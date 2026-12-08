package main

import (
	"bytes"
	"context"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// Containers whose last log line is read per list, at most.
	diagMaxLogs = 6
	diagLogWait = 6 * time.Second
)

// warningIndex holds warning events by the object they are about, newest
// first.
type warningIndex map[string][]object

func eventKey(kind, ns, name string) string { return kind + "|" + ns + "|" + name }

// readWarnings fetches the warning events of a namespace (all when ns is
// empty). A failure leaves the index empty: the rules then work from the
// objects alone.
func readWarnings(ctx context.Context, c *cluster, ns string) (warningIndex, []object) {
	path := "/api/v1/events"
	if ns != "" {
		path = "/api/v1/namespaces/" + url.PathEscape(ns) + "/events"
	}
	data, err := c.get(ctx, path, url.Values{"fieldSelector": {"type=Warning"}}, acceptJSON)
	if err != nil {
		return warningIndex{}, nil
	}
	list, err := decodeObject(data)
	if err != nil {
		return warningIndex{}, nil
	}
	events := objects(list, "items")
	sortEventsNewest(events)
	idx := warningIndex{}
	for _, e := range events {
		k := eventKey(text(e, "involvedObject", "kind"), text(e, "involvedObject", "namespace"), text(e, "involvedObject", "name"))
		idx[k] = append(idx[k], e)
	}
	return idx, events
}

func sortEventsNewest(events []object) {
	sort.SliceStable(events, func(i, j int) bool { return eventTime(events[i]).After(eventTime(events[j])) })
}

// logTarget names the container whose last log line explains a pod: one
// in CrashLoopBackOff (its previous run) or one that ended in error.
func logTarget(pod object) (container string, previous, ok bool) {
	for _, c := range failingContainers(pod) {
		if text(c.status, "lastState", "terminated", "reason") == "OOMKilled" {
			continue
		}
		if text(c.status, "state", "waiting", "reason") == "CrashLoopBackOff" {
			return c.name, true, true
		}
		if exit := text(c.status, "state", "terminated", "exitCode"); exit != "" && exit != "0" {
			return c.name, false, true
		}
	}
	return "", false, false
}

// lastLogLine reads the last non-empty line a container logged, redacted
// and clipped to one short line.
func lastLogLine(ctx context.Context, c *cluster, ns, pod, container string, previous bool) string {
	ctx, cancel := context.WithTimeout(ctx, diagLogWait)
	defer cancel()
	q := url.Values{"container": {container}, "tailLines": {"5"}, "limitBytes": {"4096"}}
	if previous {
		q.Set("previous", "true")
	}
	data, err := c.get(ctx, podsRef.path(ns, pod)+"/log", q, "*/*")
	if err != nil {
		return ""
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(string(lines[i])); line != "" {
			return redact(line, 80)
		}
	}
	return ""
}

// statusCell returns the Status column of a row, or "".
func statusCell(columns []string, row rowView) string {
	for i, c := range columns {
		if c == "Status" && i < len(row.Cells) {
			return row.Cells[i]
		}
	}
	return ""
}

// diagnoseRows fills Diag on the unhealthy rows that carry their object.
// idx may be nil: the warning events are then read here.
func (a *app) diagnoseRows(ctx context.Context, c *cluster, kind kindRef, ns string, t *table, idx warningIndex, now time.Time) {
	type todo struct {
		row  *rowView
		obj  object
		logs string
	}
	var list []*todo
	for i := range t.rows {
		row := &t.rows[i]
		if !row.Bad || row.obj == nil {
			continue
		}
		o, err := decodeObject(row.obj)
		row.obj = nil
		if err == nil {
			list = append(list, &todo{row: row, obj: o})
		}
	}
	if len(list) == 0 {
		return
	}
	if idx == nil {
		idx, _ = readWarnings(ctx, c, ns)
	}
	if kind.is("", "pods") {
		var wg sync.WaitGroup
		n := 0
		for _, td := range list {
			container, previous, ok := logTarget(td.obj)
			if !ok || n == diagMaxLogs {
				continue
			}
			n++
			wg.Add(1)
			go func() {
				defer wg.Done()
				td.logs = lastLogLine(ctx, c, td.row.NS, td.row.Name, container, previous)
			}()
		}
		wg.Wait()
	}
	for _, td := range list {
		td.row.since = badSince(td.obj)
		td.row.Diag = diagnose(diagInput{
			resource: kind.Resource,
			obj:      td.obj,
			events:   idx[eventKey(firstOf(text(td.obj, "kind"), kind.Kind), td.row.NS, td.row.Name)],
			logLine:  td.logs,
			status:   statusCell(t.columns, *td.row),
			now:      now,
			loc:      a.loc,
		})
	}
}

// objectDiag explains one object shown on its own page, or returns "" when
// no rule finds anything wrong.
func (a *app) objectDiag(ctx context.Context, c *cluster, kind kindRef, o object, events []object, now time.Time) string {
	if !diagKind(kind) {
		return ""
	}
	var warnings []object
	for _, e := range events {
		if text(e, "type") == "Warning" {
			warnings = append(warnings, e)
		}
	}
	in := diagInput{resource: kind.Resource, obj: o, events: warnings, now: now, loc: a.loc}
	if kind.is("", "pods") {
		if container, previous, ok := logTarget(o); ok {
			in.logLine = lastLogLine(ctx, c, text(o, "metadata", "namespace"), text(o, "metadata", "name"), container, previous)
		}
	}
	line, _ := diagnoseRules(in)
	return line
}

// signalReason is the stable word a signal is keyed on. A failing pod
// cycles through Running, Error and CrashLoopBackOff, so pods share one
// word: the set of problems changes when a pod does, not its phase.
func signalReason(kind kindRef, status string) string {
	switch {
	case kind.is("", "pods"):
		return "unhealthy"
	case status == "" || status == "Running":
		return "NotReady"
	}
	return status
}

// signalSettle is how long a pod must stay unhealthy before it counts for
// the briefing, so that a rollout does not change the set.
const signalSettle = 5 * time.Minute

// signalRank orders the kinds from the most likely origin of trouble.
func signalRank(kind kindRef) int {
	switch kind.Resource {
	case "nodes":
		return 0
	case "pods", "persistentvolumeclaims":
		// Pods carry the causes; their workloads mostly repeat them.
		return 2
	case "deployments", "statefulsets", "daemonsets":
		return 3
	}
	return 5
}

// kubeRef encodes an object for the briefing's tap: kind and place.
func kubeRef(k kindRef, ns, name string) string {
	namespaced := "0"
	if k.Namespaced {
		namespaced = "1"
	}
	return strings.Join([]string{"k8s", k.Group, k.Version, k.Resource, k.Kind, namespaced, ns, name}, "|")
}

// targetOfRef turns a briefing target into an object the views open, or
// nil when another app opens it.
func targetOfRef(t *Target) *targetView {
	if t == nil {
		return nil
	}
	parts := strings.Split(t.Ref, "|")
	switch {
	case len(parts) == 8 && parts[0] == "k8s":
		k := kindRef{Group: parts[1], Version: parts[2], Resource: parts[3], Kind: parts[4], Namespaced: parts[5] == "1"}
		return &targetView{Label: k.Kind + " " + parts[7], Kind: k, NS: parts[6], Name: parts[7]}
	case len(parts) == 2 && parts[0] == "argocd":
		ns, name, ok := strings.Cut(parts[1], "/")
		if !ok {
			return nil
		}
		k := kindRef{Group: "argoproj.io", Version: "v1alpha1", Resource: "applications", Kind: "Application", Namespaced: true}
		return &targetView{Label: "Application " + name, Kind: k, NS: ns, Name: name}
	}
	return nil
}

// badSince is when an object last became unhealthy, from its conditions.
func badSince(o object) time.Time {
	for _, c := range objects(o, "status", "conditions") {
		typ, status := text(c, "type"), text(c, "status")
		bad := (typ == "Ready" || typ == "Available" || typ == "PodScheduled") && status != "True" ||
			typ == "Failed" && status == "True"
		if bad {
			return parseStamp(text(c, "lastTransitionTime"))
		}
	}
	return time.Time{}
}
