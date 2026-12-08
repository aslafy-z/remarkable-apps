package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestListWithSelectorsFiltersOnTheServer(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/namespaces/media/pods", podTable([]string{"media", "web-1", "1/1", "Running", "0", "5d", "", ""}))
	ta := newTestApp(t, api)
	base := request{Op: "list", Ctx: "test", NS: "media", Kind: podsKind, Count: 10, Labels: "app=web", Fields: "spec.nodeName=n1"}
	one[listEvent](ta, base)
	call := api.callsTo("GET /api/v1/namespaces/media/pods")[0]
	if call.Query.Get("labelSelector") != "app=web" || call.Query.Get("fieldSelector") != "spec.nodeName=n1" {
		t.Errorf("query = %v", call.Query)
	}
	other := base
	other.Labels = "app=db"
	one[listEvent](ta, other)
	if n := len(api.callsTo("GET /api/v1/namespaces/media/pods")); n != 2 {
		t.Errorf("server asked %d times, want 2: another selector is another list", n)
	}
}

func TestOverviewOfAPod(t *testing.T) {
	ta := newTestApp(t, podFixtures())
	ev := one[overviewEvent](ta, request{Op: "get", Req: 5, View: "overview", Ctx: "test", NS: "media", Name: "web-1", Kind: podsKind})

	if ev.Req != 5 || ev.Title != "Pod web-1" {
		t.Errorf("req = %d, title = %q", ev.Req, ev.Title)
	}
	facts := map[string]string{}
	for _, f := range ev.Facts {
		facts[f.K] = f.V
	}
	if facts["Namespace"] != "media" || facts["Owner"] != "ReplicaSet/web-5d9" || facts["NodeName"] != "n1" || facts["PodIP"] != "10.0.0.1" {
		t.Errorf("facts = %+v", ev.Facts)
	}
	if !reflect.DeepEqual(ev.Labels, []string{"app=web"}) {
		t.Errorf("labels = %v", ev.Labels)
	}
	if !reflect.DeepEqual(ev.ContainerNames, []string{"app", "sidecar"}) {
		t.Errorf("container names = %v", ev.ContainerNames)
	}
	if len(ev.Containers) != 2 {
		t.Fatalf("containers = %+v", ev.Containers)
	}
	app, sidecar := ev.Containers[0], ev.Containers[1]
	if app.Name != "app" || app.Image != "ghcr.io/acme/web:1.2" || app.State != "CrashLoopBackOff" || app.Restarts != 12 || !app.Bad || !strings.Contains(app.Last, "OOMKilled") || !strings.Contains(app.Last, "exit 137") {
		t.Errorf("app = %+v", app)
	}
	if sidecar.State != "Running" || sidecar.Bad || sidecar.Restarts != 0 {
		t.Errorf("sidecar = %+v", sidecar)
	}
	if len(ev.Conditions) != 1 || ev.Conditions[0].Type != "Ready" || !ev.Conditions[0].Bad || !strings.Contains(ev.Conditions[0].Message, "unready") {
		t.Errorf("conditions = %+v", ev.Conditions)
	}
	if len(ev.Events) != 2 || ev.Events[0].Reason != "BackOff" || ev.Events[0].Count != 40 || ev.Events[0].Type != "Warning" {
		t.Errorf("events = %+v", ev.Events)
	}
}

func TestConditionPolarity(t *testing.T) {
	cases := []struct {
		typ, status string
		bad         bool
	}{
		{"Ready", "True", false},
		{"Ready", "False", true},
		{"Available", "Unknown", true},
		{"MemoryPressure", "False", false},
		{"MemoryPressure", "True", true},
		{"NetworkUnavailable", "True", true},
		{"ReplicaFailure", "True", true},
		{"Degraded", "False", false},
	}
	for _, c := range cases {
		if got := conditionIsBad(c.typ, c.status); got != c.bad {
			t.Errorf("conditionIsBad(%s, %s) = %v, want %v", c.typ, c.status, got, c.bad)
		}
	}
}

func TestOverviewRelatesAWorkloadToItsPods(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /apis/apps/v1/namespaces/media/deployments/web",
		`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"web","namespace":"media"},
		  "spec":{"replicas":3,"selector":{"matchLabels":{"tier":"front","app":"web"}}}}`)
	api.on("GET /api/v1/namespaces/media/events", `{"items":[]}`)
	ta := newTestApp(t, api)
	ev := one[overviewEvent](ta, request{Op: "get", View: "overview", Ctx: "test", NS: "media", Name: "web", Kind: deploymentsKind})
	want := []relatedView{{Label: "Pods", Kind: podsRef, NS: "media", Labels: "app=web,tier=front"}}
	if !reflect.DeepEqual(ev.Related, want) {
		t.Errorf("related = %+v, want %+v", ev.Related, want)
	}
	if ev.Replicas == nil || *ev.Replicas != 3 {
		t.Errorf("replicas = %v", ev.Replicas)
	}
}

func TestOverviewRelatesANodeAndAServiceToTheirPods(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/nodes/n1", `{"apiVersion":"v1","kind":"Node","metadata":{"name":"n1"},
		"status":{"conditions":[{"type":"Ready","status":"True"},{"type":"DiskPressure","status":"False"}]}}`)
	api.on("GET /api/v1/events", `{"items":[]}`)
	api.on("GET /api/v1/namespaces/media/services/web", `{"apiVersion":"v1","kind":"Service","metadata":{"name":"web","namespace":"media"},"spec":{"selector":{"app":"web"}}}`)
	api.on("GET /api/v1/namespaces/media/events", `{"items":[]}`)
	ta := newTestApp(t, api)

	nodes := kindRef{Version: "v1", Resource: "nodes", Kind: "Node"}
	node := one[overviewEvent](ta, request{Op: "get", View: "overview", Ctx: "test", Name: "n1", Kind: nodes})
	if want := []relatedView{{Label: "Pods", Kind: podsRef, Fields: "spec.nodeName=n1"}}; !reflect.DeepEqual(node.Related, want) {
		t.Errorf("node related = %+v", node.Related)
	}
	for _, c := range node.Conditions {
		if c.Bad {
			t.Errorf("healthy node condition marked bad: %+v", c)
		}
	}

	services := kindRef{Version: "v1", Resource: "services", Kind: "Service", Namespaced: true}
	svc := one[overviewEvent](ta, request{Op: "get", View: "overview", Ctx: "test", NS: "media", Name: "web", Kind: services})
	if want := []relatedView{{Label: "Pods", Kind: podsRef, NS: "media", Labels: "app=web"}}; !reflect.DeepEqual(svc.Related, want) {
		t.Errorf("service related = %+v", svc.Related)
	}
}

func TestPulseSummarisesTheCluster(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/nodes", tableJSON(
		[]tableColumn{{"Name", 0, "name"}, {"Status", 0, ""}},
		[]tableRow{{"", "n1", []any{"n1", "Ready"}}, {"", "n2", []any{"n2", "NotReady"}}}))
	api.on("GET /api/v1/pods", podTable(
		[]string{"a", "p1", "1/1", "Running", "0", "5d", "", ""},
		[]string{"a", "p2", "1/1", "Running", "0", "5d", "", ""},
		[]string{"a", "p3", "0/1", "CrashLoopBackOff", "9", "5d", "", ""},
		[]string{"a", "p4", "0/1", "Completed", "0", "5d", "", ""},
	))
	api.on("GET /apis/apps/v1/deployments", tableJSON(
		[]tableColumn{{"Name", 0, "name"}, {"Ready", 0, ""}},
		[]tableRow{{"a", "d1", []any{"d1", "1/1"}}}))
	now := time.Now().UTC()
	api.on("GET /api/v1/events", fmt.Sprintf(`{"items":[
		{"type":"Warning","reason":"Unhealthy","message":"probe failed","lastTimestamp":%q,"involvedObject":{"kind":"Pod","namespace":"a","name":"p9"}},
		{"type":"Warning","reason":"BackOff","message":"back-off","lastTimestamp":%q,"involvedObject":{"kind":"Pod","namespace":"a","name":"p3"}}]}`,
		now.Add(-2*time.Hour).Format(time.RFC3339), now.Add(-30*time.Second).Format(time.RFC3339)))
	ta := newTestApp(t, api)
	ev := one[pulseEvent](ta, request{Op: "pulse", Req: 6, Ctx: "test"})

	tiles := map[string]tileView{}
	for _, tile := range ev.Tiles {
		tiles[tile.Key] = tile
	}
	if n := tiles["nodes"]; n.Total != 2 || n.Bad != 1 || n.Kind.Resource != "nodes" {
		t.Errorf("nodes = %+v", n)
	}
	if p := tiles["pods"]; p.Total != 4 || p.Bad != 1 {
		t.Errorf("pods = %+v", p)
	}
	if d := tiles["deployments"]; d.Total != 1 || d.Bad != 0 || d.Error != "" {
		t.Errorf("deployments = %+v", d)
	}
	// Not scripted in the fake: the tile reports it instead of failing the page.
	if s := tiles["statefulsets"]; s.Error == "" {
		t.Errorf("statefulsets = %+v, want an error", s)
	}
	wantStates := []stateView{{Status: "Running", Count: 2}, {Status: "Completed", Count: 1}, {Status: "CrashLoopBackOff", Count: 1, Bad: true}}
	if !reflect.DeepEqual(ev.States, wantStates) {
		t.Errorf("states = %+v, want %+v", ev.States, wantStates)
	}
	if len(ev.Warnings) != 2 || ev.Warnings[0].Title != "pod/p3" || ev.Warnings[0].Reason != "BackOff" || !strings.HasSuffix(ev.Warnings[0].Age, "s") || ev.Warnings[0].NS != "a" {
		t.Errorf("warnings = %+v", ev.Warnings)
	}
	if got := api.callsTo("GET /api/v1/events")[0].Query.Get("fieldSelector"); got != "type=Warning" {
		t.Errorf("events selector = %q", got)
	}
	if ev.Req != 6 || ev.Time == "" {
		t.Errorf("event = %+v", ev)
	}
}

func TestListFilterKeepsMatchingNames(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/pods", podTable(
		[]string{"media", "Jellyfin-1", "1/1", "Running", "0", "5d", "", ""},
		[]string{"media", "prowlarr-0", "1/1", "Running", "0", "5d", "", ""},
		[]string{"jelly", "other", "0/1", "Error", "0", "5d", "", ""},
	))
	ta := newTestApp(t, api)
	ev := one[listEvent](ta, request{Op: "list", Ctx: "test", Kind: podsKind, Count: 10, Filter: "JELLY"})
	if ev.Total != 2 || ev.Items[0].Name != "Jellyfin-1" || ev.Items[1].Name != "other" || ev.Bad != 1 {
		t.Errorf("event = %+v", ev)
	}
	if n := len(api.callsTo("GET /api/v1/pods")); n != 1 {
		t.Errorf("server asked %d times", n)
	}
	one[listEvent](ta, request{Op: "list", Ctx: "test", Kind: podsKind, Count: 10, Filter: "pro"})
	if n := len(api.callsTo("GET /api/v1/pods")); n != 1 {
		t.Errorf("server asked %d times after changing the filter, want the cached list", n)
	}
}

func TestRememberKeepsRecentKinds(t *testing.T) {
	ta := newTestApp(t, newFakeAPI())
	ta.do(request{Op: "remember", Ctx: "test", Kind: podsKind, Recents: []kindRef{deploymentsKind, podsKind}})
	ev := one[contextsEvent](ta, request{Op: "contexts"})
	if ev.Saved == nil || !reflect.DeepEqual(ev.Saved.Recents, []kindRef{deploymentsKind, podsKind}) {
		t.Errorf("saved = %+v", ev.Saved)
	}
}
