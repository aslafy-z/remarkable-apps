package main

import (
	"context"
	"encoding/json"
	"log"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// Longest condition or event message sent to the frontend, in bytes.
	maxMessageBytes  = 400
	maxPulseWarnings = 8
)

var podsRef = kindRef{Version: "v1", Resource: "pods", Kind: "Pod", Namespaced: true}

// fact is one labelled value of an object.
type fact struct {
	K string `json:"k"`
	V string `json:"v"`
}

type conditionView struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Bad marks a condition in the state that needs attention.
	Bad bool `json:"bad,omitempty"`
}

type containerView struct {
	Name  string `json:"name"`
	Image string `json:"image"`
	// State is Running, or the reason a container waits or stopped.
	State    string `json:"state"`
	Since    string `json:"since,omitempty"`
	Last     string `json:"last,omitempty"`
	Restarts int    `json:"restarts"`
	Init     bool   `json:"init,omitempty"`
	Bad      bool   `json:"bad,omitempty"`
}

type eventView struct {
	Age     string `json:"age"`
	Type    string `json:"type"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Count   int64  `json:"count,omitempty"`
}

// relatedView names a list worth opening from an object, such as the pods
// of a deployment.
type relatedView struct {
	Label  string  `json:"label"`
	Kind   kindRef `json:"kind"`
	NS     string  `json:"ns"`
	Labels string  `json:"labels,omitempty"`
	Fields string  `json:"fields,omitempty"`
}

// overviewEvent describes one object in parts the frontend lays out.
type overviewEvent struct {
	Ev    string `json:"ev"`
	Req   int    `json:"req"`
	Title string `json:"title"`
	// Diag says why the object is unhealthy, when a rule finds it.
	Diag       string          `json:"diag,omitempty"`
	Facts      []fact          `json:"facts"`
	Labels     []string        `json:"labels,omitempty"`
	Spec       []fact          `json:"spec,omitempty"`
	Status     []fact          `json:"status,omitempty"`
	Conditions []conditionView `json:"conditions,omitempty"`
	Containers []containerView `json:"containers,omitempty"`
	Events     []eventView     `json:"events,omitempty"`
	// EventsNote says why the events are missing, when they are.
	EventsNote string        `json:"eventsNote,omitempty"`
	Related    []relatedView `json:"related,omitempty"`
	// ContainerNames of a pod, in the order logs offer them.
	ContainerNames []string `json:"containerNames,omitempty"`
	// Replicas is spec.replicas of a workload that has it.
	Replicas *int `json:"replicas,omitempty"`
}

// Condition types that report a problem when they are true.
var negativeCondition = regexp.MustCompile(`Pressure|Unavailable|Failure|Failed|Degraded|Stalled|Error`)

func conditionIsBad(typ, status string) bool {
	if negativeCondition.MatchString(typ) {
		return status == "True"
	}
	return status != "True"
}

func clip(s string) string {
	if len(s) <= maxMessageBytes {
		return s
	}
	return strings.ToValidUTF8(s[:maxMessageBytes], "") + "…"
}

func facts(pairs [][2]string) []fact {
	out := make([]fact, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, fact{K: p[0], V: p[1]})
	}
	return out
}

// selectorOf renders a label map as a selector, keys sorted.
func selectorOf(v any) string {
	labels, _ := v.(map[string]any)
	parts := make([]string, 0, len(labels))
	for k, val := range labels {
		if s, ok := scalar(val); ok {
			parts = append(parts, k+"="+s)
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

// relatedOf lists what can be opened from an object: the pods a workload or
// a service selects, the pods on a node, the pods of a namespace.
func relatedOf(o object, kind kindRef) []relatedView {
	ns := text(o, "metadata", "namespace")
	name := text(o, "metadata", "name")
	switch {
	case kind.is("", "nodes"):
		return []relatedView{{Label: "Pods", Kind: podsRef, Fields: "spec.nodeName=" + name}}
	case kind.is("", "namespaces"):
		return []relatedView{{Label: "Pods", Kind: podsRef, NS: name}}
	case kind.is("", "services"):
		if sel := selectorOf(field(o, "spec", "selector")); sel != "" {
			return []relatedView{{Label: "Pods", Kind: podsRef, NS: ns, Labels: sel}}
		}
	case kind.is("", "pods"):
	default:
		if sel := selectorOf(field(o, "spec", "selector", "matchLabels")); sel != "" {
			return []relatedView{{Label: "Pods", Kind: podsRef, NS: ns, Labels: sel}}
		}
	}
	return nil
}

func containerViews(pod object) []containerView {
	var out []containerView
	for _, group := range []struct {
		spec, status string
		init         bool
	}{
		{"containers", "containerStatuses", false},
		{"initContainers", "initContainerStatuses", true},
	} {
		statuses := map[string]object{}
		for _, s := range objects(pod, "status", group.status) {
			statuses[text(s, "name")] = s
		}
		for _, c := range objects(pod, "spec", group.spec) {
			v := containerView{Name: text(c, "name"), Image: text(c, "image"), Init: group.init, State: "Unknown"}
			s, ok := statuses[v.Name]
			if !ok {
				out = append(out, v)
				continue
			}
			if n, ok := field(s, "restartCount").(json.Number); ok {
				count, _ := n.Int64()
				v.Restarts = int(count)
			}
			state, _ := field(s, "state").(map[string]any)
			switch {
			case state["running"] != nil:
				v.State = "Running"
				v.Since = stamp(text(state, "running", "startedAt"))
				v.Bad = field(s, "ready") == false
			case state["waiting"] != nil:
				v.State = text(state, "waiting", "reason")
				v.Bad = v.State != "ContainerCreating" && v.State != "PodInitializing"
			case state["terminated"] != nil:
				v.State = text(state, "terminated", "reason")
				v.Bad = text(state, "terminated", "exitCode") != "0"
			}
			v.Last = containerState(field(s, "lastState"))
			out = append(out, v)
		}
	}
	return out
}

func buildOverview(o object, kind kindRef, events []object, eventsNote string, now time.Time) overviewEvent {
	ev := overviewEvent{
		Ev:         "overview",
		Title:      strings.TrimSpace(text(o, "kind") + " " + text(o, "metadata", "name")),
		Replicas:   replicas(o),
		Related:    relatedOf(o, kind),
		EventsNote: eventsNote,
	}

	var head [][2]string
	if ns := text(o, "metadata", "namespace"); ns != "" {
		head = append(head, [2]string{"Namespace", ns})
	}
	if created := text(o, "metadata", "creationTimestamp"); created != "" {
		value := stamp(created)
		if t, err := time.Parse(time.RFC3339, created); err == nil {
			value += " (" + shortAge(now.Sub(t)) + ")"
		}
		head = append(head, [2]string{"Created", value})
	}
	for _, owner := range objects(o, "metadata", "ownerReferences") {
		head = append(head, [2]string{"Owner", text(owner, "kind") + "/" + text(owner, "name")})
	}
	// A pod's node and address matter more than the rest of its fields.
	for _, path := range [][]string{{"spec", "nodeName"}, {"status", "podIP"}, {"status", "phase"}} {
		if v := text(o, path...); v != "" && kind.is("", "pods") {
			head = append(head, [2]string{title(path[1]), v})
		}
	}
	ev.Facts = facts(head)

	labels, _ := field(o, "metadata", "labels").(map[string]any)
	for k, v := range labels {
		s, _ := scalar(v)
		ev.Labels = append(ev.Labels, k+"="+s)
	}
	sort.Strings(ev.Labels)

	if !kind.is("", "pods") {
		ev.Spec = facts(scalars(field(o, "spec")))
		ev.Status = facts(scalars(field(o, "status")))
	}

	for _, c := range objects(o, "status", "conditions") {
		typ, status := text(c, "type"), text(c, "status")
		ev.Conditions = append(ev.Conditions, conditionView{
			Type:    typ,
			Status:  status,
			Reason:  text(c, "reason"),
			Message: clip(text(c, "message")),
			Bad:     conditionIsBad(typ, status),
		})
	}

	if kind.is("", "pods") {
		ev.Containers = containerViews(o)
		ev.ContainerNames = containerNames(o)
	}

	for _, e := range events {
		ev.Events = append(ev.Events, eventView{
			Age:     shortAge(now.Sub(eventTime(e))),
			Type:    text(e, "type"),
			Reason:  text(e, "reason"),
			Message: clip(text(e, "message")),
			Count:   eventCount(e),
		})
	}
	return ev
}

// tileView counts the objects of one kind for the home page.
type tileView struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Kind  kindRef `json:"kind"`
	Total int     `json:"total"`
	Bad   int     `json:"bad"`
	// Error says why the count is missing, when it is.
	Error string `json:"error,omitempty"`
}

// stateView counts the pods in one status.
type stateView struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
	Bad    bool   `json:"bad,omitempty"`
}

type warningView struct {
	NS      string `json:"ns,omitempty"`
	Title   string `json:"title"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Age     string `json:"age"`
}

// pulseEvent is the state of the cluster at a glance.
type pulseEvent struct {
	Ev       string        `json:"ev"`
	Req      int           `json:"req"`
	Time     string        `json:"time"`
	Tiles    []tileView    `json:"tiles"`
	States   []stateView   `json:"states"`
	Warnings []warningView `json:"warnings"`
	Alerts   *alertSummary `json:"alerts,omitempty"`
	// Brief is the incident briefing; Targets holds, for each of its
	// incidents, the object a tap opens, or null when the Lab app opens it.
	Brief   *BriefView    `json:"brief,omitempty"`
	Targets []*targetView `json:"targets"`
	// Offline marks a summary read from the copy kept on the tablet
	// because the cluster could not be reached; Time is then when it was
	// fetched.
	Offline bool `json:"offline,omitempty"`
}

// briefEvent carries a briefing generated after the summary was sent.
type briefEvent struct {
	Ev      string        `json:"ev"`
	Brief   *BriefView    `json:"brief"`
	Targets []*targetView `json:"targets"`
}

// The kinds counted on the home page, in display order.
var pulseKinds = []tileView{
	{Key: "nodes", Label: "Nodes", Kind: kindRef{Version: "v1", Resource: "nodes", Kind: "Node"}},
	{Key: "pods", Label: "Pods", Kind: podsRef},
	{Key: "deployments", Label: "Deployments", Kind: kindRef{Group: "apps", Version: "v1", Resource: "deployments", Kind: "Deployment", Namespaced: true}},
	{Key: "statefulsets", Label: "StatefulSets", Kind: kindRef{Group: "apps", Version: "v1", Resource: "statefulsets", Kind: "StatefulSet", Namespaced: true}},
	{Key: "daemonsets", Label: "DaemonSets", Kind: kindRef{Group: "apps", Version: "v1", Resource: "daemonsets", Kind: "DaemonSet", Namespaced: true}},
	{Key: "jobs", Label: "Jobs", Kind: kindRef{Group: "batch", Version: "v1", Resource: "jobs", Kind: "Job", Namespaced: true}},
}

// pulse sends the summary of the cluster, or the last one kept on the
// tablet when the cluster cannot be reached.
func (a *app) pulse(ctx context.Context, r request) error {
	key := "pulse|" + r.Ctx
	ev, err := a.readPulse(ctx, r)
	if err == nil {
		a.cache.save(key, ev, time.Now())
		return a.emit(ev)
	}
	if !unreachable(err) {
		return err
	}
	var cached pulseEvent
	at, ok := a.cache.load(key, &cached)
	if !ok {
		return err
	}
	cached.Req, cached.Offline, cached.Time = r.Req, true, syncLabel(at, time.Now())
	view := a.brief.latest("Hors ligne : dernier briefing connu.")
	cached.Brief, cached.Targets = &view, briefTargets(view)
	return a.emit(cached)
}

// briefReady sends a briefing that was generated in the background.
func (a *app) briefReady(view BriefView) {
	if a.emit == nil {
		return
	}
	if err := a.emit(briefEvent{Ev: "brief", Brief: &view, Targets: briefTargets(view)}); err != nil {
		log.Printf("brief: %v", err)
	}
}

func briefTargets(view BriefView) []*targetView {
	out := make([]*targetView, len(view.Incidents))
	for i, inc := range view.Incidents {
		out[i] = targetOfRef(inc.Open)
	}
	return out
}

// readPulse counts the main kinds across the cluster, collects the latest
// warnings, explains the unhealthy objects and updates the briefing. A
// kind that cannot be read costs its tile, not the page, unless nothing at
// all could be read.
func (a *app) readPulse(ctx context.Context, r request) (pulseEvent, error) {
	c, err := a.kube.cluster(r.Ctx)
	if err != nil {
		return pulseEvent{}, err
	}
	now := time.Now()
	ev := pulseEvent{Ev: "pulse", Req: r.Req, Tiles: append([]tileView(nil), pulseKinds...)}
	errs := make([]error, len(ev.Tiles))
	tables := make([]*table, len(ev.Tiles))
	var podStates []stateView
	var alerts alertSet
	var alertsErr error
	var idx warningIndex
	var warnings []object
	var wg sync.WaitGroup

	for i := range ev.Tiles {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tile := &ev.Tiles[i]
			data, err := c.get(ctx, tile.Kind.path("", ""), url.Values{"includeObject": {"Object"}}, acceptTable)
			var t *table
			if err == nil {
				t, err = parseTable(tile.Kind.Resource, data)
			}
			if err != nil {
				errs[i] = err
				_, tile.Error = describeError(err)
				return
			}
			tables[i] = t
			tile.Total = len(t.rows)
			for _, row := range t.rows {
				if row.Bad {
					tile.Bad++
				}
			}
			if tile.Key == "pods" {
				podStates = countStates(t)
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		alerts, alertsErr = a.readAlerts(ctx, r.Ctx, now)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		idx, warnings = readWarnings(ctx, c, "")
	}()
	wg.Wait()

	failed := 0
	for _, err := range errs {
		if err != nil {
			failed++
		}
	}
	if failed == len(errs) {
		return pulseEvent{}, errs[0]
	}

	ev.Alerts = summaryOf(alerts, alertsErr)
	for _, e := range warnings[:min(len(warnings), maxPulseWarnings)] {
		ev.Warnings = append(ev.Warnings, warningView{
			NS:      text(e, "involvedObject", "namespace"),
			Title:   strings.ToLower(text(e, "involvedObject", "kind")) + "/" + text(e, "involvedObject", "name"),
			Reason:  text(e, "reason"),
			Message: clip(text(e, "message")),
			Age:     shortAge(now.Sub(eventTime(e))),
		})
	}

	var signals []Signal
	for i, t := range tables {
		if t == nil {
			continue
		}
		kind := ev.Tiles[i].Kind
		a.diagnoseRows(ctx, c, kind, "", t, idx, now)
		for _, row := range t.rows {
			if !row.Bad || kind.is("", "pods") && !row.since.IsZero() && now.Sub(row.since) < signalSettle {
				continue
			}
			signals = append(signals, Signal{
				Source: "kube",
				Kind:   kind.Kind,
				NS:     row.NS,
				Name:   row.Name,
				Reason: signalReason(kind, statusCell(t.columns, row)),
				Diag:   row.Diag,
				Since:  row.since,
				Rank:   signalRank(kind),
				App:    "kube",
				Ref:    kubeRef(kind, row.NS, row.Name),
			})
		}
	}
	signals = append(signals, alertSignals(alerts.alerts)...)
	a.mu.Lock()
	a.lastSignals = signals
	a.mu.Unlock()
	view := a.brief.update(signals)
	ev.Brief, ev.Targets = &view, briefTargets(view)

	ev.States = podStates
	if ev.States == nil {
		ev.States = []stateView{}
	}
	if ev.Warnings == nil {
		ev.Warnings = []warningView{}
	}
	ev.Time = now.Format("15:04:05")
	return ev, nil
}

// alertSignals turns the firing alerts into briefing signals: name, place,
// severity and start. The annotations are free text and are not sent. The
// object an alert names is what a tap opens.
func alertSignals(alerts []alertView) []Signal {
	var out []Signal
	for _, al := range alerts {
		if al.State != "firing" || al.Severity == "none" {
			continue
		}
		s := Signal{
			Source: "alertmanager",
			Kind:   "Alert",
			NS:     al.Where,
			Name:   al.Name,
			Reason: al.Severity,
			Since:  al.start,
			Rank:   1,
			App:    "kube",
		}
		if severityRank(al.Severity) > 1 {
			s.Rank = 4
		}
		if len(al.Targets) > 0 {
			t := al.Targets[0]
			s.Ref = kubeRef(t.Kind, t.NS, t.Name)
		}
		out = append(out, s)
	}
	return out
}

// countStates groups the rows of a pod table by status, most frequent
// first.
func countStates(t *table) []stateView {
	column := -1
	for i, c := range t.columns {
		if c == "Status" {
			column = i
		}
	}
	if column < 0 {
		return nil
	}
	index := map[string]int{}
	var out []stateView
	for _, row := range t.rows {
		if column >= len(row.Cells) {
			continue
		}
		status := row.Cells[column]
		i, ok := index[status]
		if !ok {
			i = len(out)
			index[status] = i
			out = append(out, stateView{Status: status})
		}
		out[i].Count++
		out[i].Bad = out[i].Bad || row.Bad
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Status < out[j].Status
	})
	return out
}
