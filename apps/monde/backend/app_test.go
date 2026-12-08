package main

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

// fakeModel replays canned answers in small pieces, like a stream.
type fakeModel struct {
	mu      sync.Mutex
	answers []string
	calls   []Request
	err     error
	delay   time.Duration
}

func (f *fakeModel) Stream(ctx context.Context, req Request, onText func(string)) (Usage, error) {
	f.mu.Lock()
	f.calls = append(f.calls, req)
	var ans string
	if len(f.answers) > 0 {
		ans, f.answers = f.answers[0], f.answers[1:]
	}
	err := f.err
	f.mu.Unlock()
	if err != nil {
		return Usage{}, err
	}
	for i := 0; i < len(ans); i += 37 {
		if ctx.Err() != nil {
			return Usage{In: 100, Out: i / 4}, ctx.Err()
		}
		onText(ans[i:min(i+37, len(ans))])
		if f.delay > 0 {
			time.Sleep(f.delay)
		}
	}
	return Usage{In: 1000, Out: len(ans) / 4}, nil
}

func placeAnswer(title string, exits map[string]string) string {
	head, _ := json.Marshal(map[string]any{"nom": "Le monde test", "titre": title, "texte": "Deux phrases.", "sorties": exits, "lore": "Un fait de " + title})
	return string(head) + "\n" + `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 1000" data-titre="` + title + `">
<g id="d-sol" data-desc="Le sol."><path d="M0 500 C300 480 700 520 1000 500" stroke="#000" stroke-width="3" fill="none"/></g>
<g id="o-lanterne" data-nom="La lanterne" data-desc="Une lanterne."><rect x="100" y="300" width="90" height="120" stroke="#000" fill="none"/><path d="M120 320 L170 400" stroke="#000"/></g>
<g id="d-sortie-n" data-desc="Un chemin."><path d="M480 500 L500 400" stroke="#000"/></g>
</svg>`
}

type recorder struct {
	mu     sync.Mutex
	events []map[string]any
}

func (r *recorder) emit(v any) error {
	raw, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	r.mu.Lock()
	r.events = append(r.events, m)
	r.mu.Unlock()
	return nil
}

func (r *recorder) last() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.events[len(r.events)-1]
}

func (r *recorder) count(ev string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.events {
		if e["ev"] == ev {
			n++
		}
	}
	return n
}

func newTestApp(t *testing.T, m Model) (*app, *recorder) {
	t.Helper()
	root := t.TempDir()
	a := newApp(&Store{Root: root}, OpenBudget(filepath.Join(root, "budget.json"), time.Now), m)
	rec := &recorder{}
	a.emit = rec.emit
	return a, rec
}

func onlyWorld(t *testing.T, a *app) *World {
	t.Helper()
	list, err := a.store.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %+v", err, list)
	}
	w, err := a.store.Load(list[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestCreateWalkLookRevisitOffline(t *testing.T) {
	m := &fakeModel{answers: []string{
		placeAnswer("Le ponton", map[string]string{"n": "un phare", "e": "une digue"}),
		placeAnswer("Le phare", map[string]string{"o": "des dunes"}),
		`{"titre":"La lanterne","texte":"Du verre fêlé.","lore":"Les lanternes parlent."}<svg viewBox="0 0 1000 1000"><g id="o-verre" data-nom="Le verre" data-desc="Fêlé."><circle cx="500" cy="500" r="200" stroke="#000"/></g></svg>`,
	}}
	a, rec := newTestApp(t, m)
	ctx := context.Background()

	a.run(ctx, request{N: 1, Op: "creer", Theme: "estuaire"})
	ev := rec.last()
	if ev["ev"] != "scene" || ev["titre"] != "Le ponton" || ev["cache"] != false {
		t.Fatalf("%v", ev)
	}
	if rec.count("traits") == 0 || rec.count("tete") != 1 {
		t.Fatalf("no streaming events: %d traits", rec.count("traits"))
	}
	w := onlyWorld(t, a)
	if w.Name != "Le monde test" || len(w.Lore) != 1 || w.Here().Title != "Le ponton" {
		t.Fatalf("world %+v", w)
	}
	if len(w.Here().Objects) != 1 || w.Here().Objects[0].Name != "La lanterne" {
		t.Fatalf("objects %+v", w.Here().Objects)
	}

	// Walk north: a new place, linked both ways.
	a.run(ctx, request{N: 2, Op: "aller", World: w.ID, Dir: "n"})
	w = onlyWorld(t, a)
	if w.Current != "p0_-1" || w.Here().Exits["s"] == "" {
		t.Fatalf("after walk: %s %v", w.Current, w.Here().Exits)
	}
	if !strings.Contains(m.calls[1].User, "un phare") || !strings.Contains(m.calls[1].User, "Exits that must exist: sud") {
		t.Fatalf("prompt lacks context:\n%s", m.calls[1].User)
	}

	// Look closer at the lantern: a detail scene whose parts are scenery.
	a.run(ctx, request{N: 3, Op: "voir", World: w.ID, Object: "o-lanterne"})
	ev = rec.last()
	if ev["genre"] != "detail" || ev["objet"] != "o-lanterne" {
		t.Fatalf("%v", ev)
	}
	for _, g := range ev["groupes"].([]any) {
		if strings.HasPrefix(g.(map[string]any)["id"].(string), "o-") {
			t.Fatalf("detail kept an object: %v", g)
		}
	}

	// From now on the model fails as if offline: everything seen still works.
	m.err = errors.New("dial tcp: lookup api.anthropic.com: no such host")
	calls := len(m.calls)
	a.run(ctx, request{N: 4, Op: "aller", World: w.ID, Dir: "s"})
	ev = rec.last()
	if ev["ev"] != "scene" || ev["cache"] != true || ev["titre"] != "Le ponton" {
		t.Fatalf("revisit: %v", ev)
	}
	a.run(ctx, request{N: 5, Op: "sauter", World: w.ID, Place: "p0_-1"})
	if rec.last()["cache"] != true {
		t.Fatal("jump not from cache")
	}
	a.run(ctx, request{N: 6, Op: "voir", World: w.ID, Object: "o-lanterne"})
	if rec.last()["cache"] != true {
		t.Fatal("detail not from cache")
	}
	if len(m.calls) != calls {
		t.Fatalf("model called for cached scenes")
	}
	// An unknown place offline: clear message, position unchanged.
	a.run(ctx, request{N: 7, Op: "aller", World: w.ID, Dir: "o"})
	ev = rec.last()
	if ev["ev"] != "erreur" || ev["code"] != "hors_ligne" || ev["en_ligne"] != false {
		t.Fatalf("%v", ev)
	}
	if onlyWorld(t, a).Current != "p0_-1" {
		t.Fatal("moved while offline")
	}
	// No passage.
	a.run(ctx, request{N: 8, Op: "aller", World: w.ID, Dir: "e"})
	if rec.last()["code"] != "passage" {
		t.Fatalf("%v", rec.last())
	}
	// The map lists both places and the three unknown cells their exits
	// lead to (the drawn north path counts as an exit).
	a.run(ctx, request{N: 9, Op: "carte", World: w.ID})
	if cells := rec.last()["cases"].([]any); len(cells) != 5 {
		t.Fatalf("map %v", cells)
	}
}

func TestCancelLeavesWorldUntouched(t *testing.T) {
	m := &fakeModel{answers: []string{placeAnswer("A", map[string]string{"n": "x"}), placeAnswer("B", nil)}}
	a, rec := newTestApp(t, m)
	a.run(context.Background(), request{N: 1, Op: "creer", Theme: "ville"})
	w := onlyWorld(t, a)
	m.delay = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(60 * time.Millisecond); cancel() }()
	a.run(ctx, request{N: 2, Op: "aller", World: w.ID, Dir: "n"})
	if rec.last()["code"] != "annule" {
		t.Fatalf("%v", rec.last())
	}
	w2 := onlyWorld(t, a)
	if w2.Current != w.Current || len(w2.Places) != 1 || a.store.HasScene(w.ID, "p0_-1") {
		t.Fatalf("cancelled walk changed the world: %+v", w2)
	}
	if a.budget.View().Used <= 1000 {
		t.Fatal("spent tokens not booked")
	}
}

func TestCancelledCreationLeavesNoWorld(t *testing.T) {
	m := &fakeModel{answers: []string{placeAnswer("A", nil)}, delay: 20 * time.Millisecond}
	a, _ := newTestApp(t, m)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	a.run(ctx, request{N: 1, Op: "creer", Theme: "ville"})
	if list, _ := a.store.List(); len(list) != 0 {
		t.Fatalf("world left behind: %+v", list)
	}
}

func TestBudgetRefusesBeforeCalling(t *testing.T) {
	m := &fakeModel{answers: []string{placeAnswer("A", nil)}}
	a, rec := newTestApp(t, m)
	a.budget.Spend(defaultDailyLimit-5000, 0, false)
	a.run(context.Background(), request{N: 1, Op: "creer", Theme: "ville"})
	if rec.last()["code"] != "budget" || len(m.calls) != 0 {
		t.Fatalf("%v, %d calls", rec.last(), len(m.calls))
	}
}

func TestPenAdditionAppendsGroups(t *testing.T) {
	m := &fakeModel{answers: []string{
		placeAnswer("A", map[string]string{"n": "x"}),
		`{"compris":true,"ajout":"une porte basse dans le mur est","sorties":{"e":"une porte"},"lore":""}<svg viewBox="0 0 1000 1000"><g id="o-lanterne" data-nom="La porte" data-desc="Basse."><rect x="800" y="400" width="80" height="140" stroke="#000"/></g></svg>`,
		`{"compris":false,"ajout":"","sorties":{}}<svg></svg>`,
	}}
	a, rec := newTestApp(t, m)
	a.run(context.Background(), request{N: 1, Op: "creer", Theme: "ville"})
	w := onlyWorld(t, a)
	before, _ := a.store.LoadScene(w.ID, "p0_0")
	a.run(context.Background(), request{N: 2, Op: "ajouter", World: w.ID, Lines: [][]float64{{800, 400, 880, 540}}})
	ev := rec.last()
	if ev["ev"] != "scene" || ev["ajout"] != "une porte basse dans le mur est" || ev["stats"].(map[string]any)["jetons_sortie"].(float64) > 100 {
		t.Fatalf("%v", ev)
	}
	if len(m.calls[1].Image) == 0 || !strings.Contains(m.calls[1].User, "x 800 to 880") {
		t.Fatalf("addition request lacks the drawing: %q", m.calls[1].User)
	}
	after, _ := a.store.LoadScene(w.ID, "p0_0")
	if len(after.Prims) != len(before.Prims)+1 || after.Version != 2 {
		t.Fatalf("prims %d -> %d, version %d", len(before.Prims), len(after.Prims), after.Version)
	}
	// The colliding id was renamed, so the old object's detail stays its own.
	last := after.Groups[len(after.Groups)-1]
	if last.ID != "o-lanterne-2" || after.Prims[len(after.Prims)-1].G != "o-lanterne-2" {
		t.Fatalf("group %+v", last)
	}
	w = onlyWorld(t, a)
	if w.Here().Exits["e"] == "" || len(w.Here().Additions) != 1 || len(w.Here().Objects) != 2 {
		t.Fatalf("place %+v", w.Here())
	}
	// Not understood: nothing changes.
	a.run(context.Background(), request{N: 3, Op: "ajouter", World: w.ID, Lines: [][]float64{{1, 1, 2, 2}}})
	if rec.last()["code"] != "incompris" {
		t.Fatalf("%v", rec.last())
	}
	again, _ := a.store.LoadScene(w.ID, "p0_0")
	if len(again.Prims) != len(after.Prims) {
		t.Fatal("scene changed")
	}
}

func TestStallEndsGeneration(t *testing.T) {
	old := stallTimeout
	defer func() { stallTimeout = old }()
	stallTimeout = 50 * time.Millisecond
	m := &fakeModel{answers: []string{placeAnswer("A", nil)}, delay: 200 * time.Millisecond}
	a, rec := newTestApp(t, m)
	a.run(context.Background(), request{N: 1, Op: "creer", Theme: "ville"})
	if rec.last()["code"] != "interrompu" {
		t.Fatalf("%v", rec.last())
	}
}

func TestLargeScenesAreSentInSmallMessages(t *testing.T) {
	a, rec := newTestApp(t, &fakeModel{})
	prims := make([]Prim, 3000)
	for i := range prims {
		prims[i] = Prim{P: make([]int, 40), W: 1, F: -1}
	}
	if err := a.sendPrims(1, "k", 0, prims); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, e := range rec.events {
		raw, _ := json.Marshal(e)
		if len(raw) > maxRecordLength {
			t.Fatalf("message of %d bytes", len(raw))
		}
		total += len(e["traits"].([]any))
	}
	if total != 3000 || len(rec.events) < 2 {
		t.Fatalf("%d prims in %d messages", total, len(rec.events))
	}
}

func TestHeadSplitter(t *testing.T) {
	var head, body string
	h := &headSplitter{OnHead: func(r string) { head = r }, OnBody: func(b string) { body += b }}
	for _, piece := range []string{"```\n{\"titre\":\"A {b}", "\\\"c\\\"\",\"x\":{\"y\":1}}", "\n<svg>", "</svg>"} {
		h.Write(piece)
	}
	if head != `{"titre":"A {b}\"c\"","x":{"y":1}}` || body != "\n<svg></svg>" {
		t.Fatalf("head %q body %q", head, body)
	}
	head, body = "x", ""
	h = &headSplitter{OnHead: func(r string) { head = r }, OnBody: func(b string) { body += b }}
	h.Write("<svg/>")
	if head != "" || body != "<svg/>" {
		t.Fatalf("no head: %q %q", head, body)
	}
}

func TestRenderStrokes(t *testing.T) {
	png, box, err := renderStrokes([]Prim{{P: []int{0, 500, 1000, 500}, W: 3, F: -1}}, [][]float64{{100, 100, 300, 200}, {500, 900}}, 256)
	if err != nil || len(png) < 100 {
		t.Fatal(err)
	}
	if box != [4]int{100, 100, 400, 800} {
		t.Fatalf("box %v", box)
	}
	if os.Getenv("MONDE_DUMP") != "" {
		_ = os.WriteFile(os.Getenv("MONDE_DUMP")+".png", png, 0o644)
	}
}

func TestQueuedRequestsYieldToNewerOnes(t *testing.T) {
	m := &fakeModel{answers: []string{placeAnswer("A", nil)}, delay: 30 * time.Millisecond}
	a, rec := newTestApp(t, m)
	body := func(v any) []byte { b, _ := json.Marshal(v); return b }
	// Creation runs, a walk queues behind it, then "annuler" arrives: the
	// queued walk must never run.
	a.handle(body(request{N: 1, Op: "creer", Theme: "ville"}))
	time.Sleep(50 * time.Millisecond)
	a.handle(body(request{N: 2, Op: "aller", World: "x", Dir: "n"}))
	a.handle(body(request{N: 2, Op: "annuler"}))
	time.Sleep(300 * time.Millisecond)
	rec.mu.Lock()
	events := append([]map[string]any(nil), rec.events...)
	rec.mu.Unlock()
	for _, e := range events {
		if e["n"] == float64(2) && e["code"] != "annule" {
			t.Fatalf("queued request ran: %v", e)
		}
	}
	m.mu.Lock()
	calls := len(m.calls)
	m.mu.Unlock()
	if calls != 1 {
		t.Fatalf("%d model calls", calls)
	}
}

func TestUnclosedHeadKeepsTheDrawing(t *testing.T) {
	var head, body string
	h := &headSplitter{OnHead: func(r string) { head = r }, OnBody: func(b string) { body += b }}
	h.Write(`{"titre":"A", "sorties":{"n":"x"}` + "\n" + `<svg><g id="d-a" data-desc="b"></g></svg>`)
	if head != "" || !strings.HasPrefix(body, "\n<svg>") {
		t.Fatalf("head %q body %q", head, body)
	}
}

func TestIDsAreSanitised(t *testing.T) {
	for in, want := range map[string]string{"o-Épée_Rouge": "o-epee-rouge", "d-ciel ": "d-ciel", "o-" + strings.Repeat("a", 60): "o-" + strings.Repeat("a", 38)} {
		if got := cleanID(in); got != want {
			t.Errorf("cleanID(%q) = %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{".", "..", ".x", "a/b", ""} {
		if validID(bad) {
			t.Errorf("validID(%q)", bad)
		}
	}
	prims, _, _ := parseString(t, `<svg viewBox="0 0 10 10"><line x1="0" y1="0" x2="5000" y2="5" stroke="#000" stroke-width="900"/></svg>`)
	if prims[0].P[2] != 1100 || prims[0].W != 40 {
		t.Fatalf("not clamped: %+v", prims[0])
	}
}
