package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func parseString(t *testing.T, src string) ([]Prim, []Group, string) {
	t.Helper()
	var prims []Prim
	p := &SceneParser{OnPrim: func(pr Prim) { prims = append(prims, pr) }}
	if err := p.Parse(strings.NewReader(src)); err != nil {
		t.Fatal(err)
	}
	return prims, p.Groups(), p.Title
}

func TestShapesAndGroupBoxes(t *testing.T) {
	src := `<svg viewBox="0 0 1000 1000" data-titre="Test">
<g id="o-porte" data-nom="La porte" data-desc="Une porte."><rect x="100" y="200" width="50" height="80" stroke="#000"/></g>
<g id="d-ciel" data-desc="Le ciel."><line x1="0" y1="10" x2="1000" y2="10" stroke="black"/></g>
<g transform="translate(500,500)"><g id="o-rond" data-nom="Le rond"><circle cx="0" cy="0" r="40" stroke="#000"/></g></g>
<text x="1" y="1">ignored</text>
</svg>trailing`
	prims, groups, title := parseString(t, src)
	if title != "Test" {
		t.Fatalf("title %q", title)
	}
	if len(prims) != 3 {
		t.Fatalf("got %d prims", len(prims))
	}
	want := map[string][4]int{"o-porte": {100, 200, 50, 80}, "d-ciel": {0, 10, 1000, 0}, "o-rond": {460, 460, 80, 80}}
	if len(groups) != 3 {
		t.Fatalf("groups %+v", groups)
	}
	for _, g := range groups {
		if g.Box != want[g.ID] {
			t.Errorf("%s box %v, want %v", g.ID, g.Box, want[g.ID])
		}
	}
	if groups[0].Name != "La porte" || groups[0].Desc != "Une porte." || !groups[0].IsObject() || groups[1].IsObject() {
		t.Errorf("labels %+v", groups)
	}
	if prims[0].G != "o-porte" || !prims[0].Z || prims[0].F != -1 {
		t.Errorf("rect prim %+v", prims[0])
	}
}

func TestViewBoxScaling(t *testing.T) {
	prims, _, _ := parseString(t, `<svg viewBox="0 0 500 500"><line x1="0" y1="0" x2="500" y2="250" stroke="#000" stroke-width="2"/></svg>`)
	if len(prims) != 1 || prims[0].P[2] != 1000 || prims[0].P[3] != 500 || prims[0].W != 4 {
		t.Fatalf("%+v", prims)
	}
}

func TestPathCommands(t *testing.T) {
	cases := map[string]struct {
		d      string
		closed bool
		end    [2]int
	}{
		"lines":    {"M10 10 L100 10 h50 v40 l-20 0", false, [2]int{130, 50}},
		"relative": {"m10 10 20 0 0 20z", true, [2]int{30, 30}},
		"cubic":    {"M0 0 C0 100 100 100 100 0 S200 -100 200 0", false, [2]int{200, 0}},
		"quad":     {"M0 0 Q50 100 100 0 T200 0", false, [2]int{200, 0}},
		"arc":      {"M0 100 A50 50 0 0 1 100 100", false, [2]int{100, 100}},
		"arcflags": {"M0 100 a50 50 0 01100 0", false, [2]int{100, 100}},
		"broken":   {"M0 0 L100 100 L", false, [2]int{100, 100}},
	}
	for name, c := range cases {
		sub := parsePath(c.d)
		if len(sub) == 0 {
			t.Errorf("%s: no subpath", name)
			continue
		}
		last := sub[len(sub)-1]
		n := len(last.pts)
		got := [2]int{int(last.pts[n-2] + 0.5), int(last.pts[n-1] + 0.5)}
		if got != c.end || last.closed != c.closed {
			t.Errorf("%s: end %v closed %v, want %v %v", name, got, last.closed, c.end, c.closed)
		}
	}
	// The arc's midpoint bulges up to y 50.
	arc := parsePath("M0 100 A50 50 0 0 1 100 100")[0].pts
	minY := 1000.0
	for i := 1; i < len(arc); i += 2 {
		minY = min(minY, arc[i])
	}
	if minY > 52 || minY < 48 {
		t.Errorf("arc top at %v", minY)
	}
}

func TestTransforms(t *testing.T) {
	m := parseTransform("translate(10 20) scale(2) rotate(90)")
	x, y := m.apply(1, 0)
	if int(x+0.5) != 10 || int(y+0.5) != 22 {
		t.Fatalf("got %v %v", x, y)
	}
}

func TestStreamingInPieces(t *testing.T) {
	// The parser must report an element as soon as its tag is complete.
	r, w := ioPipe()
	got := make(chan Prim, 10)
	p := &SceneParser{OnPrim: func(pr Prim) { got <- pr }}
	done := make(chan struct{})
	go func() { _ = p.Parse(r); close(done) }()
	w.Write([]byte(`<svg viewBox="0 0 1000 1000"><g id="d-a" data-desc="x"><line x1="0" y1="0" x2="10" y2="10" stroke="#000"/>`))
	pr := <-got
	if pr.G != "d-a" {
		t.Fatalf("%+v", pr)
	}
	w.Write([]byte(`<line x1="0" y1="0" x2="5"`))
	select {
	case <-got:
		t.Fatal("incomplete tag reported")
	default:
	}
	w.Write([]byte(` y2="5" stroke="#000"/></g></svg>`))
	<-got
	w.Close()
	<-done
}

func TestExampleScene(t *testing.T) {
	raw, err := os.ReadFile("example.svg")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	prims, groups, title := parseString(t, src[strings.Index(src, "<svg"):])
	if title == "" || len(prims) < 40 {
		t.Fatalf("title %q, %d prims", title, len(prims))
	}
	objects := 0
	for _, g := range groups {
		if g.IsObject() {
			objects++
			if g.Name == "" || g.Box[2] < 70 || g.Box[3] < 70 {
				t.Errorf("object %+v", g)
			}
		}
	}
	if objects != 4 {
		t.Errorf("%d objects", objects)
	}
	if out := os.Getenv("MONDE_DUMP"); out != "" {
		data, _ := json.Marshal(Scene{Title: title, Prims: prims, Groups: groups})
		_ = os.WriteFile(out, data, 0o644)
	}
}
