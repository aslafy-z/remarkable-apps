package app

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"

	"atelier/internal/brush"
	"atelier/internal/paint"
	"atelier/internal/ui"
)

type panelKind int

const (
	panelNone panelKind = iota
	panelOutil
	panelGris
	panelTaille
	panelDoigt
	panelCalque
	panelVue
	panelSymetrie
	panelExporter
	panelDessins
)

var panelButtons = map[panelKind]ButtonID{
	panelOutil: BtnOutil, panelGris: BtnGris, panelTaille: BtnTaille, panelDoigt: BtnDoigt,
	panelCalque: BtnCalque, panelVue: BtnVue, panelSymetrie: BtnSymetrie,
	panelExporter: BtnExporter, panelDessins: BtnDessins,
}

var panelTitles = map[panelKind]string{
	panelOutil: "Outil", panelGris: "Gris", panelTaille: "Taille et opacité", panelDoigt: "Doigt sur la toile",
	panelCalque: "Calques", panelVue: "Vue", panelSymetrie: "Symétrie", panelExporter: "Exporter",
	panelDessins: "Dessins",
}

// item is a tappable area of the open panel, in screen coordinates.
type item struct {
	r      paint.Rect
	action func()
}

func (a *App) panelButton() ButtonID {
	if b, ok := panelButtons[a.panel]; ok {
		return b
	}
	return -1
}

// openPanel shows a picker at the bottom of the canvas, against the rail.
func (a *App) openPanel(k panelKind) {
	prev := a.panel
	if prev != panelNone {
		a.closePanel()
		if prev == k {
			return
		}
	}
	a.panel = k
	a.pipette = false
	a.layoutPanel()
	a.renderCanvas(a.panelRect)
	if b := a.panelButton(); b >= 0 {
		a.renderButton(b)
	}
}

// closePanel hides the picker and repaints the drawing under it once.
func (a *App) closePanel() {
	if a.panel == panelNone {
		return
	}
	b := a.panelButton()
	r := a.panelRect
	a.panel = panelNone
	a.delMode, a.delPending, a.pngConfirm = false, "", false
	a.items = nil
	a.panelBuf = nil
	a.renderCanvas(r)
	if b >= 0 {
		a.renderButton(b)
	}
}

// refreshPanel redraws the open picker after a change.
func (a *App) refreshPanel() {
	if a.panel == panelNone {
		return
	}
	old := a.panelRect
	a.layoutPanel()
	if old != a.panelRect {
		a.renderCanvas(old)
	}
	a.renderCanvas(a.panelRect)
}

func (a *App) blitPanel(r paint.Rect) {
	o := r.Intersect(a.panelRect)
	if o.Empty() || a.panelBuf == nil {
		return
	}
	for y := o.Y0; y < o.Y1; y++ {
		src := (y-a.panelRect.Y0)*a.panelBuf.Stride + (o.X0-a.panelRect.X0)*2
		dst := y*a.Scr.Stride + o.X0*2
		copy(a.Scr.Pix[dst:dst+(o.X1-o.X0)*2], a.panelBuf.Pix[src:src+(o.X1-o.X0)*2])
	}
}

// panel builder: draws into the panel buffer in screen coordinates.
type pb struct {
	a   *App
	r   paint.Rect
	s   *paint.Screen
	y   int // next free row, screen coordinates
	x0  int
	x1  int
	out []item
}

func (p *pb) set(x, y int, v uint8) { p.s.Set(x-p.r.X0, y-p.r.Y0, v) }

func (p *pb) local(r paint.Rect) paint.Rect {
	return paint.Rect{X0: r.X0 - p.r.X0, Y0: r.Y0 - p.r.Y0, X1: r.X1 - p.r.X0, Y1: r.Y1 - p.r.Y0}
}

func (p *pb) text(s string, x, y, size int, bold bool, fg uint8) {
	p.a.text.Draw(p.s, s, x-p.r.X0, y-p.r.Y0, size, bold, fg)
}

func (p *pb) center(s string, r paint.Rect, y, size int, bold bool, fg uint8) {
	l := p.local(r)
	p.a.text.Center(p.s, p.a.text.Fit(s, size, bold, l.X1-l.X0-8), l.X0, l.X1, y-p.r.Y0, size, bold, fg)
}

// tile draws a rounded tile, thick when selected, and registers its action.
func (p *pb) tile(r paint.Rect, selected bool, action func()) {
	bw := 2
	if selected {
		bw = 6
	}
	ui.RoundRect(p.s, p.local(r), 12, bw, 255, 0)
	p.out = append(p.out, item{r, action})
}

// grid lays n tiles in cols columns of height h starting at p.y.
func (p *pb) grid(n, cols, h int, draw func(i int, r paint.Rect)) {
	w := (p.x1 - p.x0 - (cols-1)*8) / cols
	for i := 0; i < n; i++ {
		c, row := i%cols, i/cols
		r := paint.Rect{X0: p.x0 + c*(w+8), Y0: p.y + row*(h+8), X1: p.x0 + c*(w+8) + w, Y1: p.y + row*(h+8) + h}
		draw(i, r)
	}
	rows := (n + cols - 1) / cols
	p.y += rows*(h+8) + 4
}

// panelHeight is fixed per picker, so it always covers the same area.
func (a *App) panelHeight(k panelKind) int {
	switch k {
	case panelOutil:
		return 70 + 6*(108+8) + 4
	case panelGris:
		return 70 + 8*(76+8) + 84 + 12
	case panelTaille:
		return 70 + 5*(96+8) + 40 + 84 + 84 + 20
	case panelCalque:
		return 70 + MaxLayersRows*(92+8) + 3*(76+8) + 84 + 16
	case panelDessins:
		return 70 + 2*84 + 3*(220+8) + 16
	case panelDoigt:
		return 70 + 4*(84+8) + 50
	case panelSymetrie:
		return 70 + 6*(76+8) + 8
	case panelVue:
		return 70 + 5*(76+8) + 8
	case panelExporter:
		return 70 + 2*(110+8) + 84 + 48
	}
	return 400
}

// MaxLayersRows is the number of layer rows the Calques panel shows.
const MaxLayersRows = paint.MaxLayers

func (a *App) layoutPanel() {
	h := a.panelHeight(a.panel)
	a.panelRect = paint.Rect{X0: panelX, Y0: ScreenH - margin - h, X1: panelX + panelW, Y1: ScreenH - margin}
	a.panelBuf = paint.NewScreen(panelW, h)
	p := &pb{a: a, r: a.panelRect, s: a.panelBuf, x0: panelX + 16, x1: panelX + panelW - 16}
	ui.RoundRect(p.s, p.local(a.panelRect), 18, 4, 255, 0)
	p.text(panelTitles[a.panel], p.x0, a.panelRect.Y0+46, 28, true, 0)
	p.y = a.panelRect.Y0 + 66
	switch a.panel {
	case panelOutil:
		a.buildOutil(p)
	case panelGris:
		a.buildGris(p)
	case panelTaille:
		a.buildTaille(p)
	case panelDoigt:
		a.buildChoice(p, fingerNames, int(a.set.Finger), 84, func(i int) {
			a.set.Finger = FingerMode(i)
			a.saveSettings()
			a.closePanel()
			a.renderButton(BtnDoigt)
		})
		p.text("Le doigt agit après 80 ms.", p.x0, p.y+24, 18, false, 0)
	case panelSymetrie:
		a.buildChoice(p, brush.SymmetryNames, int(a.set.Sym), 76, func(i int) {
			a.set.Sym = brush.Symmetry(i)
			a.saveSettings()
			a.closePanel()
			a.renderButton(BtnSymetrie)
			a.renderInfo()
			a.renderCanvas(canvasRect())
		})
	case panelVue:
		a.buildVue(p)
	case panelCalque:
		a.buildCalque(p)
	case panelExporter:
		a.buildExporter(p)
	case panelDessins:
		a.buildDessins(p)
	}
	a.items = p.out
}

func (a *App) buildChoice(p *pb, names []string, cur, h int, pick func(int)) {
	for i, n := range names {
		r := paint.Rect{X0: p.x0, Y0: p.y, X1: p.x1, Y1: p.y + h}
		i := i
		p.tile(r, i == cur, func() { pick(i) })
		p.center(n, r, r.Y0+h/2+10, 26, i == cur, 0)
		p.y += h + 8
	}
}

// preview returns a small drawing of a stroke of brush k, cached.
func (a *App) preview(k brush.Kind) *paint.Doc {
	if d, ok := a.brushPreview[k]; ok {
		return d
	}
	d := paint.NewDoc(180, 56, 1)
	sp := brush.Get(k)
	if k == brush.Gomme || k == brush.Estompe || k == brush.Melanger {
		d.Begin()
		g := brush.NewGroup(d, d.Layers[0], brush.Get(brush.Encre), brush.Params{Size: 14, Opacity: 1}, brush.SymNone, 0, 0, 1)
		for i := 0; i <= 40; i++ {
			g.Add(brush.Sample{X: 10 + float64(i)*4, Y: 28 + 8*math.Sin(float64(i)/6), P: 1})
		}
		g.End()
		d.Commit()
	}
	d.Begin()
	pr := brush.Params{Size: math.Min(sp.Size, 30), Opacity: sp.Opacity}
	g := brush.NewGroup(d, d.Layers[0], sp, pr, brush.SymNone, 0, 0, 2)
	for i := 0; i <= 60; i++ {
		t := float64(i) / 60
		g.Add(brush.Sample{X: 12 + 156*t, Y: 28 - 12*math.Sin(t*2*math.Pi), P: 0.15 + 0.85*t})
	}
	g.End()
	d.Commit()
	d.Composite(d.Bounds())
	a.brushPreview[k] = d
	return d
}

func (p *pb) image(d *paint.Doc, x, y int) {
	for j := 0; j < d.H; j++ {
		for i := 0; i < d.W; i++ {
			p.set(x+i, y+j, paint.Dither16(d.Flat[j*d.W+i], x+i, y+j))
		}
	}
}

func (a *App) buildOutil(p *pb) {
	p.grid(len(brush.All), 2, 108, func(i int, r paint.Rect) {
		sp := brush.All[i]
		p.tile(r, sp.Kind == a.set.Brush, func() {
			a.set.Brush = sp.Kind
			a.saveSettings()
			a.closePanel()
			a.renderButton(BtnOutil)
			a.renderButton(BtnTaille)
		})
		p.image(a.preview(sp.Kind), r.X0+(r.X1-r.X0-180)/2, r.Y0+8)
		p.center(sp.Name, r, r.Y1-14, 20, sp.Kind == a.set.Brush, 0)
	})
}

func (a *App) buildGris(p *pb) {
	p.grid(16, 2, 76, func(i int, r paint.Rect) {
		p.tile(r, i == a.set.Gray, func() {
			a.set.Gray = i
			a.saveSettings()
			a.closePanel()
			a.renderButton(BtnGris)
		})
		sw := paint.Rect{X0: r.X0 + 12, Y0: r.Y0 + 12, X1: r.X0 + 100, Y1: r.Y1 - 12}
		p.s.Fill(p.local(sw), uint8(i*17))
		ui.Outline(p.s, p.local(sw), 2, 0)
		p.text(grayName(i), sw.X1+12, r.Y0+48, 22, i == a.set.Gray, 0)
	})
	r := paint.Rect{X0: p.x0, Y0: p.y, X1: p.x1, Y1: p.y + 76}
	p.tile(r, a.pipette, func() {
		a.closePanel()
		a.pipette = true
		a.renderInfo()
	})
	p.center("Pipette : prendre sur la toile", r, r.Y0+48, 22, false, 0)
}

var sizeSteps = []float64{1, 2, 3, 4, 6, 8, 12, 16, 24, 32, 48, 64, 96, 128, 160}

func (a *App) buildTaille(p *pb) {
	sp := brush.Get(a.set.Brush)
	cur := a.params(a.set.Brush)
	p.grid(len(sizeSteps), 3, 96, func(i int, r paint.Rect) {
		sz := sizeSteps[i]
		p.tile(r, math.Abs(sz-cur.Size) < 0.5, func() {
			a.set.Sizes[sp.Name] = sz
			a.saveSettings()
			a.renderButton(BtnTaille)
			a.refreshPanel()
		})
		d := math.Max(1.5, math.Min(sz*a.view.Zoom, 56))
		cx, cy := float64(r.X0+r.X1)/2-float64(p.r.X0), float64(r.Y0)+38-float64(p.r.Y0)
		ui.Disc(p.s, cx, cy, d/2, 0)
		p.center(fmt.Sprintf("%g px", sz), r, r.Y1-10, 20, math.Abs(sz-cur.Size) < 0.5, 0)
	})
	p.text("Opacité", p.x0, p.y+28, 22, true, 0)
	p.y += 40
	ops := []float64{0.25, 0.5, 0.75, 1}
	p.grid(len(ops), 4, 76, func(i int, r paint.Rect) {
		o := ops[i]
		sel := math.Abs(o-cur.Opacity) < 0.01
		p.tile(r, sel, func() {
			a.set.Opacity[sp.Name] = o
			a.saveSettings()
			a.renderButton(BtnTaille)
			a.refreshPanel()
		})
		p.center(fmt.Sprintf("%d %%", int(o*100)), r, r.Y0+48, 24, sel, 0)
	})
	a.okTile(p)
}

func (a *App) okTile(p *pb) {
	r := paint.Rect{X0: p.x0, Y0: p.y, X1: p.x1, Y1: p.y + 76}
	p.tile(r, false, a.closePanel)
	p.center("OK", r, r.Y0+50, 28, true, 0)
	p.y += 84
}

func (a *App) buildVue(p *pb) {
	names := []string{"Ajuster", "50 %", "100 %", "200 %", "400 %"}
	zooms := []float64{0, 0.5, 1, 2, 4}
	cur := -1
	for i, z := range zooms {
		if math.Abs(z-a.view.Zoom) < 0.01 {
			cur = i
		}
	}
	a.buildChoice(p, names, cur, 76, func(i int) {
		a.closePanel()
		if zooms[i] == 0 {
			a.view = paint.Fit(a.doc.W, a.doc.H, CanvasW, ScreenH)
		} else {
			a.view = a.view.ZoomAt(zooms[i], CanvasW/2, ScreenH/2).Clamp(a.doc.W, a.doc.H)
		}
		a.viewChanged()
	})
}

func (a *App) viewChanged() {
	a.renderCanvas(canvasRect())
	a.renderButton(BtnVue)
	a.renderButton(BtnTaille)
	a.renderInfo()
	a.touched()
}

// layerThumb draws a layer over white, scaled into w x h.
func (p *pb) layerThumb(l *paint.Layer, d *paint.Doc, r paint.Rect) {
	w, h := r.X1-r.X0, r.Y1-r.Y0
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			x, y := (i*d.W+d.W/2)/w, (j*d.H+d.H/2)/h
			v, al := d.Pixel(l, x, y)
			c := (255*(255-int(al)) + int(v)*int(al)) / 255
			p.set(r.X0+i, r.Y0+j, paint.Dither16(uint8(c), i, j))
		}
	}
	ui.Outline(p.s, p.local(r), 1, 0)
}

func (a *App) buildCalque(p *pb) {
	d := a.doc
	for i := len(d.Layers) - 1; i >= 0; i-- {
		l := d.Layers[i]
		idx := i
		row := paint.Rect{X0: p.x0, Y0: p.y, X1: p.x1 - 196, Y1: p.y + 92}
		p.tile(row, idx == d.Cur, func() {
			a.doc.Cur = idx
			a.afterLayers(paint.Rect{})
		})
		p.layerThumb(l, d, paint.Rect{X0: row.X0 + 10, Y0: row.Y0 + 10, X1: row.X0 + 57, Y1: row.Y0 + 82})
		p.text(a.text.Fit(l.Name, 22, idx == d.Cur, row.X1-row.X0-80), row.X0+70, row.Y0+40, 22, idx == d.Cur, 0)
		st := fmt.Sprintf("%d %%", int(math.Round(float64(l.Opacity)/255*100)))
		p.text(st, row.X0+70, row.Y0+72, 18, false, 0)
		vis := paint.Rect{X0: row.X1 + 8, Y0: row.Y0, X1: row.X1 + 100, Y1: row.Y1}
		p.tile(vis, !l.Visible, func() {
			a.doc.Begin()
			a.doc.SetProps(l, paint.LayerProps{Name: l.Name, Visible: !l.Visible, Opacity: l.Opacity})
			a.afterLayers(a.doc.Commit())
		})
		vt := "Visible"
		if !l.Visible {
			vt = "Masqué"
		}
		p.center(vt, vis, vis.Y0+56, 18, !l.Visible, 0)
		op := paint.Rect{X0: vis.X1 + 8, Y0: row.Y0, X1: p.x1, Y1: row.Y1}
		p.tile(op, false, func() {
			next := map[uint8]uint8{255: 191, 191: 128, 128: 64, 64: 255}[l.Opacity]
			if next == 0 {
				next = 255
			}
			a.doc.Begin()
			a.doc.SetProps(l, paint.LayerProps{Name: l.Name, Visible: l.Visible, Opacity: next})
			a.afterLayers(a.doc.Commit())
		})
		p.center("Opacité", op, op.Y0+56, 18, false, 0)
		p.y += 100
	}
	p.y = a.panelRect.Y0 + 66 + MaxLayersRows*100
	acts := []struct {
		name string
		ok   bool
		fn   func() paint.Rect
	}{
		{"Ajouter", len(d.Layers) < paint.MaxLayers, a.addLayer},
		{"Supprimer", len(d.Layers) > 1, a.deleteLayer},
		{"Monter", d.Cur < len(d.Layers)-1, func() paint.Rect { return a.moveLayer(1) }},
		{"Descendre", d.Cur > 0, func() paint.Rect { return a.moveLayer(-1) }},
		{"Fusionner", d.Cur > 0, a.mergeDown},
		{"Vider", true, a.clearLayer},
	}
	p.grid(len(acts), 2, 76, func(i int, r paint.Rect) {
		ac := acts[i]
		fg := uint8(0)
		if !ac.ok {
			fg = 170
			ui.RoundRect(p.s, p.local(r), 12, 2, 255, fg)
		} else {
			p.tile(r, false, func() { a.afterLayers(ac.fn()) })
		}
		p.center(ac.name, r, r.Y0+48, 24, false, fg)
	})
	a.okTile(p)
}

// afterLayers redraws what a layer change affected.
func (a *App) afterLayers(r paint.Rect) {
	a.touched()
	a.redrawDoc(r)
	a.refreshPanel()
	a.renderButton(BtnCalque)
	a.renderButton(BtnAnnuler)
	a.renderButton(BtnRetablir)
	a.renderInfo()
}

func (a *App) addLayer() paint.Rect {
	d := a.doc
	d.Begin()
	l := d.NewLayer()
	d.Layers = append(d.Layers[:d.Cur+1], append([]*paint.Layer{l}, d.Layers[d.Cur+1:]...)...)
	d.Cur++
	d.Commit()
	return paint.Rect{}
}

func (a *App) deleteLayer() paint.Rect {
	d := a.doc
	d.Begin()
	d.Layers = append(append([]*paint.Layer(nil), d.Layers[:d.Cur]...), d.Layers[d.Cur+1:]...)
	if d.Cur >= len(d.Layers) {
		d.Cur = len(d.Layers) - 1
	}
	return d.Commit()
}

func (a *App) moveLayer(dir int) paint.Rect {
	d := a.doc
	j := d.Cur + dir
	d.Begin()
	ls := append([]*paint.Layer(nil), d.Layers...)
	ls[d.Cur], ls[j] = ls[j], ls[d.Cur]
	d.Layers = ls
	d.Cur = j
	return d.Commit()
}

// mergeDown paints the current layer onto the one below and removes it.
func (a *App) mergeDown() paint.Rect {
	d := a.doc
	top, below := d.Layers[d.Cur], d.Layers[d.Cur-1]
	d.Begin()
	if top.Visible {
		for idx, t := range top.Tiles {
			if t == nil {
				continue
			}
			tr := d.TileRect(idx)
			for y := tr.Y0; y < tr.Y1; y++ {
				for x := tr.X0; x < tr.X1; x++ {
					i := (y-tr.Y0)*paint.TileSize + x - tr.X0
					if t.A[i] == 0 {
						continue
					}
					d.Over(below, x, y, t.V[i], float32(t.A[i])/255*float32(top.Opacity)/255)
				}
			}
		}
	}
	d.Layers = append(append([]*paint.Layer(nil), d.Layers[:d.Cur]...), d.Layers[d.Cur+1:]...)
	d.Cur--
	return d.Commit()
}

func (a *App) clearLayer() paint.Rect {
	d := a.doc
	l := d.Layer()
	d.Begin()
	for idx, t := range l.Tiles {
		if t == nil {
			continue
		}
		tr := d.TileRect(idx)
		for y := tr.Y0; y < tr.Y1; y++ {
			for x := tr.X0; x < tr.X1; x++ {
				d.Set(l, x, y, 255, 0)
			}
		}
	}
	return d.Commit()
}

func (a *App) buildExporter(p *pb) {
	used := a.used.Load()
	opts := []struct {
		name, desc string
		fn         func()
	}{
		{"Image PNG", "dans /home/root", a.exportPNG},
		{"Carnet PDF", "dans Mes fichiers", a.exportNotebook},
	}
	for _, o := range opts {
		o := o
		r := paint.Rect{X0: p.x0, Y0: p.y, X1: p.x1, Y1: p.y + 110}
		p.tile(r, false, func() {
			a.closePanel()
			o.fn()
		})
		p.center(o.name, r, r.Y0+46, 28, true, 0)
		p.center(o.desc, r, r.Y0+84, 20, false, 0)
		p.y += 118
	}
	files, size := a.pngExports()
	r := paint.Rect{X0: p.x0, Y0: p.y, X1: p.x1, Y1: p.y + 76}
	label := fmt.Sprintf("Supprimer les PNG (%d, %d Mo)", len(files), (size+(1<<19))>>20)
	if a.pngConfirm {
		label = "Toucher encore pour supprimer"
	}
	if len(files) == 0 {
		ui.RoundRect(p.s, p.local(r), 12, 2, 255, 170)
		p.center(label, r, r.Y0+48, 22, false, 170)
	} else {
		p.tile(r, a.pngConfirm, func() {
			if a.pngConfirm {
				a.pngConfirm = false
				a.deletePNGs()
				a.closePanel()
				return
			}
			a.pngConfirm = true
			a.refreshPanel()
		})
		p.center(label, r, r.Y0+48, 22, a.pngConfirm, 0)
	}
	p.y += 84
	p.text(fmt.Sprintf("Atelier utilise %d Mo sur 200.", (used+(1<<19))>>20), p.x0, p.y+26, 20, false, 0)
}

func (a *App) buildDessins(p *pb) {
	r := paint.Rect{X0: p.x0, Y0: p.y, X1: p.x1, Y1: p.y + 76}
	p.tile(r, false, func() { a.openDrawing("") })
	p.center("Nouveau dessin", r, r.Y0+50, 26, true, 0)
	p.y += 84
	r = paint.Rect{X0: p.x0, Y0: p.y, X1: p.x1, Y1: p.y + 76}
	p.tile(r, a.delMode, func() {
		a.delMode = !a.delMode
		a.delPending = ""
		a.refreshPanel()
	})
	dl := "Supprimer un dessin…"
	if a.delMode {
		dl = "Choisissez le dessin à supprimer"
	}
	p.center(dl, r, r.Y0+50, 22, a.delMode, 0)
	p.y += 84
	list := a.listDrawings()
	if len(list) > 9 {
		list = list[:9]
	}
	p.grid(len(list), 3, 220, func(i int, r paint.Rect) {
		di := list[i]
		p.tile(r, di.ID == a.docID || di.ID == a.delPending, func() {
			switch {
			case a.delMode && di.ID == a.docID:
				a.setMsg("Le dessin ouvert ne peut pas être supprimé")
			case a.delMode && a.delPending == di.ID:
				a.deleteDrawing(di.ID)
			case a.delMode:
				a.delPending = di.ID
				a.refreshPanel()
			case di.ID != a.docID:
				a.openDrawing(di.ID)
			default:
				a.closePanel()
			}
		})
		if di.Thumb != nil {
			p.thumb(di.Thumb, paint.Rect{X0: r.X0 + 10, Y0: r.Y0 + 10, X1: r.X1 - 10, Y1: r.Y1 - 40})
		}
		label := di.Modified.Format("02/01 15:04")
		if di.ID == a.delPending {
			label = "Supprimer ?"
		}
		p.center(label, r, r.Y1-12, 18, di.ID == a.docID || di.ID == a.delPending, 0)
	})
}

// thumb fits an image in r, dithered.
func (p *pb) thumb(img image.Image, r paint.Rect) {
	b := img.Bounds()
	sc := math.Min(float64(r.X1-r.X0)/float64(b.Dx()), float64(r.Y1-r.Y0)/float64(b.Dy()))
	w, h := int(float64(b.Dx())*sc), int(float64(b.Dy())*sc)
	x0, y0 := r.X0+(r.X1-r.X0-w)/2, r.Y0+(r.Y1-r.Y0-h)/2
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			c := img.At(b.Min.X+int(float64(i)/sc), b.Min.Y+int(float64(j)/sc))
			gr, _, _, _ := c.RGBA()
			p.set(x0+i, y0+j, paint.Dither16(uint8(gr>>8), x0+i, y0+j))
		}
	}
	ui.Outline(p.s, p.local(paint.Rect{X0: x0, Y0: y0, X1: x0 + w, Y1: y0 + h}), 1, 0)
}

// deleteDrawing removes a saved drawing other than the open one.
func (a *App) deleteDrawing(id string) {
	if id == "" || id == a.docID {
		return
	}
	os.RemoveAll(filepath.Join(a.drawingsDir(), id))
	a.delPending = ""
	a.delMode = false
	a.refreshUsage()
	a.refreshPanel()
	a.setMsg("Dessin supprimé")
}
