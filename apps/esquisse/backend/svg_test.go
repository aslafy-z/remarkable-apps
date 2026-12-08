package main

import (
	"math"
	"strings"
	"testing"
)

const sampleAnswer = `<svg viewBox="0 0 602 936"><desc>keep a1 a4; chat assis</desc>
<path d="M120 300 Q150 280 180 300"/>
<line x1="10" y1="10" x2="40" y2="10" class="h"/>
<circle cx="100" cy="100" r="20"/>
<rect x="0" y="0" width="5" height="5"/>
</svg>`

func TestSVGStreamChunked(t *testing.T) {
	// Every split point must give the same result as one chunk.
	for size := 1; size <= len(sampleAnswer); size += 7 {
		var s svgStream
		var keep *keepList
		var els []element
		for i := 0; i < len(sampleAnswer); i += size {
			k, e := s.feed(sampleAnswer[i:min(i+size, len(sampleAnswer))])
			if k != nil {
				if keep != nil {
					t.Fatalf("size %d: keep list sent twice", size)
				}
				if len(els) > 0 {
					t.Fatalf("size %d: element before keep list", size)
				}
				keep = k
			}
			els = append(els, e...)
		}
		if keep == nil || keep.All || len(keep.IDs) != 2 || keep.IDs[0] != 1 || keep.IDs[1] != 4 || keep.Subject != "chat assis" {
			t.Fatalf("size %d: keep = %+v", size, keep)
		}
		if len(els) != 4 {
			t.Fatalf("size %d: %d elements", size, len(els))
		}
		if !els[1].H || els[0].H {
			t.Fatalf("size %d: hatching flags wrong", size)
		}
		if l := els[1].Polys[0]; l[0] != 10 || l[3] != 10 || l[2] != 40 {
			t.Fatalf("size %d: line %v", size, l)
		}
	}
}

func TestSVGStreamNoDesc(t *testing.T) {
	var s svgStream
	k, els := s.feed(`<line x1="0" y1="0" x2="10" y2="0"/>`)
	if k == nil || k.All || len(k.IDs) != 0 || len(els) != 1 {
		t.Fatalf("keep %+v, %d elements", k, len(els))
	}
}

func TestParseKeep(t *testing.T) {
	if k := parseKeep("keep *; maison"); !k.All || k.Subject != "maison" {
		t.Fatalf("%+v", k)
	}
	if k := parseKeep("keep -; "); k.All || len(k.IDs) != 0 {
		t.Fatalf("%+v", k)
	}
}

func TestCleanSrcDropsAttributes(t *testing.T) {
	var s svgStream
	_, els := s.feed(`<desc>keep -; x</desc><path id="a9" style="fill:red" stroke="red" d="M0 0 L10 10" class="h"/>`)
	if len(els) != 1 || els[0].Src != `<path class="h" d="M0 0 L10 10"/>` {
		t.Fatalf("%+v", els)
	}
	if got := withID(els[0].Src, "a", 3); got != `<path id="a3" class="h" d="M0 0 L10 10"/>` {
		t.Fatal(got)
	}
}

func TestFlattenPath(t *testing.T) {
	polys, closed := flattenPath("M0 0 L10 0 L10 10 Z M20 20 l5 5 h5 v5")
	if len(polys) != 2 || !closed[0] || closed[1] {
		t.Fatalf("%v %v", polys, closed)
	}
	last := polys[1]
	if last[len(last)-2] != 30 || last[len(last)-1] != 30 {
		t.Fatalf("relative commands: %v", last)
	}
	// A cubic ends on its endpoint.
	polys, _ = flattenPath("M0 0 C 0 50 100 50 100 0")
	p := polys[0]
	if p[len(p)-2] != 100 || p[len(p)-1] != 0 || len(p) < 10 {
		t.Fatalf("cubic: %v", p)
	}
	// Arcs with glued flags: two half circles of radius 5 from (0,0) to (20,0).
	polys, _ = flattenPath("M0 0 a5 5 0 0110 0 a5 5 0 01 10 0")
	p = polys[0]
	if math.Abs(p[len(p)-2]-20) > 1e-6 {
		t.Fatalf("arc end: %v", p[len(p)-2:])
	}
	bulge := 0.0
	for i := 1; i < len(p); i += 2 {
		bulge = math.Max(bulge, math.Abs(p[i]))
	}
	if math.Abs(bulge-5) > 0.2 {
		t.Fatalf("arc bulge %v, want 5", bulge)
	}
	// Garbage does not panic.
	for _, d := range []string{"", "Z", "M", "M1", "L1 2", "C1 2 3", "A1 1 0 2 2 3 4", strings.Repeat("M0 0 ", 200)} {
		flattenPath(d)
	}
}

func TestElementLimit(t *testing.T) {
	var s svgStream
	text := "<desc>keep -; x</desc>" + strings.Repeat(`<line x1="0" y1="0" x2="1" y2="1"/>`, maxElements+10)
	_, els := s.feed(text)
	if len(els) != maxElements {
		t.Fatalf("%d elements", len(els))
	}
}
