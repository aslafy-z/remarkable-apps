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
	"time"
)

// fakeLab plays every lab service on one local HTTP server, for the demo
// mode (screenshots, UI tests) and the Go tests. GoAlert writes change its
// in-memory alerts only; nothing leaves the process.
type fakeLab struct {
	*httptest.Server
	clock time.Time

	mu      sync.Mutex
	alerts  []map[string]any
	updates []string
	queries []string
}

const (
	fakeNtfyToken = "tk_demo"
	fakeGAKey     = "ga_demo"
)

func startFake() *fakeLab {
	f := &fakeLab{clock: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)}
	f.alerts = f.seedAlerts()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/account", f.ntfyAccount)
	mux.HandleFunc("/api/graphql", f.graphql)
	mux.HandleFunc("/__data.json", f.kenerHome)
	mux.HandleFunc("/incidents/", f.kenerIncident)
	mux.HandleFunc("/dashboard-apis/monitor-bars", f.kenerBars)
	mux.HandleFunc("/dashboard-apis/notifications", f.kenerNotes)
	mux.HandleFunc("/apis/argoproj.io/v1alpha1/applications", f.argo)
	mux.HandleFunc("/api/v1/namespaces/forecastle/services/http:forecastle:80/proxy/api/apps", f.forecastle)
	mux.HandleFunc("/svc/", func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/svc/") {
		case "lan-only":
			http.NotFound(w, r)
		case "broken":
			w.WriteHeader(http.StatusBadGateway)
		default:
			_, _ = io.WriteString(w, "ok")
		}
	})
	mux.HandleFunc("/", f.ntfyTopics)
	f.Server = httptest.NewServer(mux)
	return f
}

func (f *fakeLab) now() time.Time { return f.clock }

func (f *fakeLab) at(minutesAgo int) string {
	return f.clock.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
}

// store returns a configuration paired with every fake service, and writes
// a kubeconfig pointing at it.
func (f *fakeLab) store(home string) *store {
	kc := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: lab
clusters:
- name: lab
  cluster:
    server: %s
contexts:
- name: lab
  context: {cluster: lab, user: admin}
users:
- name: admin
  user: {token: kube-demo}
`, f.URL)
	_ = os.MkdirAll(home, 0o700)
	_ = os.WriteFile(filepath.Join(home, "kubeconfig"), []byte(kc), 0o600)
	cfg := Config{
		Ntfy:       NtfyConfig{URL: f.URL, Token: fakeNtfyToken, User: "alex", Topics: []string{"oncall-alex", "alerts", "backups"}},
		GoAlert:    GoAlertConfig{URL: f.URL, Key: fakeGAKey},
		Kener:      KenerConfig{URL: f.URL},
		Kube:       KubeConfig{Path: filepath.Join(home, "kubeconfig")},
		Forecastle: defaultConfig.Forecastle,
	}
	raw, _ := json.Marshal(cfg)
	_ = os.WriteFile(filepath.Join(home, "credentials.json"), raw, 0o600)
	return openStore(home)
}

func bearer(r *http.Request, want string) bool {
	return r.Header.Get("Authorization") == "Bearer "+want
}

// ---- ntfy

func (f *fakeLab) ntfyAccount(w http.ResponseWriter, r *http.Request) {
	if !bearer(r, fakeNtfyToken) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"code": 40101, "error": "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"username": "alex", "role": "user",
		"subscriptions": []map[string]string{
			{"base_url": f.URL, "topic": "oncall-alex"},
			{"base_url": f.URL, "topic": "alerts"},
			{"base_url": "https://ntfy.sh", "topic": "elsewhere"},
		},
	})
}

func (f *fakeLab) ntfyMessages() []ntfyMessage {
	t := func(min int) int64 { return f.clock.Add(-time.Duration(min) * time.Minute).Unix() }
	return []ntfyMessage{
		{ID: "m1", Time: t(380), Event: "message", Topic: "backups", Title: "Nightly backup done", Message: "restic: 41 snapshots kept, 2.3 GiB added", Priority: 2, Tags: []string{"floppy_disk"}},
		{ID: "m2", Time: t(240), Event: "message", Topic: "alerts", Title: "CephPGImbalance", Message: "PGs are not balanced across OSDs\nseverity: warning", Priority: 3, Tags: []string{"warning"}},
		{ID: "m3", Time: t(95), Event: "message", Topic: "oncall-alex", Title: "🚨 Cluster: TargetDown", Message: "Service: Cluster\nAlert #412\nOne or more targets are unreachable.", Priority: 5, Click: "https://oncall.home.example/alerts/412"},
		{ID: "m4", Time: t(93), Event: "message", Topic: "oncall-alex", Title: "📋 Alert #412: Acknowledged by alex", Message: "Acknowledged by alex", Priority: 2},
		{ID: "m5", Time: t(12), Event: "message", Topic: "alerts", Title: "EnvoyProxyHighLatencyP99", Message: "Envoy proxy p99 latency above 5s on public-gateway", Priority: 4, Tags: []string{"rotating_light"}},
		{ID: "m6", Time: t(3), Event: "message", Topic: "backups", Message: "Immich database dump uploaded (812 MiB)", Priority: 3},
	}
}

// ntfyTopics answers /<topics>/json, both polled and streamed.
func (f *fakeLab) ntfyTopics(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 2 || parts[1] != "json" {
		http.NotFound(w, r)
		return
	}
	if !bearer(r, fakeNtfyToken) {
		writeJSON(w, http.StatusForbidden, map[string]any{"code": 40301, "http": 403, "error": "forbidden"})
		return
	}
	topics := map[string]bool{}
	for _, t := range strings.Split(parts[0], ",") {
		if t == "secret" {
			writeJSON(w, http.StatusForbidden, map[string]any{"code": 40301, "http": 403, "error": "forbidden"})
			return
		}
		topics[t] = true
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	enc := json.NewEncoder(w)
	poll := r.URL.Query().Get("poll") == "1"
	if !poll {
		_ = enc.Encode(map[string]any{"id": "open", "event": "open", "topic": parts[0]})
	}
	for _, m := range f.ntfyMessages() {
		if topics[m.Topic] {
			_ = enc.Encode(m)
		}
	}
	if poll {
		return
	}
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
	<-r.Context().Done()
}

// ---- GoAlert

func (f *fakeLab) seedAlerts() []map[string]any {
	svc := func(id, name string) map[string]any { return map[string]any{"id": id, "name": name} }
	return []map[string]any{
		{"alertID": 412, "status": "StatusAcknowledged", "summary": "TargetDown: One or more targets are unreachable.", "details": "job: node-exporter\ninstance: talos-cp-2:9100", "createdAt": f.at(95), "service": svc("s1", "Cluster"),
			"state": map[string]any{"lastEscalation": f.at(95), "stepNumber": 0, "repeatCount": 0}},
		{"alertID": 418, "status": "StatusUnacknowledged", "summary": "CephOSDDown: OSD osd.3 is down", "details": "host: north-2\nceph cluster health: HEALTH_WARN", "createdAt": f.at(7), "service": svc("s2", "Storage"),
			"state": map[string]any{"lastEscalation": f.at(2), "stepNumber": 1, "repeatCount": 0}},
		{"alertID": 419, "status": "StatusUnacknowledged", "summary": "EnvoyProxyHighLatencyP99: p99 latency above 5s", "details": "gateway: public", "createdAt": f.at(4), "service": svc("s3", "Gateways"),
			"state": map[string]any{"lastEscalation": f.at(4), "stepNumber": 0, "repeatCount": 0}},
		{"alertID": 377, "status": "StatusClosed", "summary": "KubePodCrashLooping: immich-server", "details": "", "createdAt": f.at(1500), "service": svc("s4", "Photos")},
	}
}

func (f *fakeLab) graphql(w http.ResponseWriter, r *http.Request) {
	if !bearer(r, fakeGAKey) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "unauthorized\n")
		return
	}
	var req struct {
		Query     string         `json:"query"`
		Operation string         `json:"operationName"`
		Variables map[string]any `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, req.Operation)
	if req.Query != "" && req.Query != goalertQuery {
		writeJSON(w, http.StatusOK, map[string]any{"errors": []map[string]any{{"message": "wrong query for API key", "extensions": map[string]any{"code": "invalid_query"}}}})
		return
	}
	switch req.Operation {
	case "LabAlerts":
		want := map[string]bool{}
		if list, ok := req.Variables["status"].([]any); ok {
			for _, s := range list {
				want[fmt.Sprint(s)] = true
			}
		}
		var nodes []map[string]any
		for _, a := range f.alerts {
			if len(want) == 0 || want[a["status"].(string)] {
				nodes = append(nodes, a)
			}
		}
		if nodes == nil {
			nodes = []map[string]any{}
		}
		user := func(name string) map[string]any { return map[string]any{"name": name} }
		h := func(hours int) string { return f.clock.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339) }
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
			"alerts": map[string]any{"nodes": nodes},
			"schedules": map[string]any{"nodes": []map[string]any{
				{"id": "sc1", "name": "Homelab primary", "timeZone": "Europe/Paris", "shifts": []map[string]any{
					{"userID": "u1", "user": user("Alex"), "start": h(-20), "end": h(28), "truncated": false},
					{"userID": "u2", "user": user("Camille"), "start": h(28), "end": h(76), "truncated": false},
					{"userID": "u1", "user": user("Alex"), "start": h(76), "end": h(124), "truncated": false},
				}},
				{"id": "sc2", "name": "Homelab backup", "timeZone": "Europe/Paris", "shifts": []map[string]any{
					{"userID": "u2", "user": user("Camille"), "start": h(-20), "end": h(28), "truncated": false},
				}},
				{"id": "sc3", "name": "Weekend media", "timeZone": "Europe/Paris", "shifts": []map[string]any{}},
			}},
		}})
	case "LabAlert":
		id := int(toFloat(req.Variables["id"]))
		for _, a := range f.alerts {
			if a["alertID"] == id {
				out := map[string]any{}
				for k, v := range a {
					out[k] = v
				}
				out["meta"] = []map[string]string{{"key": "alertmanager", "value": "kube-prometheus"}}
				out["recentEvents"] = map[string]any{"nodes": []map[string]string{
					{"timestamp": f.at(2), "message": "Escalated to step #1"},
					{"timestamp": f.at(6), "message": "Notification sent to Alex (ntfy)"},
					{"timestamp": f.at(7), "message": "Created via: Alertmanager"},
				}}
				writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"alert": out}})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"alert": nil}})
	case "LabUpdate":
		status := fmt.Sprint(req.Variables["status"])
		var done []map[string]any
		ids, _ := req.Variables["ids"].([]any)
		for _, raw := range ids {
			id := int(toFloat(raw))
			for _, a := range f.alerts {
				if a["alertID"] == id && a["status"] != "StatusClosed" {
					a["status"] = status
					done = append(done, map[string]any{"alertID": id, "status": status})
					f.updates = append(f.updates, fmt.Sprintf("%d=%s", id, status))
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"updateAlerts": done}})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"errors": []map[string]any{{"message": "unknown operation"}}})
	}
}

func toFloat(v any) float64 {
	f, _ := v.(float64)
	return f
}

// ---- Kener (page data in the devalue encoding, as SvelteKit sends it)

func (f *fakeLab) kenerHome(w http.ResponseWriter, _ *http.Request) {
	page := []any{
		map[string]any{"pageStatus": 1, "monitorTags": 4},
		map[string]any{"statusSummary": 2, "statusClass": 3},
		"Partial System Outage", "bg-down",
		[]any{5, 6, 7},
		"cluster", "dns", "photos",
	}
	writeJSON(w, http.StatusOK, map[string]any{"type": "data", "nodes": []any{nil, map[string]any{"type": "data", "data": []any{map[string]any{"siteName": 1}, "Homelab"}}, map[string]any{"type": "data", "data": page}}})
}

func (f *fakeLab) kenerBars(w http.ResponseWriter, _ *http.Request) {
	day := func(i int, up, down int) map[string]any {
		return map[string]any{"ts": f.clock.Add(-time.Duration(6-i) * 24 * time.Hour).Unix(), "countOfUp": up, "countOfDown": down, "countOfDegraded": 0, "countOfMaintenance": 0}
	}
	days := func(down int) []any {
		var out []any
		for i := 0; i < 7; i++ {
			out = append(out, day(i, 1440-down, down))
		}
		return out
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"cluster": map[string]any{"name": "Cluster Infrastructure", "description": "Talos control plane and nodes", "currentStatus": "DOWN", "uptime": "71.2", "monitorType": "GROUP", "avgLatency": "", "uptimeData": days(400)},
		"dns":     map[string]any{"name": "DNS", "description": "", "currentStatus": "UP", "uptime": "100", "monitorType": "DNS", "avgLatency": "12 ms", "uptimeData": days(0)},
		"photos":  map[string]any{"name": "Photos", "description": "Immich", "currentStatus": "DEGRADED", "uptime": "99.1", "monitorType": "API", "avgLatency": "340 ms", "uptimeData": days(12)},
	}, "missingTags": []string{}})
}

func (f *fakeLab) kenerNotes(w http.ResponseWriter, _ *http.Request) {
	ts := func(min int) int64 { return f.clock.Add(-time.Duration(min) * time.Minute).Unix() }
	end := ts(600)
	writeJSON(w, http.StatusOK, map[string]any{"notifications": []map[string]any{
		{"eventURL": "/incidents/40075", "eventTitle": "EnvoyProxyHighLatencyP99: p99 latency above 5s", "eventType": "incident", "eventStartDateTime": ts(12), "eventEndDateTime": nil, "eventStatus": "INVESTIGATING"},
		{"eventURL": "/incidents/912", "eventTitle": "CephPGImbalance: PGs are not balanced across OSDs", "eventType": "incident", "eventStartDateTime": ts(3000), "eventEndDateTime": nil, "eventStatus": "IDENTIFIED"},
		{"eventURL": "/incidents/880", "eventTitle": "TargetDown: node-exporter", "eventType": "incident", "eventStartDateTime": ts(700), "eventEndDateTime": end, "eventStatus": "RESOLVED"},
		{"eventURL": "/maintenances/12", "eventTitle": "Talos 1.12 upgrade", "eventType": "maintenance", "eventStartDateTime": ts(-1440), "eventEndDateTime": ts(-1560), "eventStatus": "SCHEDULED"},
	}})
}

func (f *fakeLab) kenerIncident(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "/__data.json") {
		http.NotFound(w, r)
		return
	}
	page := []any{
		map[string]any{"incident": 1, "comments": 11, "affectedMonitors": 15},
		map[string]any{"id": 2, "title": 3, "start_date_time": 4, "end_date_time": 5, "status": 6, "state": 7, "incident_type": 8},
		40075, "EnvoyProxyHighLatencyP99: p99 latency above 5s", f.clock.Add(-12 * time.Minute).Unix(), -1, "OPEN", "INVESTIGATING", "INCIDENT",
		nil, nil,
		[]any{12},
		map[string]any{"comment": 13, "state": 7, "commented_at": 14},
		"Public gateway pods restarted, watching latency.", f.clock.Add(-5 * time.Minute).Unix(),
		[]any{16},
		map[string]any{"monitor_tag": 17, "monitor_name": 18, "monitor_impact": 19},
		"cluster", "Cluster Infrastructure", "DEGRADED",
	}
	writeJSON(w, http.StatusOK, map[string]any{"type": "data", "nodes": []any{nil, map[string]any{"type": "data", "data": page}}})
}

// ---- Kubernetes API

func (f *fakeLab) argo(w http.ResponseWriter, r *http.Request) {
	if !bearer(r, "kube-demo") {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"kind": "Status", "message": "Unauthorized"})
		return
	}
	app := func(name, ns, sync, health, msg string, res []map[string]any) map[string]any {
		return map[string]any{
			"metadata": map[string]any{"name": name, "namespace": "argo-system"},
			"spec": map[string]any{"project": "default",
				"source":      map[string]any{"repoURL": "https://github.com/example/lab", "path": "gitops/" + name, "targetRevision": "master"},
				"destination": map[string]any{"name": "in-cluster", "namespace": ns},
				"syncPolicy":  map[string]any{"automated": map[string]any{"prune": true, "selfHeal": true}}},
			"status": map[string]any{
				"sync":           map[string]any{"status": sync, "revision": "0305f02d550a99742a1fc4010cd8e61cc32f5e80"},
				"health":         map[string]any{"status": health, "message": msg},
				"reconciledAt":   f.at(3),
				"operationState": map[string]any{"phase": "Succeeded", "message": "successfully synced", "finishedAt": f.at(30)},
				"resources":      res,
			},
		}
	}
	ok := func(kind, name string) map[string]any {
		return map[string]any{"kind": kind, "name": name, "namespace": "media", "status": "Synced", "health": map[string]any{"status": "Healthy"}}
	}
	items := []map[string]any{
		app("alerting", "alerting", "Synced", "Healthy", "", []map[string]any{ok("Deployment", "ntfy"), ok("Deployment", "goalert")}),
		app("media", "media", "OutOfSync", "Degraded", "Deployment media/jellyfin has 0/1 ready", []map[string]any{
			ok("Service", "jellyfin"),
			{"kind": "Deployment", "group": "apps", "name": "jellyfin", "namespace": "media", "status": "OutOfSync", "health": map[string]any{"status": "Degraded", "message": "Deployment exceeded its progress deadline"}},
			{"kind": "ConfigMap", "name": "jellyfin-config", "namespace": "media", "status": "OutOfSync"},
		}),
		app("immich", "immich", "OutOfSync", "Healthy", "", []map[string]any{ok("Deployment", "immich-server")}),
		app("argocd", "argo-system", "Synced", "Healthy", "", nil),
	}
	failedApp := app("n8n", "n8n", "Synced", "Progressing", "", nil)
	failedApp["status"].(map[string]any)["operationState"] = map[string]any{"phase": "Failed", "message": "one or more objects failed to apply: admission webhook denied", "finishedAt": f.at(15)}
	failedApp["status"].(map[string]any)["conditions"] = []map[string]any{{"type": "SyncError", "message": "Failed sync attempt: admission webhook denied"}}
	items = append(items, failedApp)
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (f *fakeLab) forecastle(w http.ResponseWriter, r *http.Request) {
	if !bearer(r, "kube-demo") {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"kind": "Status", "message": "Unauthorized"})
		return
	}
	app := func(name, group, path, desc, nets string) map[string]any {
		return map[string]any{"name": name, "group": group, "url": f.URL + "/svc/" + path, "networkRestricted": nets != "local / vpn / public",
			"discoverySource": "HTTPRoute", "properties": map[string]string{"Description": desc, "Networks": nets}}
	}
	writeJSON(w, http.StatusOK, []map[string]any{
		app("argocd", "platform", "ok", "GitOps deployments", "local / vpn"),
		app("oncall", "observability", "lan-only", "On-call schedules and escalations", "local / vpn"),
		app("ntfy", "observability", "ok", "Push notifications", "local / vpn / public"),
		app("status", "observability", "ok", "Public status page", "local / vpn / public"),
		app("jellyfin", "media", "broken", "Media server", "local / vpn"),
		app("immich", "photos", "ok", "Photo library", "local / vpn / public"),
	})
}

// briefing gives the demo a key and a canned model, unless LAB_DEMO_NOKEY
// is set: the first incident ties the ArgoCD and Kener problems together,
// the second holds the GoAlert alerts.
func (f *fakeLab) briefing(l *lab, home string) {
	l.brief.dir = filepath.Join(home, "brief")
	l.brief.now = f.now
	l.brief.free = func(string) (uint64, error) { return 4 << 30, nil }
	if os.Getenv("LAB_DEMO_NOKEY") != "" {
		l.brief.keyFile = filepath.Join(home, "no-key")
		return
	}
	l.brief.keyFile = filepath.Join(home, "anthropic-key")
	_ = os.WriteFile(l.brief.keyFile, []byte("demo"), 0o600)
	l.brief.call = func(_ context.Context, _, _, prompt string) (string, int, int, error) {
		var infra, alerts []string
		for _, line := range strings.Split(prompt, "\n") {
			id, rest, ok := strings.Cut(line, " | ")
			if !ok {
				continue
			}
			if strings.HasPrefix(rest, "goalert") {
				alerts = append(alerts, id)
			} else {
				infra = append(infra, id)
			}
		}
		var incidents []map[string]any
		if len(infra) > 0 {
			incidents = append(incidents, map[string]any{"title": "Média dégradé après un sync raté", "signals": infra, "cause": "déploiement media/jellyfin sans réplique prête (probable)", "open": infra[0]})
		}
		if len(alerts) > 0 {
			incidents = append(incidents, map[string]any{"title": "Alertes Ceph non traitées", "signals": alerts, "cause": "OSD tombé, escalade en cours", "open": alerts[0]})
		}
		data, _ := json.Marshal(map[string]any{"incidents": incidents})
		return string(data), 800, 150, nil
	}
}
