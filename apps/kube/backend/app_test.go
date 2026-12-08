package main

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestContextsListsTheKubeconfig(t *testing.T) {
	ta := newTestApp(t, newFakeAPI())
	ev := one[contextsEvent](ta, request{Op: "contexts", Req: 7})
	if ev.Req != 7 || ev.Current != "test" {
		t.Errorf("req = %d, current = %q", ev.Req, ev.Current)
	}
	want := []contextView{
		{Name: "other", Cluster: "lab"},
		{Name: "test", Cluster: "lab", Namespace: "media"},
	}
	if !reflect.DeepEqual(ev.Items, want) {
		t.Errorf("items = %+v, want %+v", ev.Items, want)
	}
}

func TestMissingKubeconfigIsReportedWithItsOwnCode(t *testing.T) {
	ta := newTestApp(t, newFakeAPI())
	if err := os.Remove(ta.app.kube.path); err != nil {
		t.Fatal(err)
	}
	ev := one[errorEvent](ta, request{Op: "contexts", Req: 3})
	if ev.Code != "nokubeconfig" || ev.Req != 3 {
		t.Errorf("event = %+v, want code nokubeconfig for request 3", ev)
	}
}

func TestKubeconfigPushedWhileRunningIsPickedUp(t *testing.T) {
	ta := newTestApp(t, newFakeAPI())
	content, err := os.ReadFile(ta.app.kube.path)
	if err != nil {
		t.Fatal(err)
	}
	one[contextsEvent](ta, request{Op: "contexts"})
	renamed := strings.ReplaceAll(string(content), "name: other", "name: renamed")
	if err := os.WriteFile(ta.app.kube.path, []byte(renamed), 0o600); err != nil {
		t.Fatal(err)
	}
	ev := one[contextsEvent](ta, request{Op: "contexts"})
	if ev.Items[0].Name != "renamed" {
		t.Errorf("contexts = %+v, want the rewritten file", ev.Items)
	}
}

func TestListAsksTheServerForATable(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/pods", podTable(
		[]string{"data", "db-0", "0/1", "CrashLoopBackOff", "12", "3h", "10.0.0.2", "n2"},
		[]string{"media", "web-1", "1/1", "Running", "0", "5d", "10.0.0.1", "n1"},
	))
	ta := newTestApp(t, api)
	ev := one[listEvent](ta, request{Op: "list", Req: 2, Ctx: "test", Kind: podsKind, Count: 10})

	calls := api.callsTo("GET /api/v1/pods")
	if len(calls) != 1 || !strings.Contains(calls[0].Accept, "as=Table") {
		t.Fatalf("calls = %+v, want one Table request", calls)
	}
	if ev.Req != 2 || ev.Total != 2 || ev.Bad != 1 || ev.Offset != 0 {
		t.Errorf("event = %+v", ev)
	}
	if want := []string{"Ready", "Status", "Restarts", "Age"}; !reflect.DeepEqual(ev.Columns, want) {
		t.Errorf("columns = %v, want %v", ev.Columns, want)
	}
	if len(ev.Items) != 2 || ev.Items[0].Name != "db-0" || !ev.Items[0].Bad || ev.Items[1].Bad {
		t.Errorf("items = %+v", ev.Items)
	}
}

func TestListInANamespaceUsesItsPath(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /apis/apps/v1/namespaces/media/deployments", tableJSON(
		[]tableColumn{{"Name", 0, "name"}, {"Ready", 0, ""}},
		[]tableRow{{"media", "web", []any{"web", "1/1"}}},
	))
	ta := newTestApp(t, api)
	ev := one[listEvent](ta, request{Op: "list", Ctx: "test", NS: "media", Kind: deploymentsKind, Count: 10})
	if ev.Total != 1 || ev.Items[0].Name != "web" {
		t.Errorf("event = %+v", ev)
	}
}

func TestListTurnsPagesWithoutAskingTheServerAgain(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/pods", podTable(
		[]string{"a", "p1", "1/1", "Running", "0", "5d", "", ""},
		[]string{"a", "p2", "1/1", "Running", "0", "5d", "", ""},
		[]string{"a", "p3", "1/1", "Running", "0", "5d", "", ""},
	))
	ta := newTestApp(t, api)
	base := request{Op: "list", Ctx: "test", Kind: podsKind, Count: 2, Refresh: true}
	first := one[listEvent](ta, base)
	next := base
	next.Offset = 2
	next.Refresh = false
	second := one[listEvent](ta, next)

	if len(first.Items) != 2 || len(second.Items) != 1 || second.Items[0].Name != "p3" || second.Offset != 2 {
		t.Errorf("pages = %+v then %+v", first.Items, second.Items)
	}
	if n := len(api.callsTo("GET /api/v1/pods")); n != 1 {
		t.Errorf("server asked %d times, want 1", n)
	}
	one[listEvent](ta, base)
	if n := len(api.callsTo("GET /api/v1/pods")); n != 2 {
		t.Errorf("server asked %d times after a refresh, want 2", n)
	}
}

func TestListOffsetPastTheEndShowsTheLastPage(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/pods", podTable(
		[]string{"a", "p1", "1/1", "Running", "0", "5d", "", ""},
		[]string{"a", "p2", "1/1", "Running", "0", "5d", "", ""},
		[]string{"a", "p3", "1/1", "Running", "0", "5d", "", ""},
	))
	ta := newTestApp(t, api)
	ev := one[listEvent](ta, request{Op: "list", Ctx: "test", Kind: podsKind, Count: 2, Offset: 40})
	if ev.Offset != 2 || len(ev.Items) != 1 {
		t.Errorf("offset = %d with %d items, want the last page", ev.Offset, len(ev.Items))
	}
}

func TestListProblemsKeepsOnlyBadRows(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/pods", podTable(
		[]string{"a", "ok", "1/1", "Running", "0", "5d", "", ""},
		[]string{"a", "broken", "0/1", "Error", "3", "5d", "", ""},
	))
	ta := newTestApp(t, api)
	ev := one[listEvent](ta, request{Op: "list", Ctx: "test", Kind: podsKind, Count: 10, Problems: true})
	if ev.Total != 1 || ev.Bad != 1 || len(ev.Items) != 1 || ev.Items[0].Name != "broken" {
		t.Errorf("event = %+v", ev)
	}
}

func TestAPIErrorReportsTheServerMessage(t *testing.T) {
	api := newFakeAPI()
	api.onStatus("GET /api/v1/pods", http.StatusForbidden,
		`{"kind":"Status","status":"Failure","message":"pods is forbidden: User \"x\" cannot list","code":403}`)
	ta := newTestApp(t, api)
	ev := one[errorEvent](ta, request{Op: "list", Req: 9, Ctx: "test", Kind: podsKind, Count: 10})
	if ev.Req != 9 || !strings.Contains(ev.Message, "pods is forbidden") {
		t.Errorf("event = %+v", ev)
	}
}

func TestUnreachableClusterIsReportedAsANetworkError(t *testing.T) {
	ta := newTestApp(t, newFakeAPI())
	content, _ := os.ReadFile(ta.app.kube.path)
	lines := strings.Split(string(content), "\n")
	for i, l := range lines {
		if strings.Contains(l, "server:") {
			lines[i] = "    server: http://127.0.0.1:1"
		}
	}
	if err := os.WriteFile(ta.app.kube.path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	ev := one[errorEvent](ta, request{Op: "list", Ctx: "test", Kind: podsKind, Count: 10})
	if ev.Code != "network" {
		t.Errorf("event = %+v, want code network", ev)
	}
}

func TestNamespacesListsNames(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/namespaces", `{"items":[{"metadata":{"name":"media"}},{"metadata":{"name":"argo-system"}}]}`)
	ta := newTestApp(t, api)
	ev := one[namesEvent](ta, request{Op: "namespaces", Req: 4, Ctx: "test"})
	if want := []string{"argo-system", "media"}; !reflect.DeepEqual(ev.Items, want) || !ev.Last || ev.Ev != "namespaces" {
		t.Errorf("event = %+v", ev)
	}
}

func TestKindsListsListableResourcesCommonOnesFirst(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api", `{"kind":"APIVersions","versions":["v1"]}`)
	api.on("GET /apis", `{"kind":"APIGroupList","groups":[
		{"name":"apps","versions":[{"groupVersion":"apps/v1","version":"v1"}],"preferredVersion":{"groupVersion":"apps/v1","version":"v1"}},
		{"name":"acme.test","versions":[{"groupVersion":"acme.test/v1","version":"v1"}],"preferredVersion":{"groupVersion":"acme.test/v1","version":"v1"}}]}`)
	api.on("GET /api/v1", `{"kind":"APIResourceList","groupVersion":"v1","resources":[
		{"name":"bindings","namespaced":true,"kind":"Binding","verbs":["create"]},
		{"name":"configmaps","namespaced":true,"kind":"ConfigMap","verbs":["get","list"]},
		{"name":"pods","namespaced":true,"kind":"Pod","verbs":["get","list"]},
		{"name":"pods/log","namespaced":true,"kind":"Pod","verbs":["get"]},
		{"name":"nodes","namespaced":false,"kind":"Node","verbs":["get","list"]}]}`)
	api.on("GET /apis/apps/v1", `{"kind":"APIResourceList","groupVersion":"apps/v1","resources":[
		{"name":"deployments","namespaced":true,"kind":"Deployment","verbs":["get","list"]}]}`)
	api.on("GET /apis/acme.test/v1", `{"kind":"APIResourceList","groupVersion":"acme.test/v1","resources":[
		{"name":"anvils","namespaced":true,"kind":"Anvil","verbs":["get","list"]}]}`)
	ta := newTestApp(t, api)
	ev := one[kindsEvent](ta, request{Op: "kinds", Ctx: "test"})

	var names []string
	for _, k := range ev.Items {
		names = append(names, k.Resource)
	}
	if want := []string{"pods", "deployments", "nodes", "configmaps", "anvils"}; !reflect.DeepEqual(names, want) {
		t.Errorf("kinds = %v, want %v", names, want)
	}
	if !ev.Items[0].Common || ev.Items[4].Common {
		t.Errorf("common flags = %+v", ev.Items)
	}
	if got := ev.Items[4]; got.Group != "acme.test" || got.Version != "v1" || got.Kind != "Anvil" || !got.Namespaced {
		t.Errorf("anvils = %+v", got)
	}
	if ev.Items[2].Namespaced {
		t.Errorf("nodes reported as namespaced")
	}
}

const podJSON = `{
	"apiVersion":"v1","kind":"Pod",
	"metadata":{"name":"web-1","namespace":"media","creationTimestamp":"2026-11-27T10:00:00Z",
		"labels":{"app":"web"},
		"ownerReferences":[{"kind":"ReplicaSet","name":"web-5d9"}],
		"managedFields":[{"manager":"kubelet"}]},
	"spec":{"nodeName":"n1","containers":[{"name":"app","image":"ghcr.io/acme/web:1.2"},{"name":"sidecar","image":"envoy:1"}]},
	"status":{"phase":"Running","podIP":"10.0.0.1",
		"conditions":[{"type":"Ready","status":"False","reason":"ContainersNotReady","message":"containers with unready status: [app]"}],
		"containerStatuses":[
			{"name":"app","restartCount":12,"state":{"waiting":{"reason":"CrashLoopBackOff"}},
				"lastState":{"terminated":{"reason":"OOMKilled","exitCode":137,"finishedAt":"2026-12-02T09:00:00Z"}}},
			{"name":"sidecar","restartCount":0,"state":{"running":{"startedAt":"2026-11-27T10:00:05Z"}}}]}}`

func podFixtures() *fakeAPI {
	api := newFakeAPI()
	api.on("GET /api/v1/namespaces/media/pods/web-1", podJSON)
	api.on("GET /api/v1/namespaces/media/events", `{"items":[
		{"type":"Normal","reason":"Pulled","message":"Container image already present","count":1,"lastTimestamp":"2026-12-02T08:00:00Z"},
		{"type":"Warning","reason":"BackOff","message":"Back-off restarting failed container","count":40,"lastTimestamp":"2026-12-02T09:05:00Z"}]}`)
	return api
}

func TestInfoDescribesAPod(t *testing.T) {
	api := podFixtures()
	ta := newTestApp(t, api)
	first, lines := docLines(ta, request{Op: "get", Req: 5, View: "info", Ctx: "test", NS: "media", Name: "web-1", Kind: podsKind, Cols: 200})
	text := strings.Join(lines, "\n")

	if first.Req != 5 {
		t.Errorf("req = %d, want 5", first.Req)
	}
	if want := []string{"app", "sidecar"}; !reflect.DeepEqual(first.Containers, want) {
		t.Errorf("containers = %v, want %v", first.Containers, want)
	}
	for _, want := range []string{
		"Pod web-1",
		"media",
		"app=web",
		"ReplicaSet/web-5d9",
		"n1",
		"10.0.0.1",
		"Ready=False",
		"containers with unready status: [app]",
		"ghcr.io/acme/web:1.2",
		"CrashLoopBackOff",
		"restarts 12",
		"OOMKilled",
		"exit 137",
		"Back-off restarting failed container",
		"x40",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("info lacks %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "Back-off restarting") > strings.Index(text, "Container image already present") {
		t.Errorf("events are not newest first:\n%s", text)
	}
	events := api.callsTo("GET /api/v1/namespaces/media/events")
	if len(events) != 1 || !strings.Contains(events[0].Query.Get("fieldSelector"), "involvedObject.name=web-1") {
		t.Errorf("event calls = %+v, want one filtered on the pod", events)
	}
}

func TestInfoReportsReplicasOfAScalableWorkload(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /apis/apps/v1/namespaces/media/deployments/web",
		`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"web","namespace":"media"},"spec":{"replicas":3},
		  "status":{"readyReplicas":2,"conditions":[{"type":"Available","status":"True","reason":"MinimumReplicasAvailable"}]}}`)
	api.on("GET /api/v1/namespaces/media/events", `{"items":[]}`)
	ta := newTestApp(t, api)
	first, lines := docLines(ta, request{Op: "get", View: "info", Ctx: "test", NS: "media", Name: "web", Kind: deploymentsKind, Cols: 200})
	if first.Replicas == nil || *first.Replicas != 3 {
		t.Errorf("replicas = %v, want 3", first.Replicas)
	}
	text := strings.Join(lines, "\n")
	if !strings.Contains(text, "Available=True") || !strings.Contains(text, "Replicas") {
		t.Errorf("info = %s", text)
	}
}

func TestYamlDropsManagedFields(t *testing.T) {
	ta := newTestApp(t, podFixtures())
	_, lines := docLines(ta, request{Op: "get", View: "yaml", Ctx: "test", NS: "media", Name: "web-1", Kind: podsKind, Cols: 200})
	text := strings.Join(lines, "\n")
	if strings.Contains(text, "managedFields") || strings.Contains(text, "kubelet") {
		t.Errorf("yaml still has managedFields:\n%s", text)
	}
	if !strings.Contains(text, "nodeName: n1") || !strings.Contains(text, "kind: Pod") {
		t.Errorf("yaml = %s", text)
	}
}

func TestLogsTailTheDefaultContainer(t *testing.T) {
	api := podFixtures()
	api.onText("GET /api/v1/namespaces/media/pods/web-1/log", "line one\nline two is long\n")
	ta := newTestApp(t, api)
	first, lines := docLines(ta, request{Op: "get", View: "logs", Ctx: "test", NS: "media", Name: "web-1", Kind: podsKind, Cols: 12})

	if want := []string{"line one", "line two is ", "long"}; !reflect.DeepEqual(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
	if first.Container != "app" || !reflect.DeepEqual(first.Containers, []string{"app", "sidecar"}) {
		t.Errorf("container = %q of %v", first.Container, first.Containers)
	}
	call := api.callsTo("GET /api/v1/namespaces/media/pods/web-1/log")[0]
	if call.Query.Get("container") != "app" || call.Query.Get("tailLines") != "500" || call.Query.Get("previous") != "" {
		t.Errorf("query = %v", call.Query)
	}
}

func TestLogsOfAChosenContainerPreviousRun(t *testing.T) {
	api := podFixtures()
	api.onText("GET /api/v1/namespaces/media/pods/web-1/log", "")
	ta := newTestApp(t, api)
	_, lines := docLines(ta, request{Op: "get", View: "logs", Ctx: "test", NS: "media", Name: "web-1", Kind: podsKind, Container: "sidecar", Previous: true, Cols: 80})

	call := api.callsTo("GET /api/v1/namespaces/media/pods/web-1/log")[0]
	if call.Query.Get("container") != "sidecar" || call.Query.Get("previous") != "true" {
		t.Errorf("query = %v", call.Query)
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "no log") {
		t.Errorf("lines = %q, want a note that the log is empty", lines)
	}
}

func TestLongDocumentIsSentInSlices(t *testing.T) {
	api := podFixtures()
	api.onText("GET /api/v1/namespaces/media/pods/web-1/log", strings.Repeat(strings.Repeat("x", 99)+"\n", 2000))
	ta := newTestApp(t, api)
	events := ta.do(request{Op: "get", View: "logs", Ctx: "test", NS: "media", Name: "web-1", Kind: podsKind, Cols: 100})
	if len(events) < 2 {
		t.Fatalf("got %d slices, want several", len(events))
	}
	total := 0
	for _, e := range events {
		body, err := encodeEvent(e)
		if err != nil {
			t.Fatal(err)
		}
		if len(body) > maxRecordLength {
			t.Errorf("slice of %d bytes exceeds one record", len(body))
		}
		total += len(e.(docEvent).Lines)
	}
	if total != 2000 {
		t.Errorf("got %d lines, want 2000", total)
	}
}

func TestDeleteAPod(t *testing.T) {
	api := newFakeAPI()
	api.on("DELETE /api/v1/namespaces/media/pods/web-1", `{"kind":"Pod"}`)
	ta := newTestApp(t, api)
	ev := one[doneEvent](ta, request{Op: "act", Req: 8, Action: "delete", Ctx: "test", NS: "media", Name: "web-1", Kind: podsKind})
	if ev.Req != 8 || !strings.Contains(ev.Message, "web-1") {
		t.Errorf("event = %+v", ev)
	}
	if len(api.callsTo("DELETE /api/v1/namespaces/media/pods/web-1")) != 1 {
		t.Errorf("calls = %+v", api.allCalls())
	}
}

func TestDeleteIsRefusedOutsidePodsAndJobs(t *testing.T) {
	api := newFakeAPI()
	ta := newTestApp(t, api)
	claims := kindRef{Version: "v1", Resource: "persistentvolumeclaims", Kind: "PersistentVolumeClaim", Namespaced: true}
	one[errorEvent](ta, request{Op: "act", Action: "delete", Ctx: "test", NS: "media", Name: "data", Kind: claims})
	if calls := api.allCalls(); len(calls) != 0 {
		t.Errorf("server was called: %+v", calls)
	}
}

func TestActionWithoutANameNeverReachesTheCollection(t *testing.T) {
	api := newFakeAPI()
	ta := newTestApp(t, api)
	one[errorEvent](ta, request{Op: "act", Action: "delete", Ctx: "test", NS: "media", Kind: podsKind})
	one[errorEvent](ta, request{Op: "act", Action: "delete", Ctx: "test", Name: "web-1", Kind: podsKind})
	if calls := api.allCalls(); len(calls) != 0 {
		t.Errorf("server was called: %+v", calls)
	}
}

func TestRestartStampsThePodTemplate(t *testing.T) {
	api := newFakeAPI()
	api.on("PATCH /apis/apps/v1/namespaces/media/deployments/web", `{"kind":"Deployment"}`)
	ta := newTestApp(t, api)
	one[doneEvent](ta, request{Op: "act", Action: "restart", Ctx: "test", NS: "media", Name: "web", Kind: deploymentsKind})

	calls := api.callsTo("PATCH /apis/apps/v1/namespaces/media/deployments/web")
	if len(calls) != 1 || calls[0].ContentType != "application/merge-patch+json" {
		t.Fatalf("calls = %+v", calls)
	}
	var patch struct {
		Spec struct {
			Template struct {
				Metadata struct {
					Annotations map[string]string `json:"annotations"`
				} `json:"metadata"`
			} `json:"template"`
		} `json:"spec"`
	}
	if err := json.Unmarshal([]byte(calls[0].Body), &patch); err != nil {
		t.Fatal(err)
	}
	if patch.Spec.Template.Metadata.Annotations["kubectl.kubernetes.io/restartedAt"] == "" {
		t.Errorf("patch = %s, want a restartedAt annotation", calls[0].Body)
	}
}

func TestRestartIsRefusedForAPod(t *testing.T) {
	api := newFakeAPI()
	ta := newTestApp(t, api)
	one[errorEvent](ta, request{Op: "act", Action: "restart", Ctx: "test", NS: "media", Name: "web-1", Kind: podsKind})
	if calls := api.allCalls(); len(calls) != 0 {
		t.Errorf("server was called: %+v", calls)
	}
}

func TestScalePatchesTheScaleSubresource(t *testing.T) {
	api := newFakeAPI()
	api.on("PATCH /apis/apps/v1/namespaces/media/deployments/web/scale", `{"kind":"Scale"}`)
	ta := newTestApp(t, api)
	ev := one[doneEvent](ta, request{Op: "act", Action: "scale", Replicas: 4, Ctx: "test", NS: "media", Name: "web", Kind: deploymentsKind})
	if !strings.Contains(ev.Message, "4") {
		t.Errorf("message = %q", ev.Message)
	}
	calls := api.callsTo("PATCH /apis/apps/v1/namespaces/media/deployments/web/scale")
	if len(calls) != 1 || strings.Join(strings.Fields(calls[0].Body), "") != `{"spec":{"replicas":4}}` {
		t.Errorf("calls = %+v", calls)
	}
}

func TestScaleRefusesANegativeCount(t *testing.T) {
	api := newFakeAPI()
	ta := newTestApp(t, api)
	one[errorEvent](ta, request{Op: "act", Action: "scale", Replicas: -1, Ctx: "test", NS: "media", Name: "web", Kind: deploymentsKind})
	if calls := api.allCalls(); len(calls) != 0 {
		t.Errorf("server was called: %+v", calls)
	}
}

func TestRememberedViewComesBackWithTheContexts(t *testing.T) {
	ta := newTestApp(t, newFakeAPI())
	if ev := one[contextsEvent](ta, request{Op: "contexts"}); ev.Saved != nil {
		t.Errorf("saved = %+v before anything was remembered", ev.Saved)
	}
	if events := ta.do(request{Op: "remember", Ctx: "other", NS: "media", Kind: deploymentsKind}); len(events) != 0 {
		t.Errorf("remember produced events: %+v", events)
	}
	again := newApp(ta.app.kube.path, ta.app.statePath)
	var got contextsEvent
	again.emit = func(v any) error { got = v.(contextsEvent); return nil }
	again.serve(t.Context(), request{Op: "contexts"})
	want := &savedState{Ctx: "other", NS: "media", Kind: deploymentsKind}
	if !reflect.DeepEqual(got.Saved, want) {
		t.Errorf("saved = %+v, want %+v", got.Saved, want)
	}
}

func TestUnknownContextIsAnError(t *testing.T) {
	ta := newTestApp(t, newFakeAPI())
	ev := one[errorEvent](ta, request{Op: "list", Ctx: "gone", Kind: podsKind, Count: 10})
	if !strings.Contains(ev.Message, "gone") || ev.Code != "nocontext" {
		t.Errorf("event = %+v, want code nocontext naming the context", ev)
	}
}
