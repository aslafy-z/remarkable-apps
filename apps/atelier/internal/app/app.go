// Package app is Atelier: the drawing state, the rail and its panels, and
// the handling of pen and touch input. It draws into a paint.Screen and
// tells an Output which rectangles changed; cmd/atelier connects both to
// qtfb and evdev, tests drive it directly.
package app

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"atelier/internal/brush"
	"atelier/internal/paint"
	"atelier/internal/ui"
)

// Output receives screen changes.
type Output interface {
	FullRefresh()
}

// FingerMode is what one finger does on the canvas.
type FingerMode int

// Finger modes, in picker order.
const (
	FingerNone FingerMode = iota
	FingerSmudge
	FingerSoften
	FingerPaint
)

var fingerNames = []string{"Rien", "Estomper", "Mélanger", "Peindre"}

// Config holds the paths the app writes to and its clock.
type Config struct {
	DataDir     string // drawings and settings
	ExportDir   string // PNG exports
	NotebookDir string // xochitl documents, for PDF import
	Now         func() time.Time
	// TouchInfo returns pressure and contact size (0..255) of the finger
	// nearest to a screen point, when the touchscreen reports them.
	TouchInfo func(x, y int) (pressure, major int, ok bool)
	// Screen is drawn into; nil allocates one. On the tablet it is the
	// qtfb shared memory.
	Screen *paint.Screen
	// FreeBytes reports free space for the data directory; nil uses statfs.
	FreeBytes func() int64
}

// Settings persist between sessions.
type Settings struct {
	Brush   brush.Kind
	Sizes   map[string]float64
	Opacity map[string]float64
	Gray    int // 0 black .. 15 white
	Finger  FingerMode
	Sym     brush.Symmetry
	Doc     string
}

// App is the running drawing app.
type App struct {
	cfg  Config
	out  Output
	Scr  *paint.Screen
	text *ui.Text

	doc       *paint.Doc
	docID     string
	view      paint.View
	set       Settings
	dirty     []paint.Rect // screen rectangles changed since TakeDirty
	docDirty  []paint.Rect // document rectangles painted, not yet drawn
	infoStale bool         // info block to redraw once the pen lifts
	closed    bool

	panel     panelKind
	panelRect paint.Rect
	panelBuf  *paint.Screen
	items     []item
	pipette   bool

	inputLine string
	msg       string
	saved     bool // shown in the info block
	editGen   int  // bumped on every change
	saveGen   int  // editGen when the last save started
	lastInput time.Time

	pen penState
	// distrust is set when a stroke got no qtfb press (the window was not
	// in front): later strokes wait for their press until qtfb input comes.
	// Otherwise strokes draw at once and roll back if their press is missing.
	distrust    bool
	unconfirmed *strokeCheck // last stroke, drawn before qtfb confirmed it
	touches     map[int]*touch
	released    map[int]releasedTouch // releases waiting releaseGrace
	gest        *gesture
	finger      *fingerStroke
	seed        uint64

	brushPreview map[brush.Kind]*paint.Doc
	saver        *saver
	savedLayers  map[int]bool // layer ids written by the last save

	// Bytes Atelier uses on the tablet. atomic.Int64 is 8-byte aligned even
	// on 32-bit ARM, where a plain int64 field makes 64-bit atomics panic.
	used        atomic.Int64
	blockedGen  int // editGen of a save refused for lack of room
	rec         *brush.Record
	recStart    time.Time
	touchLogged int    // touches written to the log, capped
	delMode     bool   // Dessins: next tap on a drawing asks to delete it
	delPending  string // drawing whose deletion awaits a second tap
	pngConfirm  bool   // Exporter: next tap deletes the PNG exports
}

// New opens the last drawing, or a new one, and draws the whole screen.
func New(cfg Config, out Output) *App {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	scr := cfg.Screen
	if scr == nil {
		scr = paint.NewScreen(ScreenW, ScreenH)
	}
	a := &App{cfg: cfg, out: out, Scr: scr, text: ui.NewText(),
		touches: map[int]*touch{}, released: map[int]releasedTouch{}, brushPreview: map[brush.Kind]*paint.Doc{}, saved: true}
	a.saver = newSaver()
	a.set = a.loadSettings()
	a.blockedGen = -1
	a.refreshUsage()
	if a.set.Doc != "" {
		if d, v, err := a.loadDoc(a.set.Doc); err == nil {
			a.doc, a.view, a.docID = d, v, a.set.Doc
			a.setupHistory()
		} else {
			log.Printf("open %s: %v", a.set.Doc, err)
		}
	}
	if a.doc == nil {
		a.newDoc()
	}
	a.RenderAll()
	return a
}

// DocW and DocH are the size of a new drawing: twice the canvas area, so
// the whole page shows at 50 %.
const (
	DocW = CanvasW * 2
	DocH = ScreenH * 2
)

func (a *App) newDoc() {
	a.doc = paint.NewDoc(DocW, DocH, 3)
	a.doc.Cur = 1
	a.savedLayers = map[int]bool{}
	a.docID = a.cfg.Now().Format("20060102-150405")
	a.view = paint.Fit(DocW, DocH, CanvasW, ScreenH)
	a.set.Doc = a.docID
	a.saved = false
	a.editGen++
	a.setupHistory()
	a.saveSettings()
}

func (a *App) setupHistory() {
	if a.cfg.DataDir != "" {
		h := a.doc.History()
		h.SpillPath = filepath.Join(a.cfg.DataDir, "undo.bin")
		// The spill file counts against the storage budget.
		h.SpillOK = func(n int64) bool { ok, _ := a.room(n); return ok }
	}
}

// Doc exposes the drawing to tests.
func (a *App) Doc() *paint.Doc { return a.doc }

// View exposes the view to tests.
func (a *App) View() paint.View { return a.view }

// Closed reports whether the user closed the app.
func (a *App) Closed() bool { return a.closed }

// TakeDirty draws the strokes received since the last call and returns
// the screen rectangles to send. They are kept apart rather than merged
// into one box: a box spanning a stroke and the rail would make the UI
// repaint most of the screen.
func (a *App) TakeDirty() []paint.Rect {
	a.Flush()
	r := a.dirty
	a.dirty = nil
	return r
}

// Flush composites and renders the document areas strokes changed. Pen
// reports are applied as they come; drawing waits for this call, so a
// burst of reports costs one redraw.
func (a *App) Flush() {
	rs := a.docDirty
	a.docDirty = nil
	for _, r := range rs {
		a.redrawDoc(r)
	}
	if a.infoStale && !a.pen.down {
		a.renderInfo()
	}
}

func mergeRect(list []paint.Rect, r paint.Rect, slack int) []paint.Rect {
	if r.Empty() {
		return list
	}
	for {
		merged := false
		for i, d := range list {
			if !d.Inset(slack).Intersect(r).Empty() {
				r = r.Union(d)
				list = append(list[:i], list[i+1:]...)
				merged = true
				break
			}
		}
		if !merged {
			break
		}
	}
	return append(list, r)
}

func (a *App) markDirty(r paint.Rect) { a.dirty = mergeRect(a.dirty, r, 16) }

func (a *App) docChanged(rs []paint.Rect) {
	for _, r := range rs {
		a.docDirty = mergeRect(a.docDirty, r, 8)
	}
}

// spec returns the current brush, with its size and opacity settings.
func (a *App) params(k brush.Kind) brush.Params {
	sp := brush.Get(k)
	p := brush.Params{Size: sp.Size, Opacity: sp.Opacity, Value: uint8(a.set.Gray * 17)}
	if v, ok := a.set.Sizes[sp.Name]; ok {
		p.Size = v
	}
	if v, ok := a.set.Opacity[sp.Name]; ok {
		p.Opacity = v
	}
	return p
}

// RenderAll redraws the whole screen.
func (a *App) RenderAll() {
	a.renderCanvas(canvasRect())
	a.renderRail()
	a.markDirty(paint.Rect{X0: 0, Y0: 0, X1: ScreenW, Y1: ScreenH})
}

// renderCanvas draws the drawing into a screen rectangle of the canvas
// area, then the open panel over it.
func (a *App) renderCanvas(r paint.Rect) {
	r = r.Intersect(canvasRect())
	if r.Empty() {
		return
	}
	a.doc.Render(a.Scr, a.view, r)
	a.drawAxes(r)
	if a.panel != panelNone {
		a.blitPanel(r)
	}
	a.markDirty(r)
}

// redrawDoc recomposites a document rectangle and shows it.
func (a *App) redrawDoc(r paint.Rect) {
	if r.Empty() {
		return
	}
	a.doc.Composite(r)
	a.renderCanvas(a.view.DocToScreen(r))
}

// drawAxes marks the symmetry centre with short ticks inside the page
// edges, so they never cover the middle of the drawing.
func (a *App) drawAxes(r paint.Rect) {
	if a.set.Sym == brush.SymNone {
		return
	}
	cx, cy := a.view.ToScreen(float64(a.doc.W)/2, float64(a.doc.H)/2)
	left, top := a.view.ToScreen(0, 0)
	right, bot := a.view.ToScreen(float64(a.doc.W), float64(a.doc.H))
	x, y := int(cx), int(cy)
	l, t, rr, b := max(int(left), 0), max(int(top), 0), min(int(right), CanvasW), min(int(bot), ScreenH)
	for _, tk := range []paint.Rect{
		{X0: x - 2, Y0: t, X1: x + 2, Y1: t + 24}, {X0: x - 2, Y0: b - 24, X1: x + 2, Y1: b},
		{X0: l, Y0: y - 2, X1: l + 24, Y1: y + 2}, {X0: rr - 24, Y0: y - 2, X1: rr, Y1: y + 2},
	} {
		a.Scr.Fill(tk.Intersect(r), 0)
	}
}

// renderRail draws the info block and every button.
func (a *App) renderRail() {
	a.Scr.Fill(railRect(), 255)
	a.Scr.Fill(paint.Rect{X0: railX, Y0: 0, X1: railX + 2, Y1: ScreenH}, 0)
	a.renderInfo()
	for id := ButtonID(0); id < btnCount; id++ {
		a.renderButton(id)
	}
	a.markDirty(railRect())
}

func (a *App) renderInfo() {
	a.infoStale = false
	r := infoRect()
	a.Scr.Fill(r, 255)
	x := btnX
	y := 52
	a.text.Draw(a.Scr, "Atelier", x, y, 30, true, 0)
	y += 44
	line := func(s string, bold bool) {
		for _, l := range a.text.Wrap(s, 20, bold, btnW) {
			if y > r.Y1-8 {
				return
			}
			a.text.Draw(a.Scr, l, x, y, 20, bold, 0)
			y += 28
		}
	}
	in := a.inputLine
	if in == "" {
		in = "aucune entrée"
	}
	line(in, false)
	y += 8
	line(fmt.Sprintf("Zoom %d %%", int(math.Round(a.view.Zoom*100))), false)
	l := a.doc.Layer()
	ls := fmt.Sprintf("Calque %d/%d", a.doc.Cur+1, len(a.doc.Layers))
	if !l.Visible {
		ls += " masqué"
	}
	line(ls, !l.Visible)
	if a.set.Sym != brush.SymNone {
		line("Sym. "+brush.SymmetryNames[a.set.Sym], false)
	}
	if a.pipette {
		line("Pipette : touchez la toile", true)
	}
	if a.saved {
		line("Enregistré", false)
	} else {
		line("Modifié", false)
	}
	if a.msg != "" {
		y += 8
		line(a.msg, true)
	}
	a.markDirty(r)
}

func (a *App) setMsg(s string) {
	a.msg = s
	a.renderInfo()
}

func (a *App) buttonEnabled(id ButtonID) bool {
	switch id {
	case BtnAnnuler:
		return a.doc.CanUndo()
	case BtnRetablir:
		return a.doc.CanRedo()
	}
	return true
}

func (a *App) renderButton(id ButtonID) {
	r := ButtonRect(id)
	a.Scr.Fill(r.Inset(2), 255)
	fg := uint8(0)
	if !a.buttonEnabled(id) {
		fg = 170
	}
	bw := 2
	if a.panelButton() == id {
		bw = 6
	}
	ui.RoundRect(a.Scr, r, 16, bw, 255, fg)
	cap := captions[id]
	val := ""
	switch id {
	case BtnOutil:
		val = brush.Get(a.set.Brush).Name
	case BtnGris:
		val = grayName(a.set.Gray)
	case BtnTaille:
		p := a.params(a.set.Brush)
		val = fmt.Sprintf("%g · %d%%", math.Round(p.Size), int(math.Round(p.Opacity*100)))
	case BtnDoigt:
		val = fingerNames[a.set.Finger]
	case BtnCalque:
		val = fmt.Sprintf("%d/%d", a.doc.Cur+1, len(a.doc.Layers))
		if !a.doc.Layer().Visible {
			val += " masqué"
		}
	case BtnVue:
		val = fmt.Sprintf("%d %%", int(math.Round(a.view.Zoom*100)))
	case BtnSymetrie:
		val = brush.SymmetryNames[a.set.Sym]
	}
	if val == "" {
		a.text.Center(a.Scr, cap, r.X0, r.X1, r.Y0+53, 26, false, fg)
	} else {
		a.text.Center(a.Scr, cap, r.X0, r.X1, r.Y0+30, 19, false, fg)
		x0 := r.X0 + 10
		switch id {
		case BtnGris:
			sw := paint.Rect{X0: r.X0 + 14, Y0: r.Y0 + 42, X1: r.X0 + 54, Y1: r.Y0 + 72}
			a.Scr.Fill(sw, uint8(a.set.Gray*17))
			ui.Outline(a.Scr, sw, 2, 0)
			x0 = sw.X1
		case BtnTaille:
			d := math.Max(2, math.Min(a.params(a.set.Brush).Size*a.view.Zoom, 30))
			ui.Disc(a.Scr, float64(r.X0)+32, float64(r.Y0)+57, d/2, 0)
			x0 = r.X0 + 50
		}
		a.text.Center(a.Scr, a.text.Fit(val, 24, true, r.X1-8-x0), x0, r.X1-8, r.Y0+68, 24, true, fg)
	}
	a.markDirty(r)
}

func grayName(g int) string {
	switch g {
	case 0:
		return "Noir"
	case 15:
		return "Blanc"
	}
	return fmt.Sprintf("%d %%", int(math.Round(float64(15-g)/15*100)))
}

// Close saves and marks the app as closed.
func (a *App) Close() {
	a.endStrokes()
	a.save(true)
	a.doc.History().Close()
	a.closed = true
}

// Tick runs timers: pen gate timeouts, delayed finger strokes, the pan
// preview and autosave.
func (a *App) Tick(now time.Time) {
	a.penTick(now)
	a.touchTick(now)
	if a.saveGen != a.editGen && a.blockedGen != a.editGen && !a.busy() && !a.saver.isBusy() &&
		now.Sub(a.lastInput) > 2*time.Second {
		a.save(false)
	}
	if done, failed := a.saver.takeDone(); done {
		switch {
		case failed:
			// Some tiles may be missing on disk: write every layer whole
			// at the next save, and say it is not saved.
			a.savedLayers = map[int]bool{}
			a.saveGen = -1
			a.saved = false
			a.setMsg("Enregistrement impossible, nouvel essai bientôt")
		case a.saveGen == a.editGen && !a.saved:
			a.saved = true
			a.renderInfo()
		}
	}
}

func (a *App) busy() bool {
	return a.pen.down || a.finger != nil || a.gest != nil || a.doc.Recording()
}

func (a *App) endStrokes() {
	if a.pen.group != nil {
		a.endPenStroke()
	}
	if a.finger != nil && a.finger.group != nil {
		a.endFinger()
	}
}

func (a *App) touched() {
	a.lastInput = a.cfg.Now()
	a.editGen++
	if a.saved {
		a.saved = false
		a.infoStale = true
	}
}

func ensureDir(p string) error { return os.MkdirAll(p, 0o755) }
