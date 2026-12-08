package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDraftsPersistEditAndDelete(t *testing.T) {
	h := cachedHarness(t)
	h.run(t, request{Op: "saveDraft", Req: 1, Draft: &draft{Repo: "o/r", Number: 12, Kind: "pr", Title: "Fix it", Action: "comment", Body: "First", CanReview: true, Commit: "abc123"}})
	if ev := h.lastOf("done"); ev["action"] != "draft" {
		t.Fatalf("got %v", ev)
	}
	items := h.lastOf("drafts")["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items %v", items)
	}
	id := items[0].(map[string]any)["id"].(string)
	if items[0].(map[string]any)["login"] != "octo" {
		t.Fatalf("login not kept: %v", items[0])
	}

	// A new store on the same file, as after a UI restart.
	again := &draftStore{path: h.app.drafts.path}
	list, err := again.list()
	if err != nil || len(list) != 1 || list[0].Body != "First" {
		t.Fatalf("reloaded %v %v", list, err)
	}
	if info, _ := os.Stat(h.app.drafts.path); info.Mode().Perm() != 0o600 {
		t.Fatalf("drafts mode %v", info.Mode())
	}

	// The editor changes the text and the verdict, never the target.
	h.run(t, request{Op: "saveDraft", Draft: &draft{ID: id, Repo: "evil/x", Number: 1, Action: "approve", Body: "Second"}})
	dr, _, _ := h.app.drafts.get(id)
	if dr.Body != "Second" || dr.Action != "approve" || dr.Repo != "o/r" || dr.Number != 12 || dr.Commit != "abc123" {
		t.Fatalf("edited %+v", dr)
	}

	// Lists carry excerpts; the editor asks for the whole text.
	long := strings.Repeat("é", 400)
	h.run(t, request{Op: "saveDraft", Draft: &draft{ID: id, Action: "comment", Body: long}})
	item := h.lastOf("drafts")["items"].([]any)[0].(map[string]any)
	if item["long"] != true || len(item["body"].(string)) > draftExcerpt {
		t.Fatalf("excerpt %v", item)
	}
	h.run(t, request{Op: "draft", Req: 4, ID: id})
	if got := h.last()["draft"].(map[string]any)["body"]; got != long {
		t.Fatal("the editor did not get the whole text")
	}

	h.run(t, request{Op: "deleteDraft", ID: id})
	if list, _ := h.app.drafts.list(); len(list) != 0 {
		t.Fatalf("left %v", list)
	}
	if w := h.fake.writes(); len(w) != 0 {
		t.Fatalf("drafts reached GitHub: %v", w)
	}
}

func TestDraftsKeepTheirLimits(t *testing.T) {
	h := cachedHarness(t)
	bad := []draft{
		{Repo: "o/r", Number: 12, Kind: "issue", Action: "approve"},
		{Repo: "o/r", Number: 12, Kind: "pr", Action: "approve"},
		{Repo: "o/r", Number: 12, Kind: "pr", Action: "comment", Body: " "},
		{Repo: "o/r", Number: 12, Kind: "pr", Action: "comment", Body: strings.Repeat("x", maxDraftBody+1)},
		{Repo: "nope", Number: 12, Kind: "pr", Action: "comment", Body: "x"},
	}
	for _, d := range bad {
		if err := h.app.run(t.Context(), request{Op: "saveDraft", Draft: &d}); err == nil {
			t.Errorf("accepted %+v", d)
		}
	}
}

// Nothing sends a draft but sendDraft: opening the app, browsing,
// prefetching and coming back online leave them in place.
func TestDraftsAreNeverSentAutomatically(t *testing.T) {
	h := packHarness(t)
	h.run(t, request{Op: "network", Offline: true})
	h.run(t, request{Op: "act", Action: "comment", Body: "Offline note", Repo: "o/r", Number: 12, Kind: "pr", Title: "Fix it"})
	h.run(t, request{Op: "act", Action: "request", Body: "Please rename", Repo: "o/r", Number: 12, Kind: "pr", CanReview: true})
	h.run(t, request{Op: "network", Offline: false})
	h.app.emit(readyEvent{Ev: "ready"})
	for _, r := range []request{
		{Op: "start"}, {Op: "home"}, {Op: "drafts"},
		{Op: "list", List: "inbox", State: "open", Page: 1, Per: 15},
		{Op: "thread", Repo: "o/r", Number: 12},
	} {
		h.run(t, r)
	}
	h.prep(t, false)
	h.app.prepOp(request{Op: "prep", Auto: true, Per: 15})
	h.app.stopPrep()
	if list, _ := h.app.drafts.list(); len(list) != 2 {
		t.Fatalf("drafts %v", list)
	}
	if w := h.fake.writes(); len(w) != 0 {
		t.Fatalf("something was sent: %v", w)
	}
}

// waitSent waits for the draft being sent to finish.
func (h *harness) waitSent(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h.app.mu.Lock()
		sending := h.app.sending
		h.app.mu.Unlock()
		if !sending {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the send did not end")
}

func TestSendDraftPostsItOnceToItsTarget(t *testing.T) {
	h := cachedHarness(t)
	dr, err := h.app.drafts.put(draft{Repo: "o/r", Number: 12, Kind: "pr", Action: "approve", Body: "Nice", Login: "octo", CanReview: true, Commit: "abc123"})
	if err != nil {
		t.Fatal(err)
	}
	h.app.handle(mustJSON(t, request{Op: "sendDraft", Req: 9, ID: dr.ID}))
	h.waitSent(t)
	if ev := h.lastOf("done"); ev["action"] != "sendDraft" || ev["req"].(float64) != 9 {
		t.Fatalf("got %v", ev)
	}
	var body map[string]string
	json.Unmarshal([]byte(h.fake.bodies["POST /repos/o/r/pulls/12/reviews"]), &body)
	if body["event"] != "APPROVE" || body["commit_id"] != "abc123" || body["body"] != "Nice" {
		t.Fatalf("review body %v", body)
	}
	if list, _ := h.app.drafts.list(); len(list) != 0 {
		t.Fatalf("sent draft kept: %v", list)
	}
	if w := h.fake.writes(); len(w) != 1 {
		t.Fatalf("writes %v", w)
	}
}

func TestSendDraftKeepsItWhenNotSent(t *testing.T) {
	h := cachedHarness(t)
	h.app.gh.offlineFile = t.TempDir() + "/offline"
	h.app.setOffline(true)
	dr, _ := h.app.drafts.put(draft{Repo: "o/r", Number: 12, Kind: "pr", Action: "comment", Body: "x", Login: "octo"})
	h.app.handle(mustJSON(t, request{Op: "sendDraft", Req: 2, ID: dr.ID}))
	h.waitSent(t)
	if ev := h.lastOf("error"); ev == nil || ev["code"] != "network" {
		t.Fatalf("got %v", ev)
	}
	if got, ok, _ := h.app.drafts.get(dr.ID); !ok || got.Uncertain {
		t.Fatalf("draft after a refused dial: %+v %t", got, ok)
	}
}

func TestSendDraftMarksAnUnansweredSendUncertain(t *testing.T) {
	h := cachedHarness(t)
	dr, _ := h.app.drafts.put(draft{Repo: "o/r", Number: 99, Kind: "issue", Action: "comment", Body: "x", Login: "octo"})
	h.app.handle(mustJSON(t, request{Op: "sendDraft", Req: 2, ID: dr.ID}))
	h.waitSent(t)
	if ev := h.lastOf("error"); ev == nil || !strings.Contains(ev["message"].(string), "peut-être déjà envoyé") {
		t.Fatalf("got %v", ev)
	}
	if got, ok, _ := h.app.drafts.get(dr.ID); !ok || !got.Uncertain {
		t.Fatalf("draft %+v %t", got, ok)
	}
}

func TestSendDraftRefusesAnotherAccount(t *testing.T) {
	h := cachedHarness(t)
	dr, _ := h.app.drafts.put(draft{Repo: "o/r", Number: 12, Kind: "issue", Action: "comment", Body: "x", Login: "someone"})
	h.app.handle(mustJSON(t, request{Op: "sendDraft", Req: 2, ID: dr.ID}))
	h.waitSent(t)
	if ev := h.lastOf("error"); ev == nil || !strings.Contains(ev["message"].(string), "someone") {
		t.Fatalf("got %v", ev)
	}
	if w := h.fake.writes(); len(w) != 0 {
		t.Fatalf("writes %v", w)
	}
}

func TestDraftsStayAtSignOut(t *testing.T) {
	h := cachedHarness(t)
	h.app.drafts.put(draft{Repo: "o/r", Number: 12, Kind: "issue", Action: "comment", Body: "x"})
	h.run(t, request{Op: "logout"})
	if list, _ := h.app.drafts.list(); len(list) != 1 {
		t.Fatal("drafts removed at sign-out")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
