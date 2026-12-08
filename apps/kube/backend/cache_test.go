package main

import (
	"os"
	"regexp"
	"testing"
)

// cutOff points the kubeconfig at a port where nothing listens, as when
// the tablet is away from the home network.
func (ta *testApp) cutOff() {
	ta.t.Helper()
	data, err := os.ReadFile(ta.app.kube.path)
	if err != nil {
		ta.t.Fatal(err)
	}
	data = regexp.MustCompile(`server: \S+`).ReplaceAll(data, []byte("server: http://127.0.0.1:1"))
	if err := os.WriteFile(ta.app.kube.path, data, 0o600); err != nil {
		ta.t.Fatal(err)
	}
}

func TestOfflineHomeShowsTheLastSummary(t *testing.T) {
	api := alertFixtures()
	api.on("GET /api/v1/nodes", `{"kind":"Table","columnDefinitions":[{"name":"Name","format":"name"}],"rows":[{"cells":["n1"],"object":{"metadata":{"name":"n1"}}}]}`)
	ta := newTestApp(t, api)
	fresh := one[pulseEvent](ta, request{Op: "pulse", Req: 1, Ctx: "test"})
	if fresh.Offline {
		t.Fatal("fresh summary marked offline")
	}

	ta.cutOff()
	ev := one[pulseEvent](ta, request{Op: "pulse", Req: 2, Ctx: "test"})
	if !ev.Offline || ev.Req != 2 || len(ev.Time) != len("15:04") {
		t.Errorf("event = %+v", ev)
	}
	if ev.Tiles[0].Total != 1 || ev.Alerts == nil || ev.Alerts.Firing != 2 {
		t.Errorf("tiles = %+v, alerts = %+v", ev.Tiles, ev.Alerts)
	}
}

func TestOfflineListShowsTheLastCopy(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/namespaces/media/pods", podTable([]string{"media", "web-1", "1/1", "Running", "0", "5d", "", ""}))
	ta := newTestApp(t, api)
	r := request{Op: "list", Ctx: "test", NS: "media", Kind: podsKind, Count: 10, Refresh: true}
	fresh := one[listEvent](ta, r)

	ta.cutOff()
	// A fresh app, as after a restart of the tablet.
	ta.app = newApp(ta.app.kube.path, ta.app.statePath)
	ta.app.emit = func(v any) error { ta.events = append(ta.events, v); return nil }
	ev := one[listEvent](ta, r)
	if !ev.Offline || ev.Total != fresh.Total || len(ev.Items) != len(fresh.Items) {
		t.Errorf("offline list = %+v, fresh %+v", ev, fresh)
	}
}

func TestOfflineAlertsShowTheLastCopy(t *testing.T) {
	ta := newTestApp(t, alertFixtures())
	fresh := one[alertsEvent](ta, request{Op: "alerts", Ctx: "test"})
	ta.cutOff()
	ev := one[alertsEvent](ta, request{Op: "alerts", Req: 9, Ctx: "test"})
	if !ev.Offline || ev.Req != 9 || len(ev.Items) != len(fresh.Items) || len(ev.Silences) != 1 || *ev.Summary != *fresh.Summary {
		t.Errorf("offline alerts = %+v", ev)
	}
	if ev.Items[0].Name != "KubePodCrashLooping" {
		t.Errorf("order lost: %+v", ev.Items[0])
	}
}

func TestOfflineWithoutACopyIsANetworkError(t *testing.T) {
	ta := newTestApp(t, newFakeAPI())
	ta.cutOff()
	ev := one[errorEvent](ta, request{Op: "pulse", Ctx: "test"})
	if ev.Code != "network" {
		t.Errorf("error = %+v", ev)
	}
}

func TestAnAnswerOfTheClusterIsNotHiddenByTheCopy(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/namespaces/media/pods", podTable([]string{"media", "web-1", "1/1", "Running", "0", "5d", "", ""}))
	ta := newTestApp(t, api)
	r := request{Op: "list", Ctx: "test", NS: "media", Kind: podsKind, Count: 10, Refresh: true}
	one[listEvent](ta, r)
	api.onStatus("GET /api/v1/namespaces/media/pods", 403, `{"message":"forbidden"}`)
	ev := one[errorEvent](ta, r)
	if ev.Code != "api" {
		t.Errorf("error = %+v", ev)
	}
}
