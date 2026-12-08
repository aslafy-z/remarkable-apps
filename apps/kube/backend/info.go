package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Events shown at the end of an info page.
const maxInfoEvents = 20

// object is a decoded API object. Numbers are json.Number.
type object = map[string]any

func decodeObject(data []byte) (object, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var o object
	if err := dec.Decode(&o); err != nil {
		return nil, fmt.Errorf("decode object: %w", err)
	}
	return o, nil
}

// field walks nested maps; it returns nil when a step is missing.
func field(o object, path ...string) any {
	var cur any = o
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

// scalar renders a string, number or boolean; ok is false for anything
// else, including an empty string.
func scalar(v any) (string, bool) {
	switch s := v.(type) {
	case string:
		return s, s != ""
	case json.Number:
		return s.String(), true
	case bool:
		return fmt.Sprint(s), true
	}
	return "", false
}

func text(o object, path ...string) string {
	s, _ := scalar(field(o, path...))
	return s
}

func objects(o object, path ...string) []object {
	list, _ := field(o, path...).([]any)
	var out []object
	for _, v := range list {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// containerNames lists the containers of a pod, init containers last.
func containerNames(pod object) []string {
	var names []string
	for _, key := range []string{"containers", "initContainers"} {
		for _, c := range objects(pod, "spec", key) {
			if n := text(c, "name"); n != "" {
				names = append(names, n)
			}
		}
	}
	return names
}

// replicas is spec.replicas, or nil when the object has none.
func replicas(o object) *int {
	n, ok := field(o, "spec", "replicas").(json.Number)
	if !ok {
		return nil
	}
	v, err := n.Int64()
	if err != nil {
		return nil
	}
	count := int(v)
	return &count
}

// pairs renders "key value" lines with the values aligned.
func pairs(kv [][2]string) []string {
	width := 0
	for _, p := range kv {
		width = max(width, len(p[0]))
	}
	width = min(width, 24)
	out := make([]string, 0, len(kv))
	for _, p := range kv {
		out = append(out, fmt.Sprintf("  %-*s  %s", width, p[0], p[1]))
	}
	return out
}

// scalars lists the plain values directly under a map, by key.
func scalars(m any) [][2]string {
	obj, _ := m.(map[string]any)
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out [][2]string
	for _, k := range keys {
		if v, ok := scalar(obj[k]); ok {
			out = append(out, [2]string{title(k), v})
		}
	}
	return out
}

func title(key string) string {
	r := []rune(key)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

func section(lines *[]string, name string, body []string) {
	if len(body) == 0 {
		return
	}
	*lines = append(*lines, "", name)
	*lines = append(*lines, body...)
}

// renderInfo builds the overview page of an object: identity, the plain
// fields of its spec and status, conditions, containers for a pod, and the
// latest events about it.
func renderInfo(o object, events []object, eventsNote string, now time.Time) []string {
	lines := []string{strings.TrimSpace(text(o, "kind") + " " + text(o, "metadata", "name"))}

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
	labels, _ := field(o, "metadata", "labels").(map[string]any)
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		name := ""
		if i == 0 {
			name = "Labels"
		}
		v, _ := scalar(labels[k])
		head = append(head, [2]string{name, k + "=" + v})
	}
	lines = append(lines, pairs(head)...)

	section(&lines, "SPEC", pairs(scalars(field(o, "spec"))))
	section(&lines, "STATUS", pairs(scalars(field(o, "status"))))

	var conditions []string
	for _, c := range objects(o, "status", "conditions") {
		line := "  " + text(c, "type") + "=" + text(c, "status")
		if reason := text(c, "reason"); reason != "" {
			line += "  " + reason
		}
		conditions = append(conditions, line)
		if msg := text(c, "message"); msg != "" {
			conditions = append(conditions, "      "+msg)
		}
	}
	section(&lines, "CONDITIONS", conditions)
	section(&lines, "CONTAINERS", renderContainers(o))

	var eventLines []string
	for _, e := range events {
		line := "  " + shortAge(now.Sub(eventTime(e))) + "  " + text(e, "type") + "  " + text(e, "reason")
		if n := eventCount(e); n > 1 {
			line += fmt.Sprintf("  x%d", n)
		}
		eventLines = append(eventLines, line, "      "+text(e, "message"))
	}
	if eventsNote != "" {
		eventLines = append(eventLines, "  "+eventsNote)
	}
	section(&lines, "EVENTS", eventLines)
	return lines
}

func renderContainers(pod object) []string {
	var out []string
	for _, group := range []struct{ spec, status, suffix string }{
		{"initContainers", "initContainerStatuses", " (init)"},
		{"containers", "containerStatuses", ""},
	} {
		statuses := map[string]object{}
		for _, s := range objects(pod, "status", group.status) {
			statuses[text(s, "name")] = s
		}
		for _, c := range objects(pod, "spec", group.spec) {
			name := text(c, "name")
			out = append(out, "  "+name+group.suffix+"  "+text(c, "image"))
			s, ok := statuses[name]
			if !ok {
				continue
			}
			out = append(out, "      "+containerState(field(s, "state"))+", restarts "+text(s, "restartCount"))
			if last := containerState(field(s, "lastState")); last != "" {
				out = append(out, "      Last: "+last)
			}
		}
	}
	return out
}

// containerState describes a container state object, which holds exactly
// one of running, waiting or terminated.
func containerState(v any) string {
	state, _ := v.(map[string]any)
	if s, ok := state["running"].(map[string]any); ok {
		return "Running since " + stamp(text(s, "startedAt"))
	}
	if s, ok := state["waiting"].(map[string]any); ok {
		return "Waiting: " + text(s, "reason")
	}
	if s, ok := state["terminated"].(map[string]any); ok {
		out := "Terminated: " + text(s, "reason") + ", exit " + text(s, "exitCode")
		if at := text(s, "finishedAt"); at != "" {
			out += ", " + stamp(at)
		}
		return out
	}
	return ""
}

// eventTime is when an event last happened.
func eventTime(e object) time.Time {
	for _, path := range [][]string{
		{"series", "lastObservedTime"},
		{"lastTimestamp"},
		{"eventTime"},
		{"metadata", "creationTimestamp"},
	} {
		if t, err := time.Parse(time.RFC3339, text(e, path...)); err == nil {
			return t
		}
	}
	return time.Time{}
}

func eventCount(e object) int64 {
	for _, path := range [][]string{{"series", "count"}, {"count"}} {
		if n, ok := field(e, path...).(json.Number); ok {
			if v, err := n.Int64(); err == nil {
				return v
			}
		}
	}
	return 0
}

// latestEvents sorts events newest first and keeps the first few.
func latestEvents(events []object) []object {
	sort.SliceStable(events, func(i, j int) bool {
		return eventTime(events[i]).After(eventTime(events[j]))
	})
	if len(events) > maxInfoEvents {
		events = events[:maxInfoEvents]
	}
	return events
}
