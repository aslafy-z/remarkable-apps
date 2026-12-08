package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	requestTimeout = 90 * time.Second
	saveDelay      = 2 * time.Second
	maxPending     = 60
	// Longest wait for the SVG engine's subject before the image starts.
	subjectWait = 2500 * time.Millisecond
	maxHistory  = 200
	// Largest event body: one socket record holds about 176 kB.
	maxEventBytes = 90 << 10
)

var errEmpty = errors.New("empty answer")

// request is what the frontend sends; op selects the fields used.
type request struct {
	Op      string    `json:"op"`
	ID      int       `json:"id"`
	Engine  string    `json:"engine"`
	Width   int       `json:"width"`
	Height  int       `json:"height"`
	Pts     []float64 `json:"pts"`
	T       []int     `json:"t"`
	At      int64     `json:"at"`
	Session string    `json:"session"`
	Pending bool      `json:"pending"`
}

// snapshot is one step of the undo history. Strokes and elements are never
// modified in place, so shallow copies are enough.
type snapshot struct {
	strokes        []Stroke
	accepted       []Element
	acceptedImages []string
	pending        *Layer
	rejected       string
}

type app struct {
	emit   func(v any) error
	store  *store
	budget *budget
	claude *claudeEngine
	images *imageEngine
	now    func() time.Time

	mu    sync.Mutex
	ss    *Session
	shown map[string]bool // keys of the items the frontend currently shows
	undo  []snapshot
	redo  []snapshot

	reqID int // the frontend's id of the request in flight, echoed in events
	// gen identifies the request that owns cancel. Frontend ids restart at
	// 1 with every new frontend while the backend lives on, so ownership
	// uses this backend-side counter.
	gen       int
	cancel    context.CancelFunc
	saveTimer *time.Timer
	lastWarm  time.Time
}

func newApp(st *store, b *budget, c *claudeEngine, im *imageEngine) *app {
	return &app{store: st, budget: b, claude: c, images: im, now: time.Now, shown: map[string]bool{}}
}

func (a *app) send(v any) bool {
	if a.emit == nil {
		return false
	}
	if err := a.emit(v); err != nil {
		log.Printf("send: %v", err)
		return false
	}
	return true
}

// safe runs f and logs a panic instead of letting it end the process.
func safe(what string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic in %s: %v", what, r)
		}
	}()
	f()
}

// handle runs one frontend request. A panic is logged, never fatal: a
// backend that exits makes AppLoad crash the tablet UI.
func (a *app) handle(body []byte) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic: %v", r)
		}
	}()
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		log.Printf("bad request: %v", err)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch req.Op {
	case "open":
		a.open(req.Width, req.Height)
	case "stroke":
		a.addStroke(req)
	case "cancel":
		a.cancelLocked()
		if a.claude != nil && a.now().Sub(a.lastWarm) > time.Minute {
			a.lastWarm = a.now()
			a.claude.warm()
		}
	case "suggest":
		a.suggest(req.ID, req.Engine)
	case "accept", "reject", "undo", "redo", "clear":
		a.cancelLocked()
		a.edit(req.Op)
	case "sessions":
		a.sendSessions()
	case "load":
		a.cancelLocked()
		ss, err := a.store.load(req.Session)
		if err != nil {
			a.notice("Séance illisible : " + err.Error())
			return
		}
		if a.leave() {
			a.switchTo(ss)
		}
	case "new":
		a.cancelLocked()
		if a.leave() {
			a.switchTo(a.newSession(a.ss.Width, a.ss.Height))
		}
	case "delete":
		a.cancelLocked()
		if req.Session == a.ss.ID {
			a.undo, a.redo = nil, nil
			a.switchTo(a.newSession(a.ss.Width, a.ss.Height))
		}
		if err := a.store.remove(req.Session); err != nil {
			a.notice("Suppression impossible : " + err.Error())
		}
		a.sendSessions()
		a.sendState()
	case "export":
		a.export(req.Session, req.Pending)
	case "flush":
		a.cancelLocked()
		a.saveNow()
	default:
		log.Printf("unknown op %q", req.Op)
	}
}

func (a *app) newSession(w, h int) *Session {
	now := a.now()
	return &Session{ID: newID(now), Created: now.UnixMilli(), Updated: now.UnixMilli(), Width: w, Height: h, NextID: 1}
}

// open is the first request of a frontend: it shows the last session.
func (a *app) open(w, h int) {
	if a.ss == nil {
		a.ss = a.store.latest()
		if a.ss == nil {
			a.ss = a.newSession(w, h)
		}
	}
	if w > 0 && h > 0 && (a.ss.Width != w || a.ss.Height != h) {
		if len(a.ss.Strokes) == 0 && len(a.ss.Accepted) == 0 {
			a.ss.Width, a.ss.Height = w, h
		} else if a.leave() {
			// A session drawn at another size opens empty beside it.
			a.ss = a.newSession(w, h)
		}
	}
	a.shown = map[string]bool{}
	a.send(map[string]any{"ev": "reset"})
	a.sync()
	a.sendState()
}

// leave saves the current session before another one replaces it. The
// undo history goes first, so images only it referred to are pruned. A
// failed save keeps the session open: switching would drop the unsaved
// strokes.
func (a *app) leave() bool {
	a.cancelLocked()
	a.undo, a.redo = nil, nil
	return a.saveNow()
}

func (a *app) switchTo(ss *Session) {
	a.ss = ss
	a.undo, a.redo = nil, nil
	a.sync()
	a.sendState()
}

func (a *app) snapshot() snapshot {
	s := snapshot{
		strokes:        a.ss.Strokes[:len(a.ss.Strokes):len(a.ss.Strokes)],
		accepted:       a.ss.Accepted[:len(a.ss.Accepted):len(a.ss.Accepted)],
		acceptedImages: a.ss.AcceptedImages[:len(a.ss.AcceptedImages):len(a.ss.AcceptedImages)],
		rejected:       a.ss.Rejected,
	}
	if a.ss.Pending != nil {
		p := *a.ss.Pending
		p.Elements = p.Elements[:len(p.Elements):len(p.Elements)]
		s.pending = &p
	}
	return s
}

func (a *app) restore(s snapshot) {
	a.ss.Strokes = s.strokes
	a.ss.Accepted = s.accepted
	a.ss.AcceptedImages = s.acceptedImages
	a.ss.Rejected = s.rejected
	a.ss.Pending = nil
	if s.pending != nil {
		p := *s.pending
		a.ss.Pending = &p
	}
}

func (a *app) pushUndo() {
	a.undo = append(a.undo, a.snapshot())
	if len(a.undo) > maxHistory {
		a.undo = a.undo[len(a.undo)-maxHistory:]
	}
	a.redo = nil
}

func (a *app) addStroke(req request) {
	a.cancelLocked()
	if len(req.Pts) < 2 || len(req.Pts)%2 != 0 {
		return
	}
	t := req.T
	if len(t) != len(req.Pts)/2 {
		t = nil
	}
	a.pushUndo()
	st := Stroke{Pts: req.Pts, T: t, At: req.At}
	a.ss.Strokes = append(a.ss.Strokes[:len(a.ss.Strokes):len(a.ss.Strokes)], st)
	a.shown[strokeKey(st)] = true
	a.changed()
	a.sendState()
}

// edit applies one of the history-recorded edits and resyncs the frontend.
func (a *app) edit(op string) {
	ss := a.ss
	switch op {
	case "accept":
		p := ss.Pending
		if p == nil || (len(p.Elements) == 0 && p.Image == "") {
			return
		}
		a.pushUndo()
		ss.Accepted = append(ss.Accepted[:len(ss.Accepted):len(ss.Accepted)], p.Elements...)
		if p.Image != "" {
			ss.AcceptedImages = a.mergeAccepted(ss.AcceptedImages, p.Image)
		}
		ss.Pending = nil
		ss.Rejected = ""
	case "reject":
		if ss.Pending == nil {
			return
		}
		a.pushUndo()
		ss.Rejected = ss.Pending.Subject
		if ss.Rejected == "" {
			ss.Rejected = "sans sujet"
		}
		ss.Pending = nil
	case "clear":
		if len(ss.Strokes) == 0 && len(ss.Accepted) == 0 && len(ss.AcceptedImages) == 0 && ss.Pending == nil {
			return
		}
		a.pushUndo()
		ss.Strokes, ss.Accepted, ss.AcceptedImages, ss.Pending, ss.Rejected = nil, nil, nil, nil, ""
	case "undo":
		if len(a.undo) == 0 {
			return
		}
		a.redo = append(a.redo, a.snapshot())
		a.restore(a.undo[len(a.undo)-1])
		a.undo = a.undo[:len(a.undo)-1]
	case "redo":
		if len(a.redo) == 0 {
			return
		}
		a.undo = append(a.undo, a.snapshot())
		a.restore(a.redo[len(a.redo)-1])
		a.redo = a.redo[:len(a.redo)-1]
	}
	a.changed()
	a.sync()
	a.sendState()
}

// changed marks the session modified and schedules a save.
func (a *app) changed() {
	a.ss.Updated = a.now().UnixMilli()
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.saveTimer = time.AfterFunc(saveDelay, func() {
		safe("autosave", func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.saveNow()
		})
	})
}

// saveNow writes the session, its thumbnail, and removes engine B images
// that neither the session nor the undo history refer to. An empty session
// is never written. It reports whether the session is safely on disk.
func (a *app) saveNow() bool {
	if a.saveTimer != nil {
		a.saveTimer.Stop()
		a.saveTimer = nil
	}
	ss := a.ss
	if ss == nil {
		return true
	}
	if len(ss.Strokes) == 0 && len(ss.Accepted) == 0 && len(ss.AcceptedImages) == 0 {
		if _, err := os.Stat(a.store.dir(ss.ID)); err != nil {
			return true
		}
	}
	if err := a.store.save(ss); err != nil {
		log.Printf("save %s: %v", ss.ID, err)
		a.notice(friendlyError(err))
		return false
	}
	scale := 150.0 / float64(max(ss.Width, 1))
	thumb := a.store.renderPage(ss, scale, false).png()
	writeFile(a.store.file(ss.ID, "thumb.png"), thumb)
	a.pruneImages()
	return true
}

var layerFileRe = regexp.MustCompile(`^(b|acc)-\d+(-p)?\.png$`)

func (a *app) pruneImages() {
	used := map[string]bool{}
	mark := func(imgs []string, p *Layer) {
		for _, f := range imgs {
			used[f] = true
		}
		if p != nil && p.Image != "" {
			used[p.Image] = true
		}
	}
	mark(a.ss.AcceptedImages, a.ss.Pending)
	for _, s := range append(append([]snapshot{}, a.undo...), a.redo...) {
		mark(s.acceptedImages, s.pending)
	}
	entries, _ := os.ReadDir(a.store.dir(a.ss.ID))
	for _, e := range entries {
		n := e.Name()
		if !layerFileRe.MatchString(n) {
			continue
		}
		base := strings.TrimSuffix(n, "-p.png")
		if !strings.HasSuffix(base, ".png") {
			base += ".png"
		}
		if !used[base] {
			os.Remove(a.store.file(a.ss.ID, n))
		}
	}
}

// cancelLocked stops the request in flight. What it already drew stays as
// the proposal.
func (a *app) cancelLocked() {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
		a.send(map[string]any{"ev": "cancelled", "id": a.reqID})
	}
}

func (a *app) cancelCurrent() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancelLocked()
}

// copySession is what a request reads while the session keeps changing.
func (a *app) copySession() *Session {
	c := *a.ss
	s := a.snapshot()
	c.Strokes, c.Accepted, c.AcceptedImages, c.Pending = s.strokes, s.accepted, s.acceptedImages, s.pending
	return &c
}

func (a *app) sendError(id int, code, message string) {
	a.send(map[string]any{"ev": "error", "id": id, "code": code, "message": message})
}

// suggest starts a proposal on one engine; it replaces any request in
// flight.
func (a *app) suggest(id int, engine string) {
	a.cancelLocked()
	if engine != engineImage && engine != engineSonnet {
		engine = engineSVG
	}
	if engine != engineImage && !a.claude.configured() || engine == engineImage && !a.images.configured() {
		a.sendError(id, "nokey", friendlyError(errNoKey))
		return
	}
	if err := a.budget.check(engine); err != nil {
		a.sendError(id, "budget", friendlyError(err))
		return
	}
	if len(a.ss.Strokes) == 0 {
		a.sendError(id, "empty", "Dessine d'abord.")
		return
	}
	if engine == engineImage {
		if n := dirSize(a.store.dir(a.ss.ID)); n > sessionBudgetBytes {
			a.sendError(id, "storage", "Séance pleine (5 Mo) : commence une nouvelle séance.")
			return
		}
		if err := a.store.room(1 << 20); err != nil {
			a.sendError(id, "storage", friendlyError(err))
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	a.reqID = id
	a.gen++
	gen := a.gen
	a.cancel = cancel
	page := a.copySession()
	strokes := len(page.Strokes)
	sessionID := a.ss.ID
	a.send(map[string]any{"ev": "req", "id": id, "engine": engine})

	go func() {
		defer cancel()
		// A panic ends the request like an error: the UI must not stay busy.
		defer func() {
			if r := recover(); r != nil {
				log.Printf("panic in request: %v", r)
				safe("request cleanup", func() {
					a.mu.Lock()
					defer a.mu.Unlock()
					if a.gen == gen && a.cancel != nil {
						a.cancel = nil
						a.sendError(id, "other", "Erreur interne.")
						a.sendState()
					}
				})
			}
		}()
		start := a.now()
		var first time.Duration
		elements := 0
		// current reports whether this request still owns the session.
		current := func() bool {
			return a.gen == gen && ctx.Err() == nil && a.ss.ID == sessionID
		}
		var cost float64
		var err error
		// seen records the first element or image on screen; called under a.mu.
		seen := func() {
			if first == 0 {
				first = a.now().Sub(start)
			}
		}
		if engine != engineImage {
			model := claudeModel
			if engine == engineSonnet {
				model = sonnetModel
			}
			cost, err = a.streamSVG(ctx, model, page, strokes, current, seen, &elements)
		} else {
			cost, err = a.runHybrid(ctx, page, strokes, current, seen, &elements)
		}
		a.budget.add(engine, cost)
		total := a.now().Sub(start)
		log.Printf("request %d engine %s: first %d ms, total %d ms, %d elements, $%.5f, err %v",
			id, engine, first.Milliseconds(), total.Milliseconds(), elements, cost, err)

		a.mu.Lock()
		defer a.mu.Unlock()
		if a.gen != gen || a.ss.ID != sessionID {
			return
		}
		cancelled := ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) && a.cancel == nil
		a.cancel = nil
		if err != nil && !cancelled {
			a.sendError(id, errorCode(err), friendlyError(err))
		} else {
			a.send(map[string]any{
				"ev": "done", "id": id, "engine": engine, "cancelled": cancelled,
				"firstMs": first.Milliseconds(), "totalMs": total.Milliseconds(),
				"elements": elements, "cost": cost,
			})
		}
		a.changed()
		a.sendState()
	}()
}

// applyKeep starts the new proposal from the kept elements of the old one.
func (a *app) applyKeep(k *keepList, strokes int) {
	old := a.ss.Pending
	p := &Layer{Engine: engineSVG, Subject: k.Subject, Strokes: strokes}
	if old != nil && old.Engine != engineImage {
		keep := map[int]bool{}
		for _, id := range k.IDs {
			keep[id] = true
		}
		for _, e := range old.Elements {
			if k.All || keep[e.ID] {
				p.Elements = append(p.Elements, e)
			}
		}
	}
	if p.Subject == "" && old != nil {
		p.Subject = old.Subject
	}
	a.ss.Pending = p
	a.ss.Rejected = ""
	if k.Subject != "" {
		a.ss.Subject = k.Subject
	}
}

// toElement converts a parsed element to canvas pixels, clamped to the
// page (a line far off the page would ask the frontend for a huge Canvas),
// and gives it an id.
func (a *app) toElement(e element) Element {
	out := Element{ID: a.ss.NextID, H: e.H, Closed: e.Closed, Src: e.Src}
	a.ss.NextID++
	limit := [2]float64{float64(a.ss.Width), float64(a.ss.Height)}
	for _, p := range e.Polys {
		q := make([]float64, len(p))
		for i, v := range p {
			v = math.Round(v/modelScale*2) / 2
			q[i] = math.Min(math.Max(v, 0), limit[i%2])
		}
		out.Polys = append(out.Polys, q)
	}
	return out
}

// streamSVG asks Claude for line art and adds each element to the pending
// proposal as it arrives. Called without a.mu held.
func (a *app) streamSVG(ctx context.Context, model string, page *Session, strokes int, current func() bool, seen func(), elements *int) (float64, error) {
	return a.streamSVGUnless(ctx, model, page, strokes, current, seen, elements, nil, nil)
}

// streamSVGUnless is streamSVG that stops adding once blocked reports true
// (the image replaced the proposal) and reports the keep list to onKeep;
// both run under a.mu.
func (a *app) streamSVGUnless(ctx context.Context, model string, page *Session, strokes int, current func() bool, seen func(), elements *int, blocked func() bool, onKeep func(*keepList)) (float64, error) {
	stop := func() bool { return !current() || (blocked != nil && blocked()) }
	png := a.store.renderPage(page, claudeImageScale, true).png()
	return a.claude.run(ctx, model, png, promptText(page), svgEvents{
		keep: func(k *keepList) {
			a.mu.Lock()
			defer a.mu.Unlock()
			if onKeep != nil {
				onKeep(k)
			}
			if stop() {
				return
			}
			a.applyKeep(k, strokes)
			a.sync()
		},
		element: func(e element) {
			a.mu.Lock()
			defer a.mu.Unlock()
			if stop() || a.ss.Pending == nil || len(a.ss.Pending.Elements) >= maxPending {
				return
			}
			a.ss.Pending.Elements = append(a.ss.Pending.Elements, a.toElement(e))
			*elements++
			seen()
			a.sync()
		},
	})
}

// runHybrid serves the image engine. The image takes 4 to 14 s, so a
// Sonnet SVG proposal runs beside it and shows lines within about a second;
// when the image arrives it replaces those lines and the SVG stream is
// stopped. The image request waits for Sonnet's reading of the subject (at
// most subjectWait) and names it in its prompt: alone, image models often
// read an unfinished house as a box. Without the Anthropic key or Claude
// budget, the image runs alone with the plain prompt. It returns the
// image's cost; the SVG cost goes to budget A here.
func (a *app) runHybrid(ctx context.Context, page *Session, strokes int, current func() bool, seen func(), elements *int) (float64, error) {
	svgCtx, stopSVG := context.WithCancel(ctx)
	defer stopSVG()
	placed := false // guarded by a.mu
	svgElements := 0
	var svgErr error
	var wg sync.WaitGroup
	subject := make(chan string, 1)
	withSVG := a.claude.configured() && a.budget.check(engineSonnet) == nil
	if withSVG {
		wg.Add(1)
		go safe("hybrid svg", func() {
			defer wg.Done()
			cost, err := a.streamSVGUnless(svgCtx, sonnetModel, page, strokes, current, seen, &svgElements,
				func() bool { return placed },
				func(k *keepList) {
					select {
					case subject <- k.Subject:
					default:
					}
				})
			a.budget.add(engineSonnet, cost)
			if svgCtx.Err() == nil {
				svgErr = err
			}
		})
	}
	prompt := ""
	if withSVG {
		select {
		case s := <-subject:
			prompt = subjectPrompt(s)
		case <-time.After(subjectWait):
		case <-ctx.Done():
		}
	}
	cost, err := a.runImage(ctx, page, strokes, prompt, current, seen, func() {
		placed = true
		stopSVG()
	})
	wg.Wait()
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case err == nil:
		*elements = 1
	case ctx.Err() == nil && svgElements > 0:
		// The image failed but the lines are on screen: keep them, say why.
		log.Printf("image engine: %v", err)
		a.notice("Image indisponible (" + friendlyError(err) + "), lignes gardées.")
		*elements = svgElements
		err = nil
	case svgErr != nil && ctx.Err() == nil:
		log.Printf("hybrid svg: %v", svgErr)
	}
	return cost, err
}

// runImage requests the image and makes it the pending proposal. onPlaced
// runs under a.mu right after the proposal changed.
func (a *app) runImage(ctx context.Context, page *Session, strokes int, prompt string, current func() bool, seen func(), onPlaced func()) (float64, error) {
	ref := a.store.referenceImage(page, 936)
	img, cost, err := a.images.run(ctx, ref, imageOptions{Prompt: prompt})
	if err != nil {
		return cost, err
	}
	if ctx.Err() != nil {
		return cost, ctx.Err()
	}
	full, pending := imageLayer(page, img)
	a.mu.Lock()
	defer a.mu.Unlock()
	if !current() {
		return cost, ctx.Err()
	}
	name := fmt.Sprintf("b-%d.png", a.now().UnixMilli())
	if err := writeFile(a.store.file(page.ID, name), full); err != nil {
		return cost, err
	}
	if err := writeFile(a.store.file(page.ID, strings.TrimSuffix(name, ".png")+"-p.png"), pending); err != nil {
		return cost, err
	}
	subject := "image"
	if a.ss.Pending != nil && a.ss.Pending.Subject != "" {
		subject = a.ss.Pending.Subject
	}
	a.ss.Pending = &Layer{Engine: engineImage, Image: name, Strokes: strokes, Subject: subject}
	a.ss.Rejected = ""
	onPlaced()
	seen()
	a.sync()
	return cost, nil
}

// mergeAccepted folds an accepted image into the session's single accepted
// layer, so the frontend shows one full-page image however many were
// accepted. The merged layer gets a new name: undo snapshots still refer to
// the previous one. On failure the image is kept as a separate layer.
func (a *app) mergeAccepted(layers []string, add string) []string {
	files := append(append([]string{}, layers...), add)
	merged, err := mergeLayers(func(n string) string { return a.store.file(a.ss.ID, n) }, files)
	if err == nil {
		err = a.store.room(int64(len(merged)))
	}
	if err == nil {
		name := fmt.Sprintf("acc-%d.png", a.now().UnixMilli())
		if err = writeFile(a.store.file(a.ss.ID, name), merged); err == nil {
			return []string{name}
		}
	}
	log.Printf("merge accepted layers: %v", err)
	return files
}

func dirSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if info, err := e.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// export renders a session (the current one by default) at full size.
func (a *app) export(id string, withPending bool) {
	ss := a.ss
	if id != "" && id != a.ss.ID {
		var err error
		if ss, err = a.store.load(id); err != nil {
			a.notice("Séance illisible : " + err.Error())
			return
		}
		withPending = false
	}
	if len(ss.Strokes) == 0 && len(ss.Accepted) == 0 {
		a.notice("Page vide : rien à exporter.")
		return
	}
	data := a.store.renderPage(ss, 1, withPending).png()
	if err := a.store.room(int64(len(data))); err != nil {
		a.notice(friendlyError(err))
		return
	}
	path := filepath.Join(a.store.exports, a.now().Format("2006-01-02-150405")+".png")
	if err := writeFile(path, data); err != nil {
		a.notice("Export impossible : " + err.Error())
		return
	}
	a.send(map[string]any{"ev": "exported", "path": path})
	a.sendState()
}

func (a *app) notice(msg string) {
	a.send(map[string]any{"ev": "notice", "message": msg})
}

func (a *app) sendSessions() {
	list := a.store.list()
	if len(list) > 200 {
		list = list[:200]
	}
	a.send(map[string]any{"ev": "sessions", "items": list, "current": a.ss.ID})
}

func (a *app) sendState() {
	ss := a.ss
	st := map[string]any{
		"ev":         "state",
		"session":    ss.ID,
		"created":    ss.Created,
		"strokes":    len(ss.Strokes),
		"canUndo":    len(a.undo) > 0,
		"canRedo":    len(a.redo) > 0,
		"pending":    ss.Pending != nil && (len(ss.Pending.Elements) > 0 || ss.Pending.Image != ""),
		"subject":    ss.Subject,
		"busy":       a.cancel != nil,
		"engineA":    a.claude.configured(),
		"engineB":    a.images.configured(),
		"budget":     a.budget.view(),
		"used":       a.store.used(),
		"limit":      a.store.maxBytes,
		"hasDrawing": len(ss.Strokes) > 0 || len(ss.Accepted) > 0 || len(ss.AcceptedImages) > 0,
	}
	a.send(st)
}

func strokeKey(st Stroke) string { return fmt.Sprintf("s%d", st.At) }

// item is one thing the frontend draws: a stroke, an AI element or an AI
// image, keyed so the frontend can remove it later.
type item struct {
	Key    string  `json:"key"`
	Kind   string  `json:"kind"` // s, e, i
	Acc    bool    `json:"acc,omitempty"`
	H      bool    `json:"h,omitempty"`
	Pts    []int   `json:"pts,omitempty"`
	Polys  [][]int `json:"polys,omitempty"`
	Closed []bool  `json:"closed,omitempty"`
	Path   string  `json:"path,omitempty"`
}

func ints(p []float64) []int {
	out := make([]int, len(p))
	for i, v := range p {
		out[i] = int(math.Round(v))
	}
	return out
}

// sync sends the frontend what to remove and what to add so it shows the
// session; only differences travel.
func (a *app) sync() {
	ss := a.ss
	want := map[string]item{}
	var order []string
	put := func(it item) {
		if _, ok := want[it.Key]; !ok {
			order = append(order, it.Key)
		}
		want[it.Key] = it
	}
	for _, f := range ss.AcceptedImages {
		put(item{Key: "G:" + f, Kind: "i", Acc: true, Path: a.store.file(ss.ID, f)})
	}
	for _, e := range ss.Accepted {
		put(elementItem(e, true))
	}
	if p := ss.Pending; p != nil {
		if p.Image != "" {
			put(item{Key: "P:" + p.Image, Kind: "i", Path: a.store.file(ss.ID, strings.TrimSuffix(p.Image, ".png")+"-p.png")})
		}
		for _, e := range p.Elements {
			put(elementItem(e, false))
		}
	}
	for _, st := range ss.Strokes {
		put(item{Key: strokeKey(st), Kind: "s", Pts: ints(st.Pts)})
	}
	var rm []string
	for k := range a.shown {
		if _, ok := want[k]; !ok {
			rm = append(rm, k)
		}
	}
	sort.Strings(rm)
	if len(rm) > 0 {
		for start := 0; start < len(rm); start += 2000 {
			a.send(map[string]any{"ev": "rm", "keys": rm[start:min(start+2000, len(rm))]})
		}
		for _, k := range rm {
			delete(a.shown, k)
		}
	}
	var batch []item
	size := 0
	// Items count as shown only once their message went out.
	flush := func() {
		if len(batch) > 0 {
			if a.send(map[string]any{"ev": "add", "items": batch}) {
				for _, it := range batch {
					a.shown[it.Key] = true
				}
			}
			batch, size = nil, 0
		}
	}
	for _, k := range order {
		if a.shown[k] {
			continue
		}
		it := want[k]
		n := itemSize(it)
		if size+n > maxEventBytes {
			flush()
		}
		batch = append(batch, it)
		size += n
	}
	flush()
}

func elementItem(e Element, acc bool) item {
	key := fmt.Sprintf("p%d", e.ID)
	if acc {
		key = fmt.Sprintf("g%d", e.ID)
	}
	it := item{Key: key, Kind: "e", Acc: acc, H: e.H, Closed: e.Closed}
	for _, p := range e.Polys {
		it.Polys = append(it.Polys, ints(p))
	}
	return it
}

// itemSize estimates the JSON size of an item: numbers average 5 bytes.
func itemSize(it item) int {
	n := 80 + len(it.Path) + 6*len(it.Pts)
	for _, p := range it.Polys {
		n += 6*len(p) + 4
	}
	return n
}
