package main

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	indexTTL       = 60 * time.Second
	maxResults     = 40
	listKindTimout = 15 * time.Second
)

// entry is one indexed object.
type entry struct {
	Kind    kindInfo
	NS      string
	Name    string
	Shape   string
	Summary string
	Labels  map[string]string
	Created time.Time
	// Pods only.
	Node        string
	Restarts    int64
	LastRestart time.Time
	Owner       ref
	// Full object, except for metadata-only kinds.
	Obj object
}

func (e *entry) ref() ref { return ref{Kind: e.Kind.Key, NS: e.NS, Name: e.Name} }

// snapshot is the cluster as last listed.
type snapshot struct {
	at      time.Time
	entries []*entry
	byKind  map[string][]*entry
	// Kinds that could not be listed, with why.
	missing map[string]string
}

func (s *snapshot) find(kind, ns, n string) *entry {
	for _, e := range s.byKind[kind] {
		if e.Name == n && e.NS == ns {
			return e
		}
	}
	return nil
}

type searchIndex struct {
	app *app

	mu   sync.Mutex
	snap *snapshot
}

// get returns the snapshot, listing the cluster again when it is older
// than indexTTL or when refresh is set.
func (x *searchIndex) get(ctx context.Context, refresh bool) (*snapshot, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.snap != nil && !refresh && x.app.now().Sub(x.snap.at) < indexTTL {
		return x.snap, nil
	}
	c, err := x.app.kube.cluster()
	if err != nil {
		return nil, err
	}
	snap := &snapshot{at: x.app.now(), byKind: map[string][]*entry{}, missing: map[string]string{}}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for _, k := range kinds {
		wg.Add(1)
		go func(k kindInfo) {
			defer wg.Done()
			lctx, cancel := context.WithTimeout(ctx, listKindTimout)
			defer cancel()
			accept := acceptJSON
			if k.MetadataOnly {
				accept = acceptMetadata
			}
			items, err := c.list(lctx, k.path("", ""), nil, accept)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if isNotFound(err) {
					snap.missing[k.Key] = "absent du cluster"
				} else {
					snap.missing[k.Key] = describeError(err)
					if firstErr == nil && (k.Key == "pod" || k.Key == "node") {
						firstErr = err
					}
				}
				return
			}
			for _, o := range items {
				snap.byKind[k.Key] = append(snap.byKind[k.Key], newEntry(k, o))
			}
		}(k)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	for _, k := range kinds {
		snap.entries = append(snap.entries, snap.byKind[k.Key]...)
	}
	x.snap = snap
	return snap, nil
}

func newEntry(k kindInfo, o object) *entry {
	e := &entry{Kind: k, NS: namespace(o), Name: name(o), Labels: strMap(o, "metadata", "labels"),
		Created: timeOf(o, "metadata", "creationTimestamp")}
	e.Shape, e.Summary = state(k, o)
	if !k.MetadataOnly {
		e.Obj = o
	}
	if k.Key == "pod" {
		e.Node = text(o, "spec", "nodeName")
		_, _, e.Restarts = podState(o)
		for _, cs := range objects(o, "status", "containerStatuses") {
			if t := timeOf(cs, "lastState", "terminated", "finishedAt"); t.After(e.LastRestart) {
				e.LastRestart = t
			}
		}
		e.Owner = podOwner(o)
	}
	return e
}

// podOwner names the workload that runs a pod, following a ReplicaSet to
// its Deployment by name.
func podOwner(p object) ref {
	for _, o := range objects(p, "metadata", "ownerReferences") {
		n := text(o, "name")
		switch text(o, "kind") {
		case "ReplicaSet":
			if i := strings.LastIndex(n, "-"); i > 0 {
				return ref{Kind: "deployment", NS: namespace(p), Name: n[:i]}
			}
		case "StatefulSet":
			return ref{Kind: "statefulset", NS: namespace(p), Name: n}
		case "DaemonSet":
			return ref{Kind: "daemonset", NS: namespace(p), Name: n}
		case "Job":
			return ref{Kind: "job", NS: namespace(p), Name: n}
		}
	}
	return ref{}
}

// query is a parsed search line.
type query struct {
	Text   string
	NS     string
	Kind   string
	On     string
	Is     string
	Since  time.Time
	Labels map[string]string
	// Tokens shown back to the reader, in the order typed.
	Tokens []string
}

// parseQuery reads "jelly ns:media kind:pod on:orion is:restarting
// since:08:00 app=immich". Unknown prefixes stay part of the free text.
func parseQuery(line string, now time.Time) query {
	q := query{Labels: map[string]string{}}
	var free []string
	for _, tok := range strings.Fields(line) {
		if tok == ">" {
			continue
		}
		key, val, ok := strings.Cut(tok, ":")
		if ok && val != "" {
			switch strings.ToLower(key) {
			case "ns", "namespace":
				q.NS = val
				q.Tokens = append(q.Tokens, tok)
				continue
			case "kind":
				q.Kind = strings.ToLower(val)
				if k, found := kindByKey(val); found {
					q.Kind = k.Key
				}
				q.Tokens = append(q.Tokens, tok)
				continue
			case "on":
				q.On = val
				q.Tokens = append(q.Tokens, tok)
				continue
			case "is":
				q.Is = strings.ToLower(val)
				q.Tokens = append(q.Tokens, tok)
				continue
			case "since":
				if t, ok := parseSince(val, now); ok {
					q.Since = t
					q.Tokens = append(q.Tokens, tok)
					continue
				}
			}
		}
		if k, v, ok := strings.Cut(tok, "="); ok && k != "" {
			q.Labels[k] = v
			q.Tokens = append(q.Tokens, tok)
			continue
		}
		free = append(free, tok)
	}
	q.Text = strings.ToLower(strings.Join(free, " "))
	return q
}

// parseSince accepts a clock time today (08:00) or a duration back (2h, 30m).
func parseSince(v string, now time.Time) (time.Time, bool) {
	if h, m, ok := strings.Cut(v, ":"); ok {
		hh, err1 := strconv.Atoi(h)
		mm, err2 := strconv.Atoi(m)
		if err1 != nil || err2 != nil || hh > 23 || mm > 59 {
			return time.Time{}, false
		}
		local := now.In(paris)
		return time.Date(local.Year(), local.Month(), local.Day(), hh, mm, 0, 0, paris), true
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return now.Add(-d), true
	}
	if strings.HasSuffix(v, "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(v, "d")); err == nil && n > 0 {
			return now.Add(-time.Duration(n) * 24 * time.Hour), true
		}
	}
	return time.Time{}, false
}

func (q query) empty() bool {
	return q.Text == "" && q.NS == "" && q.Kind == "" && q.On == "" && q.Is == "" && q.Since.IsZero() && len(q.Labels) == 0
}

// workloadsOn lists the workloads with a pod on a node.
func workloadsOn(s *snapshot, node string) map[ref]bool {
	out := map[ref]bool{}
	for _, p := range s.byKind["pod"] {
		if p.Node == node && p.Owner.Kind != "" {
			out[p.Owner] = true
		}
	}
	return out
}

func (q query) match(s *snapshot, e *entry, onNode map[ref]bool) bool {
	if q.Text != "" && !strings.Contains(strings.ToLower(e.Name), q.Text) {
		return false
	}
	if q.NS != "" && e.NS != q.NS {
		return false
	}
	if q.Kind != "" && e.Kind.Key != q.Kind {
		return false
	}
	if q.On != "" {
		switch {
		case e.Kind.Key == "pod":
			if e.Node != q.On {
				return false
			}
		case e.Kind.Key == "node":
			if e.Name != q.On {
				return false
			}
		default:
			if !onNode[e.ref()] {
				return false
			}
		}
	}
	switch q.Is {
	case "":
	case "failing":
		if e.Shape != shapeFailing {
			return false
		}
	case "degraded":
		if e.Shape != shapeDegraded {
			return false
		}
	case "pending", "waiting":
		if e.Shape != shapeWaiting {
			return false
		}
	case "healthy", "ok":
		if e.Shape != shapeHealthy {
			return false
		}
	case "unhealthy", "problem":
		if e.Shape == shapeHealthy {
			return false
		}
	case "restarting":
		if e.Kind.Key != "pod" || e.Restarts == 0 {
			return false
		}
		if q.Since.IsZero() && s.at.Sub(e.LastRestart) > 24*time.Hour {
			return false
		}
	default:
		return false
	}
	if !q.Since.IsZero() {
		at := e.Created
		if e.LastRestart.After(at) {
			at = e.LastRestart
		}
		if at.Before(q.Since) {
			return false
		}
	}
	for k, v := range q.Labels {
		if e.Labels[k] != v {
			return false
		}
	}
	return true
}

type itemView struct {
	Kind    string `json:"kind"`
	KindAPI string `json:"kindApi"`
	NS      string `json:"ns"`
	Name    string `json:"name"`
	Shape   string `json:"shape"`
	Summary string `json:"summary"`
	Family  string `json:"family"`
	Talos   bool   `json:"talos"`
}

func viewOf(e *entry) itemView {
	return itemView{Kind: e.Kind.Key, KindAPI: e.Kind.Kind, NS: e.NS, Name: e.Name, Shape: e.Shape,
		Summary: e.Summary, Family: e.Kind.Family, Talos: e.Kind.Key == "node"}
}

type countView struct {
	Family string `json:"family"`
	N      int    `json:"n"`
}

type recentView struct {
	itemView
	Ago string `json:"ago"`
}

type resultsEvent struct {
	Ev      string       `json:"ev"`
	Req     int          `json:"req"`
	Query   string       `json:"query"`
	Text    string       `json:"text"`
	Tokens  []string     `json:"tokens"`
	Total   int          `json:"total"`
	Counts  []countView  `json:"counts"`
	Items   []itemView   `json:"items"`
	Best    *objectBrief `json:"best"`
	Pins    []itemView   `json:"pins"`
	Recents []recentView `json:"recents"`
	At      string       `json:"at"`
	Missing []string     `json:"missing"`
}

// objectBrief is the first result, with what it connects to.
type objectBrief struct {
	itemView
	Neighbors []neighborView `json:"neighbors"`
}

func rank(e *entry, text string) int {
	n := strings.ToLower(e.Name)
	switch {
	case text == "":
		return 3
	case n == text:
		return 0
	case strings.HasPrefix(n, text):
		return 1
	}
	return 2
}

func (a *app) search(ctx context.Context, r request) (any, error) {
	s, err := a.index.get(ctx, r.Refresh)
	if err != nil {
		return nil, err
	}
	q := parseQuery(r.Query, a.now())
	if q.Tokens == nil {
		q.Tokens = []string{}
	}
	ev := resultsEvent{Ev: "results", Req: r.Req, Query: r.Query, Text: q.Text, Tokens: q.Tokens, At: clock(s.at),
		Counts: []countView{}, Items: []itemView{}, Pins: []itemView{}, Recents: []recentView{}}
	for k, why := range s.missing {
		if why != "absent du cluster" {
			ev.Missing = append(ev.Missing, k+" : "+why)
		}
	}
	sort.Strings(ev.Missing)
	st := a.state.load()
	for _, p := range st.Pins {
		if e := s.find(p.Kind, p.NS, p.Name); e != nil {
			ev.Pins = append(ev.Pins, viewOf(e))
		}
	}
	for _, rc := range st.Recents {
		if e := s.find(rc.Kind, rc.NS, rc.Name); e != nil {
			ev.Recents = append(ev.Recents, recentView{itemView: viewOf(e), Ago: ago(a.now().Sub(rc.At))})
		}
	}
	if q.empty() {
		return ev, nil
	}
	var onNode map[ref]bool
	if q.On != "" {
		onNode = workloadsOn(s, q.On)
	}
	var found []*entry
	families := map[string]int{}
	for _, e := range s.entries {
		if q.match(s, e, onNode) {
			found = append(found, e)
			families[e.Kind.Family]++
		}
	}
	order := map[string]int{}
	for i, k := range kinds {
		order[k.Key] = i
	}
	sort.SliceStable(found, func(i, j int) bool {
		ri, rj := rank(found[i], q.Text), rank(found[j], q.Text)
		if ri != rj {
			return ri < rj
		}
		if si, sj := shapeRank[found[i].Shape], shapeRank[found[j].Shape]; si != sj {
			return si < sj
		}
		return order[found[i].Kind.Key] < order[found[j].Kind.Key]
	})
	ev.Total = len(found)
	seen := map[string]bool{}
	for _, k := range kinds {
		if n := families[k.Family]; n > 0 && !seen[k.Family] {
			seen[k.Family] = true
			ev.Counts = append(ev.Counts, countView{Family: k.Family, N: n})
		}
	}
	for i, e := range found {
		if i >= maxResults {
			break
		}
		ev.Items = append(ev.Items, viewOf(e))
	}
	if len(found) > 0 {
		best := found[0]
		ev.Best = &objectBrief{itemView: viewOf(best), Neighbors: neighborsOf(s, best)}
	}
	return ev, nil
}

// describeQuery is the query in the words the screen prints.
func describeQuery(q query) string {
	var parts []string
	if q.Text != "" {
		parts = append(parts, fmt.Sprintf("%q", q.Text))
	}
	parts = append(parts, q.Tokens...)
	return strings.Join(parts, " ")
}

// listPods lists the pods of a namespace with a label selector.
func listPods(ctx context.Context, c *cluster, ns, selector string) ([]object, error) {
	q := url.Values{}
	if selector != "" {
		q.Set("labelSelector", selector)
	}
	pk, _ := kindByKey("pod")
	return c.list(ctx, pk.path(ns, ""), q, acceptJSON)
}
