package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGridConstraintsAndExits(t *testing.T) {
	w := NewWorld("estuaire", "")
	if w.Name != "L'estuaire des cloches" || w.Seed == "" {
		t.Fatalf("theme not applied: %+v", w)
	}
	start := &Place{ID: placeID(0, 0), X: 0, Y: 0, Title: "Le ponton"}
	w.SetExits(start, map[string]string{"n": "un phare", "e": "une digue", "x": "bad", "s": " "}, "")
	if len(start.Exits) != 2 || start.Exits["n"] == "" || start.Exits["e"] == "" {
		t.Fatalf("exits %v", start.Exits)
	}
	w.Places[start.ID] = start
	// A place north of the start: the way back south is forced open.
	north := &Place{ID: placeID(0, -1), X: 0, Y: -1, Title: "Le phare"}
	w.SetExits(north, map[string]string{"o": "des dunes"}, "s")
	if _, ok := north.Exits["s"]; !ok {
		t.Fatalf("no way back: %v", north.Exits)
	}
	w.Places[north.ID] = north
	// The cell east of the phare touches the phare (no exit east) and is
	// north of the digue cell, which is unknown: the west side must stay
	// closed even if the model proposes it.
	open, closed := w.Constraints(1, -1)
	if _, ok := closed["o"]; !ok || len(open) != 0 {
		t.Fatalf("open %v closed %v", open, closed)
	}
	ne := &Place{ID: placeID(1, -1), X: 1, Y: -1}
	w.SetExits(ne, map[string]string{"o": "vers le phare", "n": "loin"}, "")
	if _, ok := ne.Exits["o"]; ok {
		t.Fatalf("west should be closed: %v", ne.Exits)
	}
	// The cell east of the start: the start has an exit east, so west is
	// open with the start's title.
	open, _ = w.Constraints(1, 0)
	if open["o"] != "Le ponton" {
		t.Fatalf("open %v", open)
	}
}

func TestMapListsUnknownCells(t *testing.T) {
	w := NewWorld("foret", "")
	a := &Place{ID: placeID(0, 0), Title: "A", Exits: map[string]string{"n": "une rumeur", "e": "vers B"}}
	b := &Place{ID: placeID(1, 0), X: 1, Title: "B", Exits: map[string]string{"o": "vers A"}}
	w.Places[a.ID], w.Places[b.ID] = a, b
	cells := w.Map(func(id string) bool { return id == a.ID })
	if len(cells) != 3 {
		t.Fatalf("cells %+v", cells)
	}
	byID := map[string]MapEntry{}
	for _, c := range cells {
		byID[c.ID] = c
	}
	if !byID["p0_0"].Here || !byID["p0_0"].Cached || byID["p1_0"].Cached {
		t.Errorf("flags %+v", byID)
	}
	if u := byID["p0_-1"]; u.Visited || u.Title != "une rumeur" || u.Y != -1 {
		t.Errorf("unknown cell %+v", u)
	}
}

func TestLoreIsCappedAndDeduplicated(t *testing.T) {
	w := NewWorld("", "graine")
	for i := 0; i < 40; i++ {
		w.AddLore(string(rune('a'+i%26)) + " fait")
	}
	w.AddLore("A FAIT")
	if len(w.Lore) != maxLore {
		t.Fatalf("%d facts", len(w.Lore))
	}
}

func TestStoreRoundTripAndList(t *testing.T) {
	s := &Store{Root: t.TempDir()}
	w := NewWorld("ville", "")
	w.Places["p0_0"] = &Place{ID: "p0_0", Title: "Le quai"}
	if err := s.Save(w); err != nil {
		t.Fatal(err)
	}
	sc := &Scene{Key: sceneKey("p0_0", "o-lanterne"), Title: "La lanterne", Prims: []Prim{{P: []int{1, 2, 3, 4}, W: 2, F: -1}}}
	if err := s.SaveScene(w.ID, sc); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadScene(w.ID, "p0_0.o-lanterne")
	if err != nil || got == nil || got.Title != "La lanterne" || len(got.Prims) != 1 {
		t.Fatalf("%v %+v", err, got)
	}
	if missing, err := s.LoadScene(w.ID, "p9_9"); err != nil || missing != nil {
		t.Fatalf("missing scene: %v %v", err, missing)
	}
	// A damaged file counts as not cached.
	_ = os.WriteFile(s.scenePath(w.ID, "p1_1"), []byte("{broken"), 0o644)
	if bad, err := s.LoadScene(w.ID, "p1_1"); err != nil || bad != nil {
		t.Fatalf("damaged scene: %v %v", err, bad)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Places != 1 || list[0].Here != "Le quai" {
		t.Fatalf("%v %+v", err, list)
	}
	if _, err := s.Load("../etc"); err != errNoWorld {
		t.Fatalf("path traversal not refused: %v", err)
	}
	if _, err := s.LoadScene(w.ID, "../../x"); err == nil {
		t.Fatal("scene path traversal not refused")
	}
	if err := s.Delete(w.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(); len(list) != 0 {
		t.Fatalf("not deleted: %+v", list)
	}
}

func TestCheckRoomRefusesPastBudget(t *testing.T) {
	s := &Store{Root: t.TempDir()}
	if err := s.CheckRoom(); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, dataBudget)
	if err := os.WriteFile(filepath.Join(s.Root, "big"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckRoom(); err != errDataFull {
		t.Fatalf("got %v", err)
	}
}

func TestBudgetDailyHardLimit(t *testing.T) {
	now := time.Date(2026, 12, 4, 23, 50, 0, 0, time.Local)
	path := filepath.Join(t.TempDir(), "budget.json")
	b := OpenBudget(path, func() time.Time { return now })
	if b.View().Limit != defaultDailyLimit {
		t.Fatal("default limit")
	}
	if err := b.Reserve(12000); err != nil {
		t.Fatal(err)
	}
	b.Spend(defaultDailyLimit-10000, 5000, true)
	if err := b.Reserve(12000); err != errBudget {
		t.Fatalf("over budget accepted: %v", err)
	}
	// The spend survives a restart.
	b2 := OpenBudget(path, func() time.Time { return now })
	if v := b2.View(); v.Used != defaultDailyLimit-10000 || v.Scenes != 1 || v.CostMicro != 5000 {
		t.Fatalf("%+v", v)
	}
	// A new day starts from zero and keeps the limit.
	now = now.Add(20 * time.Minute)
	if v := b2.View(); v.Used != 0 || v.Limit != defaultDailyLimit {
		t.Fatalf("%+v", v)
	}
	if err := b2.Reserve(12000); err != nil {
		t.Fatal(err)
	}
}

func TestUsageCost(t *testing.T) {
	u := Usage{In: 1000, Out: 3000, CacheRead: 4000, CacheWrite: 0}
	// 1000*0.1 + 3000*0.5 + 4000*0.01 = 1640 micro-dollars.
	if c := u.CostMicro(); c != 1640 {
		t.Fatalf("cost %d", c)
	}
	if u.Tokens() != 8000 {
		t.Fatalf("tokens %d", u.Tokens())
	}
}
