package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newTestLab returns a lab paired with a fresh fake of every service.
func newTestLab(t *testing.T) (*lab, *fakeLab) {
	t.Helper()
	f := startFake()
	t.Cleanup(f.Close)
	l := newLab(f.store(t.TempDir()))
	l.now = f.now
	// No key: the briefing is off unless a test turns it on.
	l.brief.dir = filepath.Join(t.TempDir(), "brief")
	l.brief.keyFile = filepath.Join(t.TempDir(), "no-key")
	t.Cleanup(l.ntfy.stop)
	return l, f
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func titles(rows []Row) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Title)
	}
	return out
}

func TestDevalue(t *testing.T) {
	flat := []any{
		map[string]any{"a": float64(1), "list": float64(2), "when": float64(5), "missing": float64(-1)},
		"x",
		[]any{float64(3), float64(4)},
		"p", float64(7),
		[]any{"Date", "2026-12-01T18:28:40.660Z"},
	}
	got := devalue(flat).(map[string]any)
	if got["a"] != "x" || got["when"] != "2026-12-01T18:28:40.660Z" || got["missing"] != nil {
		t.Fatalf("decoded %v", got)
	}
	list := got["list"].([]any)
	if len(list) != 2 || list[0] != "p" || list[1] != float64(7) {
		t.Fatalf("list %v", list)
	}
}

func TestKener(t *testing.T) {
	l, _ := newTestLab(t)
	ctx := context.Background()

	v := l.view(ctx, "status", "monitors", nil)
	if v.Error != "" || strings.Join(titles(v.Rows), ",") != "Cluster Infrastructure,DNS,Photos" {
		t.Fatalf("monitors: %q %v", v.Error, titles(v.Rows))
	}
	if v.Open != -1 {
		t.Fatalf("a list must not open a row by itself (open=%d)", v.Open)
	}
	if v.Rows[0].Chip != "down" || v.Rows[0].Right != "71.2 %" || v.Note != "Partial System Outage" {
		t.Fatalf("first monitor %+v, note %q", v.Rows[0], v.Note)
	}
	if n := len(v.Rows[0].Detail.Fields); n != 1+3+7 || v.Rows[0].Detail.Fields[0][0] != "Cause" {
		t.Fatalf("monitor detail has %d fields, want the cause, 3 and 7 days", n)
	}
	if v.Rows[0].Diag != "En panne, sur les dernières 24 h 6 h en panne" || v.Rows[1].Diag != "" {
		t.Fatalf("diag of a down monitor %q, of an up one %q", v.Rows[0].Diag, v.Rows[1].Diag)
	}

	v = l.view(ctx, "status", "incidents", nil)
	if len(v.Rows) != 3 || v.Rows[0].Chip != "investigating" || !strings.Contains(v.Note, "2 open") {
		t.Fatalf("incidents: %v note %q", titles(v.Rows), v.Note)
	}
	if v.Rows[0].Detail.More == nil || v.Rows[0].Detail.More.ID != "40075" {
		t.Fatalf("incident more: %+v", v.Rows[0].Detail.More)
	}
	more, err := l.more(ctx, *v.Rows[0].Detail.More)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.ReplaceAll(strings.Trim(strings.Join(flatten(more), "|"), "|"), "  ·  ", " ")
	for _, want := range []string{"INVESTIGATING OPEN", "Cluster Infrastructure degraded", "Public gateway pods restarted"} {
		if !strings.Contains(joined, want) {
			t.Errorf("incident detail %q lacks %q", joined, want)
		}
	}

	v = l.view(ctx, "status", "maintenance", nil)
	if len(v.Rows) != 1 || v.Rows[0].Title != "Talos 1.12 upgrade" {
		t.Fatalf("maintenance: %v", titles(v.Rows))
	}
}

func flatten(pairs [][2]string) []string {
	var out []string
	for _, p := range pairs {
		out = append(out, p[0]+" "+p[1])
	}
	return out
}

func TestGoAlertReadAndWrite(t *testing.T) {
	l, f := newTestLab(t)
	ctx := context.Background()

	v := l.view(ctx, "alerts", "open", nil)
	if v.Error != "" || len(v.Rows) != 3 || v.Note != "2 unacked" {
		t.Fatalf("open alerts: %q %v %q", v.Error, titles(v.Rows), v.Note)
	}
	var row Row
	for _, r := range v.Rows {
		if strings.HasPrefix(r.Title, "CephOSDDown") {
			row = r
		}
	}
	if row.Chip != "unacked" || row.Right != "7 min ago" || len(row.Detail.Actions) != 3 {
		t.Fatalf("ceph row %+v", row)
	}
	if a := row.Detail.Actions[1]; a.Do != "close" || !a.Confirm {
		t.Fatalf("close must ask for confirmation: %+v", a)
	}

	more, err := l.more(ctx, *row.Detail.More)
	if err != nil || len(more) != 4 || more[0][0] != "alertmanager" {
		t.Fatalf("alert more: %v %v", more, err)
	}

	if n, err := l.alertUpdate(ctx, []int{418}, "StatusAcknowledged"); err != nil || n != 1 {
		t.Fatalf("ack: %d %v", n, err)
	}
	v = l.view(ctx, "alerts", "unacked", nil)
	if len(v.Rows) != 1 || !strings.HasPrefix(v.Rows[0].Title, "EnvoyProxy") {
		t.Fatalf("after ack, unacked: %v", titles(v.Rows))
	}
	if _, err := l.alertUpdate(ctx, []int{419}, "StatusClosed"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.updates, " "); got != "418=StatusAcknowledged 419=StatusClosed" {
		t.Fatalf("fake GoAlert saw %q", got)
	}
	v = l.view(ctx, "alerts", "closed", nil)
	if len(v.Rows) != 2 {
		t.Fatalf("closed: %v", titles(v.Rows))
	}
	if _, err := l.alertUpdate(ctx, []int{1}, "StatusUnacknowledged"); err == nil {
		t.Fatal("reopening must be refused")
	}
	// The tablet never sends the query text: the key holds it.
	for _, op := range f.queries {
		if op == "" {
			t.Fatal("a request had no operation name")
		}
	}
}

func TestGoAlertOnCall(t *testing.T) {
	l, _ := newTestLab(t)
	ctx := context.Background()
	v := l.view(ctx, "alerts", "oncall", nil)
	if len(v.Rows) != 3 {
		t.Fatalf("schedules: %v", titles(v.Rows))
	}
	if v.Rows[0].Sub != "Alex" || v.Rows[0].Right != "Thu 3 Dec 14:00" || v.Rows[2].Chip != "nobody" {
		t.Fatalf("on call rows: %+v / %+v", v.Rows[0], v.Rows[2])
	}
	shifts := l.view(ctx, "", "", &Drill{Kind: "shifts", ID: "sc1"})
	if len(shifts.Rows) != 3 || shifts.Rows[0].Chip != "now" || shifts.Rows[1].Title != "Camille" {
		t.Fatalf("shifts: %+v", shifts.Rows)
	}
	cards := l.home(ctx)
	if cards[1].Value != "Alex" || len(cards[1].Lines) != 2 {
		t.Fatalf("on-call card %+v", cards[1])
	}
}

func TestGoAlertWrongKey(t *testing.T) {
	l, _ := newTestLab(t)
	_ = l.store.update(func(c *Config) { c.GoAlert.Key = "nope" })
	v := l.view(context.Background(), "alerts", "open", nil)
	if !strings.Contains(v.Error, "refused") {
		t.Fatalf("error %q", v.Error)
	}
	_ = l.store.update(func(c *Config) { c.GoAlert.Key = "" })
	l.invalidate("")
	v = l.view(context.Background(), "alerts", "open", nil)
	if !strings.Contains(v.Error, "Not paired") {
		t.Fatalf("error %q", v.Error)
	}
}

func TestNtfyFeed(t *testing.T) {
	l, f := newTestLab(t)
	l.start()
	waitFor(t, "ntfy live", func() bool { s := l.ntfy.snapshot(); return s.Live && len(s.Messages) == 6 })

	v := l.view(context.Background(), "ntfy", "all", nil)
	if len(v.Rows) != 6 || v.Rows[0].Title != "Immich database dump uploaded (812 MiB)" || v.Note != "live" {
		t.Fatalf("all: %v %q", titles(v.Rows), v.Note)
	}
	urgent := l.view(context.Background(), "ntfy", "urgent", nil)
	if len(urgent.Rows) != 2 || urgent.Rows[1].Chip != "urgent" || urgent.Rows[1].Detail.QR != "https://oncall.home.example/alerts/412" {
		t.Fatalf("urgent: %+v", urgent.Rows)
	}
	topics := l.view(context.Background(), "ntfy", "topics", nil)
	if strings.Join(titles(topics.Rows), ",") != "oncall-alex,alerts,backups" || topics.Rows[0].Right != "2" {
		t.Fatalf("topics: %+v", topics.Rows)
	}
	drill := l.view(context.Background(), "", "", &Drill{Kind: "topic", ID: "backups"})
	if len(drill.Rows) != 2 {
		t.Fatalf("topic drill: %v", titles(drill.Rows))
	}

	user, subs, err := ntfyCheck(context.Background(), l.http, f.URL, fakeNtfyToken)
	if err != nil || user != "alex" || strings.Join(subs, ",") != "oncall-alex,alerts" {
		t.Fatalf("check: %q %v %v", user, subs, err)
	}
	if _, _, err := ntfyCheck(context.Background(), l.http, f.URL, "bad"); err == nil {
		t.Fatal("a bad token must be refused")
	}
	if err := ntfyProbeTopics(context.Background(), l.http, f.URL, fakeNtfyToken, []string{"alerts", "secret"}); err == nil || !strings.Contains(err.Error(), "secret") {
		t.Fatalf("probe: %v", err)
	}
}

func TestNtfyLiveMessage(t *testing.T) {
	// A server that publishes one more message after the replay.
	push := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fl := w.(http.Flusher)
		_, _ = io.WriteString(w, `{"id":"o","event":"open","topic":"t"}`+"\n")
		fl.Flush()
		select {
		case <-push:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, `{"id":"new","time":100,"event":"message","topic":"t","message":"hello","priority":5}`+"\n")
		fl.Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	revs := 0
	feed := newNtfyFeed(srv.Client(), func() { revs++ })
	feed.configure(NtfyConfig{URL: srv.URL, Token: "x", Topics: []string{"t"}})
	defer feed.stop()
	waitFor(t, "live", func() bool { return feed.snapshot().Live })
	close(push)
	waitFor(t, "message", func() bool { return len(feed.snapshot().Messages) == 1 })
	if m := feed.snapshot().Messages[0]; m.Message != "hello" || m.priority() != 5 {
		t.Fatalf("message %+v", m)
	}
}

func TestArgoAndServices(t *testing.T) {
	l, _ := newTestLab(t)
	ctx := context.Background()
	v := l.view(ctx, "argocd", "problems", nil)
	if strings.Join(titles(v.Rows), ",") != "media,n8n,immich" || v.Note != "3 of 5 need a look" {
		t.Fatalf("problems: %v %q", titles(v.Rows), v.Note)
	}
	if v.Rows[1].Chip != "sync failed" || v.Rows[2].Chip != "outofsync" {
		t.Fatalf("chips %q %q", v.Rows[1].Chip, v.Rows[2].Chip)
	}
	all := l.view(ctx, "argocd", "all", nil)
	if len(all.Rows) != 5 {
		t.Fatalf("all: %v", titles(all.Rows))
	}
	res := l.view(ctx, "", "", &Drill{Kind: "resources", ID: "argo-system/media"})
	if len(res.Rows) != 3 || res.Rows[0].Title != "jellyfin" || res.Rows[0].Right != "degraded" || res.Note != "2 of 3 off" {
		t.Fatalf("resources: %+v %q", res.Rows, res.Note)
	}

	s := l.view(ctx, "services", "all", nil)
	if len(s.Rows) != 6 || s.Note != "4 of 6 answer from here" {
		t.Fatalf("services: %v %q", titles(s.Rows), s.Note)
	}
	chips := map[string]string{}
	for _, r := range s.Rows {
		chips[r.Title] = r.Chip
	}
	if s.Rows[1].Right != "lan+vpn+web" {
		t.Fatalf("networks %q", s.Rows[1].Right)
	}
	if chips["oncall"] != "not routed" || chips["jellyfin"] != "HTTP 502" || chips["ntfy"] != "up" {
		t.Fatalf("reach chips %v", chips)
	}
	down := l.view(ctx, "services", "unreachable", nil)
	if len(down.Rows) != 2 {
		t.Fatalf("unreachable: %v", titles(down.Rows))
	}
}

func TestKubeconfigErrors(t *testing.T) {
	if _, err := loadKube(filepath.Join(t.TempDir(), "none")); err != errNoKubeconfig {
		t.Fatalf("missing file: %v", err)
	}
	p := filepath.Join(t.TempDir(), "kc")
	_ = os.WriteFile(p, []byte(`current-context: c
clusters: [{name: k, cluster: {server: "https://x"}}]
contexts: [{name: c, context: {cluster: k, user: u}}]
users: [{name: u, user: {exec: {command: kubelogin}}}]
`), 0o600)
	if _, err := loadKube(p); err == nil || !strings.Contains(err.Error(), "exec") {
		t.Fatalf("exec plugin: %v", err)
	}
}

func TestHomeCards(t *testing.T) {
	l, _ := newTestLab(t)
	l.start()
	waitFor(t, "ntfy", func() bool { return len(l.ntfy.snapshot().Messages) == 6 })
	cards := l.home(context.Background())
	want := []string{"Alerts 3", "On call Alex", "Status page 1/3", "ArgoCD 3", "Notifications 6", "Services 4/6"}
	for i, c := range cards {
		if got := c.Label + " " + c.Value; got != want[i] {
			t.Errorf("card %d: %q, want %q", i, got, want[i])
		}
	}
	if !cards[0].Alarm || cards[3].Lines[0][0] != "media" {
		t.Errorf("alerts alarm %v, argo first line %v", cards[0].Alarm, cards[3].Lines)
	}
}

func TestSetupView(t *testing.T) {
	l, _ := newTestLab(t)
	v := l.view(context.Background(), "setup", "", nil)
	if v.Open != 0 || v.Rows[0].Detail.QR != "pair" || len(v.Rows) != 5 {
		t.Fatalf("setup: %+v", v)
	}
	states := map[string]string{}
	for _, r := range v.Rows[1:] {
		states[r.Title] = r.Chip
	}
	if states["GoAlert"] != "paired" || states["Kener"] != "public" || states["Kubernetes"] != "ok" {
		t.Fatalf("states %v", states)
	}
}

// ---- local HTTP API and pairing

func call(t *testing.T, h http.Handler, method, target, body string, local bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:5555"
	if local {
		req.Header.Set(localHeader, "1")
	}
	if method == http.MethodPost && strings.HasPrefix(target, "/p/") {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestLocalGuard(t *testing.T) {
	l, _ := newTestLab(t)
	h := newServer(l, 0).handler()
	if rec := call(t, h, "GET", "/local/state", "", false); rec.Code != http.StatusForbidden {
		t.Fatalf("no header: %d", rec.Code)
	}
	req := httptest.NewRequest("GET", "/local/state", nil)
	req.RemoteAddr = "198.51.100.20:4444"
	req.Header.Set(localHeader, "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("from the LAN: %d", rec.Code)
	}
}

func TestActionsOverHTTP(t *testing.T) {
	l, f := newTestLab(t)
	h := newServer(l, 0).handler()
	rec := call(t, h, "GET", "/local/view?section=alerts&tab=unacked", "", true)
	var v View
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	if len(v.Rows) != 2 {
		t.Fatalf("view: %s", rec.Body)
	}
	act, _ := json.Marshal(v.Rows[0].Detail.Actions[0])
	rec = call(t, h, "POST", "/local/action", string(act), true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "1 alert updated") {
		t.Fatalf("action: %d %s", rec.Code, rec.Body)
	}
	if len(f.updates) != 1 || !strings.HasSuffix(f.updates[0], "=StatusAcknowledged") {
		t.Fatalf("updates %v", f.updates)
	}
	rec = call(t, h, "GET", "/local/more?kind=alert&id=418", "", true)
	if !strings.Contains(rec.Body.String(), "Escalated to step #1") {
		t.Fatalf("more: %s", rec.Body)
	}
	rec = call(t, h, "GET", "/local/view?drill=resources&id=argo-system/media", "", true)
	if !strings.Contains(rec.Body.String(), "jellyfin-config") {
		t.Fatalf("drill: %s", rec.Body)
	}
	rec = call(t, h, "POST", "/local/action", `{"do":"forget","source":"goalert"}`, true)
	if rec.Code != http.StatusOK || l.store.get().GoAlert.Key != "" {
		t.Fatalf("forget: %d %s", rec.Code, rec.Body)
	}
}

func TestPairing(t *testing.T) {
	f := startFake()
	defer f.Close()
	home := t.TempDir()
	st := openStore(home)
	_ = st.update(func(c *Config) {
		c.Ntfy.URL, c.GoAlert.URL = f.URL, f.URL
	})
	l := newLab(st)
	defer l.ntfy.stop()
	s := newServer(l, 0)
	h := s.handler()
	nonce := s.currentNonce()

	if rec := call(t, h, "GET", "/p/wrong", "", false); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "expired") {
		t.Fatalf("wrong nonce: %d", rec.Code)
	}
	rec := call(t, h, "GET", "/p/"+nonce, "", false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "mutation LabUpdate") {
		t.Fatalf("page: %d", rec.Code)
	}

	form := url.Values{"source": {"goalert"}, "url": {f.URL}, "key": {"bad"}}
	rec = call(t, h, "POST", "/p/"+nonce, form.Encode(), false)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "refused") {
		t.Fatalf("bad key: %d %s", rec.Code, rec.Body)
	}
	form.Set("key", fakeGAKey)
	rec = call(t, h, "POST", "/p/"+nonce, form.Encode(), false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "3 schedules visible") {
		t.Fatalf("good key: %d %s", rec.Code, rec.Body)
	}

	// Topics left empty: the account's subscriptions on this server.
	form = url.Values{"source": {"ntfy"}, "url": {f.URL}, "token": {fakeNtfyToken}, "topics": {""}}
	rec = call(t, h, "POST", "/p/"+nonce, form.Encode(), false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "following oncall-alex, alerts") {
		t.Fatalf("ntfy: %d %s", rec.Code, rec.Body)
	}
	// Changing the topics alone keeps the token.
	form = url.Values{"source": {"ntfy"}, "url": {f.URL}, "token": {""}, "topics": {"backups, alerts, bad topic!"}}
	rec = call(t, h, "POST", "/p/"+nonce, form.Encode(), false)
	if rec.Code != http.StatusOK {
		t.Fatalf("topics: %d %s", rec.Code, rec.Body)
	}
	cfg := openStore(home).get()
	if cfg.Ntfy.Token != fakeNtfyToken || strings.Join(cfg.Ntfy.Topics, ",") != "backups,alerts,bad" || cfg.GoAlert.Key != fakeGAKey {
		t.Fatalf("stored %+v", cfg)
	}
	info, err := os.Stat(filepath.Join(home, "credentials.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("credentials file %v %v", info, err)
	}
	form = url.Values{"source": {"ntfy"}, "url": {f.URL}, "token": {""}, "topics": {"secret"}}
	rec = call(t, h, "POST", "/p/"+nonce, form.Encode(), false)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("forbidden topic: %d", rec.Code)
	}
}

func TestHomeWithoutKeyHasNoBriefing(t *testing.T) {
	l, _ := newTestLab(t)
	h := l.homePage(context.Background())
	if h.Brief.State != "off" || len(h.Targets) != 0 || len(h.Cards) != 6 {
		t.Fatalf("home = %+v", h.Brief)
	}
	if _, err := os.Stat(l.brief.dir); !os.IsNotExist(err) {
		t.Fatalf("briefing files written without a key")
	}
}

func TestHomeBriefingTiesSourcesAndOpensRows(t *testing.T) {
	l, f := newTestLab(t)
	home := t.TempDir()
	f.briefing(l, home)
	ready := make(chan struct{}, 1)
	rev := l.revision()
	// A peer signal from the Kube app: its incident opens nothing here.
	peer := signalFile{At: f.now(), Signals: []Signal{{Source: "kube", Kind: "Node", Name: "lyra", Reason: "NotReady", App: "kube", Ref: "k8s|||nodes|Node|0||lyra"}}}
	data, _ := json.Marshal(peer)
	os.MkdirAll(l.brief.dir, 0o700)
	os.WriteFile(filepath.Join(l.brief.dir, "signals-kube.json"), data, 0o600)
	calls := 0
	model := l.brief.call
	l.brief.call = func(ctx context.Context, key, system, prompt string) (string, int, int, error) {
		calls++
		for _, s := range []string{"goalert", "kener", "argocd", "lyra"} {
			if !strings.Contains(prompt, s) {
				t.Errorf("prompt lacks %s:\n%s", s, prompt)
			}
		}
		defer func() { ready <- struct{}{} }()
		return model(ctx, key, system, prompt)
	}
	h := l.homePage(context.Background())
	if h.Brief.State != "pending" {
		t.Fatalf("state = %q", h.Brief.State)
	}
	<-ready
	waitFor(t, "the revision bump", func() bool { return l.revision() != rev })
	h = l.homePage(context.Background())
	if h.Brief.State != "ready" || calls != 1 || len(h.Brief.Incidents) != 2 {
		t.Fatalf("brief = %+v, calls = %d", h.Brief, calls)
	}
	for i, inc := range h.Brief.Incidents {
		tgt := h.Targets[i]
		switch {
		case inc.Open.App == "kube" && tgt != nil:
			t.Errorf("incident %d opens a Kube object here: %+v", i, tgt)
		case inc.Open.App == "lab" && (tgt == nil || tgt.Focus != inc.Open.Name && !strings.HasSuffix(inc.Open.Name, tgt.Focus)):
			t.Errorf("incident %d target = %+v for %+v", i, tgt, inc.Open)
		}
	}
}
