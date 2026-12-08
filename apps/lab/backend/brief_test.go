package main

// Shared with remarkable-lab/backend/brief_test.go: keep both identical.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRedactRemovesSecrets(t *testing.T) {
	cases := []struct{ in, want string }{
		{"connecting with password=hunter2 to db", "connecting with password=… to db"},
		{`{"api_key": "abc123def"}`, `{"api_key": …}`},
		{"DB_TOKEN=s3cr3t-value next", "DB_TOKEN=… next"},
		{"Authorization: Bearer abcdefghijklmnop", "Authorization: …"},
		{"curl -H 'X' bearer abcdefghijklmnop", "curl -H 'X' bearer …"},
		{"fetch https://admin:pa55@git.lab/repo.git failed", "fetch https://…@git.lab/repo.git failed"},
		{"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0In0.c2lnbmF0dXJl ok", "jwt … ok"}, // gitleaks:allow (redaction test fixture)
		{"key sk-ant-api03-AbCdEf_123 leaked", "key … leaked"},
		{"gh ghp_abcdefghijklmnopqrstuvwxyz0123 here", "gh … here"},
		{"aws AKIAIOSFODNN7EXAMPLE id", "aws … id"},
		{"-----BEGIN PRIVATE KEY-----\nMIIEv\n-----END PRIVATE KEY----- tail", "[clé] tail"},
		{"digest sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", "digest sha256:…"},
		{"cookie: session=abc; path=/", "cookie: …; path=/"},
		{"tskey-auth-kABCDEF1234-xyz used", "… used"},
		{"dial postgres://app:ab/cd@db:5432 failed", "dial postgres://…@db:5432 failed"},
		{"GET https://:pw@host/x", "GET https://…@host/x"},
		{"redis://u:p@ss@h down", "redis://…@h down"},
		{"run --password hunter2 now", "run --password … now"},
		{"DB_PASS=hunter2 x", "DB_PASS=… x"},
		{"password => 'x y'", "password => …"},
		{`{"token":"ab\"cd"} tail`, `{"token":…} tail`},
		{"key AIzaSyEXAMPLEKEYEXAMPLEKEYEXAMPLEKEY000 end", "key … end"}, // gitleaks:allow (redaction test fixture)
	}
	for _, c := range cases {
		if got := redact(c.in, 0); got != c.want {
			t.Errorf("redact(%q)\n got  %q\n want %q", c.in, got, c.want)
		}
	}
}

func TestRedactKeepsOrdinaryLines(t *testing.T) {
	for _, s := range []string{
		"Volume non attaché (pvc-5b39a78c-78e6-43ef-8f1e-0280f6e2da22) : context deadline exceeded",
		"0/6 nœuds : 1 taint non tolérée (node.kubernetes.io/unreachable)",
		"OOMKilled 3×, dernier à 10:12, limite 256Mi",
		"Degraded : CephCluster rook-ceph/rook-ceph : HEALTH_WARN 5 osds down",
		"author of the secret garden",
		"exec /usr/local/bin/docker_entrypoint_script_long failed",
		"env KUBERNETES_SERVICE_PORT_HTTPS_LONG_NAME missing",
		"test passed: 3 of 4",
	} {
		if got := redact(s, 0); got != s {
			t.Errorf("redact changed %q into %q", s, got)
		}
	}
}

func TestRedactFoldsAndClips(t *testing.T) {
	if got := redact("line one\n  line two\tthree", 0); got != "line one line two three" {
		t.Errorf("got %q", got)
	}
	if got := redact(strings.Repeat("é", 50), 10); got != strings.Repeat("é", 9)+"…" {
		t.Errorf("got %q", got)
	}
}

// testBriefer returns a briefer on a temp directory with a key and a fake
// model; calls counts the requests and prompts keeps what was sent.
type fakeModel struct {
	mu      sync.Mutex
	calls   int
	prompts []string
	answer  string
	in, out int
}

func (f *fakeModel) call(_ context.Context, key, system, prompt string) (string, int, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.prompts = append(f.prompts, prompt)
	return f.answer, f.in, f.out, nil
}

func (f *fakeModel) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func newTestBriefer(t *testing.T, app, dir string, clock *time.Time, model *fakeModel) (*briefer, chan BriefView) {
	t.Helper()
	keyFile := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(keyFile, []byte("sk-ant-test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan BriefView, 4)
	b := newBriefer(app, nil, time.UTC, func(v BriefView) { done <- v })
	b.dir, b.keyFile = dir, keyFile
	b.now = func() time.Time { return *clock }
	b.call = model.call
	b.free = func(string) (uint64, error) { return 4 << 30, nil }
	return b, done
}

func sampleSignals() []Signal {
	t0 := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	return []Signal{
		{Source: "kube", Kind: "Node", Name: "lyra", Reason: "NotReady", Diag: "NotReady depuis 2 h", Since: t0, Rank: 0, Ref: "k8s|||nodes|Node|0||lyra"},
		{Source: "kube", Kind: "Pod", NS: "rook-ceph", Name: "osd-1", Reason: "Pending", Diag: "Pending : 0/6 nœuds", Since: t0.Add(5 * time.Minute), Rank: 3},
		{Source: "kube", Kind: "Pod", NS: "rook-ceph", Name: "osd-2", Reason: "Pending", Diag: "Pending : 0/6 nœuds", Since: t0.Add(6 * time.Minute), Rank: 3},
	}
}

const sampleAnswer = `Voici : {"incidents":[{"title":"Nœud lyra tombé","signals":["S1","S2","S3","S99"],"cause":"lyra injoignable, OSD sans place (probable)","open":"S1"},{"title":"fantôme","signals":["S42"],"cause":"x","open":"S42"}]}`

func waitBrief(t *testing.T, done chan BriefView) BriefView {
	t.Helper()
	select {
	case v := <-done:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("no briefing")
	}
	return BriefView{}
}

func TestBriefIsOffWithoutAKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "brief")
	b := newBriefer("kube", nil, time.UTC, nil)
	b.dir, b.keyFile = dir, filepath.Join(t.TempDir(), "missing")
	b.call = func(context.Context, string, string, string) (string, int, int, error) {
		t.Fatal("called the model without a key")
		return "", 0, 0, nil
	}
	if v := b.update(sampleSignals()); v.State != "off" {
		t.Errorf("state = %q", v.State)
	}
	if v := b.latest("hors ligne"); v.State != "off" {
		t.Errorf("latest state = %q", v.State)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("wrote %s without a key", dir)
	}
}

func TestBriefIsGeneratedOncePerSetOfProblems(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	model := &fakeModel{answer: sampleAnswer, in: 900, out: 120}
	b, done := newTestBriefer(t, "kube", dir, &clock, model)

	v := b.update(sampleSignals())
	if v.State != "pending" {
		t.Fatalf("first state = %q", v.State)
	}
	got := waitBrief(t, done)
	if len(got.Incidents) != 1 {
		t.Fatalf("incidents = %+v", got.Incidents)
	}
	inc := got.Incidents[0]
	if inc.Title != "Nœud lyra tombé" || inc.Open == nil || inc.Open.Name != "lyra" || inc.Open.App != "kube" {
		t.Errorf("incident = %+v", inc)
	}
	wantSteps := []string{"Node lyra : NotReady depuis 2 h", "2 Pod Pending (osd-1…), depuis 08:05"}
	if strings.Join(inc.Steps, "|") != strings.Join(wantSteps, "|") {
		t.Errorf("steps = %q", inc.Steps)
	}

	// Same set, other order and other counts in the lines: no new call.
	clock = clock.Add(10 * time.Minute)
	again := sampleSignals()
	again[0], again[2] = again[2], again[0]
	again[1].Diag = "Pending : 0/7 nœuds"
	v = b.update(again)
	if v.State != "ready" || len(v.Incidents) != 1 || model.count() != 1 {
		t.Errorf("state = %q, calls = %d", v.State, model.count())
	}
	if !strings.Contains(v.Budget, "1 appel") || !strings.Contains(v.Budget, "1 020") {
		t.Errorf("budget = %q", v.Budget)
	}
}

func TestBriefWaitsForTheMinimumGap(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	model := &fakeModel{answer: sampleAnswer}
	b, done := newTestBriefer(t, "kube", dir, &clock, model)
	b.update(sampleSignals())
	waitBrief(t, done)

	clock = clock.Add(time.Minute)
	changed := append(sampleSignals(), Signal{Source: "kube", Kind: "Pod", NS: "a", Name: "b", Reason: "Error"})
	v := b.update(changed)
	if v.State != "stale" || model.count() != 1 || len(v.Incidents) != 1 {
		t.Errorf("state = %q, calls = %d, incidents = %d", v.State, model.count(), len(v.Incidents))
	}
	clock = clock.Add(briefMinGap)
	if v := b.update(changed); v.State != "pending" {
		t.Errorf("after the gap state = %q", v.State)
	}
	waitBrief(t, done)
	if model.count() != 2 {
		t.Errorf("calls = %d", model.count())
	}
}

func TestBriefStopsAtTheDailyBudget(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	model := &fakeModel{answer: sampleAnswer}
	b, _ := newTestBriefer(t, "kube", dir, &clock, model)
	u := briefUsage{Day: "2026-12-04", Input: briefDailyInput - 10, Calls: 30}
	data, _ := json.Marshal(u)
	os.WriteFile(filepath.Join(dir, "usage.json"), data, 0o600)
	v := b.update(sampleSignals())
	if v.State != "budget" || model.count() != 0 {
		t.Errorf("state = %q, calls = %d", v.State, model.count())
	}
	// A new day resets it.
	clock = clock.Add(24 * time.Hour)
	if v := b.update(sampleSignals()); v.State != "pending" {
		t.Errorf("next day state = %q", v.State)
	}
}

func TestBriefNeedsFreeSpace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "brief")
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	model := &fakeModel{answer: sampleAnswer}
	b, _ := newTestBriefer(t, "kube", dir, &clock, model)
	b.free = func(string) (uint64, error) { return 1 << 30, nil }
	v := b.update(sampleSignals())
	if v.State != "error" || model.count() != 0 {
		t.Errorf("state = %q, calls = %d", v.State, model.count())
	}
	if entries, _ := os.ReadDir(dir); len(entries) > 1 {
		t.Errorf("wrote %d files with too little space", len(entries))
	}
}

func TestBriefMergesTheOtherAppAndDropsStaleSignals(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	model := &fakeModel{answer: sampleAnswer}
	lab, _ := newTestBriefer(t, "lab", dir, &clock, model)
	kube, _ := newTestBriefer(t, "kube", dir, &clock, model)
	argo := Signal{Source: "argocd", Kind: "Application", Name: "rook-ceph-cluster", Reason: "degraded", Ref: "argocd|argo-system/rook-ceph-cluster"}
	lab.gather([]Signal{argo}, clock)

	all, h1 := kube.gather(sampleSignals(), clock)
	fromLab := 0
	for _, s := range all {
		if s.App == "lab" && s.Source == "argocd" {
			fromLab++
		}
	}
	if len(all) != 4 || fromLab != 1 {
		t.Errorf("merged = %+v", all)
	}
	clock = clock.Add(briefPeerMaxAge + time.Minute)
	all, h2 := kube.gather(sampleSignals(), clock)
	if len(all) != 3 || h1 == h2 {
		t.Errorf("stale peer kept: %d signals, hashes %s %s", len(all), h1, h2)
	}
}

func TestBriefSingleProblemNeedsNoModel(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	model := &fakeModel{answer: sampleAnswer}
	b, _ := newTestBriefer(t, "kube", dir, &clock, model)
	v := b.update(sampleSignals()[:1])
	if v.State != "single" || model.count() != 0 || len(v.Incidents) != 1 || v.Incidents[0].Cause != "NotReady depuis 2 h" {
		t.Errorf("view = %+v, calls = %d", v, model.count())
	}
	// The signal stays for the grace period, then the set is clear.
	if v := b.update(nil); v.State != "single" {
		t.Errorf("within the grace state = %q", v.State)
	}
	clock = clock.Add(briefGrace + time.Minute)
	if v := b.update(nil); v.State != "clear" {
		t.Errorf("empty state = %q", v.State)
	}
	if v := b.latest("hors ligne"); v.State != "stale" || len(v.Incidents) != 0 {
		t.Errorf("offline view after clear = %+v", v)
	}
}

func TestBriefPromptCarriesOnlyRedactedFacts(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	model := &fakeModel{answer: sampleAnswer}
	b, done := newTestBriefer(t, "kube", dir, &clock, model)
	signals := sampleSignals()
	signals[1].Diag = "CrashLoopBackOff, dernière ligne de log : login with token=abcd1234efgh and " + strings.Repeat("x", 300) // gitleaks:allow (redaction test fixture)
	signals[2].Name = "web-https://u:p@host"
	b.update(signals)
	waitBrief(t, done)
	prompt := model.prompts[0]
	for _, secret := range []string{"abcd1234efgh", "u:p@", strings.Repeat("x", 200)} {
		if strings.Contains(prompt, secret) {
			t.Errorf("prompt carries %q:\n%s", secret, prompt)
		}
	}
	// The signals file the other app reads is redacted too.
	data, _ := os.ReadFile(filepath.Join(dir, "signals-kube.json"))
	if strings.Contains(string(data), "abcd1234efgh") {
		t.Errorf("signals file carries the token")
	}
	for _, line := range strings.Split(strings.TrimSpace(prompt), "\n") {
		if n := len([]rune(line)); n > 400 {
			t.Errorf("prompt line of %d runes", n)
		}
	}
}

func TestBriefShowsTheLastOneOffline(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	model := &fakeModel{answer: sampleAnswer}
	b, done := newTestBriefer(t, "kube", dir, &clock, model)
	b.update(sampleSignals())
	waitBrief(t, done)
	v := b.latest("hors ligne")
	if v.State != "stale" || v.Note != "hors ligne" || len(v.Incidents) != 1 || v.Time != "09:00" {
		t.Errorf("latest = %+v", v)
	}
}

func TestParseBriefIgnoresUnknownSignalsAndKeepsThree(t *testing.T) {
	all := sampleSignals()
	text := `{"incidents":[
		{"title":"a","signals":["S1"],"cause":"c","open":"S7"},
		{"title":"b","signals":["S2"],"cause":"run kubectl delete pod osd-1","open":"S2"},
		{"title":"c","signals":["S3"]},
		{"title":"d","signals":["S1"]}]}`
	got := parseBrief(text, all, time.UTC, time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC))
	if len(got) != 3 {
		t.Fatalf("got %d incidents", len(got))
	}
	if got[0].Open.Name != "lyra" {
		t.Errorf("unknown open id should fall back to the first signal: %+v", got[0].Open)
	}
	if parseBrief("pas de JSON", all, time.UTC, time.Now()) != nil {
		t.Error("parsed garbage")
	}
}

func TestBriefDoesNotRetryAFailedSetAtOnce(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	calls := 0
	model := &fakeModel{}
	b, _ := newTestBriefer(t, "kube", dir, &clock, model)
	b.call = func(context.Context, string, string, string) (string, int, int, error) {
		calls++
		return "", 0, 0, errors.New("API Claude : HTTP 401")
	}
	b.update(sampleSignals())
	waitUntil(t, func() bool { return calls == 1 && b.usage(clock).FailedHash != "" })
	clock = clock.Add(briefMinGap + time.Minute)
	if v := b.update(sampleSignals()); v.State != "error" || calls != 1 {
		t.Errorf("state = %q, calls = %d", v.State, calls)
	}
	u := b.usage(clock)
	if u.Input != 0 || u.Output != 0 || u.Calls != 1 {
		t.Errorf("a failed call left %+v", u)
	}
	clock = clock.Add(briefRetry)
	if v := b.update(sampleSignals()); v.State != "pending" {
		t.Errorf("after the retry delay state = %q", v.State)
	}
}

func TestBriefCountsTokensBeforeTheCall(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	release := make(chan struct{})
	model := &fakeModel{}
	b, done := newTestBriefer(t, "kube", dir, &clock, model)
	b.call = func(context.Context, string, string, string) (string, int, int, error) {
		<-release
		return sampleAnswer, 10, 10, nil
	}
	b.update(sampleSignals())
	u := b.usage(clock)
	if u.Output != briefMaxTokens || u.Input == 0 {
		t.Errorf("reserved %+v", u)
	}
	close(release)
	waitBrief(t, done)
	if u := b.usage(clock); u.Input != 10 || u.Output != 10 {
		t.Errorf("settled %+v", u)
	}
}

func TestBriefStripsMarkupFromTheAnswer(t *testing.T) {
	text := `{"incidents":[{"title":"<img src=\"https://x/?d=1\">Nœud","signals":["S1"],"cause":"<b>x</b>","open":"S1"}]}`
	got := parseBrief(text, sampleSignals(), time.UTC, time.Now())
	if len(got) != 1 || strings.ContainsAny(got[0].Title+got[0].Cause, "<>") {
		t.Errorf("got %+v", got)
	}
}

func TestBriefIgnoresTimesInTheFuture(t *testing.T) {
	dir := t.TempDir()
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	model := &fakeModel{answer: sampleAnswer}
	b, done := newTestBriefer(t, "kube", dir, &clock, model)
	u := briefUsage{Day: "2026-12-04", LastCall: clock.Add(5 * time.Hour)}
	data, _ := json.Marshal(u)
	os.WriteFile(filepath.Join(dir, "usage.json"), data, 0o600)
	if v := b.update(sampleSignals()); v.State != "pending" {
		t.Errorf("state = %q", v.State)
	}
	waitBrief(t, done)
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
