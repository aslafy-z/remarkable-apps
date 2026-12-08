package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"atelier/internal/qtfb"
)

// Regression tests for defects found in review; the scenarios come from the
// reviewer's reproductions.

func TestSmallPinchLeavesViewUnchanged(t *testing.T) {
	r := newRig(t)
	v0 := r.a.view
	r.touchEv(qtfb.TouchPress, 1, 500, 900)
	r.touchEv(qtfb.TouchPress, 2, 560, 900)
	r.now = r.now.Add(500 * time.Millisecond)
	r.touchEv(qtfb.TouchUpdate, 2, 579, 900)
	r.touchEv(qtfb.TouchRelease, 1, 500, 900)
	r.touchEv(qtfb.TouchRelease, 2, 579, 900)
	if r.a.view != v0 {
		t.Fatalf("zoom %v, want %v", r.a.view.Zoom, v0.Zoom)
	}
}

func TestRollbackWaitsForTheOpenStroke(t *testing.T) {
	r := newRig(t)
	r.stroke(line(100, 100, 600, 100, 20), 3000, true)
	r.now = r.now.Add(time.Second)
	r.a.Qtfb(qtfb.Input{Type: qtfb.TouchUpdate, Dev: 9}, r.now)
	start := r.now
	r.stroke(line(100, 300, 600, 300, 10), 3000, false) // never confirmed
	for r.now.Sub(start) < gateWindow+50*time.Millisecond {
		r.now = r.now.Add(4 * time.Millisecond)
		r.a.Pen(PenReport{X: 100 + float64(r.now.Sub(start)/time.Millisecond), Y: 600, Pressure: 3000, Touch: true, InRange: true, Time: r.now})
		r.a.penTick(r.now)
	}
	if r.a.doc.Recording() != (r.a.pen.group != nil) {
		t.Fatal("stroke group open without an undo action")
	}
	// Neither stroke got a press: both end up removed, and nothing is left
	// half-recorded.
	r.step(gateWindow + 100*time.Millisecond)
	r.a.TakeDirty()
	d := r.a.doc
	for _, y := range []float64{300, 600} {
		x, yy := r.a.view.ToDoc(300, y)
		if _, al := d.Pixel(d.Layer(), int(x), int(yy)); al != 0 {
			t.Fatalf("unconfirmed stroke at y %v kept", y)
		}
	}
	if d.Recording() {
		t.Fatal("an action is left open")
	}
}

func TestQuickSecondStrokeIsNotJoined(t *testing.T) {
	r := newRig(t)
	r.a.distrust = true // after a rollback: strokes wait for their press
	p := func(x, y float64, touch bool) {
		r.now = r.now.Add(4 * time.Millisecond)
		r.a.Pen(PenReport{X: x, Y: y, Pressure: 3000, Touch: touch, InRange: true, Time: r.now})
	}
	p(100, 1000, true)
	p(110, 1000, true)
	p(110, 1000, false)
	p(800, 1500, true)
	p(810, 1500, true)
	r.a.Qtfb(qtfb.Input{Type: qtfb.PenPress, X: 100, Y: 1000}, r.now)
	r.a.TakeDirty()
	d := r.a.doc
	mx, my := r.a.view.ToDoc(455, 1250)
	if _, al := d.Pixel(d.Layer(), int(mx), int(my)); al != 0 {
		t.Fatal("a line joins the two strokes")
	}
}

func TestFailedSaveIsRetriedWhole(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	r := newRig(t)
	r.stroke(line(100, 100, 600, 100, 20), 3000, true)
	r.a.save(true)
	ld := filepath.Join(r.a.drawingsDir(), r.a.docID, "L2")
	os.Chmod(ld, 0o500)
	r.stroke(line(100, 700, 600, 700, 20), 3000, true)
	r.a.save(true)
	r.a.Tick(r.now)
	os.Chmod(ld, 0o755)
	if r.a.saved {
		t.Fatal("shown as saved after a failed write")
	}
	r.a.save(true)
	d, _, err := r.a.loadDoc(r.a.docID)
	if err != nil {
		t.Fatal(err)
	}
	bx, by := r.a.view.ToDoc(300, 700)
	if _, al := d.Pixel(d.Layers[d.Cur], int(bx), int(by)); al == 0 {
		t.Fatal("stroke lost after a failed save")
	}
}

func TestReopenedDrawingSpillsUndo(t *testing.T) {
	r := newRig(t)
	r.stroke(line(100, 100, 600, 100, 20), 3000, true)
	r.a.Close()
	a2 := New(r.a.cfg, &fakeOut{})
	if a2.doc.History().SpillPath == "" {
		t.Fatal("no undo spill file after reopening")
	}
}

func TestPenNearEndsFingerStroke(t *testing.T) {
	r := newRig(t)
	r.a.set.Finger = FingerPaint
	r.touchEv(qtfb.TouchPress, 1, 300, 1200)
	for i := 1; i <= 5; i++ {
		r.now = r.now.Add(30 * time.Millisecond)
		r.touchEv(qtfb.TouchUpdate, 1, 300+float64(i)*20, 1200)
	}
	r.now = r.now.Add(500 * time.Millisecond)
	r.stroke(line(100, 300, 600, 300, 10), 3000, true)
	for i := 6; i <= 20; i++ {
		r.now = r.now.Add(30 * time.Millisecond)
		r.touchEv(qtfb.TouchUpdate, 1, 300+float64(i)*20, 1200)
	}
	r.touchEv(qtfb.TouchRelease, 1, 700, 1200)
	for r.a.doc.CanUndo() {
		r.a.undo()
	}
	r.a.TakeDirty()
	if n := r.layerInk(); n != 0 {
		t.Fatalf("%d pixels left after undoing everything", n)
	}
}

func TestBadSettingsDoNotCrash(t *testing.T) {
	r := newRig(t)
	os.MkdirAll(filepath.Join(r.dir, "data"), 0o755)
	os.WriteFile(filepath.Join(r.dir, "data", "settings.json"), []byte(`{"Finger":9,"Sym":42,"Gray":99,"Brush":77}`), 0o644)
	a := New(r.a.cfg, &fakeOut{})
	if a.set.Finger != FingerPaint || a.set.Gray != 15 {
		t.Fatalf("settings %+v", a.set)
	}
}
