package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"atelier/internal/brush"
	"atelier/internal/paint"
	"atelier/internal/qtfb"
)

type fakeOut struct{ full int }

func (f *fakeOut) FullRefresh() { f.full++ }

type rig struct {
	t   *testing.T
	a   *App
	now time.Time
	dir string
}

func newRig(t *testing.T) *rig {
	dir := t.TempDir()
	r := &rig{t: t, dir: dir, now: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	r.a = New(Config{DataDir: filepath.Join(dir, "data"), ExportDir: dir, NotebookDir: filepath.Join(dir, "xochitl"),
		Now: func() time.Time { return r.now }}, &fakeOut{})
	// Runs before TempDir's cleanup: let a background save finish first.
	t.Cleanup(func() {
		for r.a.saver.isBusy() {
			time.Sleep(5 * time.Millisecond)
		}
	})
	return r
}

func (r *rig) step(d time.Duration) {
	r.now = r.now.Add(d)
	r.a.Tick(r.now)
}

// stroke draws a pen stroke along pts with the qtfb confirmation AppLoad
// sends a few milliseconds after the first report.
func (r *rig) stroke(pts [][2]float64, p int, confirm bool) {
	for i, pt := range pts {
		r.now = r.now.Add(4 * time.Millisecond)
		r.a.Pen(PenReport{X: pt[0], Y: pt[1], Pressure: p, Touch: true, InRange: true, Time: r.now})
		if i == 1 && confirm {
			r.a.Qtfb(qtfb.Input{Type: qtfb.PenPress, X: int(pts[0][0]), Y: int(pts[0][1])}, r.now)
		}
	}
	r.now = r.now.Add(4 * time.Millisecond)
	last := pts[len(pts)-1]
	r.a.Pen(PenReport{X: last[0], Y: last[1], InRange: true, Time: r.now})
	if confirm {
		r.a.Qtfb(qtfb.Input{Type: qtfb.PenRelease, X: int(last[0]), Y: int(last[1])}, r.now)
	}
	r.a.TakeDirty()
}

func line(x0, y0, x1, y1 float64, n int) [][2]float64 {
	var out [][2]float64
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		out = append(out, [2]float64{x0 + (x1-x0)*t, y0 + (y1-y0)*t})
	}
	return out
}

// tapPen taps with the pen through qtfb, as AppLoad forwards it.
func (r *rig) tapPen(x, y int) {
	r.now = r.now.Add(50 * time.Millisecond)
	r.a.Qtfb(qtfb.Input{Type: qtfb.PenPress, X: x, Y: y}, r.now)
	r.a.Qtfb(qtfb.Input{Type: qtfb.PenRelease, X: x, Y: y}, r.now.Add(60*time.Millisecond))
	r.now = r.now.Add(100 * time.Millisecond)
}

func (r *rig) tapButton(id ButtonID) {
	b := ButtonRect(id)
	r.tapPen((b.X0+b.X1)/2, (b.Y0+b.Y1)/2)
}

func (r *rig) shot(name string) {
	r.a.Flush()
	dir := os.Getenv("ATELIER_SHOTS")
	if dir == "" {
		return
	}
	img := image.NewGray(image.Rect(0, 0, ScreenW, ScreenH))
	for y := 0; y < ScreenH; y++ {
		for x := 0; x < ScreenW; x++ {
			img.Pix[y*ScreenW+x] = r.a.Scr.Get(x, y)
		}
	}
	f, _ := os.Create(filepath.Join(dir, name))
	png.Encode(f, img)
	f.Close()
}

func (r *rig) layerInk() int {
	n := 0
	for _, l := range r.a.doc.Layers {
		for _, t := range l.Tiles {
			if t != nil {
				for _, al := range t.A {
					if al > 0 {
						n++
					}
				}
			}
		}
	}
	return n
}

func TestRailIsOneColumnOnTheRight(t *testing.T) {
	prev := paint.Rect{}
	for id := ButtonID(0); id < btnCount; id++ {
		r := ButtonRect(id)
		if r.X0 != btnX || float64(r.X0) < 0.85*ScreenW {
			t.Fatalf("%s at x %d", captions[id], r.X0)
		}
		if r.Y0 < infoRect().Y1 {
			t.Fatalf("%s overlaps the info block", captions[id])
		}
		if id > 0 && prev.Y0-r.Y1 > 40 {
			t.Fatalf("%s is %d px above the previous button", captions[id], prev.Y0-r.Y1)
		}
		prev = r
	}
}

func TestPenStrokeNeedsQtfbConfirmation(t *testing.T) {
	r := newRig(t)
	// Drawn at once, rolled back when qtfb never forwards its press.
	r.stroke(line(100, 100, 600, 400, 80), 3000, false)
	if r.layerInk() == 0 {
		t.Fatal("stroke not drawn at once")
	}
	r.step(gateWindow + 100*time.Millisecond)
	if n := r.layerInk(); n != 0 {
		t.Fatalf("unconfirmed stroke left %d pixels", n)
	}
	// After that, strokes wait for their press.
	r.stroke(line(100, 100, 600, 400, 80), 3000, false)
	if n := r.layerInk(); n != 0 {
		t.Fatalf("stroke drawn before its press after a rollback: %d pixels", n)
	}
	r.step(gateWindow + 100*time.Millisecond)
	r.stroke(line(100, 100, 600, 400, 80), 3000, true)
	if r.layerInk() == 0 {
		t.Fatal("confirmed stroke painted nothing")
	}
	if !r.a.doc.CanUndo() {
		t.Fatal("stroke not undoable")
	}
}

func TestStrokeOnRailDoesNotPaint(t *testing.T) {
	r := newRig(t)
	r.stroke(line(1300, 300, 1350, 400, 20), 3000, true)
	if r.layerInk() != 0 {
		t.Fatal("stroke on the rail painted")
	}
}

func TestUndoRedoButtons(t *testing.T) {
	r := newRig(t)
	r.stroke(line(100, 100, 600, 400, 80), 3000, true)
	ink := r.layerInk()
	r.tapButton(BtnAnnuler)
	if r.layerInk() != 0 {
		t.Fatal("undo left ink")
	}
	r.tapButton(BtnRetablir)
	if r.layerInk() != ink {
		t.Fatal("redo did not restore the stroke")
	}
}

func TestEveryPanelOpensAndScreens(t *testing.T) {
	r := newRig(t)
	for i, b := range brush.All {
		r.a.set.Brush = b.Kind
		y := 120 + float64(i)*140
		r.stroke(line(60, y, 1100, y+60, 120), 1000+i*250, true)
	}
	r.shot("01-canvas.png")
	for _, id := range []ButtonID{BtnOutil, BtnGris, BtnTaille, BtnDoigt, BtnCalque, BtnVue, BtnSymetrie, BtnExporter, BtnDessins} {
		r.tapButton(id)
		if r.a.panel == panelNone {
			t.Fatalf("%s opened no panel", captions[id])
		}
		if len(r.a.items) == 0 {
			t.Fatalf("%s panel has no items", captions[id])
		}
		for _, it := range r.a.items {
			if !inRect(r.a.panelRect, float64(it.r.X0), float64(it.r.Y0)) || it.r.Y1 > r.a.panelRect.Y1 {
				t.Fatalf("%s item %v outside its panel %v", captions[id], it.r, r.a.panelRect)
			}
		}
		r.shot("panel-" + strings.ToLower(captions[id]) + ".png")
		r.tapButton(id)
		if r.a.panel != panelNone {
			t.Fatalf("%s did not close on a second tap", captions[id])
		}
	}
}

func TestPickBrushFromPanel(t *testing.T) {
	r := newRig(t)
	r.tapButton(BtnOutil)
	it := r.a.items[int(brush.Encre)]
	r.tapPen((it.r.X0+it.r.X1)/2, (it.r.Y0+it.r.Y1)/2)
	if r.a.set.Brush != brush.Encre || r.a.panel != panelNone {
		t.Fatalf("brush %v panel %v", r.a.set.Brush, r.a.panel)
	}
}

func TestLayersAddHideDelete(t *testing.T) {
	r := newRig(t)
	r.tapButton(BtnCalque)
	n := len(r.a.doc.Layers)
	r.a.afterLayers(r.a.addLayer())
	if len(r.a.doc.Layers) != n+1 || r.a.doc.Cur != 2 {
		t.Fatalf("layers %d cur %d", len(r.a.doc.Layers), r.a.doc.Cur)
	}
	r.tapButton(BtnCalque)
	r.stroke(line(100, 100, 600, 400, 50), 3000, true)
	before := append([]uint8(nil), r.a.doc.Flat...)
	l := r.a.doc.Layer()
	r.a.doc.Begin()
	r.a.doc.SetProps(l, paint.LayerProps{Name: l.Name, Visible: false, Opacity: l.Opacity})
	r.a.afterLayers(r.a.doc.Commit())
	if bytes.Equal(before, r.a.doc.Flat) {
		t.Fatal("hiding the layer changed nothing")
	}
	r.a.undo()
	if !bytes.Equal(before, r.a.doc.Flat) {
		t.Fatal("undo of hide did not restore")
	}
	r.a.afterLayers(r.a.deleteLayer())
	if len(r.a.doc.Layers) != n {
		t.Fatal("delete failed")
	}
	r.a.undo()
	if len(r.a.doc.Layers) != n+1 || !bytes.Equal(before, r.a.doc.Flat) {
		t.Fatal("undo of delete failed")
	}
}

func TestMergeDownKeepsLook(t *testing.T) {
	r := newRig(t)
	r.stroke(line(100, 100, 600, 400, 50), 3000, true)
	before := append([]uint8(nil), r.a.doc.Flat...)
	r.a.afterLayers(r.a.mergeDown())
	if len(r.a.doc.Layers) != 2 {
		t.Fatal("merge did not remove a layer")
	}
	diff := 0
	for i := range before {
		if d := int(before[i]) - int(r.a.doc.Flat[i]); d > 2 || d < -2 {
			diff++
		}
	}
	if diff > 0 {
		t.Fatalf("merge changed %d pixels", diff)
	}
}

func (r *rig) touchEv(typ, id int, x, y float64) {
	r.a.Qtfb(qtfb.Input{Type: typ, Dev: id, X: int(x), Y: int(y)}, r.now)
	if typ == qtfb.TouchRelease {
		// A release counts once no press of the same finger follows.
		r.now = r.now.Add(releaseGrace + 10*time.Millisecond)
		r.a.Tick(r.now)
	}
}

func TestPinchZoomsAndTwoFingerTapUndoes(t *testing.T) {
	r := newRig(t)
	z0 := r.a.view.Zoom
	r.touchEv(qtfb.TouchPress, 1, 400, 900)
	r.touchEv(qtfb.TouchPress, 2, 800, 900)
	for i := 1; i <= 10; i++ {
		r.now = r.now.Add(30 * time.Millisecond)
		r.touchEv(qtfb.TouchUpdate, 1, 400-float64(i)*20, 900)
		r.touchEv(qtfb.TouchUpdate, 2, 800+float64(i)*20, 900)
		r.a.Tick(r.now)
	}
	r.shot("pinch-outline.png")
	r.touchEv(qtfb.TouchRelease, 1, 200, 900)
	r.touchEv(qtfb.TouchRelease, 2, 1000, 900)
	if r.a.view.Zoom <= z0*1.5 {
		t.Fatalf("zoom %v from %v", r.a.view.Zoom, z0)
	}
	r.shot("pinch-done.png")

	r.stroke(line(100, 100, 600, 400, 50), 3000, true)
	r.now = r.now.Add(time.Second)
	r.touchEv(qtfb.TouchPress, 3, 400, 900)
	r.touchEv(qtfb.TouchPress, 4, 600, 900)
	r.now = r.now.Add(120 * time.Millisecond)
	r.touchEv(qtfb.TouchRelease, 3, 400, 900)
	r.touchEv(qtfb.TouchRelease, 4, 600, 900)
	if r.layerInk() != 0 {
		t.Fatal("two-finger tap did not undo")
	}
}

func TestSecondFingerCancelsSmudge(t *testing.T) {
	r := newRig(t)
	r.stroke(line(100, 300, 1100, 300, 100), 4000, true)
	before := append([]uint8(nil), r.a.doc.Flat...)
	undo := r.a.doc.History().Len()
	r.a.set.Finger = FingerSmudge
	r.now = r.now.Add(time.Second)
	r.touchEv(qtfb.TouchPress, 1, 300, 200)
	for i := 1; i <= 10; i++ {
		r.now = r.now.Add(20 * time.Millisecond)
		r.touchEv(qtfb.TouchUpdate, 1, 300, 200+float64(i)*20)
		r.a.Tick(r.now)
	}
	r.shot("smudge.png")
	r.a.Flush()
	if bytes.Equal(before, r.a.doc.Flat) {
		t.Fatal("finger did not smudge")
	}
	r.touchEv(qtfb.TouchPress, 2, 700, 600)
	if !bytes.Equal(before, r.a.doc.Flat) {
		t.Fatal("second finger did not roll the smudge back")
	}
	r.touchEv(qtfb.TouchRelease, 1, 300, 400)
	r.touchEv(qtfb.TouchRelease, 2, 700, 600)
	if r.a.doc.History().Len() != undo {
		t.Fatal("cancelled smudge left an undo step")
	}
}

func TestTouchIgnoredWhilePenHovers(t *testing.T) {
	r := newRig(t)
	r.a.set.Finger = FingerPaint
	r.a.Pen(PenReport{X: 500, Y: 500, InRange: true, Time: r.now})
	r.touchEv(qtfb.TouchPress, 1, 300, 200)
	for i := 1; i <= 10; i++ {
		r.now = r.now.Add(20 * time.Millisecond)
		r.touchEv(qtfb.TouchUpdate, 1, 300, 200+float64(i)*20)
	}
	r.touchEv(qtfb.TouchRelease, 1, 300, 400)
	if r.layerInk() != 0 {
		t.Fatal("palm painted while the pen hovered")
	}
}

func TestSwipeUpFromBottomCloses(t *testing.T) {
	r := newRig(t)
	r.a.set.Finger = FingerPaint
	r.touchEv(qtfb.TouchPress, 1, 600, ScreenH-20)
	for i := 1; i <= 10; i++ {
		r.now = r.now.Add(20 * time.Millisecond)
		r.touchEv(qtfb.TouchUpdate, 1, 600, ScreenH-20-float64(i)*50)
	}
	r.touchEv(qtfb.TouchRelease, 1, 600, ScreenH-520)
	if !r.a.Closed() {
		t.Fatal("not closed")
	}
	if r.layerInk() != 0 {
		t.Fatal("close swipe painted")
	}
}

func TestSaveAndReopen(t *testing.T) {
	r := newRig(t)
	r.stroke(line(100, 100, 600, 400, 80), 3000, true)
	r.a.afterLayers(r.a.addLayer())
	r.a.set.Brush = brush.Fusain
	r.stroke(line(200, 800, 900, 900, 80), 4000, true)
	want := append([]uint8(nil), r.a.doc.Flat...)
	r.a.Close()
	a2 := New(r.a.cfg, &fakeOut{})
	if len(a2.doc.Layers) != 4 || !bytes.Equal(want, a2.doc.Flat) {
		t.Fatalf("reopened drawing differs (layers %d)", len(a2.doc.Layers))
	}
	if a2.set.Brush != brush.Fusain {
		t.Fatal("settings not kept")
	}
	// Delete a layer, save, reopen: the layer's files go away.
	a2.afterLayers(a2.deleteLayer())
	a2.Close()
	a3 := New(r.a.cfg, &fakeOut{})
	if len(a3.doc.Layers) != 3 {
		t.Fatalf("layers after delete %d", len(a3.doc.Layers))
	}
}

func TestAutosaveAfterIdle(t *testing.T) {
	r := newRig(t)
	r.stroke(line(100, 100, 600, 400, 80), 3000, true)
	r.step(3 * time.Second)
	for i := 0; i < 200 && !r.a.saved; i++ {
		time.Sleep(5 * time.Millisecond)
		r.step(10 * time.Millisecond)
	}
	if !r.a.saved {
		t.Fatal("not saved after idle")
	}
	if _, err := os.Stat(filepath.Join(r.dir, "data", "drawings", r.a.docID, "doc.json")); err != nil {
		t.Fatal(err)
	}
}

func TestExports(t *testing.T) {
	r := newRig(t)
	r.stroke(line(100, 100, 600, 400, 80), 3000, true)
	r.a.exportPNG()
	m, _ := filepath.Glob(filepath.Join(r.dir, "atelier-*.png"))
	if len(m) != 1 {
		t.Fatalf("png exports %v", m)
	}
	r.a.exportNotebook()
	m, _ = filepath.Glob(filepath.Join(r.dir, "xochitl", "*.metadata"))
	if len(m) != 1 {
		t.Fatalf("notebook files %v", m)
	}
	pdf, err := os.ReadFile(strings.TrimSuffix(m[0], ".metadata") + ".pdf")
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) || !bytes.HasSuffix(pdf, []byte("%%EOF\n")) {
		t.Fatalf("bad pdf: %v", err)
	}
	if os.Getenv("ATELIER_SHOTS") != "" {
		os.WriteFile(filepath.Join(os.Getenv("ATELIER_SHOTS"), "export.pdf"), pdf, 0o644)
	}
}

func TestSymmetryAxesAndPipette(t *testing.T) {
	r := newRig(t)
	r.a.set.Sym = brush.SymRadial8
	r.a.set.Brush = brush.Encre
	r.a.RenderAll()
	r.stroke(line(450, 700, 560, 760, 40), 3500, true)
	r.shot("symmetry.png")
	r.a.pipette = true
	r.a.set.Gray = 9
	x, y := r.a.view.ToScreen(float64(r.a.doc.W)/2+300, float64(r.a.doc.H)/2+300)
	_ = math.Abs
	r.stroke([][2]float64{{x, y}, {x, y}}, 3000, true)
	if r.a.set.Gray != 15 || r.a.pipette {
		t.Fatalf("pipette on white gave grey %d", r.a.set.Gray)
	}
}

func (r *rig) tapFinger(x, y int) {
	r.now = r.now.Add(50 * time.Millisecond)
	r.touchEv(qtfb.TouchPress, 9, float64(x), float64(y))
	r.now = r.now.Add(60 * time.Millisecond)
	r.touchEv(qtfb.TouchRelease, 9, float64(x), float64(y))
	r.now = r.now.Add(100 * time.Millisecond)
}

func TestFingerTapsInPanels(t *testing.T) {
	r := newRig(t)
	b := ButtonRect(BtnOutil)
	r.tapFinger((b.X0+b.X1)/2, (b.Y0+b.Y1)/2)
	it := r.a.items[int(brush.Fusain)]
	r.tapFinger((it.r.X0+it.r.X1)/2, (it.r.Y0+it.r.Y1)/2)
	if r.a.set.Brush != brush.Fusain || r.a.panel != panelNone {
		t.Fatalf("brush %v panel %v", r.a.set.Brush, r.a.panel)
	}
}

func TestTrustedStrokeDrawsAtOnceAndRollsBackWithoutPress(t *testing.T) {
	r := newRig(t)
	r.tapButton(BtnEcran) // any qtfb input: the window is in front
	// No qtfb press for this stroke: it draws at once, then rolls back.
	r.stroke(line(100, 100, 600, 400, 40), 3000, false)
	if r.layerInk() == 0 {
		t.Fatal("trusted stroke did not draw at once")
	}
	r.step(gateWindow + 100*time.Millisecond)
	if r.layerInk() != 0 || r.a.doc.CanRedo() {
		t.Fatal("unconfirmed stroke not rolled back")
	}
	// Now untrusted: the next one waits for its press.
	r.stroke(line(100, 100, 600, 400, 40), 3000, false)
	if r.layerInk() != 0 {
		t.Fatal("untrusted stroke drew before confirmation")
	}
}

func TestDirtyRectsStayApart(t *testing.T) {
	r := newRig(t)
	r.a.TakeDirty()
	r.tapButton(BtnEcran)
	r.a.TakeDirty()
	r.stroke(line(100, 100, 200, 150, 20), 3000, true)
	for _, d := range r.a.TakeDirty() {
		if d.X0 < CanvasW && d.X1 > railX+10 {
			t.Fatalf("one rectangle spans canvas and rail: %v", d)
		}
	}
}

func TestStrokeLogReplaysTheStroke(t *testing.T) {
	r := newRig(t)
	r.a.set.Brush = brush.Encre
	r.stroke(line(100, 100, 600, 400, 60), 3000, true)
	want := append([]uint8(nil), r.a.doc.Flat...)
	r.tapButton(BtnAnnuler)
	b, err := os.ReadFile(filepath.Join(r.dir, "data", "drawings", r.a.docID, "strokes.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[1], `"op":"undo"`) {
		t.Fatalf("log %q", lines)
	}
	var e logEntry
	if err := json.Unmarshal([]byte(lines[0]), &e); err != nil || e.Stroke == nil || len(e.Stroke.Points) < 50 {
		t.Fatalf("entry %+v %v", e, err)
	}
	if e.Stroke.Points[len(e.Stroke.Points)-1].T <= 0 {
		t.Fatal("no time in the points")
	}
	// Replaying the record on the undone drawing paints the same pixels.
	k, _ := brush.KindByName(e.Stroke.Brush)
	d := r.a.doc
	d.Begin()
	g := brush.NewGroup(d, d.Layer(), brush.Get(k), brush.Params{Size: e.Stroke.Size, Opacity: e.Stroke.Opacity, Value: e.Stroke.Value},
		brush.SymNone, float64(d.W)/2, float64(d.H)/2, 1)
	for _, s := range e.Stroke.Points {
		g.Add(s)
	}
	g.End()
	d.Commit()
	d.Composite(d.Bounds())
	// Rounding is randomised, so pixels may differ by one or two levels.
	for i := range want {
		if dv := int(want[i]) - int(d.Flat[i]); dv > 3 || dv < -3 {
			t.Fatalf("replay differs at %d: %d vs %d", i, want[i], d.Flat[i])
		}
	}
}

func TestBudgetRefusesSavesAndExports(t *testing.T) {
	r := newRig(t)
	r.a.cfg.FreeBytes = func() int64 { return MinFree + 1000 } // 1 kB above the floor
	r.stroke(line(100, 100, 600, 400, 60), 3000, true)
	r.a.exportPNG()
	if m, _ := filepath.Glob(filepath.Join(r.dir, "atelier-*.png")); len(m) != 0 {
		t.Fatal("PNG written below the free-space floor")
	}
	if !strings.Contains(r.a.msg, "1,5 Go") {
		t.Fatalf("message %q", r.a.msg)
	}
	r.step(3 * time.Second)
	if _, err := os.Stat(filepath.Join(r.dir, "data", "drawings", r.a.docID, "doc.json")); err == nil {
		t.Fatal("drawing saved below the free-space floor")
	}
	r.a.cfg.FreeBytes = nil
	r.a.used.Store(Budget - 1000)
	r.a.exportPNG()
	if !strings.Contains(r.a.msg, "Atelier plein") {
		t.Fatalf("message %q", r.a.msg)
	}
}

func TestDeleteDrawingNeedsTwoTaps(t *testing.T) {
	r := newRig(t)
	r.stroke(line(100, 100, 600, 400, 30), 3000, true)
	first := r.a.docID
	r.now = r.now.Add(2 * time.Second)
	r.a.openDrawing("") // second drawing, the first is saved
	r.tapButton(BtnDessins)
	tap := func(i int) {
		it := r.a.items[i]
		r.tapPen((it.r.X0+it.r.X1)/2, (it.r.Y0+it.r.Y1)/2)
	}
	tap(1) // Supprimer un dessin…
	var idx int
	for i, di := range r.a.listDrawings() {
		if di.ID == first {
			idx = 2 + i
		}
	}
	tap(idx)
	if _, err := os.Stat(filepath.Join(r.dir, "data", "drawings", first)); err != nil {
		t.Fatal("deleted on the first tap")
	}
	tap(idx)
	if _, err := os.Stat(filepath.Join(r.dir, "data", "drawings", first)); err == nil {
		t.Fatal("not deleted on the second tap")
	}
}

func TestFingerPaintsByDefault(t *testing.T) {
	r := newRig(t)
	r.touchEv(qtfb.TouchPress, 1, 300, 600)
	for i := 1; i <= 10; i++ {
		r.now = r.now.Add(20 * time.Millisecond)
		r.touchEv(qtfb.TouchUpdate, 1, 300+float64(i)*30, 600)
		r.a.Tick(r.now)
	}
	r.touchEv(qtfb.TouchRelease, 1, 600, 600)
	r.a.TakeDirty()
	if r.layerInk() == 0 {
		t.Fatal("a finger stroke drew nothing")
	}
}

func TestReleasePressBurstKeepsTheGesture(t *testing.T) {
	r := newRig(t)
	z0 := r.a.view.Zoom
	r.touchEv(qtfb.TouchPress, 1, 400, 900)
	r.touchEv(qtfb.TouchPress, 2, 800, 900)
	for i := 1; i <= 10; i++ {
		r.now = r.now.Add(30 * time.Millisecond)
		if i == 5 {
			// AppLoad's burst: both fingers released and pressed again.
			r.a.Qtfb(qtfb.Input{Type: qtfb.TouchRelease, Dev: 1, X: 300, Y: 900}, r.now)
			r.a.Qtfb(qtfb.Input{Type: qtfb.TouchRelease, Dev: 2, X: 900, Y: 900}, r.now)
			r.a.Qtfb(qtfb.Input{Type: qtfb.TouchPress, Dev: 1, X: 300, Y: 900}, r.now)
			r.a.Qtfb(qtfb.Input{Type: qtfb.TouchPress, Dev: 2, X: 900, Y: 900}, r.now)
		}
		r.touchEv(qtfb.TouchUpdate, 1, 400-float64(i)*20, 900)
		r.touchEv(qtfb.TouchUpdate, 2, 800+float64(i)*20, 900)
		r.a.Tick(r.now)
	}
	r.touchEv(qtfb.TouchRelease, 1, 200, 900)
	r.touchEv(qtfb.TouchRelease, 2, 1000, 900)
	if r.a.view.Zoom <= z0*1.5 {
		t.Fatalf("zoom %v from %v: the burst ended the pinch", r.a.view.Zoom, z0)
	}
}

func TestFingerStrokeFollowsTheFinger(t *testing.T) {
	r := newRig(t)
	r.touchEv(qtfb.TouchPress, 1, 200, 400)
	for i := 1; i <= 20; i++ {
		r.now = r.now.Add(15 * time.Millisecond)
		y := 400 + 200*math.Sin(float64(i)/20*math.Pi)
		r.touchEv(qtfb.TouchUpdate, 1, 200+float64(i)*30, y)
	}
	r.touchEv(qtfb.TouchRelease, 1, 800, 400)
	r.a.TakeDirty()
	// The middle of the arc is inked, not the straight chord under it.
	d := r.a.doc
	ax, ay := r.a.view.ToDoc(500, 600)
	cx, cy := r.a.view.ToDoc(500, 400)
	_, arc := d.Pixel(d.Layer(), int(ax), int(ay))
	_, chord := d.Pixel(d.Layer(), int(cx), int(cy))
	if arc == 0 || chord != 0 {
		t.Fatalf("arc alpha %d, chord alpha %d", arc, chord)
	}
}

func TestFingerStrokeUsesTouchscreenFrames(t *testing.T) {
	r := newRig(t)
	r.touchEv(qtfb.TouchPress, 1, 200, 400)
	// qtfb then jumps straight to the end, as when xochitl is busy; the
	// touchscreen reported the whole arc.
	for i := 1; i <= 20; i++ {
		r.now = r.now.Add(10 * time.Millisecond)
		y := 400 + 200*math.Sin(float64(i)/20*math.Pi)
		r.a.TouchFrame([]Contact{{Slot: 0, X: 200 + float64(i)*30, Y: y, Pressure: 70}}, r.now)
	}
	r.touchEv(qtfb.TouchUpdate, 1, 800, 400)
	r.touchEv(qtfb.TouchRelease, 1, 800, 400)
	r.a.TakeDirty()
	d := r.a.doc
	ax, ay := r.a.view.ToDoc(500, 600)
	cx, cy := r.a.view.ToDoc(500, 400)
	_, arc := d.Pixel(d.Layer(), int(ax), int(ay))
	_, chord := d.Pixel(d.Layer(), int(cx), int(cy))
	if arc == 0 || chord != 0 {
		t.Fatalf("arc alpha %d, chord alpha %d", arc, chord)
	}
}
