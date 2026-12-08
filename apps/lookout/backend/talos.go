package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	goyaml "go.yaml.in/yaml/v4"
	"google.golang.org/protobuf/types/known/emptypb"
	"sigs.k8s.io/yaml"
)

var errNoTalosconfig = errors.New("no talosconfig")

// Talos resources are read as raw COSI resources and decoded from the YAML
// spec the server sends along. The typed decoders of the machinery
// packages fail on the tablet's armv7 ("error while unmarshalling field
// 'State'"), so those packages are not imported: unregistered types come
// back undecoded.
const (
	peerStatusType     = "KubeSpanPeerStatuses.kubespan.talos.dev"
	diskType           = "Disks.block.talos.dev"
	securityStateType  = "SecurityStates.talos.dev"
	extensionStatus    = "ExtensionStatuses.runtime.talos.dev"
	kubespanNamespace  = "kubespan"
	talosRuntimeSpaces = "runtime"
)

// cosiItem is one resource: its ID and its spec as JSON.
type cosiItem struct {
	ID   string
	Spec []byte
}

// listResources lists a resource type on the node in ctx.
func listResources(ctx context.Context, tc *talosclient.Client, ns, typ string) ([]cosiItem, error) {
	list, err := tc.COSI.List(ctx, resource.NewMetadata(ns, typ, "", resource.VersionUndefined))
	if err != nil {
		return nil, err
	}
	var out []cosiItem
	for _, r := range list.Items {
		raw, err := goyaml.Marshal(r.Spec())
		if err != nil {
			return nil, fmt.Errorf("%s: %w", typ, err)
		}
		spec, err := yaml.YAMLToJSON(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", typ, err)
		}
		out = append(out, cosiItem{ID: r.Metadata().ID(), Spec: spec})
	}
	return out, nil
}

// talosAccess opens a Talos API client from the talosconfig pushed to the
// tablet. That config carries the os:reader role: every call here reads.
type talosAccess struct {
	path string

	mu      sync.Mutex
	modTime time.Time
	client  *talosclient.Client
}

func (t *talosAccess) get(ctx context.Context) (*talosclient.Client, error) {
	info, err := os.Stat(t.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errNoTalosconfig
		}
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.client != nil && info.ModTime().Equal(t.modTime) {
		return t.client, nil
	}
	if t.client != nil {
		t.client.Close()
	}
	c, err := talosclient.New(ctx, talosclient.WithConfigFromFile(t.path))
	if err != nil {
		return nil, fmt.Errorf("talos client: %w", err)
	}
	t.client, t.modTime = c, info.ModTime()
	return c, nil
}

// nodeIP returns the InternalIP of a Kubernetes node, which Talos also
// answers on.
func nodeIP(n *entry) string {
	for _, a := range objects(n.Obj, "status", "addresses") {
		if text(a, "type") == "InternalIP" {
			return text(a, "address")
		}
	}
	return ""
}

func controlPlane(s *snapshot) *entry {
	for _, n := range s.byKind["node"] {
		if _, ok := strMap(n.Obj, "metadata", "labels")["node-role.kubernetes.io/control-plane"]; ok {
			return n
		}
	}
	return nil
}

type serviceView struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Shape string `json:"shape"`
}

type diskView struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Size   string `json:"size"`
	Used   int    `json:"used"`
	Shape  string `json:"shape"`
	Health string `json:"health"`
}

type machineEvent struct {
	Ev         string        `json:"ev"`
	Req        int           `json:"req"`
	Name       string        `json:"name"`
	Role       string        `json:"role"`
	Zone       string        `json:"zone"`
	IP         string        `json:"ip"`
	Uptime     string        `json:"uptime"`
	Shape      string        `json:"shape"`
	Pods       int           `json:"pods"`
	Talos      string        `json:"talos"`
	Kubernetes string        `json:"kubernetes"`
	Arch       string        `json:"arch"`
	Extensions []string      `json:"extensions"`
	SecureBoot string        `json:"secureBoot"`
	Services   []serviceView `json:"services"`
	Disks      []diskView    `json:"disks"`
	Unreadable []string      `json:"unreadable"`
	Cordoned   bool          `json:"cordoned"`
	At         string        `json:"at"`
}

func humanBytes(n uint64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d o", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.0f %co", float64(n)/float64(div), "kMGTPE"[exp])
}

func (a *app) machine(ctx context.Context, r request) (any, error) {
	s, err := a.index.get(ctx, false)
	if err != nil {
		return nil, err
	}
	n := s.find("node", "", r.Name)
	if n == nil {
		return nil, fmt.Errorf("machine %q inconnue", r.Name)
	}
	ev := machineEvent{Ev: "machine", Req: r.Req, Name: n.Name, Shape: n.Shape, IP: nodeIP(n), At: clock(a.now()),
		Zone:       text(n.Obj, "metadata", "labels", "topology.kubernetes.io/zone"),
		Kubernetes: strings.TrimPrefix(text(n.Obj, "status", "nodeInfo", "kubeletVersion"), "v"),
		Arch:       text(n.Obj, "status", "nodeInfo", "architecture"),
		Extensions: []string{}, Services: []serviceView{}, Disks: []diskView{}, Unreadable: []string{}}
	ev.Role = "worker"
	if _, ok := strMap(n.Obj, "metadata", "labels")["node-role.kubernetes.io/control-plane"]; ok {
		ev.Role = "control plane"
	}
	ev.Cordoned, _ = field(n.Obj, "spec", "unschedulable").(bool)
	if m := talosVersionRe.FindStringSubmatch(text(n.Obj, "status", "nodeInfo", "osImage")); m != nil {
		ev.Talos = m[1]
	}
	for _, p := range s.byKind["pod"] {
		if p.Node == n.Name {
			ev.Pods++
		}
	}
	if nodeOutOfService(n.Obj) {
		ev.Unreadable = append(ev.Unreadable, "Machine hors service : l'API Talos n'est pas interrogée.")
		return ev, nil
	}
	tc, err := a.talos.get(ctx)
	if err != nil {
		return nil, err
	}
	nctx := talosclient.WithNode(ctx, ev.IP)
	fail := func(what string, err error) {
		log := what + " : " + talosError(err)
		ev.Unreadable = append(ev.Unreadable, log)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	run := func(f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f()
		}()
	}
	run(func() {
		resp, err := tc.MachineClient.SystemStat(nctx, &emptypb.Empty{})
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			fail("uptime", err)
			return
		}
		if len(resp.Messages) > 0 && resp.Messages[0].BootTime > 0 {
			ev.Uptime = ago(a.now().Sub(time.Unix(int64(resp.Messages[0].BootTime), 0)))
		}
	})
	run(func() {
		resp, err := tc.ServiceList(nctx)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			fail("services", err)
			return
		}
		for _, m := range resp.Messages {
			for _, svc := range m.Services {
				v := serviceView{Name: svc.Id, State: svc.State, Shape: shapeHealthy}
				switch {
				case svc.State != "Running" && svc.State != "Finished":
					v.Shape = shapeFailing
				case svc.Health != nil && !svc.Health.Unknown && !svc.Health.Healthy:
					v.Shape = shapeDegraded
				}
				ev.Services = append(ev.Services, v)
			}
		}
		sort.Slice(ev.Services, func(i, j int) bool { return ev.Services[i].Name < ev.Services[j].Name })
	})
	run(func() {
		list, err := listResources(nctx, tc, talosRuntimeSpaces, extensionStatus)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			fail("extensions", err)
			return
		}
		for _, it := range list {
			var spec struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
			}
			if json.Unmarshal(it.Spec, &spec) == nil && spec.Metadata.Name != "" {
				ev.Extensions = append(ev.Extensions, spec.Metadata.Name)
			}
		}
		sort.Strings(ev.Extensions)
	})
	run(func() {
		list, err := listResources(nctx, tc, talosRuntimeSpaces, securityStateType)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			fail("Secure Boot", err)
			return
		}
		for _, it := range list {
			var spec struct {
				SecureBoot bool `json:"secureBoot"`
			}
			_ = json.Unmarshal(it.Spec, &spec)
			if spec.SecureBoot {
				ev.SecureBoot = "activé"
			} else {
				ev.SecureBoot = "désactivé"
			}
		}
	})
	var disks []cosiItem
	var mounts []*machine.MountStat
	run(func() {
		list, err := listResources(nctx, tc, talosRuntimeSpaces, diskType)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			fail("disques", err)
			return
		}
		disks = list
	})
	run(func() {
		resp, err := tc.Mounts(nctx)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			fail("montages", err)
			return
		}
		for _, m := range resp.Messages {
			mounts = append(mounts, m.Stats...)
		}
	})
	run(func() {
		resp, err := tc.Version(nctx)
		mu.Lock()
		defer mu.Unlock()
		if err == nil && len(resp.Messages) > 0 && resp.Messages[0].Version != nil {
			ev.Talos = strings.TrimPrefix(resp.Messages[0].Version.Tag, "v")
		}
	})
	wg.Wait()
	ev.Disks = diskViews(disks, mounts)
	return ev, nil
}

// diskViews keeps the real disks and reads the EPHEMERAL usage from /var.
func diskViews(disks []cosiItem, mounts []*machine.MountStat) []diskView {
	var varSize, varAvail uint64
	var varDev string
	for _, m := range mounts {
		if m.MountedOn == "/var" {
			varSize, varAvail, varDev = m.Size, m.Available, m.Filesystem
		}
	}
	out := []diskView{}
	for _, d := range disks {
		var spec struct {
			Size      uint64 `json:"size"`
			Readonly  bool   `json:"readonly"`
			CDROM     bool   `json:"cdrom"`
			Model     string `json:"model"`
			Transport string `json:"transport"`
		}
		if json.Unmarshal(d.Spec, &spec) != nil {
			continue
		}
		id := d.ID
		if spec.CDROM || spec.Readonly || spec.Size == 0 || strings.HasPrefix(id, "loop") ||
			strings.HasPrefix(id, "zram") || strings.HasPrefix(id, "dm-") ||
			strings.HasPrefix(id, "rbd") || strings.HasPrefix(id, "nbd") {
			continue
		}
		v := diskView{Name: id, Size: humanBytes(spec.Size), Used: -1, Shape: shapeHealthy,
			Health: "santé non remontée", Role: strings.TrimSpace(spec.Model + " " + spec.Transport)}
		if varDev != "" && strings.Contains(varDev, id) && varSize > 0 {
			v.Role = "système, EPHEMERAL"
			v.Used = int(100 * (varSize - varAvail) / varSize)
			if v.Used >= 85 {
				v.Shape = shapeDegraded
			}
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func talosError(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "PermissionDenied") {
		return "refusé au rôle os:reader"
	}
	if strings.Contains(msg, "DeadlineExceeded") || errors.Is(err, context.DeadlineExceeded) {
		return "pas de réponse à temps"
	}
	if i := strings.LastIndex(msg, "desc = "); i >= 0 {
		msg = msg[i+7:]
	}
	return firstLine(msg)
}

type etcdMemberView struct {
	Name    string `json:"name"`
	Leader  bool   `json:"leader"`
	Learner bool   `json:"learner"`
	Errors  string `json:"errors"`
}

type etcdEvent struct {
	Ev          string           `json:"ev"`
	Req         int              `json:"req"`
	Version     string           `json:"version"`
	Members     []etcdMemberView `json:"members"`
	Healthy     int              `json:"healthy"`
	Quorum      int              `json:"quorum"`
	DBSize      string           `json:"dbSize"`
	DBInUse     string           `json:"dbInUse"`
	Reclaimable string           `json:"reclaimable"`
	UsedPercent int              `json:"usedPercent"`
	Quota       string           `json:"quota"`
	RaftTerm    uint64           `json:"raftTerm"`
	RaftIndex   uint64           `json:"raftIndex"`
	Alarms      []string         `json:"alarms"`
	Warning     string           `json:"warning"`
	Node        string           `json:"node"`
	At          string           `json:"at"`
}

// etcdQuota is Talos's default backend quota; the lab does not change it.
const etcdQuota = 2 << 30

func (a *app) etcd(ctx context.Context, r request) (any, error) {
	s, err := a.index.get(ctx, false)
	if err != nil {
		return nil, err
	}
	cp := controlPlane(s)
	if cp == nil {
		return nil, errors.New("aucun control plane dans le cluster")
	}
	tc, err := a.talos.get(ctx)
	if err != nil {
		return nil, err
	}
	nctx := talosclient.WithNode(ctx, nodeIP(cp))
	ev := etcdEvent{Ev: "etcd", Req: r.Req, Node: cp.Name, Members: []etcdMemberView{}, Alarms: []string{}, At: clock(a.now()),
		Quota: humanBytes(etcdQuota)}
	members, err := tc.EtcdMemberList(nctx, &machine.EtcdMemberListRequest{})
	if err != nil {
		return nil, errors.New("etcd : " + talosError(err))
	}
	status, err := tc.EtcdStatus(nctx)
	if err != nil {
		return nil, errors.New("etcd : " + talosError(err))
	}
	var leader uint64
	if len(status.Messages) > 0 && status.Messages[0].MemberStatus != nil {
		ms := status.Messages[0].MemberStatus
		leader = ms.Leader
		ev.Version = ms.StorageVersion
		ev.DBSize, ev.DBInUse = humanBytes(uint64(ms.DbSize)), humanBytes(uint64(ms.DbSizeInUse))
		ev.Reclaimable = humanBytes(uint64(ms.DbSize - ms.DbSizeInUse))
		ev.UsedPercent = int(100 * ms.DbSize / etcdQuota)
		ev.RaftTerm, ev.RaftIndex = ms.RaftTerm, ms.RaftIndex
		if len(ms.Errors) > 0 {
			ev.Alarms = append(ev.Alarms, ms.Errors...)
		}
	}
	for _, m := range members.Messages {
		for _, mb := range m.Members {
			v := etcdMemberView{Name: mb.Hostname, Leader: mb.Id == leader, Learner: mb.IsLearner}
			if !mb.IsLearner {
				ev.Healthy++
			}
			ev.Members = append(ev.Members, v)
		}
	}
	ev.Quorum = len(ev.Members)/2 + 1
	if alarms, err := tc.EtcdAlarmList(nctx); err == nil {
		for _, m := range alarms.Messages {
			for _, al := range m.MemberAlarms {
				ev.Alarms = append(ev.Alarms, al.Alarm.String())
			}
		}
	}
	if len(ev.Members) == 1 {
		ev.Warning = "Aucun membre de secours : si " + ev.Members[0].Name + " s'arrête, l'API Kubernetes s'arrête avec lui."
	}
	return ev, nil
}

// etcdCount is the home page's etcd tile, or a note saying why it is
// missing.
func (a *app) etcdCount(ctx context.Context) (*countPair, string) {
	v, err := a.etcd(ctx, request{})
	if err != nil {
		return nil, "etcd non lu : " + describeError(err)
	}
	e := v.(etcdEvent)
	return &countPair{Ready: e.Healthy, Total: len(e.Members)}, ""
}

type peerView struct {
	Name      string `json:"name"`
	State     string `json:"state"`
	Shape     string `json:"shape"`
	Handshake string `json:"handshake"`
	Received  string `json:"received"`
	Endpoint  string `json:"endpoint"`
	OutOfSvc  bool   `json:"outOfService"`
}

type siteView struct {
	Zone     string     `json:"zone"`
	Region   string     `json:"region"`
	Linked   bool       `json:"linked"`
	Machines []peerView `json:"machines"`
	Note     string     `json:"note"`
}

type sitesEvent struct {
	Ev     string     `json:"ev"`
	Req    int        `json:"req"`
	Sites  []siteView `json:"sites"`
	Linked int        `json:"linked"`
	From   string     `json:"from"`
	Note   string     `json:"note"`
	At     string     `json:"at"`
}

func (a *app) sites(ctx context.Context, r request) (any, error) {
	s, err := a.index.get(ctx, false)
	if err != nil {
		return nil, err
	}
	cp := controlPlane(s)
	if cp == nil {
		return nil, errors.New("aucun control plane dans le cluster")
	}
	ev := sitesEvent{Ev: "sites", Req: r.Req, From: cp.Name, Sites: []siteView{}, At: clock(a.now())}
	type peerSpec struct {
		Label             string    `json:"label"`
		Endpoint          string    `json:"endpoint"`
		State             string    `json:"state"`
		ReceiveBytes      int64     `json:"receiveBytes"`
		LastHandshakeTime time.Time `json:"lastHandshakeTime"`
	}
	peers := map[string]peerSpec{}
	tc, err := a.talos.get(ctx)
	if err == nil {
		var list []cosiItem
		list, err = listResources(talosclient.WithNode(ctx, nodeIP(cp)), tc, kubespanNamespace, peerStatusType)
		for _, it := range list {
			var p peerSpec
			if json.Unmarshal(it.Spec, &p) == nil {
				peers[p.Label] = p
			}
		}
	}
	if err != nil {
		ev.Note = "KubeSpan non lu : " + describeErrorOrTalos(err)
	}
	byZone := map[string]*siteView{}
	var order []string
	for _, n := range s.byKind["node"] {
		zone := text(n.Obj, "metadata", "labels", "topology.kubernetes.io/zone")
		sv := byZone[zone]
		if sv == nil {
			sv = &siteView{Zone: zone, Region: text(n.Obj, "metadata", "labels", "topology.kubernetes.io/region")}
			byZone[zone] = sv
			order = append(order, zone)
		}
		pv := peerView{Name: n.Name, Shape: n.Shape, OutOfSvc: nodeOutOfService(n.Obj)}
		if n.Name == cp.Name {
			pv.State = "point de vue"
			pv.Endpoint = nodeIP(n)
			sv.Linked = true
		} else if p, ok := peers[n.Name]; ok {
			pv.State = p.State
			if !p.LastHandshakeTime.IsZero() {
				pv.Handshake = ago(a.now().Sub(p.LastHandshakeTime))
			}
			pv.Received = humanBytes(uint64(p.ReceiveBytes))
			pv.Endpoint = p.Endpoint
			if p.State == "up" {
				sv.Linked = true
			}
		} else if ev.Note == "" {
			pv.State = "inconnu"
		}
		sv.Machines = append(sv.Machines, pv)
	}
	// The control plane's site first, then by name.
	cpZone := text(cp.Obj, "metadata", "labels", "topology.kubernetes.io/zone")
	sort.SliceStable(order, func(i, j int) bool {
		ci, cj := order[i] == cpZone, order[j] == cpZone
		if ci != cj {
			return ci
		}
		return order[i] < order[j]
	})
	for _, z := range order {
		sv := byZone[z]
		sort.Slice(sv.Machines, func(i, j int) bool { return sv.Machines[i].Name < sv.Machines[j].Name })
		if sv.Linked {
			ev.Linked++
		}
		ev.Sites = append(ev.Sites, *sv)
	}
	return ev, nil
}

func describeErrorOrTalos(err error) string {
	if errors.Is(err, errNoTalosconfig) {
		return describeError(err)
	}
	return talosError(err)
}
