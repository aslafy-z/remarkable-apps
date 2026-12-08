package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeAnthropic plays the Messages API. It records the requests and
// answers with status, or with a summary when status is 200.
func fakeAnthropic(t *testing.T, status int) (*httptest.Server, *atomic.Int32, *[]map[string]any) {
	t.Helper()
	var calls atomic.Int32
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		key := r.Header.Get("X-Api-Key")
		if key == "" {
			key = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		if r.URL.Path != "/v1/messages" || key != "test-key" {
			w.WriteHeader(404)
			return
		}
		var body map[string]any
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &body)
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		if status != 200 {
			w.WriteHeader(status)
			io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"no"}}`)
			return
		}
		io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5",
			"content":[{"type":"text","text":"Paris est la capitale.\nPoints clés :\n• 2 millions d'habitants"}],
			"stop_reason":"end_turn","usage":{"input_tokens":1200,"output_tokens":80}}`)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls, &bodies
}

func summaryApp(t *testing.T, apiURL string, withKey bool) (*app, *[]any) {
	t.Helper()
	a, _ := testAppNoSocket(t)
	keyFile := filepath.Join(t.TempDir(), "key")
	if withKey {
		os.WriteFile(keyFile, []byte("test-key\n"), 0o600)
	}
	a.summaries.keyFile = keyFile
	a.summaries.baseURL = apiURL
	var events []any
	a.emit = func(v any) error {
		events = append(events, v)
		return nil
	}
	return a, &events
}

// testAppNoSocket returns an app over the sample archive, without socket.
func testAppNoSocket(t *testing.T) (*app, string) {
	t.Helper()
	dir := t.TempDir()
	data, _ := os.ReadFile(sampleZimPath(t))
	os.MkdirAll(filepath.Join(dir, "zim"), 0o755)
	os.WriteFile(filepath.Join(dir, "zim", "exemple.zim"), data, 0o644)
	a := newApp(filepath.Join(dir, "zim"), filepath.Join(dir, "cache"), filepath.Join(dir, "state"), filepath.Join(dir, "img"))
	a.lib.scan()
	return a, dir
}

func lastSummary(t *testing.T, events *[]any) summaryEvent {
	t.Helper()
	if len(*events) == 0 {
		t.Fatal("no event")
	}
	ev, ok := (*events)[len(*events)-1].(summaryEvent)
	if !ok {
		t.Fatalf("not a summary: %#v", (*events)[len(*events)-1])
	}
	return ev
}

func TestSummaryIsMadeThenServedFromDisk(t *testing.T) {
	srv, calls, bodies := fakeAnthropic(t, 200)
	a, events := summaryApp(t, srv.URL, true)
	r := request{Op: "summary", Req: 3, Book: "exemple", Path: "C/Paris"}
	if err := a.run(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	ev := lastSummary(t, events)
	if ev.Error != "" || !strings.Contains(ev.Text, "capitale") || ev.Cached || ev.Req != 3 {
		t.Fatalf("%+v", ev)
	}
	if ev.Left != dailyTokenBudget-1280 {
		t.Errorf("left %d", ev.Left)
	}
	body := (*bodies)[0]
	if body["model"] != "claude-haiku-5-5" {
		t.Errorf("model %v", body["model"])
	}
	msg, _ := json.Marshal(body["messages"])
	if !strings.Contains(string(msg), "Capitale") {
		t.Errorf("article text not sent: %s", msg)
	}

	// Offline later: the stored summary comes back without a call.
	a.summaries.baseURL = "http://127.0.0.1:1"
	if err := a.run(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	ev = lastSummary(t, events)
	if !ev.Cached || !strings.Contains(ev.Text, "capitale") || calls.Load() != 1 {
		t.Errorf("cached: %+v, calls %d", ev, calls.Load())
	}
}

func TestSummaryWithoutKeyOrNetwork(t *testing.T) {
	srv, calls, _ := fakeAnthropic(t, 200)
	a, events := summaryApp(t, srv.URL, false)
	a.run(t.Context(), request{Op: "summary", Book: "exemple", Path: "C/Paris"})
	if ev := lastSummary(t, events); !strings.Contains(ev.Error, "Pas de clé") || calls.Load() != 0 {
		t.Errorf("no key: %+v", ev)
	}

	a, events = summaryApp(t, "http://127.0.0.1:1", true)
	start := time.Now()
	a.run(t.Context(), request{Op: "summary", Book: "exemple", Path: "C/Paris"})
	if ev := lastSummary(t, events); !strings.Contains(ev.Error, "Hors ligne") {
		t.Errorf("offline: %+v", ev)
	}
	if time.Since(start) > 6*time.Second {
		t.Errorf("offline answer took %v", time.Since(start))
	}
}

func TestSummaryBudgetAndRefusedKey(t *testing.T) {
	srv, calls, _ := fakeAnthropic(t, 200)
	a, events := summaryApp(t, srv.URL, true)
	a.summaries.addTokens(dailyTokenBudget)
	a.run(t.Context(), request{Op: "summary", Book: "exemple", Path: "C/Paris"})
	if ev := lastSummary(t, events); !strings.Contains(ev.Error, "Budget du jour") || calls.Load() != 0 || ev.Left != 0 {
		t.Errorf("budget: %+v", ev)
	}
	// A new day resets it.
	a.summaries.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if used := a.summaries.usedToday(); used != 0 {
		t.Errorf("next day %d", used)
	}

	srv401, _, _ := fakeAnthropic(t, 401)
	a, events = summaryApp(t, srv401.URL, true)
	a.run(t.Context(), request{Op: "summary", Book: "exemple", Path: "C/Paris"})
	if ev := lastSummary(t, events); !strings.Contains(ev.Error, "refusée") {
		t.Errorf("401: %+v", ev)
	}
}

func TestArticleTextIsTrimmed(t *testing.T) {
	var blocks []block
	for range 2000 {
		blocks = append(blocks, block{Kind: kindParagraph, Text: "Une phrase &amp; <b>du gras</b> pour remplir."})
	}
	blocks = append(blocks, block{Kind: kindImage, Text: "alt"})
	text := articleText("Titre", blocks)
	if len(text) > summaryInputChars || !strings.HasPrefix(text, "Titre") || strings.Contains(text, "<b>") || !strings.Contains(text, "& du gras") {
		t.Errorf("%d bytes: %q", len(text), text[:80])
	}
}

func TestSummaryCacheIsBounded(t *testing.T) {
	dir := t.TempDir()
	for i := range 30 {
		p := filepath.Join(dir, itoa(i))
		os.WriteFile(p, make([]byte, 1000), 0o644)
		os.Chtimes(p, time.Now(), time.Now().Add(time.Duration(i)*time.Second))
	}
	pruneDir(dir, 10_000)
	entries, _ := os.ReadDir(dir)
	if len(entries) != 10 {
		t.Fatalf("%d files kept", len(entries))
	}
	if _, err := os.Stat(filepath.Join(dir, "29")); err != nil {
		t.Error("newest file dropped")
	}
}
