package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAPI is a stand-in API server: it answers lists from fixtures and
// records every write, so write paths are tested without a real cluster.
type fakeAPI struct {
	mu     sync.Mutex
	writes []string
	bodies []map[string]any
	lists  map[string]string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.writes = append(f.writes, r.Method+" "+r.URL.Path+" "+r.Header.Get("Content-Type"))
		f.bodies = append(f.bodies, body)
		f.mu.Unlock()
		w.Write([]byte(`{}`))
		return
	}
	if body, ok := f.lists[r.URL.Path]; ok {
		w.Write([]byte(body))
		return
	}
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte(`{"message":"not found"}`))
}

const fixtureNodes = `{"items":[
 {"metadata":{"name":"atlas","labels":{"node-role.kubernetes.io/control-plane":"","topology.kubernetes.io/zone":"amsterdam"}},
  "status":{"conditions":[{"type":"Ready","status":"True"}],"addresses":[{"type":"InternalIP","address":"10.0.0.1"}],
  "nodeInfo":{"osImage":"Talos (v1.14.7)","kubeletVersion":"v1.36.4","architecture":"amd64"}}},
 {"metadata":{"name":"orion","labels":{"topology.kubernetes.io/zone":"east"}},
  "status":{"conditions":[{"type":"Ready","status":"True"}],"nodeInfo":{"osImage":"Talos (v1.14.7)","kubeletVersion":"v1.36.4"}}},
 {"metadata":{"name":"lyra","labels":{"topology.kubernetes.io/zone":"north"}},
  "spec":{"taints":[{"key":"node.kubernetes.io/out-of-service"}]},
  "status":{"conditions":[{"type":"Ready","status":"Unknown"}],"nodeInfo":{"osImage":"Talos (v1.14.7)"}}}]}`

const fixtureDeployments = `{"items":[
 {"metadata":{"name":"immich-ml","namespace":"media","annotations":{"argocd.argoproj.io/tracking-id":"media:apps/Deployment:media/immich-ml"}},
  "spec":{"replicas":1,"selector":{"matchLabels":{"app":"immich-ml"}},"template":{"metadata":{"labels":{"app":"immich-ml"}},
  "spec":{"containers":[{"name":"main","image":"ghcr.io/immich/ml:v2"}],"volumes":[{"name":"c","persistentVolumeClaim":{"claimName":"model-cache"}}]}}},
  "status":{"readyReplicas":0}},
 {"metadata":{"name":"jellyfin","namespace":"media"},"spec":{"replicas":1},"status":{"readyReplicas":1}}]}`

const fixturePods = `{"items":[
 {"metadata":{"name":"immich-ml-7f9c8d6b4-x2","namespace":"media","labels":{"app":"immich-ml"},"creationTimestamp":"2026-12-04T13:48:00Z",
  "ownerReferences":[{"kind":"ReplicaSet","name":"immich-ml-7f9c8d6b4"}]},
  "spec":{"nodeName":"orion","containers":[{"name":"main","image":"ghcr.io/immich/ml:v2"}]},
  "status":{"phase":"Running","containerStatuses":[{"name":"main","ready":false,"restartCount":7,
   "state":{"waiting":{"reason":"CrashLoopBackOff"}},
   "lastState":{"terminated":{"exitCode":1,"finishedAt":"2026-12-04T14:06:00Z","message":"CUDA error: no kernel image"}}}]}}]}`

const fixtureServices = `{"items":[
 {"metadata":{"name":"immich-ml","namespace":"media"},"spec":{"type":"ClusterIP","selector":{"app":"immich-ml"},"ports":[{"port":3003}]}}]}`

const fixturePVCs = `{"items":[{"metadata":{"name":"model-cache","namespace":"media"},"spec":{"storageClassName":"ceph"},"status":{"phase":"Bound","capacity":{"storage":"10Gi"}}}]}`

const fixtureApps = `{"items":[{"metadata":{"name":"media","namespace":"argo-system"},
 "spec":{"syncPolicy":{"automated":{"selfHeal":true}}},
 "status":{"health":{"status":"Degraded"},"sync":{"status":"Synced","revision":"4be1a7fdeadbeef"}}}]}`

const fixtureSecrets = `{"items":[{"metadata":{"name":"immich-db","namespace":"media"}}]}`

func newTestApp(t *testing.T, writes bool) (*app, *fakeAPI) {
	t.Helper()
	api := &fakeAPI{lists: map[string]string{
		"/api/v1/nodes":                              fixtureNodes,
		"/apis/apps/v1/deployments":                  fixtureDeployments,
		"/api/v1/pods":                               fixturePods,
		"/api/v1/services":                           fixtureServices,
		"/api/v1/persistentvolumeclaims":             fixturePVCs,
		"/apis/argoproj.io/v1alpha1/applications":    fixtureApps,
		"/api/v1/secrets":                            fixtureSecrets,
		"/api/v1/namespaces/media/events":            `{"items":[]}`,
		"/api/v1/events":                             `{"items":[]}`,
		"/apis/apps/v1/namespaces/media/replicasets": `{"items":[]}`,
	}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".kube"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`apiVersion: v1
current-context: admin@homelab
contexts:
- name: admin@homelab
  context: {cluster: homelab, user: admin}
clusters:
- name: homelab
  cluster: {server: %s}
users:
- name: admin
  user: {token: test}
`, srv.URL)
	if err := os.WriteFile(filepath.Join(home, ".kube", "config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", "")
	t.Setenv("TALOSCONFIG", filepath.Join(home, "absent"))
	t.Setenv("LOOKOUT_KEY_FILE", filepath.Join(home, "absent"))
	a := newApp(home)
	a.now = func() time.Time { return time.Date(2026, 12, 4, 14, 6, 0, 0, time.UTC) }
	releaseURL = srv.URL + "/no-release"
	if writes {
		dir := filepath.Join(home, ".config", "lookout")
		os.MkdirAll(dir, 0o700)
		os.WriteFile(filepath.Join(dir, "writes"), nil, 0o600)
	}
	return a, api
}

func TestParseQuery(t *testing.T) {
	now := time.Date(2026, 12, 4, 13, 0, 0, 0, time.UTC)
	q := parseQuery("jelly ns:media kind:deploy on:orion is:restarting since:08:00 app=immich >", now)
	if q.Text != "jelly" || q.NS != "media" || q.Kind != "deployment" || q.On != "orion" || q.Is != "restarting" {
		t.Fatalf("parsed %+v", q)
	}
	if q.Labels["app"] != "immich" {
		t.Fatalf("labels %v", q.Labels)
	}
	if got := q.Since.In(paris).Format("15:04"); got != "08:00" {
		t.Fatalf("since %s", got)
	}
	if len(q.Tokens) != 6 {
		t.Fatalf("tokens %v", q.Tokens)
	}
	q = parseQuery("since:2h since:nope", now)
	if !q.Since.Equal(now.Add(-2*time.Hour)) || q.Text != "since:nope" {
		t.Fatalf("since %+v", q)
	}
}

func TestPodState(t *testing.T) {
	var l struct{ Items []object }
	json.Unmarshal([]byte(fixturePods), &l)
	shape, reason, restarts := podState(l.Items[0])
	if shape != shapeFailing || reason != "CrashLoopBackOff" || restarts != 7 {
		t.Fatalf("got %s %s %d", shape, reason, restarts)
	}
	if replicaState(2, 1) != shapeDegraded || replicaState(1, 0) != shapeFailing || replicaState(0, 0) != shapeWaiting {
		t.Fatal("replicaState")
	}
}

func TestSearchFindsNeighbors(t *testing.T) {
	a, _ := newTestApp(t, false)
	ev, err := a.search(context.Background(), request{Query: "immich on:orion is:failing"})
	if err != nil {
		t.Fatal(err)
	}
	res := ev.(resultsEvent)
	if res.Total != 2 || res.Best == nil || res.Best.Name != "immich-ml" {
		t.Fatalf("results %+v", res)
	}
	var labels []string
	for _, n := range res.Best.Neighbors {
		labels = append(labels, n.Label+":"+n.Name)
	}
	want := "pod:immich-ml-7f9c8d6b4-x2 svc:immich-ml pvc:model-cache argo:media sur:orion"
	if strings.Join(labels, " ") != want {
		t.Fatalf("neighbors %v, want %s", labels, want)
	}
}

func TestSecretsAreListedWithoutValues(t *testing.T) {
	a, _ := newTestApp(t, false)
	s, err := a.index.get(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	e := s.find("secret", "media", "immich-db")
	if e == nil || e.Obj != nil || e.Summary != "valeurs masquées" {
		t.Fatalf("secret entry %+v", e)
	}
}

func TestHomeAttention(t *testing.T) {
	a, _ := newTestApp(t, false)
	ev, err := a.home(context.Background(), request{})
	if err != nil {
		t.Fatal(err)
	}
	h := ev.(homeEvent)
	if h.Machines.Ready != 2 || h.Machines.Total != 3 || h.Talos != "1.14.7" || h.Sites != 3 {
		t.Fatalf("home %+v", h)
	}
	if h.Etcd != nil || len(h.Notes) == 0 {
		t.Fatalf("etcd without talosconfig should be a note: %+v", h)
	}
	if len(h.Attention) == 0 || h.Attention[0].Name != "immich-ml" || h.Attention[0].ErrorLine != "CUDA error: no kernel image" {
		t.Fatalf("attention %+v", h.Attention)
	}
}

func TestWritesRefusedWithoutMarker(t *testing.T) {
	a, api := newTestApp(t, false)
	_, err := a.act(context.Background(), request{Action: "restart", Kind: "deployment", NS: "media", Name: "immich-ml"})
	if err != errWritesOff {
		t.Fatalf("err %v", err)
	}
	if len(api.writes) != 0 {
		t.Fatalf("writes reached the API: %v", api.writes)
	}
}

func TestWritesAgainstFakeAPI(t *testing.T) {
	a, api := newTestApp(t, true)
	ctx := context.Background()
	for _, r := range []request{
		{Action: "restart", Kind: "deployment", NS: "media", Name: "immich-ml"},
		{Action: "scale", Kind: "deployment", NS: "media", Name: "immich-ml", Replicas: 2},
		{Action: "cordon", Kind: "node", Name: "orion"},
	} {
		if _, err := a.act(ctx, r); err != nil {
			t.Fatalf("%s: %v", r.Action, err)
		}
	}
	want := []string{
		"PATCH /apis/apps/v1/namespaces/media/deployments/immich-ml application/merge-patch+json",
		"PATCH /apis/apps/v1/namespaces/media/deployments/immich-ml/scale application/merge-patch+json",
		"PATCH /api/v1/nodes/orion application/merge-patch+json",
	}
	if strings.Join(api.writes, "\n") != strings.Join(want, "\n") {
		t.Fatalf("writes\n%s", strings.Join(api.writes, "\n"))
	}
	restarted := field(api.bodies[0], "spec", "template", "metadata", "annotations", "kubectl.kubernetes.io/restartedAt")
	if restarted != "2026-12-04T14:06:00Z" {
		t.Fatalf("restart body %v", api.bodies[0])
	}
	if field(api.bodies[1], "spec", "replicas") != float64(2) || field(api.bodies[2], "spec", "unschedulable") != true {
		t.Fatalf("bodies %v", api.bodies)
	}
	for _, bad := range []request{
		{Action: "scale", Kind: "deployment", NS: "media", Name: "x", Replicas: 500},
		{Action: "delete", Kind: "deployment", NS: "media", Name: "x"},
		{Action: "restart", Kind: "pod", NS: "media", Name: "x"},
	} {
		if _, err := a.act(ctx, bad); err == nil {
			t.Fatalf("%+v accepted", bad)
		}
	}
	if len(api.writes) != 3 {
		t.Fatalf("refused actions reached the API: %v", api.writes)
	}
}

func TestLogPages(t *testing.T) {
	var raw strings.Builder
	for i := 0; i < 95; i++ {
		fmt.Fprintf(&raw, "2026-12-04T13:49:%02dZ line %d\n", i%60, i)
	}
	raw.WriteString("2026-12-04T13:50:00Z ERROR CUDA error\n")
	lines := parseLog(raw.String())
	if len(lines) != 96 || lines[95].Level != "error" || lines[0].T != "14:49:00" {
		t.Fatalf("parsed %d lines, last %+v first %+v", len(lines), lines[95], lines[0])
	}
}

func TestVersionLess(t *testing.T) {
	if !versionLess("1.14.7", "1.15.0") || versionLess("1.15.0", "1.14.7") || versionLess("1.14.7", "1.14.7") {
		t.Fatal("versionLess")
	}
}

func TestDecodeJSONAnswer(t *testing.T) {
	var v struct{ Query string }
	if err := decodeJSONAnswer("```json\n{\"query\": \"on:orion\"}\n```", &v); err != nil || v.Query != "on:orion" {
		t.Fatalf("%v %+v", err, v)
	}
	if err := decodeJSONAnswer("pas de json", &v); err == nil {
		t.Fatal("accepted text")
	}
}
