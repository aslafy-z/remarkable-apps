package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// neighborView is an object linked to the one shown.
type neighborView struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
	NS    string `json:"ns"`
	Name  string `json:"name"`
	Shape string `json:"shape"`
	Talos bool   `json:"talos"`
}

func neighborOf(label string, e *entry) neighborView {
	return neighborView{Label: label, Kind: e.Kind.Key, NS: e.NS, Name: e.Name, Shape: e.Shape, Talos: e.Kind.Key == "node"}
}

var shortLabel = map[string]string{
	"deployment": "deploy", "statefulset": "sts", "daemonset": "ds", "job": "job", "cronjob": "cronjob",
	"pod": "pod", "service": "svc", "httproute": "route", "ingress": "ingress", "pvc": "pvc",
	"configmap": "cm", "secret": "secret", "certificate": "cert", "application": "argo", "node": "sur",
	"namespace": "ns",
}

// selects reports whether a label selector (matchLabels or a plain map)
// selects the labels.
func selects(selector, labels map[string]string) bool {
	if len(selector) == 0 {
		return false
	}
	for k, v := range selector {
		if labels[k] != v {
			return false
		}
	}
	return true
}

// argoAppOf names the Argo CD application that manages an object, from its
// tracking annotation or instance label.
func argoAppOf(o object) string {
	if t := text(o, "metadata", "annotations", "argocd.argoproj.io/tracking-id"); t != "" {
		if i := strings.Index(t, ":"); i > 0 {
			return t[:i]
		}
	}
	return text(o, "metadata", "labels", "app.kubernetes.io/instance")
}

func findApp(s *snapshot, appName string) *entry {
	if appName == "" {
		return nil
	}
	for _, e := range s.byKind["application"] {
		if e.Name == appName {
			return e
		}
	}
	return nil
}

// volumesOf returns the PVC and ConfigMap names a pod spec uses.
func volumesOf(spec any) (pvcs, cms []string) {
	for _, v := range objects(spec, "volumes") {
		if c := text(v, "persistentVolumeClaim", "claimName"); c != "" {
			pvcs = append(pvcs, c)
		}
		if c := text(v, "configMap", "name"); c != "" {
			cms = append(cms, c)
		}
	}
	for _, ctr := range objects(spec, "containers") {
		for _, f := range objects(ctr, "envFrom") {
			if c := text(f, "configMapRef", "name"); c != "" {
				cms = append(cms, c)
			}
		}
	}
	return pvcs, cms
}

func podsOf(s *snapshot, owner ref) []*entry {
	var out []*entry
	for _, p := range s.byKind["pod"] {
		if p.Owner == owner {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return shapeRank[out[i].Shape] < shapeRank[out[j].Shape] })
	return out
}

// neighborsOf lists what an object is connected to, most useful first.
func neighborsOf(s *snapshot, e *entry) []neighborView {
	out := []neighborView{}
	seen := map[ref]bool{e.ref(): true}
	add := func(label string, n *entry) {
		if n == nil || seen[n.ref()] || len(out) >= 10 {
			return
		}
		seen[n.ref()] = true
		out = append(out, neighborOf(label, n))
	}
	addPodSpec := func(spec any, ns string) {
		pvcs, cms := volumesOf(spec)
		for _, p := range pvcs {
			add("pvc", s.find("pvc", ns, p))
		}
		for _, c := range cms {
			if !strings.HasSuffix(c, "kube-root-ca.crt") {
				add("cm", s.find("configmap", ns, c))
			}
		}
	}
	addServicesFor := func(labels map[string]string, ns string) {
		for _, svc := range s.byKind["service"] {
			if svc.NS == ns && selects(strMap(svc.Obj, "spec", "selector"), labels) {
				add("svc", svc)
			}
		}
	}
	switch e.Kind.Key {
	case "deployment", "statefulset", "daemonset", "job":
		pods := podsOf(s, e.ref())
		for i, p := range pods {
			if i < 2 {
				add("pod", p)
			}
		}
		tplLabels := strMap(e.Obj, "spec", "template", "metadata", "labels")
		addServicesFor(tplLabels, e.NS)
		addPodSpec(field(e.Obj, "spec", "template", "spec"), e.NS)
		if e.Kind.Key == "statefulset" {
			for _, p := range pods {
				pvcs, _ := volumesOf(field(p.Obj, "spec"))
				for _, c := range pvcs {
					add("pvc", s.find("pvc", e.NS, c))
				}
			}
		}
		add("argo", findApp(s, argoAppOf(e.Obj)))
		for _, p := range pods {
			add("sur", s.find("node", "", p.Node))
		}
	case "pod":
		if e.Owner.Kind != "" {
			add(shortLabel[e.Owner.Kind], s.find(e.Owner.Kind, e.Owner.NS, e.Owner.Name))
		}
		addServicesFor(e.Labels, e.NS)
		addPodSpec(field(e.Obj, "spec"), e.NS)
		if owner := s.find(e.Owner.Kind, e.Owner.NS, e.Owner.Name); owner != nil {
			add("argo", findApp(s, argoAppOf(owner.Obj)))
		}
		add("sur", s.find("node", "", e.Node))
	case "service":
		sel := strMap(e.Obj, "spec", "selector")
		for _, p := range s.byKind["pod"] {
			if p.NS == e.NS && selects(sel, p.Labels) {
				add("pod", p)
			}
		}
		for _, r := range s.byKind["httproute"] {
			for _, rule := range objects(r.Obj, "spec", "rules") {
				for _, b := range objects(rule, "backendRefs") {
					if text(b, "name") == e.Name && (r.NS == e.NS || text(b, "namespace") == e.NS) {
						add("route", r)
					}
				}
			}
		}
		add("argo", findApp(s, argoAppOf(e.Obj)))
	case "httproute":
		for _, rule := range objects(e.Obj, "spec", "rules") {
			for _, b := range objects(rule, "backendRefs") {
				ns := text(b, "namespace")
				if ns == "" {
					ns = e.NS
				}
				add("svc", s.find("service", ns, text(b, "name")))
			}
		}
		add("argo", findApp(s, argoAppOf(e.Obj)))
	case "pvc":
		for _, p := range s.byKind["pod"] {
			pvcs, _ := volumesOf(field(p.Obj, "spec"))
			for _, c := range pvcs {
				if c == e.Name && p.NS == e.NS {
					add("pod", p)
				}
			}
		}
		add("argo", findApp(s, argoAppOf(e.Obj)))
	case "application":
		for _, res := range objects(e.Obj, "status", "resources") {
			k, ok := kindByAPIKind(text(res, "kind"))
			if ok {
				add(shortLabel[k.Key], s.find(k.Key, text(res, "namespace"), text(res, "name")))
			}
		}
	case "secret", "configmap", "certificate", "cronjob", "ingress":
		for _, p := range s.byKind["pod"] {
			if p.NS != e.NS || e.Kind.Key != "configmap" {
				continue
			}
			_, cms := volumesOf(field(p.Obj, "spec"))
			for _, c := range cms {
				if c == e.Name {
					add("pod", p)
				}
			}
		}
	}
	return out
}

type conditionView struct {
	Type   string `json:"type"`
	Status string `json:"status"`
	Bad    bool   `json:"bad"`
}

type argoView struct {
	Name     string `json:"name"`
	NS       string `json:"ns"`
	Sync     string `json:"sync"`
	Health   string `json:"health"`
	Auto     bool   `json:"auto"`
	SelfHeal bool   `json:"selfHeal"`
	Commit   string `json:"commit"`
	SyncedAt string `json:"syncedAt"`
}

type containerView struct {
	Name     string `json:"name"`
	Pod      string `json:"pod"`
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Image    string `json:"image"`
	ExitCode string `json:"exitCode"`
	Restarts int64  `json:"restarts"`
	Bad      bool   `json:"bad"`
}

type revisionView struct {
	Rev     string   `json:"rev"`
	Age     string   `json:"age"`
	Note    string   `json:"note"`
	Current bool     `json:"current"`
	Bad     bool     `json:"bad"`
	Images  []string `json:"images"`
}

type diffLine struct {
	Sign string `json:"sign"`
	Text string `json:"text"`
}

type diffView struct {
	From   string     `json:"from"`
	To     string     `json:"to"`
	Commit string     `json:"commit"`
	Lines  []diffLine `json:"lines"`
}

type timelineView struct {
	Time  string `json:"time"`
	Text  string `json:"text"`
	Shape string `json:"shape"`
}

type factView struct {
	K string `json:"k"`
	V string `json:"v"`
}

type objectEvent struct {
	Ev         string          `json:"ev"`
	Req        int             `json:"req"`
	Kind       string          `json:"kind"`
	KindAPI    string          `json:"kindApi"`
	NS         string          `json:"ns"`
	Name       string          `json:"name"`
	Shape      string          `json:"shape"`
	Headline   string          `json:"headline"`
	Reason     string          `json:"reason"`
	Conditions []conditionView `json:"conditions"`
	Argo       *argoView       `json:"argo"`
	Neighbors  []neighborView  `json:"neighbors"`
	Containers []containerView `json:"containers"`
	Revisions  []revisionView  `json:"revisions"`
	Diff       *diffView       `json:"diff"`
	Timeline   []timelineView  `json:"timeline"`
	Warnings   int             `json:"warnings"`
	Facts      []factView      `json:"facts"`
	Replicas   int64           `json:"replicas"`
	Desired    int64           `json:"desired"`
	Ready      int64           `json:"ready"`
	LogPod     string          `json:"logPod"`
	LogCtr     string          `json:"logContainer"`
	Node       string          `json:"node"`
	Pinned     bool            `json:"pinned"`
	Actions    []string        `json:"actions"`
	At         string          `json:"at"`
}

func eventTime(e object) time.Time {
	for _, p := range [][]string{{"lastTimestamp"}, {"series", "lastObservedTime"}, {"eventTime"}, {"metadata", "creationTimestamp"}} {
		raw := text(e, p...)
		if raw == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

func eventCount(e object) int64 {
	if n := number(e, "series", "count"); n > 0 {
		return n
	}
	if n := number(e, "count"); n > 0 {
		return n
	}
	return 1
}

// eventsAbout lists the events of a namespace whose object, as
// "Kind/name", is in names.
func eventsAbout(ctx context.Context, c *cluster, ns string, names map[string]bool) []object {
	ek := kindInfo{Version: "v1", Resource: "events", Namespaced: true}
	items, err := c.list(ctx, ek.path(ns, ""), nil, acceptJSON)
	if err != nil {
		return nil
	}
	var out []object
	for _, e := range items {
		if names[text(e, "involvedObject", "kind")+"/"+text(e, "involvedObject", "name")] {
			out = append(out, e)
		}
	}
	sortByTimeDesc(out, eventTime)
	return out
}

func containerViews(pod *entry) []containerView {
	out := []containerView{}
	specs := map[string]string{}
	for _, c := range objects(pod.Obj, "spec", "containers") {
		specs[text(c, "name")] = text(c, "image")
	}
	for _, cs := range objects(pod.Obj, "status", "containerStatuses") {
		v := containerView{Name: text(cs, "name"), Pod: pod.Name, Image: shortImage(specs[text(cs, "name")]),
			Restarts: number(cs, "restartCount")}
		if v.Image == "" {
			v.Image = shortImage(text(cs, "image"))
		}
		switch {
		case hasField(cs, "state", "running"):
			v.State = "Running"
			if ready, _ := field(cs, "ready").(bool); !ready {
				v.State, v.Bad = "Running, pas prêt", true
			}
		case hasField(cs, "state", "waiting"):
			v.State, v.Reason = "Waiting", text(cs, "state", "waiting", "reason")
			v.Bad = badWaitingReasons[v.Reason]
		case hasField(cs, "state", "terminated"):
			v.State, v.Reason = "Terminated", text(cs, "state", "terminated", "reason")
			v.ExitCode = text(cs, "state", "terminated", "exitCode")
			v.Bad = v.Reason != "Completed"
		}
		if code := text(cs, "lastState", "terminated", "exitCode"); v.ExitCode == "" && code != "" {
			v.ExitCode = code
		}
		out = append(out, v)
	}
	return out
}

func (a *app) object(ctx context.Context, r request) (any, error) {
	k, ok := kindByKey(r.Kind)
	if !ok {
		return nil, fmt.Errorf("type inconnu %q", r.Kind)
	}
	c, err := a.kube.cluster()
	if err != nil {
		return nil, err
	}
	s, err := a.index.get(ctx, r.Refresh)
	if err != nil {
		return nil, err
	}
	e := s.find(k.Key, r.NS, r.Name)
	if e == nil || e.Obj == nil || r.Refresh {
		accept := acceptJSON
		if k.MetadataOnly {
			o, err := c.getObject(ctx, k.path(r.NS, r.Name), url.Values{})
			if err != nil {
				return nil, err
			}
			// Secret values never leave this function.
			delete(o, "data")
			delete(o, "stringData")
			e = newEntry(k, o)
		} else {
			data, err := c.do(ctx, "GET", k.path(r.NS, r.Name), nil, accept, "", nil)
			if err != nil {
				return nil, err
			}
			o, err := decodeObject(data)
			if err != nil {
				return nil, err
			}
			e = newEntry(k, o)
		}
	}
	a.state.opened(e.ref(), a.now())
	ev := buildObject(ctx, a, c, s, e)
	ev.Req = r.Req
	for _, p := range a.state.load().Pins {
		if p == e.ref() {
			ev.Pinned = true
		}
	}
	return ev, nil
}

func buildObject(ctx context.Context, a *app, c *cluster, s *snapshot, e *entry) objectEvent {
	now := a.now()
	ev := objectEvent{Ev: "object", Kind: e.Kind.Key, KindAPI: e.Kind.Kind, NS: e.NS, Name: e.Name, Shape: e.Shape,
		Headline: e.Summary, Replicas: -1, At: clock(now), Conditions: []conditionView{},
		Neighbors: neighborsOf(s, e), Containers: []containerView{}, Revisions: []revisionView{},
		Timeline: []timelineView{}, Facts: []factView{}, Actions: []string{}}
	names := map[string]bool{e.Kind.Kind + "/" + e.Name: true}
	var pods []*entry

	for _, cond := range objects(e.Obj, "status", "conditions") {
		typ, st := text(cond, "type"), text(cond, "status")
		bad := (st == "False" && typ != "ReplicaFailure" && typ != "DiskPressure" && typ != "MemoryPressure" && typ != "PIDPressure" && typ != "NetworkUnavailable") ||
			(st == "True" && (typ == "ReplicaFailure" || strings.HasSuffix(typ, "Pressure") || typ == "NetworkUnavailable"))
		ev.Conditions = append(ev.Conditions, conditionView{Type: typ, Status: st, Bad: bad})
	}

	if app := findApp(s, argoAppOf(e.Obj)); app != nil && e.Kind.Key != "application" {
		ev.Argo = argoOf(app)
	}

	switch e.Kind.Key {
	case "deployment", "statefulset", "daemonset", "job":
		pods = podsOf(s, e.ref())
		ev.Desired, ev.Ready = number(e.Obj, "spec", "replicas"), number(e.Obj, "status", "readyReplicas")
		if e.Kind.Key == "daemonset" {
			ev.Desired, ev.Ready = number(e.Obj, "status", "desiredNumberScheduled"), number(e.Obj, "status", "numberReady")
		} else if e.Kind.Key != "job" {
			if !hasField(e.Obj, "spec", "replicas") {
				ev.Desired = 1
			}
			ev.Replicas = ev.Desired
			ev.Actions = append(ev.Actions, "restart", "scale")
		}
		if e.Kind.Key == "daemonset" {
			ev.Actions = append(ev.Actions, "restart")
		}
		if e.Kind.Key != "job" {
			ev.Headline = fmt.Sprintf("%d sur %d prêt", ev.Ready, ev.Desired)
		}
	case "pod":
		pods = []*entry{e}
		ev.Node = e.Node
		ev.Headline = e.Summary
	case "node":
		ev.Node = e.Name
		ev.Actions = append(ev.Actions, "cordon")
		if v, _ := field(e.Obj, "spec", "unschedulable").(bool); v {
			ev.Actions = []string{"uncordon"}
		}
		ev.Facts = append(ev.Facts,
			factView{"Kubelet", text(e.Obj, "status", "nodeInfo", "kubeletVersion")},
			factView{"OS", text(e.Obj, "status", "nodeInfo", "osImage")},
			factView{"Zone", text(e.Obj, "metadata", "labels", "topology.kubernetes.io/zone")})
	case "application":
		ev.Argo = argoOf(e)
		ev.Facts = append(ev.Facts,
			factView{"Dépôt", text(e.Obj, "spec", "source", "repoURL")},
			factView{"Chemin", text(e.Obj, "spec", "source", "path")},
			factView{"Destination", text(e.Obj, "spec", "destination", "namespace")})
	case "service":
		ev.Facts = append(ev.Facts, factView{"Type", text(e.Obj, "spec", "type")}, factView{"IP", text(e.Obj, "spec", "clusterIP")})
		var ports []string
		for _, p := range objects(e.Obj, "spec", "ports") {
			ports = append(ports, text(p, "port")+"/"+text(p, "protocol"))
		}
		ev.Facts = append(ev.Facts, factView{"Ports", strings.Join(ports, ", ")})
	case "pvc":
		ev.Facts = append(ev.Facts, factView{"Classe", text(e.Obj, "spec", "storageClassName")},
			factView{"Taille", text(e.Obj, "status", "capacity", "storage")}, factView{"Volume", text(e.Obj, "spec", "volumeName")})
	case "secret", "configmap":
		ev.Facts = append(ev.Facts, factView{"Contenu", "jamais lu par la tablette"})
	case "certificate":
		ev.Facts = append(ev.Facts, factView{"Expire", text(e.Obj, "status", "notAfter")},
			factView{"Domaines", strings.Join(stringList(field(e.Obj, "spec", "dnsNames")), ", ")})
	}

	for _, p := range pods {
		names["Pod/"+p.Name] = true
	}
	if len(pods) > 0 {
		worst := pods[0]
		ev.Containers = containerViews(worst)
		ev.LogPod = worst.Name
		for _, ctr := range ev.Containers {
			if ev.LogCtr == "" || (ctr.Bad && !containerBad(ev.Containers, ev.LogCtr)) {
				ev.LogCtr = ctr.Name
			}
		}
		if _, reason, _ := podState(worst.Obj); worst.Shape != shapeHealthy {
			ev.Reason = reason
		}
	}

	if e.Kind.Key == "deployment" {
		ev.Revisions, ev.Diff = revisionsOf(ctx, c, e, ev.Argo, now)
		for _, rv := range ev.Revisions {
			names["ReplicaSet/"+e.Name+"-"+rv.Note] = true
		}
		if ev.Reason != "" && len(ev.Revisions) > 0 {
			cur := ev.Revisions[len(ev.Revisions)-1]
			ev.Reason += " depuis rev " + cur.Rev + ", il y a " + cur.Age
		}
	}

	if e.Kind.Key != "secret" && e.Kind.Key != "configmap" {
		ns := e.NS
		if !e.Kind.Namespaced {
			ns = "default"
		}
		for i, evt := range eventsAbout(ctx, c, ns, names) {
			if text(evt, "type") == "Warning" {
				ev.Warnings++
			}
			if i < 5 {
				shape := shapeHealthy
				if text(evt, "type") == "Warning" {
					shape = shapeDegraded
				}
				msg := text(evt, "reason") + " · " + firstLine(text(evt, "message"))
				if n := eventCount(evt); n > 1 {
					msg += fmt.Sprintf(" ×%d", n)
				}
				ev.Timeline = append(ev.Timeline, timelineView{Time: clock(eventTime(evt)), Text: msg, Shape: shape})
			}
		}
	}
	return ev
}

func containerBad(list []containerView, n string) bool {
	for _, c := range list {
		if c.Name == n {
			return c.Bad
		}
	}
	return false
}

func stringList(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 160 {
		s = s[:157] + "…"
	}
	return s
}

func argoOf(app *entry) *argoView {
	v := &argoView{Name: app.Name, NS: app.NS, Sync: text(app.Obj, "status", "sync", "status"),
		Health: text(app.Obj, "status", "health", "status"), Auto: hasField(app.Obj, "spec", "syncPolicy", "automated")}
	v.SelfHeal, _ = field(app.Obj, "spec", "syncPolicy", "automated", "selfHeal").(bool)
	rev := text(app.Obj, "status", "sync", "revision")
	// OCI sources report "sha256:<digest>".
	if _, digest, ok := strings.Cut(rev, ":"); ok {
		rev = digest
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	v.Commit = rev
	if t := timeOf(app.Obj, "status", "operationState", "finishedAt"); !t.IsZero() {
		v.SyncedAt = clock(t)
	}
	return v
}

func imagesOf(spec any) []string {
	var out []string
	for _, ctr := range objects(spec, "containers") {
		out = append(out, text(ctr, "name")+"="+text(ctr, "image"))
	}
	return out
}

// revisionsOf lists the last three ReplicaSets of a Deployment, oldest
// first, and the image change from the previous to the current one.
func revisionsOf(ctx context.Context, c *cluster, d *entry, argo *argoView, now time.Time) ([]revisionView, *diffView) {
	rsk := kindInfo{Group: "apps", Version: "v1", Resource: "replicasets", Namespaced: true}
	items, err := c.list(ctx, rsk.path(d.NS, ""), nil, acceptJSON)
	if err != nil {
		return []revisionView{}, nil
	}
	type rs struct {
		rev    int
		obj    object
		images []string
	}
	// Scheduling fields compared between revisions, besides images.
	placement := []string{"nodeSelector", "affinity", "tolerations", "nodeName", "priorityClassName"}
	var list []rs
	for _, o := range items {
		owned := false
		for _, ow := range objects(o, "metadata", "ownerReferences") {
			if text(ow, "kind") == "Deployment" && text(ow, "name") == d.Name {
				owned = true
			}
		}
		if !owned {
			continue
		}
		n, _ := strconv.Atoi(text(o, "metadata", "annotations", "deployment.kubernetes.io/revision"))
		list = append(list, rs{rev: n, obj: o, images: imagesOf(field(o, "spec", "template", "spec"))})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].rev < list[j].rev })
	if len(list) > 3 {
		list = list[len(list)-3:]
	}
	out := []revisionView{}
	for i, x := range list {
		current := i == len(list)-1
		v := revisionView{Rev: strconv.Itoa(x.rev), Age: ago(now.Sub(timeOf(x.obj, "metadata", "creationTimestamp"))),
			Current: current, Images: x.images}
		hash := name(x.obj)
		if j := strings.LastIndex(hash, "-"); j >= 0 {
			hash = hash[j+1:]
		}
		v.Note = hash
		if current {
			v.Bad = d.Shape == shapeFailing || d.Shape == shapeDegraded
		}
		out = append(out, v)
	}
	if len(list) < 2 {
		return out, nil
	}
	prev, cur := list[len(list)-2], list[len(list)-1]
	diff := &diffView{From: strconv.Itoa(prev.rev), To: strconv.Itoa(cur.rev)}
	if argo != nil {
		diff.Commit = argo.Commit
	}
	old := map[string]string{}
	for _, im := range prev.images {
		k, v, _ := strings.Cut(im, "=")
		old[k] = v
	}
	for _, im := range cur.images {
		k, v, _ := strings.Cut(im, "=")
		if old[k] != v {
			if old[k] != "" {
				diff.Lines = append(diff.Lines, diffLine{Sign: "-", Text: "image: " + shortImage(old[k])})
			}
			diff.Lines = append(diff.Lines, diffLine{Sign: "+", Text: "image: " + shortImage(v)})
		}
	}
	for _, f := range placement {
		before := compactJSON(field(prev.obj, "spec", "template", "spec", f))
		after := compactJSON(field(cur.obj, "spec", "template", "spec", f))
		if before != after {
			if before != "" {
				diff.Lines = append(diff.Lines, diffLine{Sign: "-", Text: f + ": " + before})
			}
			if after != "" {
				diff.Lines = append(diff.Lines, diffLine{Sign: "+", Text: f + ": " + after})
			}
		}
	}
	if len(diff.Lines) == 0 {
		diff.Lines = append(diff.Lines, diffLine{Sign: " ", Text: "mêmes images et même placement, autre changement du template"})
	}
	return out, diff
}

// compactJSON prints a value on one line, at most 300 characters.
func compactJSON(v any) string {
	if v == nil {
		return ""
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	out := string(raw)
	if len(out) > 300 {
		out = out[:297] + "…"
	}
	return out
}
