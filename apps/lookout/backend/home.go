package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxAttention    = 4
	recentWindow    = time.Hour
	maxRecent       = 7
	releaseCacheTTL = 6 * time.Hour
)

type countPair struct {
	Ready int `json:"ready"`
	Total int `json:"total"`
}

type attentionView struct {
	Kind      string `json:"kind"`
	NS        string `json:"ns"`
	Name      string `json:"name"`
	Shape     string `json:"shape"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	ErrorLine string `json:"errorLine"`
	Age       string `json:"age"`
	Talos     bool   `json:"talos"`
}

type upgradeCard struct {
	From     string   `json:"from"`
	To       string   `json:"to"`
	Machines int      `json:"machines"`
	Skipped  []string `json:"skipped"`
}

type homeEvent struct {
	Ev           string          `json:"ev"`
	Req          int             `json:"req"`
	Cluster      string          `json:"cluster"`
	Talos        string          `json:"talos"`
	Kubernetes   string          `json:"kubernetes"`
	Sites        int             `json:"sites"`
	Machines     countPair       `json:"machines"`
	Pods         countPair       `json:"pods"`
	Etcd         *countPair      `json:"etcd"`
	Alerts       int             `json:"alerts"`
	AlertsKnown  bool            `json:"alertsKnown"`
	Attention    []attentionView `json:"attention"`
	Upgrade      *upgradeCard    `json:"upgrade"`
	Recent       []eventView     `json:"recent"`
	Integrations []integration   `json:"integrations"`
	Notes        []string        `json:"notes"`
	At           string          `json:"at"`
}

var talosVersionRe = regexp.MustCompile(`v(\d+\.\d+\.\d+)`)

func (a *app) home(ctx context.Context, r request) (any, error) {
	c, err := a.kube.cluster()
	if err != nil {
		return nil, err
	}
	s, err := a.index.get(ctx, r.Refresh)
	if err != nil {
		return nil, err
	}
	ev := homeEvent{Ev: "home", Req: r.Req, Cluster: c.context, At: clock(s.at), Attention: []attentionView{},
		Recent: []eventView{}, Integrations: []integration{}, Notes: []string{}}
	if i := strings.Index(ev.Cluster, "@"); i >= 0 {
		ev.Cluster = ev.Cluster[i+1:]
	}

	zones := map[string]bool{}
	var outOfService []string
	for _, n := range s.byKind["node"] {
		ev.Machines.Total++
		if nodeReady(n.Obj) {
			ev.Machines.Ready++
		}
		if nodeOutOfService(n.Obj) {
			outOfService = append(outOfService, n.Name)
		}
		if z := text(n.Obj, "metadata", "labels", "topology.kubernetes.io/zone"); z != "" {
			zones[z] = true
		}
		if m := talosVersionRe.FindStringSubmatch(text(n.Obj, "status", "nodeInfo", "osImage")); m != nil && ev.Talos == "" {
			ev.Talos = m[1]
		}
		if ev.Kubernetes == "" {
			ev.Kubernetes = strings.TrimPrefix(text(n.Obj, "status", "nodeInfo", "kubeletVersion"), "v")
		}
	}
	ev.Sites = len(zones)
	for _, p := range s.byKind["pod"] {
		ev.Pods.Total++
		if p.Shape == shapeHealthy {
			ev.Pods.Ready++
		}
	}

	var wg sync.WaitGroup
	var alerts []alert
	var alertState integration
	var recent []eventView
	var etcd *countPair
	var etcdNote string
	var latest string
	wg.Add(4)
	go func() {
		defer wg.Done()
		alerts, alertState = readAlerts(ctx, c, s)
	}()
	go func() {
		defer wg.Done()
		rows, _, _ := a.readEvents(ctx, c, s, "", false, true)
		cut := a.now().Add(-recentWindow)
		for _, v := range rows {
			if v.at.Before(cut) || len(recent) >= maxRecent {
				break
			}
			if v.Source == "vmalert" || v.Shape != shapeHealthy || interestingNormal(v.Reason) {
				recent = append(recent, v)
			}
		}
	}()
	go func() {
		defer wg.Done()
		tctx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		etcd, etcdNote = a.etcdCount(tctx)
	}()
	go func() {
		defer wg.Done()
		latest = a.latest.get(ctx, a.now())
	}()
	wg.Wait()

	ev.Integrations = append(ev.Integrations, alertState)
	if alertState.Status == "ok" {
		ev.AlertsKnown = true
		for _, al := range alerts {
			if al.counted() {
				ev.Alerts++
			}
		}
	} else if alertState.Status != "absent" {
		ev.Notes = append(ev.Notes, "Alertes partielles : "+alertState.Note+".")
	}
	ev.Etcd = etcd
	if etcdNote != "" {
		ev.Notes = append(ev.Notes, etcdNote)
	}
	ev.Recent = recent
	if ev.Recent == nil {
		ev.Recent = []eventView{}
	}

	ev.Attention = a.attention(ctx, c, s)

	if latest != "" && ev.Talos != "" && versionLess(ev.Talos, latest) {
		sort.Strings(outOfService)
		ev.Upgrade = &upgradeCard{From: ev.Talos, To: latest, Machines: ev.Machines.Total - len(outOfService), Skipped: outOfService}
	}
	return ev, nil
}

// interestingNormal keeps the normal events worth a line on the home page.
func interestingNormal(reason string) bool {
	switch reason {
	case "ScalingReplicaSet", "SuccessfulCreate", "Scheduled", "Pulled", "Pulling", "Created", "Started",
		"SuccessfulDelete", "Killing", "LeaderElection", "Sync", "Completed", "SawCompletedJob", "SuccessfulRescale":
		return false
	}
	return true
}

// attention lists what needs the reader, worst first.
func (a *app) attention(ctx context.Context, c *cluster, s *snapshot) []attentionView {
	var out []attentionView
	add := func(e *entry, title, detail string) {
		out = append(out, attentionView{Kind: e.Kind.Key, NS: e.NS, Name: e.Name, Shape: e.Shape, Title: title,
			Detail: detail, Talos: e.Kind.Key == "node"})
	}
	for _, key := range []string{"node", "deployment", "statefulset", "daemonset", "application", "pvc", "certificate"} {
		for _, e := range s.byKind[key] {
			if e.Shape != shapeFailing && e.Shape != shapeDegraded {
				continue
			}
			switch key {
			case "node":
				add(e, e.Name, "Machine NotReady")
			case "deployment", "statefulset", "daemonset":
				pods := podsOf(s, e.ref())
				detail := e.Summary
				if len(pods) > 0 && pods[0].Shape != shapeHealthy {
					_, reason, restarts := podState(pods[0].Obj)
					detail = reason + " · " + e.NS
					if restarts > 0 {
						detail = fmt.Sprintf("%s, %d redémarrages · %s", reason, restarts, e.NS)
					}
				}
				add(e, e.Name, detail)
			case "application":
				add(e, e.Name, "Argo CD "+e.Summary)
			default:
				add(e, e.Name, e.Kind.Kind+" · "+e.Summary+" · "+e.NS)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return shapeRank[out[i].Shape] < shapeRank[out[j].Shape] })
	if len(out) > maxAttention {
		out = out[:maxAttention]
	}
	// Workloads in trouble give their age; the first one also gets the
	// line that explains it.
	explained := false
	for i := range out {
		if out[i].Kind != "deployment" && out[i].Kind != "statefulset" && out[i].Kind != "daemonset" {
			continue
		}
		e := s.find(out[i].Kind, out[i].NS, out[i].Name)
		pods := podsOf(s, e.ref())
		if len(pods) == 0 {
			continue
		}
		out[i].Age = ago(a.now().Sub(pods[0].Created))
		if !explained {
			out[i].ErrorLine = a.errorLine(ctx, c, pods[0])
			explained = true
		}
	}
	if out == nil {
		out = []attentionView{}
	}
	return out
}

// errorLine is the termination message of a failing container, else the
// last error line of its previous run.
func (a *app) errorLine(ctx context.Context, c *cluster, pod *entry) string {
	for _, cs := range objects(pod.Obj, "status", "containerStatuses") {
		if msg := strings.TrimSpace(text(cs, "lastState", "terminated", "message")); msg != "" {
			return firstLine(msg)
		}
	}
	for _, cs := range objects(pod.Obj, "status", "containerStatuses") {
		if number(cs, "restartCount") == 0 {
			continue
		}
		lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		lines := a.tailOf(lctx, c, pod.NS, pod.Name, text(cs, "name"), true, 60)
		cancel()
		for i := len(lines) - 1; i >= 0; i-- {
			if lines[i].Level == "error" {
				return firstLine(lines[i].Text)
			}
		}
	}
	return ""
}

// releaseCache remembers the latest Talos release published on GitHub.
type releaseCache struct {
	mu  sync.Mutex
	at  time.Time
	tag string
}

var releaseURL = "https://api.github.com/repos/siderolabs/talos/releases/latest"

func (rc *releaseCache) get(ctx context.Context, now time.Time) string {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if !rc.at.IsZero() && now.Sub(rc.at) < releaseCacheTTL {
		return rc.tag
	}
	rctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return rc.tag
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "lookout-remarkable")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return rc.tag
	}
	defer resp.Body.Close()
	var body struct {
		TagName string `json:"tag_name"`
	}
	if resp.StatusCode == 200 && json.NewDecoder(resp.Body).Decode(&body) == nil {
		rc.tag = strings.TrimPrefix(body.TagName, "v")
		rc.at = now
	}
	return rc.tag
}

// versionLess compares two x.y.z versions.
func versionLess(a, b string) bool {
	var x, y [3]int
	fmt.Sscanf(a, "%d.%d.%d", &x[0], &x[1], &x[2])
	fmt.Sscanf(b, "%d.%d.%d", &y[0], &y[1], &y[2])
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}
