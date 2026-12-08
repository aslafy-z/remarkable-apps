package main

import (
	"strings"
	"testing"
)

func line(x0, y0, x1, y1 float64, n int) []float64 {
	var pts []float64
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		pts = append(pts, x0+(x1-x0)*t, y0+(y1-y0)*t)
	}
	return pts
}

func times(n, step int) []int {
	t := make([]int, n)
	for i := range t {
		t[i] = i * step
	}
	return t
}

func TestStrokeLine(t *testing.T) {
	a := Stroke{Pts: line(100, 100, 700, 100, 20), T: times(21, 10), At: 1000}
	b := Stroke{Pts: line(300, 400, 300, 200, 10), T: times(11, 100), At: 3200}
	got := strokeLine(2, &b, &a, true)
	for _, want := range []string{"s2 new", "pause=2.0s", "jump=-200,+150", "dur=1.0s", "speed=slow", "dir=N>N", "closed=no", "pts=150,200 150,100"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q lacks %q", got, want)
		}
	}
	got = strokeLine(1, &a, nil, false)
	if strings.Contains(got, "pause") || !strings.Contains(got, "speed=fast") || !strings.Contains(got, "dir=E>E") {
		t.Fatal(got)
	}
}

func TestPromptText(t *testing.T) {
	ss := &Session{Width: 1204, Height: 1872}
	for i := 0; i < 35; i++ {
		ss.Strokes = append(ss.Strokes, Stroke{Pts: line(10, float64(10*i), 100, float64(10*i), 5), T: times(6, 20), At: int64(i * 1000)})
	}
	ss.Accepted = []Element{{ID: 2, Src: `<line x1="1" y1="1" x2="2" y2="2"/>`}}
	ss.Pending = &Layer{Engine: engineSVG, Subject: "maison", Strokes: 33, Elements: []Element{{ID: 5, Src: `<circle cx="1" cy="1" r="3"/>`}}}
	ss.Rejected = "arbre"
	got := promptText(ss)
	for _, want := range []string{"W=602 H=936", "5 older strokes", "s35 new", `<line id="g2"`, `<circle id="a5"`, `subject "maison"`, `rejected your previous proposal ("arbre")`} {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "s33 new") || !strings.Contains(got, "s34 new") || strings.Contains(got, "s5 ") {
		t.Fatalf("new flags or window wrong:\n%s", got)
	}
}

func TestSimplifyCap(t *testing.T) {
	var pts []float64
	for i := 0; i < 500; i++ {
		pts = append(pts, float64(i), float64((i%7)*5))
	}
	if n := len(simplify(pts, 1, 24)) / 2; n > 24 || n < 2 {
		t.Fatalf("%d points", n)
	}
}
