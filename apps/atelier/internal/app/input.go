package app

import (
	"fmt"
	"log"
	"math"
	"time"

	"atelier/internal/brush"
	"atelier/internal/paint"
	"atelier/internal/qtfb"
)

// PenReport is one digitizer report (one evdev SYN) in screen pixels.
type PenReport struct {
	X, Y     float64
	Pressure int // 0..4095
	TiltX    int // hundredths of a degree, raw digitizer axes
	TiltY    int
	Touch    bool // tip on the surface
	InRange  bool // pen or rubber near the surface
	Rubber   bool
	Time     time.Time
}

// gateWindow is how long a pen stroke read from evdev waits for qtfb to
// confirm that our window received the same pen press. qtfb input can lag
// by hundreds of milliseconds while xochitl is busy.
const gateWindow = 2 * time.Second

type penState struct {
	down       bool
	trusted    bool // drawn at once, checked against qtfb afterwards
	start      time.Time
	pending    []PenReport
	confirmed  bool
	upPending  bool // pen lifted before the gate confirmed
	onCanvas   bool
	group      *brush.Group
	nearUntil  time.Time // palm rejection: touches ignored until then
	lastPress  time.Time // last qtfb pen press
	pressX     float64   // qtfb pen press position, for taps
	pressY     float64
	pressValid bool
}

// FastWanted reports whether the fast pen waveform should be on: the pen
// is near or drawing, or a finger draws or moves the view.
func (a *App) FastWanted(now time.Time) bool {
	return a.pen.down || now.Before(a.pen.nearUntil) || a.finger != nil || a.gest != nil
}

// pressure maps the raw value to 0..1 with a soft start.
func pressure(raw int) float64 {
	p := float64(raw) / 4095
	return math.Pow(math.Max(0, math.Min(1, p)), 1.2)
}

// docSample converts a report to the drawing. Raw tilt X runs along the
// screen's vertical axis (upwards) and raw tilt Y along the horizontal.
func (a *App) docSample(r PenReport) brush.Sample {
	dx, dy := a.view.ToDoc(r.X, r.Y)
	return brush.Sample{X: dx, Y: dy, P: pressure(r.Pressure),
		TX: float64(r.TiltY) / 100, TY: -float64(r.TiltX) / 100}
}

// Pen handles a digitizer report read from evdev.
func (a *App) Pen(r PenReport) {
	if r.InRange || r.Touch {
		a.pen.nearUntil = r.Time.Add(400 * time.Millisecond)
		a.palmOut()
	}
	ps := &a.pen
	switch {
	case r.Touch && !ps.down:
		*ps = penState{down: true, start: r.Time, nearUntil: ps.nearUntil, lastPress: ps.lastPress,
			pressX: ps.pressX, pressY: ps.pressY, pressValid: ps.pressValid}
		ps.onCanvas = r.X < CanvasW && a.panel == panelNone
		ps.confirmed = !ps.lastPress.Before(r.Time.Add(-30 * time.Millisecond))
		ps.pending = []PenReport{r}
		ps.trusted = !a.distrust
		a.showInput(r)
		if ps.confirmed || ps.trusted {
			a.penStart()
		}
	case r.Touch && ps.down && ps.upPending:
		// The previous stroke lifted before qtfb confirmed it and a new one
		// begins: draw the previous one now (it rolls back if its press
		// never comes) and start the new one.
		ps.trusted = true
		a.penStart()
		a.Pen(r)
		return
	case r.Touch && ps.down:
		a.showInputThrottled(r)
		if !ps.confirmed && !ps.trusted {
			ps.pending = append(ps.pending, r)
			return
		}
		a.penSample(r)
	case !r.Touch && ps.down:
		if !ps.confirmed && !ps.trusted {
			ps.upPending = true
			return
		}
		a.penUp()
	}
}

// penStart draws what was buffered: once qtfb has shown the press is
// ours, or at once while the window is known to be in front.
func (a *App) penStart() {
	ps := &a.pen
	pend := ps.pending
	ps.pending = nil
	for _, r := range pend {
		a.penSample(r)
	}
	if ps.upPending {
		a.penUp()
	}
}

func (a *App) penSample(r PenReport) {
	ps := &a.pen
	if !ps.onCanvas {
		return
	}
	if ps.group == nil {
		if a.pipette {
			a.pickGray(r.X, r.Y)
			ps.onCanvas = false
			return
		}
		if !a.doc.Layer().Visible {
			a.setMsg("Calque masqué : rendez-le visible pour peindre")
			ps.onCanvas = false
			return
		}
		k := a.set.Brush
		if r.Rubber {
			k = brush.Gomme
		}
		a.doc.Begin()
		a.seed++
		ps.group = brush.NewGroup(a.doc, a.doc.Layer(), brush.Get(k), a.params(k), a.set.Sym,
			float64(a.doc.W)/2, float64(a.doc.H)/2, a.seed)
		a.startRecord(k, false, ps.start)
		a.touched()
	}
	s := a.docSample(r)
	s.T = float64(r.Time.Sub(ps.start).Microseconds()) / 1000
	ps.group.Add(s)
	a.recordSample(s)
	a.docChanged(ps.group.Dirty())
}

func (a *App) penUp() {
	ps := &a.pen
	ps.down = false
	ps.upPending = false
	if ps.group != nil {
		a.endPenStroke()
		if !ps.confirmed {
			a.unconfirmed = &strokeCheck{start: ps.start, act: a.doc.History().Top()}
		}
	}
}

// strokeCheck is a finished stroke drawn before qtfb confirmed it.
type strokeCheck struct {
	start time.Time
	act   *paint.Action // its undo step, nil if it changed nothing
}

// penPressed is a qtfb pen press: it confirms the oldest stroke waiting.
func (a *App) penPressed() {
	if a.unconfirmed != nil {
		a.unconfirmed = nil
		return
	}
	ps := &a.pen
	if ps.down && !ps.confirmed {
		ps.confirmed = true
		if !ps.trusted {
			a.penStart()
		}
	}
}

// startRecord opens the input record of a stroke.
func (a *App) startRecord(k brush.Kind, finger bool, start time.Time) {
	p := a.params(k)
	a.rec = &brush.Record{Brush: brush.Get(k).Name, Size: p.Size, Opacity: p.Opacity, Value: p.Value,
		Layer: a.doc.Layer().ID, Symmetry: brush.SymmetryNames[a.set.Sym], Finger: finger}
	a.recStart = start
}

func (a *App) recordSample(s brush.Sample) {
	if a.rec != nil {
		a.rec.Points = append(a.rec.Points, s)
	}
}

// commitStroke closes the undo action of a stroke and logs its record when
// it changed the drawing.
func (a *App) commitStroke() {
	n := a.doc.History().Len()
	a.doc.Commit()
	if a.rec != nil && a.doc.History().Len() > n {
		a.logOp(logEntry{Op: "stroke", Stroke: a.rec})
	}
	a.rec = nil
}

func (a *App) endPenStroke() {
	ps := &a.pen
	ps.group.End()
	a.docChanged(ps.group.Dirty())
	ps.group = nil
	a.commitStroke()
	a.touched()
	a.renderButton(BtnAnnuler)
	a.renderButton(BtnRetablir)
}

func (a *App) penTick(now time.Time) {
	ps := &a.pen
	if ps.down && !ps.confirmed && now.Sub(ps.start) > gateWindow {
		log.Printf("pen stroke dropped: no qtfb press within %v", gateWindow)
		if ps.group != nil {
			ps.group = nil
			a.rec = nil
			a.Flush()
			a.redrawDoc(a.doc.Cancel())
		}
		ps.down, ps.pending, ps.upPending, ps.onCanvas = false, nil, false, false
		a.distrust = true
	}
	// Postponed while another stroke is open: Undo would commit and revert
	// that one instead.
	if u := a.unconfirmed; u != nil && now.Sub(u.start) > gateWindow && !a.doc.Recording() {
		a.unconfirmed = nil
		a.distrust = true
		if u.act != nil && a.doc.History().Top() == u.act {
			log.Printf("pen stroke rolled back: no qtfb press within %v", gateWindow)
			a.afterHistory(a.doc.Undo())
			a.logOp(logEntry{Op: "undo"})
			a.doc.DropRedo()
			a.renderButton(BtnRetablir)
		}
	}
	if !ps.down && ps.upPending {
		ps.upPending = false
	}
}

// pickGray takes the grey under a screen point as the paint grey.
func (a *App) pickGray(x, y float64) {
	dx, dy := a.view.ToDoc(x, y)
	ix, iy := int(dx), int(dy)
	a.pipette = false
	if ix >= 0 && iy >= 0 && ix < a.doc.W && iy < a.doc.H {
		v := a.doc.Flat[iy*a.doc.W+ix]
		a.set.Gray = (int(v) + 8) / 17
		a.saveSettings()
	}
	a.renderButton(BtnGris)
	a.renderInfo()
}

func (a *App) showInputThrottled(r PenReport) { a.showInput(r) }

// showInput updates the input line; the info block is redrawn once the
// pen lifts, so text rendering never delays ink.
func (a *App) showInput(r PenReport) {
	s := a.docSample(r)
	alt := 90 - math.Min(math.Hypot(s.TX, s.TY), 90)
	tool := "stylet"
	if r.Rubber {
		tool = "gomme"
	}
	a.inputLine = fmt.Sprintf("%s %.2f · %d°", tool, s.P, int(math.Round(alt)))
	a.infoStale = true
}

// Qtfb handles input forwarded by AppLoad: proof for the pen gate, taps
// on the rail and panels, and every touch.
func (a *App) Qtfb(in qtfb.Input, now time.Time) {
	a.distrust = false
	switch in.Type {
	case qtfb.PenPress:
		a.pen.lastPress = now
		a.pen.pressX, a.pen.pressY, a.pen.pressValid = float64(in.X), float64(in.Y), true
		a.penPressed()
		if a.panel != panelNone && !inRect(a.panelRect, float64(in.X), float64(in.Y)) && in.X < CanvasW {
			a.closePanel()
		}
	case qtfb.PenUpdate:
	case qtfb.PenRelease:
		if a.pen.pressValid && math.Hypot(float64(in.X)-a.pen.pressX, float64(in.Y)-a.pen.pressY) < 40 {
			a.tap(a.pen.pressX, a.pen.pressY, false)
		}
		a.pen.pressValid = false
	case qtfb.TouchPress, qtfb.TouchUpdate, qtfb.TouchRelease:
		a.touch(in, now)
	}
}

// tap handles a tap on the rail or the open panel. Taps on the canvas
// only close a panel (done on press).
func (a *App) tap(x, y float64, finger bool) {
	if a.panel != panelNone && inRect(a.panelRect, x, y) {
		for _, it := range a.items {
			if inRect(it.r, x, y) {
				it.action()
				return
			}
		}
		return
	}
	if x < railX {
		return
	}
	for id := ButtonID(0); id < btnCount; id++ {
		if inRect(ButtonRect(id), x, y) {
			a.button(id)
			return
		}
	}
}

func (a *App) button(id ButtonID) {
	if !a.buttonEnabled(id) {
		return
	}
	switch id {
	case BtnFermer:
		a.Close()
	case BtnAnnuler:
		a.undo()
	case BtnRetablir:
		a.redo()
	case BtnEcran:
		a.closePanel()
		a.RenderAll()
		if a.out != nil {
			a.out.FullRefresh()
		}
	case BtnOutil:
		a.openPanel(panelOutil)
	case BtnGris:
		a.openPanel(panelGris)
	case BtnTaille:
		a.openPanel(panelTaille)
	case BtnDoigt:
		a.openPanel(panelDoigt)
	case BtnCalque:
		a.openPanel(panelCalque)
	case BtnVue:
		a.openPanel(panelVue)
	case BtnSymetrie:
		a.openPanel(panelSymetrie)
	case BtnExporter:
		a.openPanel(panelExporter)
	case BtnDessins:
		a.openPanel(panelDessins)
	}
}

func (a *App) undo() {
	a.endStrokes()
	if a.doc.CanUndo() {
		a.afterHistory(a.doc.Undo())
		a.logOp(logEntry{Op: "undo"})
	}
}

func (a *App) redo() {
	if a.doc.CanRedo() {
		a.afterHistory(a.doc.Redo())
		a.logOp(logEntry{Op: "redo"})
	}
}

func (a *App) afterHistory(r paint.Rect) {
	a.touched()
	a.redrawDoc(r)
	if a.panel == panelCalque {
		a.refreshPanel()
	}
	for _, b := range []ButtonID{BtnAnnuler, BtnRetablir, BtnCalque} {
		a.renderButton(b)
	}
	a.renderInfo()
}

// --- touch ---

type touch struct {
	id             int
	x0, y0, x, y   float64
	t0, last       time.Time
	onCanvas, palm bool
}

type gesture struct {
	a, b       int // touch ids
	view0      paint.View
	d0, cx0    float64
	cy0        float64
	start      time.Time
	moved      bool
	lastDraw   time.Time
	pendingOut bool
	tapOK      bool // both fingers landed together: a quick lift is an undo
}

type fingerStroke struct {
	id      int
	start   time.Time
	group   *brush.Group
	started bool
	samples []brush.Sample
	slot    int  // touchscreen slot feeding the stroke, -1 until bound
	evdev   bool // samples come from the touchscreen, not from qtfb
}

// Contact is one finger as the touchscreen reports it, in screen pixels.
type Contact struct {
	Slot           int
	X, Y           float64
	Pressure, Size int
}

// TouchFrame takes one touchscreen report. A finger stroke follows it
// rather than qtfb, which drops intermediate moves while xochitl is busy
// and so turns curves into straight segments. qtfb still decides which
// finger draws and when (taps, gestures, focus).
func (a *App) TouchFrame(cs []Contact, now time.Time) {
	f := a.finger
	if f == nil || f.group == nil {
		return
	}
	if f.slot < 0 {
		t := a.touches[f.id]
		if t == nil {
			return
		}
		// qtfb's press can arrive after the finger has moved on, so the
		// only finger down is taken whatever its distance.
		if len(cs) == 1 {
			f.slot = cs[0].Slot
		}
		best := 200.0
		for _, c := range cs {
			if d := math.Hypot(c.X-t.x, c.Y-t.y); len(cs) > 1 && d < best {
				best, f.slot = d, c.Slot
			}
		}
		if f.slot < 0 {
			return
		}
	}
	for _, c := range cs {
		if c.Slot != f.slot {
			continue
		}
		f.evdev = true
		dx, dy := a.view.ToDoc(c.X, c.Y)
		p := 0.6
		if c.Pressure > 0 {
			p = math.Min(1, 0.2+float64(c.Pressure)/fingerPressureFull)
		}
		s := brush.Sample{X: dx, Y: dy, P: p, T: float64(now.Sub(f.start).Microseconds()) / 1000}
		f.group.Add(s)
		a.recordSample(s)
		a.docChanged(f.group.Dirty())
	}
}

func (a *App) touch(in qtfb.Input, now time.Time) {
	x, y := float64(in.X), float64(in.Y)
	switch in.Type {
	case qtfb.TouchPress:
		// AppLoad re-sends release then press for every finger when another
		// finger lands; a press right after the release of the same finger
		// near the same place continues that touch.
		if old, ok := a.released[in.Dev]; ok && now.Sub(old.at) < releaseGrace &&
			math.Hypot(old.t.x-x, old.t.y-y) < 60 {
			delete(a.released, in.Dev)
			old.t.x, old.t.y, old.t.last = x, y, now
			a.touches[in.Dev] = old.t
			return
		}
		onPanel := a.panel != panelNone && inRect(a.panelRect, x, y)
		t := &touch{id: in.Dev, x0: x, y0: y, x: x, y: y, t0: now, last: now, onCanvas: x < CanvasW && !onPanel}
		a.logTouch(in.X, in.Y)
		if t.onCanvas && now.Before(a.pen.nearUntil) {
			t.palm = true
		}
		a.touches[in.Dev] = t
		a.touchPressed(t, now)
	case qtfb.TouchUpdate:
		t := a.touches[in.Dev]
		if t == nil {
			return
		}
		t.x, t.y, t.last = x, y, now
		a.touchMoved(t, now)
	case qtfb.TouchRelease:
		t := a.touches[in.Dev]
		if t == nil {
			return
		}
		t.x, t.y = x, y
		delete(a.touches, in.Dev)
		a.released[in.Dev] = releasedTouch{t, now}
	}
}

// releaseGrace is how long a release waits for a press of the same finger
// before it counts.
const releaseGrace = 80 * time.Millisecond

type releasedTouch struct {
	t  *touch
	at time.Time
}

// flushReleases applies the releases older than releaseGrace.
func (a *App) flushReleases(now time.Time) {
	for id, r := range a.released {
		if now.Sub(r.at) >= releaseGrace {
			delete(a.released, id)
			a.touchReleased(r.t, r.at)
		}
	}
}

// logTouch writes the pressure and contact size the touchscreen reports
// for a new finger, the data needed to tell fingers from palms.
func (a *App) logTouch(x, y int) {
	if a.cfg.TouchInfo == nil || a.touchLogged >= 200 {
		return
	}
	a.touchLogged++
	if pr, major, ok := a.cfg.TouchInfo(x, y); ok {
		log.Printf("touch at %d,%d: pressure %d, contact size %d", x, y, pr, major)
	} else {
		log.Printf("touch at %d,%d: no touchscreen data", x, y)
	}
}

func (a *App) canvasTouches() []*touch {
	var out []*touch
	for _, t := range a.touches {
		if t.onCanvas && !t.palm {
			out = append(out, t)
		}
	}
	return out
}

func (a *App) touchPressed(t *touch, now time.Time) {
	if !t.onCanvas || t.palm {
		return
	}
	if a.panel != panelNone && !inRect(a.panelRect, t.x, t.y) {
		a.closePanel()
	}
	ct := a.canvasTouches()
	if len(ct) == 2 && a.gest == nil {
		// A second finger: cancel any finger stroke and start pan and zoom.
		if a.finger != nil {
			if a.finger.group != nil {
				a.rec = nil
				a.Flush()
				a.redrawDoc(a.doc.Cancel())
			}
			a.finger = nil
		}
		p, q := ct[0], ct[1]
		a.gest = &gesture{a: p.id, b: q.id, view0: a.view, d0: math.Max(20, math.Hypot(p.x-q.x, p.y-q.y)),
			cx0: (p.x + q.x) / 2, cy0: (p.y + q.y) / 2, start: now,
			tapOK: math.Abs(float64(p.t0.Sub(q.t0))) < float64(150*time.Millisecond)}
		return
	}
	if len(ct) == 1 && a.gest == nil && a.finger == nil && a.set.Finger != FingerNone &&
		t.y < ScreenH-bottomEdge && t.x < CanvasW-40 && !inRect(a.panelRect, t.x, t.y) {
		a.finger = &fingerStroke{id: t.id, start: now, slot: -1}
		a.finger.samples = append(a.finger.samples, a.fingerSample(t, now))
		a.startFinger()
		a.flushFinger()
	}
}

func (a *App) fingerSample(t *touch, now time.Time) brush.Sample {
	dx, dy := a.view.ToDoc(t.x, t.y)
	p := 0.6
	if a.cfg.TouchInfo != nil {
		if pr, _, ok := a.cfg.TouchInfo(int(t.x), int(t.y)); ok && pr > 0 {
			p = math.Min(1, 0.2+float64(pr)/fingerPressureFull)
		}
	}
	st := now
	if a.finger != nil {
		st = a.finger.start
	}
	return brush.Sample{X: dx, Y: dy, P: p, T: float64(now.Sub(st).Microseconds()) / 1000}
}

// fingerPressureFull is the touchscreen pressure read as full strength.
const fingerPressureFull = 120

func (a *App) touchMoved(t *touch, now time.Time) {
	if g := a.gest; g != nil && (t.id == g.a || t.id == g.b) {
		p, q := a.touches[g.a], a.touches[g.b]
		if p == nil || q == nil {
			return
		}
		d := math.Max(20, math.Hypot(p.x-q.x, p.y-q.y))
		cx, cy := (p.x+q.x)/2, (p.y+q.y)/2
		if math.Abs(d-g.d0) > 20 || math.Hypot(cx-g.cx0, cy-g.cy0) > 20 {
			g.moved = true
		}
		z := snapZoom(math.Max(0.25, math.Min(4, g.view0.Zoom*d/g.d0)))
		// Keep the document point under the first centre under the fingers.
		docX, docY := g.view0.ToDoc(g.cx0, g.cy0)
		v := g.view0
		v.Zoom = z
		v.OX, v.OY = docX-cx/z, docY-cy/z
		a.view = v.Clamp(a.doc.W, a.doc.H)
		if g.moved && now.Sub(g.lastDraw) > 250*time.Millisecond {
			g.lastDraw = now
			a.drawOutline()
		} else if g.moved {
			g.pendingOut = true
		}
		return
	}
	if f := a.finger; f != nil && f.id == t.id && !f.evdev {
		f.samples = append(f.samples, a.fingerSample(t, now))
		a.flushFinger()
	}
}

// snapZoom pulls the zoom to 50, 100, 200 or 400 % when within 10 %.
func snapZoom(z float64) float64 {
	for _, s := range []float64{0.5, 1, 2, 4} {
		if math.Abs(z-s)/s < 0.1 {
			return s
		}
	}
	return z
}

// drawOutline shows where the page will be, without its content: redrawing
// the drawing at every move would leave trails on e-ink.
func (a *App) drawOutline() {
	c := canvasRect()
	a.Scr.Fill(c, 200)
	x0, y0 := a.view.ToScreen(0, 0)
	x1, y1 := a.view.ToScreen(float64(a.doc.W), float64(a.doc.H))
	page := paint.Rect{X0: int(x0), Y0: int(y0), X1: int(x1), Y1: int(y1)}.Intersect(c)
	a.Scr.Fill(page, 255)
	ui := paint.Rect{X0: int(x0), Y0: int(y0), X1: int(x1), Y1: int(y1)}
	for _, e := range []paint.Rect{
		{X0: ui.X0, Y0: ui.Y0, X1: ui.X1, Y1: ui.Y0 + 3}, {X0: ui.X0, Y0: ui.Y1 - 3, X1: ui.X1, Y1: ui.Y1},
		{X0: ui.X0, Y0: ui.Y0, X1: ui.X0 + 3, Y1: ui.Y1}, {X0: ui.X1 - 3, Y0: ui.Y0, X1: ui.X1, Y1: ui.Y1},
	} {
		a.Scr.Fill(e.Intersect(c), 0)
	}
	a.markDirty(c)
	a.renderButton(BtnVue)
}

func (a *App) startFinger() {
	f := a.finger
	f.started = true
	if a.pen.group != nil || a.doc.Recording() {
		a.finger = nil
		return
	}
	if !a.doc.Layer().Visible {
		a.setMsg("Calque masqué : rendez-le visible pour peindre")
		a.finger = nil
		return
	}
	k := brush.Estompe
	switch a.set.Finger {
	case FingerSoften:
		k = brush.Melanger
	case FingerPaint:
		k = a.set.Brush
	}
	a.doc.Begin()
	a.seed++
	f.group = brush.NewGroup(a.doc, a.doc.Layer(), brush.Get(k), a.params(k), a.set.Sym,
		float64(a.doc.W)/2, float64(a.doc.H)/2, a.seed)
	a.startRecord(k, true, f.start)
	a.touched()
	a.inputLine = fmt.Sprintf("doigt %.2f", f.samples[len(f.samples)-1].P)
	a.renderInfo()
}

func (a *App) flushFinger() {
	f := a.finger
	if f == nil || f.group == nil {
		return
	}
	for _, s := range f.samples {
		f.group.Add(s)
		a.recordSample(s)
	}
	f.samples = nil
	a.docChanged(f.group.Dirty())
}

func (a *App) endFinger() {
	f := a.finger
	a.finger = nil
	if f.group == nil {
		return
	}
	if a.rec != nil {
		log.Printf("finger stroke: %d points, from the touchscreen: %v", len(a.rec.Points), f.evdev)
	}
	a.flushFinger2(f)
	a.commitStroke()
	a.touched()
	a.renderButton(BtnAnnuler)
	a.renderButton(BtnRetablir)
}

func (a *App) flushFinger2(f *fingerStroke) {
	for _, s := range f.samples {
		f.group.Add(s)
		a.recordSample(s)
	}
	f.group.End()
	a.docChanged(f.group.Dirty())
}

func (a *App) touchReleased(t *touch, now time.Time) {
	moved := math.Hypot(t.x-t.x0, t.y-t.y0)
	// Close: swipe up from the bottom edge.
	if t.y0 >= ScreenH-bottomEdge && t.y0-t.y > ScreenH/5 {
		if a.finger != nil && a.finger.group != nil {
			a.rec = nil
			a.Flush()
			a.redrawDoc(a.doc.Cancel())
		}
		a.finger = nil
		a.Close()
		return
	}
	if g := a.gest; g != nil && (t.id == g.a || t.id == g.b) {
		other := g.a
		if t.id == g.a {
			other = g.b
		}
		if _, still := a.touches[other]; still {
			return
		}
		a.gest = nil
		if !g.moved {
			// Small finger drift: the view never visibly changed.
			a.view = g.view0
		}
		if !g.moved && g.tapOK && now.Sub(g.start) < 400*time.Millisecond {
			a.undo()
			return
		}
		if g.moved {
			a.viewChanged()
		}
		return
	}
	if f := a.finger; f != nil && f.id == t.id {
		if !f.evdev {
			f.samples = append(f.samples, a.fingerSample(t, now))
		}
		if f.group == nil && moved < 10 {
			a.finger = nil
		} else {
			if f.group == nil {
				a.startFinger()
			}
			if a.finger != nil {
				a.endFinger()
			}
		}
		return
	}
	if !t.onCanvas && moved < 40 {
		a.tap(t.x0, t.y0, true)
	}
}

// staleTouch reports a touch whose release was probably lost: the
// touchscreen shows no finger near it for a second, or, without touchscreen
// data, nothing moved for 10 s.
func (a *App) staleTouch(t *touch, now time.Time) bool {
	if a.cfg.TouchInfo != nil {
		_, _, ok := a.cfg.TouchInfo(int(t.x), int(t.y))
		return !ok && now.Sub(t.last) > time.Second
	}
	return now.Sub(t.last) > 10*time.Second
}

func (a *App) touchTick(now time.Time) {
	a.flushReleases(now)
	for id, t := range a.touches {
		if a.staleTouch(t, now) {
			delete(a.touches, id)
			t.onCanvas = true // never a tap
			a.touchReleased(t, now)
		}
	}
	if g := a.gest; g != nil && g.pendingOut && now.Sub(g.lastDraw) > 250*time.Millisecond {
		g.pendingOut = false
		g.lastDraw = now
		a.drawOutline()
	}
}

// palmOut ends finger input when the pen comes near: the hand holding it
// rests on the screen. A finger stroke in progress is rolled back and the
// fingers already down are ignored until lifted.
func (a *App) palmOut() {
	if f := a.finger; f != nil {
		a.finger = nil
		if f.group != nil {
			a.rec = nil
			a.Flush()
			a.redrawDoc(a.doc.Cancel())
		}
	}
	for _, t := range a.touches {
		if a.gest == nil || (t.id != a.gest.a && t.id != a.gest.b) {
			t.palm = true
		}
	}
}
