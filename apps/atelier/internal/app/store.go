package app

import (
	"bytes"
	"compress/flate"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"atelier/internal/brush"
	"atelier/internal/paint"
)

type layerMeta struct {
	ID      int
	Name    string
	Visible bool
	Opacity uint8
}

type docMeta struct {
	W, H     int
	Cur      int
	Layers   []layerMeta
	Zoom     float64
	OX, OY   float64
	Modified time.Time
}

func (a *App) drawingsDir() string { return filepath.Join(a.cfg.DataDir, "drawings") }

func (a *App) settingsPath() string { return filepath.Join(a.cfg.DataDir, "settings.json") }

func (a *App) loadSettings() Settings {
	s := Settings{Brush: brush.Crayon, Sizes: map[string]float64{}, Opacity: map[string]float64{}, Finger: FingerPaint}
	if a.cfg.DataDir == "" {
		return s
	}
	b, err := os.ReadFile(a.settingsPath())
	if err == nil {
		json.Unmarshal(b, &s)
	}
	if s.Finger < 0 || int(s.Finger) >= len(fingerNames) {
		s.Finger = FingerPaint
	}
	if s.Sym < 0 || int(s.Sym) >= len(brush.SymmetryNames) {
		s.Sym = brush.SymNone
	}
	s.Gray = min(max(s.Gray, 0), 15)
	if s.Brush < 0 || int(s.Brush) >= len(brush.All) {
		s.Brush = brush.Crayon
	}
	if s.Sizes == nil {
		s.Sizes = map[string]float64{}
	}
	if s.Opacity == nil {
		s.Opacity = map[string]float64{}
	}
	return s
}

func (a *App) saveSettings() {
	if a.cfg.DataDir == "" {
		return
	}
	if ok, _ := a.room(4 << 10); !ok {
		return
	}
	ensureDir(a.cfg.DataDir)
	b, _ := json.MarshalIndent(a.set, "", "  ")
	writeAtomic(a.settingsPath(), b)
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// saver writes drawings in the background, one save at a time.
type saver struct {
	mu     sync.Mutex
	busy   bool
	done   bool
	failed bool // the last save could not write everything
}

func newSaver() *saver { return &saver{} }

func (s *saver) isBusy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy
}

// takeDone reports a finished save and whether it failed.
func (s *saver) takeDone() (done, failed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	done, failed = s.done, s.failed
	s.done, s.failed = false, false
	return done, failed
}

type tileWrite struct {
	layer int
	idx   int
	tile  *paint.Tile // nil: delete the file
}

// save writes the drawing: changed tiles, doc.json and the thumbnail.
// With wait it blocks until written, as on close.
func (a *App) save(wait bool) {
	if a.cfg.DataDir == "" {
		return
	}
	if a.saver.isBusy() {
		if !wait {
			return
		}
		for a.saver.isBusy() {
			time.Sleep(10 * time.Millisecond)
		}
	}
	// Estimate: about 12 kB per compressed tile, plus the thumbnail.
	if ok, msg := a.room(int64(a.doc.ChangedCount())*12<<10 + 64<<10); !ok {
		a.blockedGen = a.editGen
		a.setMsg(msg)
		return
	}
	a.saveGen = a.editGen
	dir := filepath.Join(a.drawingsDir(), a.docID)
	meta := docMeta{W: a.doc.W, H: a.doc.H, Cur: a.doc.Cur, Zoom: a.view.Zoom, OX: a.view.OX, OY: a.view.OY,
		Modified: a.cfg.Now()}
	keep := map[string]bool{}
	for _, l := range a.doc.Layers {
		meta.Layers = append(meta.Layers, layerMeta{l.ID, l.Name, l.Visible, l.Opacity})
		keep["L"+strconv.Itoa(l.ID)] = true
	}
	var writes []tileWrite
	// A layer missing from the last save (new, or back from an undo) is
	// written whole.
	for _, l := range a.doc.Layers {
		if a.savedLayers[l.ID] {
			continue
		}
		for i, t := range l.Tiles {
			w := tileWrite{layer: l.ID, idx: i}
			if t != nil {
				cp := *t
				w.tile = &cp
			}
			writes = append(writes, w)
		}
	}
	a.savedLayers = map[int]bool{}
	for _, l := range a.doc.Layers {
		a.savedLayers[l.ID] = true
	}
	for _, c := range a.doc.TakeChanged() {
		w := tileWrite{layer: c.Layer.ID, idx: c.Index}
		if t := c.Layer.Tiles[c.Index]; t != nil {
			cp := *t
			w.tile = &cp
		}
		writes = append(writes, w)
	}
	thumb := a.thumbnail(150)
	a.saver.mu.Lock()
	a.saver.busy = true
	a.saver.mu.Unlock()
	run := func() {
		err := writeDrawing(dir, meta, writes, keep, thumb)
		if err != nil {
			log.Printf("save: %v", err)
		}
		a.refreshUsage()
		a.saver.mu.Lock()
		a.saver.busy, a.saver.done, a.saver.failed = false, true, err != nil
		a.saver.mu.Unlock()
	}
	a.saveSettings()
	if wait {
		run()
	} else {
		go run()
	}
}

func writeDrawing(dir string, meta docMeta, writes []tileWrite, keep map[string]bool, thumb *image.Gray) error {
	if err := ensureDir(dir); err != nil {
		return err
	}
	for _, w := range writes {
		ld := filepath.Join(dir, "L"+strconv.Itoa(w.layer))
		p := filepath.Join(ld, strconv.Itoa(w.idx)+".t")
		if w.tile == nil {
			os.Remove(p)
			continue
		}
		ensureDir(ld)
		var b bytes.Buffer
		fw, _ := flate.NewWriter(&b, flate.BestSpeed)
		fw.Write(w.tile.V[:])
		fw.Write(w.tile.A[:])
		fw.Close()
		if err := writeAtomic(p, b.Bytes()); err != nil {
			return err
		}
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() && strings.HasPrefix(e.Name(), "L") && !keep[e.Name()] {
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	var tb bytes.Buffer
	png.Encode(&tb, thumb)
	writeAtomic(filepath.Join(dir, "thumb.png"), tb.Bytes())
	b, _ := json.MarshalIndent(meta, "", "  ")
	return writeAtomic(filepath.Join(dir, "doc.json"), b)
}

// loadDoc reads a drawing and returns it with its saved view.
func (a *App) loadDoc(id string) (*paint.Doc, paint.View, error) {
	dir := filepath.Join(a.drawingsDir(), id)
	b, err := os.ReadFile(filepath.Join(dir, "doc.json"))
	if err != nil {
		return nil, paint.View{}, err
	}
	var m docMeta
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, paint.View{}, err
	}
	if m.W <= 0 || m.H <= 0 || len(m.Layers) == 0 {
		return nil, paint.View{}, fmt.Errorf("bad drawing %s", id)
	}
	d := paint.NewDoc(m.W, m.H, 0)
	for _, lm := range m.Layers {
		l := d.NewLayer()
		l.ID, l.Name, l.Visible, l.Opacity = lm.ID, lm.Name, lm.Visible, lm.Opacity
		d.SetNextID(lm.ID)
		ld := filepath.Join(dir, "L"+strconv.Itoa(lm.ID))
		ents, _ := os.ReadDir(ld)
		for _, e := range ents {
			idx, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".t"))
			if err != nil || idx < 0 || idx >= len(l.Tiles) {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(ld, e.Name()))
			if err != nil {
				continue
			}
			t := new(paint.Tile)
			r := flate.NewReader(bytes.NewReader(raw))
			if _, err := io.ReadFull(r, t.V[:]); err != nil {
				continue
			}
			if _, err := io.ReadFull(r, t.A[:]); err != nil {
				continue
			}
			l.Tiles[idx] = t
		}
		d.Layers = append(d.Layers, l)
	}
	d.Cur = min(max(m.Cur, 0), len(d.Layers)-1)
	a.savedLayers = map[int]bool{}
	for _, l := range d.Layers {
		a.savedLayers[l.ID] = true
	}
	d.TakeChanged()
	d.Composite(d.Bounds())
	v := paint.Fit(m.W, m.H, CanvasW, ScreenH)
	if m.Zoom > 0 {
		v.Zoom, v.OX, v.OY = m.Zoom, m.OX, m.OY
	}
	a.docID = id
	return d, v, nil
}

// thumbnail scales the flat image to w pixels wide.
func (a *App) thumbnail(w int) *image.Gray {
	d := a.doc
	h := w * d.H / d.W
	img := image.NewGray(image.Rect(0, 0, w, h))
	sx, sy := float64(d.W)/float64(w), float64(d.H)/float64(h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var sum, n int
			for j := 0; j < 4; j++ {
				for i := 0; i < 4; i++ {
					px := int((float64(x) + (float64(i)+0.5)/4) * sx)
					py := int((float64(y) + (float64(j)+0.5)/4) * sy)
					sum += int(d.Flat[py*d.W+px])
					n++
				}
			}
			img.Pix[y*img.Stride+x] = uint8(sum / n)
		}
	}
	return img
}

type drawingInfo struct {
	ID       string
	Modified time.Time
	Thumb    image.Image
}

// listDrawings returns saved drawings, newest first.
func (a *App) listDrawings() []drawingInfo {
	ents, _ := os.ReadDir(a.drawingsDir())
	var out []drawingInfo
	for _, e := range ents {
		dir := filepath.Join(a.drawingsDir(), e.Name())
		b, err := os.ReadFile(filepath.Join(dir, "doc.json"))
		if err != nil {
			continue
		}
		var m docMeta
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		di := drawingInfo{ID: e.Name(), Modified: m.Modified}
		if f, err := os.Open(filepath.Join(dir, "thumb.png")); err == nil {
			di.Thumb, _ = png.Decode(f)
			f.Close()
		}
		out = append(out, di)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out
}

// openDrawing saves the current drawing and switches to another.
func (a *App) openDrawing(id string) {
	a.endStrokes()
	a.save(true)
	if id == "" {
		a.doc.History().Close()
		a.newDoc()
	} else {
		prevID, prevSaved := a.docID, a.savedLayers
		d, v, err := a.loadDoc(id)
		if err != nil {
			a.docID, a.savedLayers = prevID, prevSaved
			a.setMsg("Ouverture impossible")
			return
		}
		a.doc.History().Close()
		a.doc, a.view = d, v
		a.set.Doc = id
		a.setupHistory()
		a.saveSettings()
	}
	a.closePanel()
	a.RenderAll()
}
