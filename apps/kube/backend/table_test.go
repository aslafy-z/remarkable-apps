package main

import (
	"reflect"
	"testing"
	"time"
)

func TestRowIsBad(t *testing.T) {
	podCols := []string{"Name", "Ready", "Status", "Restarts", "Age"}
	cases := []struct {
		name     string
		resource string
		columns  []string
		cells    []string
		want     bool
	}{
		{"running pod", "pods", podCols, []string{"a", "1/1", "Running", "0", "5d"}, false},
		{"crashing pod", "pods", podCols, []string{"a", "0/1", "CrashLoopBackOff", "12", "5d"}, true},
		{"completed pod is not ready by design", "pods", podCols, []string{"a", "0/1", "Completed", "0", "5d"}, false},
		{"running pod with a container down", "pods", podCols, []string{"a", "1/2", "Running", "0", "5d"}, true},
		{"pending pod", "pods", podCols, []string{"a", "0/1", "Pending", "0", "5d"}, true},
		{"pod status unknown to the list", "pods", podCols, []string{"a", "0/1", "Init:0/2", "0", "5d"}, true},
		{"deployment fully ready", "deployments", []string{"Name", "Ready", "Up-to-date", "Available", "Age"}, []string{"a", "3/3", "3", "3", "5d"}, false},
		{"deployment missing a replica", "deployments", []string{"Name", "Ready", "Up-to-date", "Available", "Age"}, []string{"a", "2/3", "3", "2", "5d"}, true},
		{"deployment scaled to zero", "deployments", []string{"Name", "Ready", "Up-to-date", "Available", "Age"}, []string{"a", "0/0", "0", "0", "5d"}, false},
		{"daemonset fully ready", "daemonsets", []string{"Name", "Desired", "Current", "Ready", "Up-to-date", "Available"}, []string{"a", "3", "3", "3", "3", "3"}, false},
		{"daemonset missing a pod", "daemonsets", []string{"Name", "Desired", "Current", "Ready", "Up-to-date", "Available"}, []string{"a", "3", "3", "2", "3", "2"}, true},
		{"ready node", "nodes", []string{"Name", "Status", "Roles", "Age", "Version"}, []string{"n1", "Ready", "worker", "5d", "v1.36.0"}, false},
		{"node not ready", "nodes", []string{"Name", "Status", "Roles", "Age", "Version"}, []string{"n1", "NotReady", "worker", "5d", "v1.36.0"}, true},
		{"cordoned node", "nodes", []string{"Name", "Status", "Roles", "Age", "Version"}, []string{"n1", "Ready,SchedulingDisabled", "worker", "5d", "v1.36.0"}, true},
		{"warning event", "events", []string{"Last Seen", "Type", "Reason", "Object", "Message"}, []string{"5m", "Warning", "BackOff", "pod/a", "x"}, true},
		{"normal event", "events", []string{"Last Seen", "Type", "Reason", "Object", "Message"}, []string{"5m", "Normal", "Pulled", "pod/a", "x"}, false},
		{"healthy argo application", "applications", []string{"Name", "Sync Status", "Health Status"}, []string{"a", "Synced", "Healthy"}, false},
		{"out of sync argo application", "applications", []string{"Name", "Sync Status", "Health Status"}, []string{"a", "OutOfSync", "Healthy"}, true},
		{"degraded argo application", "applications", []string{"Name", "Sync Status", "Health Status"}, []string{"a", "Synced", "Degraded"}, true},
		{"bound claim", "persistentvolumeclaims", []string{"Name", "Status", "Volume"}, []string{"a", "Bound", "pv"}, false},
		{"pending claim", "persistentvolumeclaims", []string{"Name", "Status", "Volume"}, []string{"a", "Pending", ""}, true},
		{"crossplane resource not ready", "buckets", []string{"Name", "Synced", "Ready", "Age"}, []string{"a", "True", "False", "5d"}, true},
		{"crossplane resource ready", "buckets", []string{"Name", "Synced", "Ready", "Age"}, []string{"a", "True", "True", "5d"}, false},
		{"custom status the heuristic does not know", "widgets", []string{"Name", "Status"}, []string{"a", "Reconciled"}, false},
		{"service", "services", []string{"Name", "Type", "Cluster-IP"}, []string{"a", "ClusterIP", "10.0.0.1"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := rowIsBad(c.resource, c.columns, c.cells); got != c.want {
				t.Errorf("rowIsBad = %v, want %v", got, c.want)
			}
		})
	}
}

func TestParseAge(t *testing.T) {
	cases := map[string]time.Duration{
		"5s":    5 * time.Second,
		"3m12s": 3*time.Minute + 12*time.Second,
		"2d3h":  51 * time.Hour,
		"1y2d":  (365 + 2) * 24 * time.Hour,
	}
	for in, want := range cases {
		got, ok := parseAge(in)
		if !ok || got != want {
			t.Errorf("parseAge(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "<unknown>", "abc", "5"} {
		if _, ok := parseAge(in); ok {
			t.Errorf("parseAge(%q) succeeded, want failure", in)
		}
	}
}

func TestParseTableKeepsDefaultColumnsAndMetadata(t *testing.T) {
	body := podTable(
		[]string{"media", "web-1", "1/1", "Running", "0", "5d", "10.0.0.1", "n1"},
		[]string{"data", "db-0", "0/1", "CrashLoopBackOff", "12", "3h", "10.0.0.2", "n2"},
	)
	tb, err := parseTable("pods", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Ready", "Status", "Restarts", "Age"}; !reflect.DeepEqual(tb.columns, want) {
		t.Errorf("columns = %v, want %v", tb.columns, want)
	}
	if len(tb.rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(tb.rows))
	}
	want := rowView{NS: "data", Name: "db-0", Title: "db-0", Cells: []string{"0/1", "CrashLoopBackOff", "12", "3h"}, Bad: true}
	if !reflect.DeepEqual(tb.rows[1], want) {
		t.Errorf("row = %+v, want %+v", tb.rows[1], want)
	}
}

func TestParseTableShowsNewestEventsFirstUnderTheirObject(t *testing.T) {
	body := tableJSON(
		[]tableColumn{{"Last Seen", 0, ""}, {"Type", 0, ""}, {"Reason", 0, ""}, {"Object", 0, ""}, {"Message", 0, ""}, {"Name", 1, "name"}},
		[]tableRow{
			{"media", "web-1.17a", []any{"2h", "Normal", "Pulled", "pod/web-1", "pulled image", "web-1.17a"}},
			{"media", "db-0.17b", []any{"30s", "Warning", "BackOff", "pod/db-0", "back-off", "db-0.17b"}},
			{"media", "x.17c", []any{"<unknown>", "Normal", "Created", "pod/x", "created", "x.17c"}},
		},
	)
	tb, err := parseTable("events", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, r := range tb.rows {
		titles = append(titles, r.Title)
	}
	if want := []string{"pod/db-0", "pod/web-1", "pod/x"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("titles = %v, want %v", titles, want)
	}
	if want := []string{"Last Seen", "Type", "Reason", "Message"}; !reflect.DeepEqual(tb.columns, want) {
		t.Errorf("columns = %v, want %v", tb.columns, want)
	}
	if tb.rows[0].Name != "db-0.17b" {
		t.Errorf("name = %q, want the event's own name", tb.rows[0].Name)
	}
}

func TestParseTableRendersNonStringCells(t *testing.T) {
	body := tableJSON(
		[]tableColumn{{"Name", 0, "name"}, {"Desired", 0, ""}, {"Suspend", 0, ""}, {"Note", 0, ""}},
		[]tableRow{{"", "a", []any{"a", 3, false, nil}}},
	)
	tb, err := parseTable("things", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"3", "false", ""}; !reflect.DeepEqual(tb.rows[0].Cells, want) {
		t.Errorf("cells = %v, want %v", tb.rows[0].Cells, want)
	}
}

func TestWrapLines(t *testing.T) {
	got := wrapLines("ab\n\tcdefgh\nijk", 6)
	want := []string{"ab", "    cd", "efgh", "ijk"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wrapLines = %q, want %q", got, want)
	}
}

func TestWrapLinesCountsRunesNotBytes(t *testing.T) {
	got := wrapLines("ééééé", 3)
	want := []string{"ééé", "éé"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wrapLines = %q, want %q", got, want)
	}
}
