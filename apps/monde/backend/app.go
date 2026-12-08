package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// app runs the requests of the frontend one at a time. A new request
// cancels the generation in flight, so the frontend never waits behind a
// scene it no longer shows.
type app struct {
	store  *Store
	budget *Budget
	model  Model
	emit   func(v any) error

	mu     sync.Mutex
	cancel context.CancelFunc
	queue  chan request
	online bool
	once   sync.Once
	// seq numbers requests as they arrive; a queued request older than
	// latest is skipped, so only the last thing asked for runs.
	seq    int
	latest int
	closed bool
}

type request struct {
	N      int         `json:"n"`
	Op     string      `json:"op"`
	World  string      `json:"monde"`
	Theme  string      `json:"theme"`
	Seed   string      `json:"graine"`
	Dir    string      `json:"dir"`
	Object string      `json:"objet"`
	Place  string      `json:"lieu"`
	Lines  [][]float64 `json:"traits"`
	seq    int
}

func newApp(store *Store, budget *Budget, model Model) *app {
	return &app{store: store, budget: budget, model: model, online: true, queue: make(chan request, 16)}
}

func (a *app) start() {
	a.once.Do(func() { go a.worker() })
}

// handle receives one frontend message.
func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("bad request: %v", err)
		return
	}
	a.start()
	a.mu.Lock()
	a.seq++
	r.seq = a.seq
	a.latest = a.seq
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.mu.Unlock()
	if r.Op == "annuler" {
		return
	}
	select {
	case a.queue <- r:
	default:
		a.fail(r.N, "occupe", "Trop de demandes à la fois. Réessayez.")
	}
}

// shutdown stops the request in flight and every queued one once the
// socket is gone.
func (a *app) shutdown() {
	a.mu.Lock()
	a.closed = true
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.mu.Unlock()
}

func (a *app) cancelCurrent() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.mu.Unlock()
}

func (a *app) worker() {
	for r := range a.queue {
		ctx, cancel := context.WithCancel(context.Background())
		a.mu.Lock()
		stale := r.seq < a.latest || a.closed
		if !stale {
			a.cancel = cancel
		}
		a.mu.Unlock()
		if !stale {
			a.run(ctx, r)
		}
		cancel()
	}
}

func (a *app) run(ctx context.Context, r request) {
	var err error
	switch r.Op {
	case "mondes":
		err = a.sendWorlds(r.N)
	case "creer":
		err = a.create(ctx, r)
	case "ouvrir", "lieu":
		err = a.showHere(ctx, r)
	case "aller":
		err = a.walk(ctx, r)
	case "voir":
		err = a.look(ctx, r)
	case "sauter":
		err = a.jump(ctx, r)
	case "carte":
		err = a.sendMap(r)
	case "ajouter":
		err = a.add(ctx, r)
	case "supprimer":
		if err = a.store.Delete(r.World); err == nil {
			err = a.sendWorlds(r.N)
		}
	default:
		err = fmt.Errorf("unknown op %q", r.Op)
	}
	if err != nil {
		code, msg := explain(err)
		if code != "annule" {
			log.Printf("%s: %v", r.Op, err)
		}
		a.fail(r.N, code, msg)
	}
}

func (a *app) fail(n int, code, msg string) {
	_ = a.emit(map[string]any{"ev": "erreur", "n": n, "code": code, "message": msg,
		"budget": a.budget.View(), "en_ligne": a.isOnline()})
}

func (a *app) isOnline() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.online
}

func (a *app) setOnline(v bool) {
	a.mu.Lock()
	a.online = v
	a.mu.Unlock()
}

var (
	errNoPassage     = errors.New("no passage")
	errNotSeen       = errors.New("place not visited")
	errNotUnderstood = errors.New("drawing not understood")
)

// explain turns an error into a code for the frontend and a French text.
func explain(err error) (string, string) {
	var apiErr *anthropic.Error
	var netErr net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "annule", "Annulé. Rien n'a changé."
	case errors.Is(err, errBudget):
		return "budget", "Budget du jour épuisé. Les lieux déjà dessinés restent ouverts. Les jetons reviennent à minuit."
	case errors.Is(err, errNoKey):
		return "cle", "Pas de clé API : posez-la dans " + keyPath + "."
	case errors.Is(err, errStalled), errors.Is(err, errNoScene):
		return "interrompu", "Le dessin s'est interrompu. Rien n'a changé."
	case errors.Is(err, errNotUnderstood):
		return "incompris", "Le monde n'a pas compris ce dessin. Rien n'a changé."
	case errors.Is(err, errRefused):
		return "refus", "Le modèle a refusé de dessiner ceci. Rien n'a changé."
	case errors.Is(err, errNoPassage):
		return "passage", "Pas de passage par là."
	case errors.Is(err, errNotSeen):
		return "inconnu", "Lieu inconnu : il faut y aller à pied."
	case errors.Is(err, errNoWorld), errors.Is(err, errNotFound):
		return "introuvable", "Ce monde ou ce lieu n'existe plus."
	case errors.Is(err, errDataFull):
		return "place", "Mémoire du monde pleine (80 Mo). Supprimez un monde pour en dessiner davantage."
	case errors.Is(err, errDiskLow):
		return "place", "La tablette est presque pleine (moins de 1,5 Go libre). Rien n'a été dessiné."
	case errors.As(err, &apiErr):
		switch apiErr.StatusCode {
		case 401, 403:
			return "cle", "La clé API est refusée. Vérifiez " + keyPath + "."
		case 429, 529:
			return "surcharge", "Le service est saturé. Réessayez dans un moment."
		}
		return "api", fmt.Sprintf("Erreur du service (%d). Rien n'a changé.", apiErr.StatusCode)
	case errors.As(err, &netErr), strings.Contains(err.Error(), "dial tcp"), strings.Contains(err.Error(), "no such host"),
		strings.Contains(err.Error(), "connection refused"), strings.Contains(err.Error(), "network is unreachable"):
		return "hors_ligne", "Hors ligne : ce lieu n'est pas encore dessiné. Vous restez ici."
	}
	return "autre", "Erreur : " + err.Error()
}

// ---- views sent to the frontend ----

type exitView struct {
	Dir     string `json:"dir"`
	Rumour  string `json:"rumeur"`
	Name    string `json:"voisin"`
	Visited bool   `json:"visite"`
	Cached  bool   `json:"cache"`
}

type objectView struct {
	ID     string `json:"id"`
	Name   string `json:"nom"`
	Desc   string `json:"desc"`
	Cached bool   `json:"vu"`
}

type placeView struct {
	ID      string       `json:"id"`
	Title   string       `json:"titre"`
	Text    string       `json:"texte"`
	Exits   []exitView   `json:"sorties"`
	Objects []objectView `json:"objets"`
	Added   []string     `json:"ajouts"`
}

func (a *app) viewPlace(w *World, p *Place) placeView {
	v := placeView{ID: p.ID, Title: p.Title, Text: p.Text, Exits: []exitView{}, Objects: []objectView{}, Added: p.Additions}
	for _, d := range dirs {
		r, ok := p.Exits[d]
		if !ok {
			continue
		}
		e := exitView{Dir: d, Rumour: r}
		if n := w.Places[Neighbour(p, d)]; n != nil {
			e.Name, e.Visited = n.Title, true
			e.Cached = a.store.HasScene(w.ID, n.ID)
		}
		v.Exits = append(v.Exits, e)
	}
	for _, o := range p.Objects {
		v.Objects = append(v.Objects, objectView{ID: o.ID, Name: o.Name, Desc: o.Desc,
			Cached: a.store.HasScene(w.ID, sceneKey(p.ID, o.ID))})
	}
	return v
}

type themeView struct {
	ID   string `json:"id"`
	Name string `json:"nom"`
	Seed string `json:"graine"`
}

func (a *app) sendWorlds(n int) error {
	list, err := a.store.List()
	if err != nil {
		return err
	}
	tv := make([]themeView, 0, len(themes))
	for _, t := range themes {
		tv = append(tv, themeView(t))
	}
	return a.emit(map[string]any{"ev": "mondes", "n": n, "mondes": list, "themes": tv,
		"budget": a.budget.View(), "en_ligne": a.isOnline(), "octets": dirSize(a.store.Root)})
}

// maxPrimBytes keeps every "traits" message well under the 180 kB record
// limit of the AppLoad socket.
const maxPrimBytes = 90_000

// sendPrims sends drawing items in messages small enough for the socket.
func (a *app) sendPrims(n int, key string, from int, prims []Prim) error {
	i := 0
	for i < len(prims) {
		j := i
		size := 0
		for j < len(prims) {
			raw, _ := json.Marshal(prims[j])
			if size+len(raw) > maxPrimBytes && j > i {
				break
			}
			size += len(raw) + 1
			j++
		}
		if err := a.emit(map[string]any{"ev": "traits", "n": n, "cle": key, "de": from + i, "traits": prims[i:j]}); err != nil {
			return err
		}
		i = j
	}
	return nil
}

// sendScene shows a finished scene: its drawing, then its description.
func (a *app) sendScene(n int, w *World, sc *Scene, detail string, cached bool, extra map[string]any) error {
	kind := "lieu"
	if detail != "" {
		kind = "detail"
	}
	if cached {
		if err := a.emit(map[string]any{"ev": "debut", "n": n, "monde": w.ID, "cle": sc.Key, "genre": kind, "cache": true, "base": 0}); err != nil {
			return err
		}
		if err := a.sendPrims(n, sc.Key, 0, sc.Prims); err != nil {
			return err
		}
	}
	ev := map[string]any{
		"ev": "scene", "n": n, "monde": w.ID, "nom_monde": w.Name, "cle": sc.Key, "genre": kind,
		"titre": sc.Title, "texte": sc.Text, "groupes": sc.Groups, "total": len(sc.Prims),
		"stats": sc.Stats, "cache": cached, "objet": detail,
		"lieu": a.viewPlace(w, w.Here()), "lieux": len(w.Places),
		"budget": a.budget.View(), "en_ligne": a.isOnline(),
	}
	for k, v := range extra {
		ev[k] = v
	}
	return a.emit(ev)
}

// ---- operations ----

func (a *app) load(id string) (*World, error) {
	return a.store.Load(id)
}

// inputAllowance bounds a request's input: system prompt about 3 700
// tokens, world context capped by prompt.go, an image about 800.
const inputAllowance = 9000

// preflight refuses a generation that could break the budget or the disk.
func (a *app) preflight() error {
	if err := a.store.CheckRoom(); err != nil {
		return err
	}
	return a.budget.Reserve(maxTokens + inputAllowance)
}

// runModel streams one generation to the frontend and books its cost.
func (a *app) runModel(ctx context.Context, n int, w *World, key, kind string, base int, req Request) (*Draft, error) {
	if err := a.emit(map[string]any{"ev": "debut", "n": n, "monde": w.ID, "cle": key, "genre": kind, "cache": false, "base": base}); err != nil {
		return nil, err
	}
	sink := Sink{
		OnHead: func(h Head) {
			_ = a.emit(map[string]any{"ev": "tete", "n": n, "cle": key, "titre": h.Title, "texte": h.Text, "sorties": h.Exits})
		},
		OnPrims: func(from int, prims []Prim) {
			_ = a.sendPrims(n, key, base+from, prims)
		},
	}
	d, usage, err := generate(ctx, a.model, req, sink)
	usage = withReceived(usage, d)
	a.budget.Spend(usage.Tokens(), usage.CostMicro(), err == nil)
	w.Tokens += usage.Tokens()
	if err == nil && len(d.Prims) == 0 && kind != "ajout" && ctx.Err() == nil {
		// A rare answer has a head and no drawing: one more try, booked
		// like the first.
		log.Printf("%s %s: no drawing in %d tokens, retrying: %.300q", kind, key, usage.Out, d.Source)
		if err := a.preflight(); err != nil {
			return d, err
		}
		d, usage, err = generate(ctx, a.model, req, sink)
		usage = withReceived(usage, d)
		a.budget.Spend(usage.Tokens(), usage.CostMicro(), err == nil)
		w.Tokens += usage.Tokens()
	}
	if err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) || strings.Contains(err.Error(), "dial tcp") || strings.Contains(err.Error(), "no such host") {
			a.setOnline(false)
		}
		return d, err
	}
	a.setOnline(true)
	log.Printf("%s %s: first text %d ms, first line %d ms, total %d ms, %d in, %d out tokens, %d prims",
		kind, key, d.Stats.FirstByteMs, d.Stats.FirstLineMs, d.Stats.TotalMs, d.Stats.InTokens, d.Stats.OutTokens, len(d.Prims))
	return d, nil
}

// withReceived corrects the usage of a cut stream: the API reports the
// output count at the end, so a cancelled answer only carries the count
// of its first event. About 3 characters of SVG make a token.
func withReceived(u Usage, d *Draft) Usage {
	if d != nil {
		if est := len(d.Source) / 3; est > u.Out {
			u.Out = est
		}
		if u.In == 0 && u.CacheRead == 0 && len(d.Source) > 0 {
			u.In = 5000
		}
	}
	return u
}

func objectsOf(groups []Group) []Thing {
	var out []Thing
	for _, g := range groups {
		if g.IsObject() {
			name := g.Name
			if name == "" {
				name = strings.ReplaceAll(strings.TrimPrefix(g.ID, "o-"), "-", " ")
			}
			out = append(out, Thing{ID: g.ID, Name: name, Desc: g.Desc})
		}
	}
	return out
}

// newPlace generates the place at (x, y). from is the side the visitor
// arrives from, "" for the first place of a world.
func (a *app) newPlace(ctx context.Context, n int, w *World, x, y int, from, rumour string) error {
	if err := a.preflight(); err != nil {
		return err
	}
	id := placeID(x, y)
	d, err := a.runModel(ctx, n, w, id, "lieu", 0, Request{User: placePrompt(w, x, y, from, rumour)})
	if err != nil {
		return err
	}
	if len(d.Prims) == 0 {
		return errNoScene
	}
	title := firstNonEmpty(d.Head.Title, d.Title, "Un lieu sans nom")
	p := &Place{ID: id, X: x, Y: y, Title: clip(title, 60), Text: clip(d.Head.Text, 400),
		Objects: objectsOf(d.Groups), Version: 1, Visited: time.Now()}
	exits := d.Head.Exits
	if exits == nil {
		exits = map[string]string{}
	}
	// An exit drawn but missing from the head still counts.
	for _, g := range d.Groups {
		if dir, ok := strings.CutPrefix(g.ID, "d-sortie-"); ok {
			if _, known := dirDelta[dir]; known && exits[dir] == "" {
				exits[dir] = firstNonEmpty(g.Desc, "un passage")
			}
		}
	}
	w.SetExits(p, exits, from)
	w.AddLore(d.Head.Lore)
	if from == "" && strings.TrimSpace(d.Head.Name) != "" {
		w.Name = clip(d.Head.Name, 60)
	}
	sc := &Scene{Key: id, Title: p.Title, Text: p.Text, Prims: d.Prims, Groups: d.Groups, Version: 1, Stats: d.Stats, Source: d.Source}
	if err := a.store.SaveScene(w.ID, sc); err != nil {
		return err
	}
	w.Places[id] = p
	w.Current = id
	if err := a.store.Save(w); err != nil {
		return err
	}
	return a.sendScene(n, w, sc, "", false, nil)
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// maxWorlds keeps the world list on one screen.
const maxWorlds = 8

func (a *app) create(ctx context.Context, r request) error {
	list, err := a.store.List()
	if err != nil {
		return err
	}
	if len(list) >= maxWorlds {
		return errors.New("Huit mondes au plus. Supprimez-en un pour en créer un autre.")
	}
	seed := strings.TrimSpace(r.Seed)
	if _, ok := themeByID(r.Theme); !ok && seed == "" {
		return errors.New("graine vide")
	}
	w := NewWorld(r.Theme, seed)
	// Nothing is written before the first scene is complete: a cancelled
	// creation leaves no world behind.
	return a.newPlace(ctx, r.N, w, 0, 0, "", "")
}

// showHere shows the current place, from the cache when possible.
func (a *app) showHere(ctx context.Context, r request) error {
	w, err := a.load(r.World)
	if err != nil {
		return err
	}
	p := w.Here()
	if p == nil {
		return a.newPlace(ctx, r.N, w, 0, 0, "", "")
	}
	return a.showPlace(ctx, r.N, w, p)
}

// showPlace sends a known place. A scene file that is missing or damaged
// is drawn again; the place keeps its state.
func (a *app) showPlace(ctx context.Context, n int, w *World, p *Place) error {
	sc, err := a.store.LoadScene(w.ID, p.ID)
	if err != nil {
		return err
	}
	if sc != nil {
		return a.sendScene(n, w, sc, "", true, nil)
	}
	if err := a.preflight(); err != nil {
		return err
	}
	from := ""
	for _, d := range dirs {
		if w.Places[Neighbour(p, d)] != nil {
			from = d
			break
		}
	}
	d, err := a.runModel(ctx, n, w, p.ID, "lieu", 0, Request{User: placePrompt(w, p.X, p.Y, from, p.Text)})
	if err != nil {
		return err
	}
	if len(d.Prims) == 0 {
		return errNoScene
	}
	sc = &Scene{Key: p.ID, Title: p.Title, Text: p.Text, Prims: d.Prims, Groups: d.Groups, Version: p.Version, Stats: d.Stats, Source: d.Source}
	p.Objects = objectsOf(d.Groups)
	if err := a.store.SaveScene(w.ID, sc); err != nil {
		return err
	}
	if err := a.store.Save(w); err != nil {
		return err
	}
	return a.sendScene(n, w, sc, "", false, nil)
}

func (a *app) walk(ctx context.Context, r request) error {
	w, err := a.load(r.World)
	if err != nil {
		return err
	}
	p := w.Here()
	if p == nil {
		return errNotFound
	}
	rumour, ok := p.Exits[r.Dir]
	if !ok {
		return errNoPassage
	}
	dd := dirDelta[r.Dir]
	x, y := p.X+dd[0], p.Y+dd[1]
	if next := w.Places[placeID(x, y)]; next != nil {
		return a.moveTo(ctx, r.N, w, next)
	}
	return a.newPlace(ctx, r.N, w, x, y, dirOpposite[r.Dir], rumour)
}

func (a *app) jump(ctx context.Context, r request) error {
	w, err := a.load(r.World)
	if err != nil {
		return err
	}
	p := w.Places[r.Place]
	if p == nil {
		return errNotSeen
	}
	return a.moveTo(ctx, r.N, w, p)
}

// moveTo makes p the current place once its scene is shown: a scene that
// has to be drawn again and fails leaves the visitor where they were.
func (a *app) moveTo(ctx context.Context, n int, w *World, p *Place) error {
	prev := w.Current
	w.Current = p.ID
	if err := a.showPlace(ctx, n, w, p); err != nil {
		w.Current = prev
		return err
	}
	p.Visited = time.Now()
	return a.store.Save(w)
}

func (a *app) look(ctx context.Context, r request) error {
	w, err := a.load(r.World)
	if err != nil {
		return err
	}
	p := w.Here()
	if p == nil {
		return errNotFound
	}
	var obj *Thing
	for i := range p.Objects {
		if p.Objects[i].ID == r.Object {
			obj = &p.Objects[i]
		}
	}
	if obj == nil {
		return errNotFound
	}
	key := sceneKey(p.ID, obj.ID)
	sc, err := a.store.LoadScene(w.ID, key)
	if err != nil {
		return err
	}
	if sc != nil {
		return a.sendScene(r.N, w, sc, obj.ID, true, nil)
	}
	if err := a.preflight(); err != nil {
		return err
	}
	d, err := a.runModel(ctx, r.N, w, key, "detail", 0, Request{User: detailPrompt(w, p, *obj)})
	if err != nil {
		return err
	}
	if len(d.Prims) == 0 {
		return errNoScene
	}
	// Parts of a detail never open a deeper scene: keep them as scenery.
	for i := range d.Groups {
		if d.Groups[i].IsObject() {
			d.Groups[i].ID = "d-" + strings.TrimPrefix(d.Groups[i].ID, "o-")
		}
	}
	for i := range d.Prims {
		if strings.HasPrefix(d.Prims[i].G, "o-") {
			d.Prims[i].G = "d-" + strings.TrimPrefix(d.Prims[i].G, "o-")
		}
	}
	sc = &Scene{Key: key, Title: firstNonEmpty(d.Head.Title, obj.Name), Text: clip(firstNonEmpty(d.Head.Text, obj.Desc), 400),
		Prims: d.Prims, Groups: d.Groups, Version: 1, Stats: d.Stats, Source: d.Source}
	w.AddLore(d.Head.Lore)
	if err := a.store.SaveScene(w.ID, sc); err != nil {
		return err
	}
	if err := a.store.Save(w); err != nil {
		return err
	}
	return a.sendScene(r.N, w, sc, obj.ID, false, nil)
}

func (a *app) sendMap(r request) error {
	w, err := a.load(r.World)
	if err != nil {
		return err
	}
	cells := w.Map(func(id string) bool { return a.store.HasScene(w.ID, id) })
	return a.emit(map[string]any{"ev": "carte", "n": r.N, "monde": w.ID, "nom_monde": w.Name, "cases": cells, "ici": w.Current})
}

// add asks the model what the pen strokes mean and appends its drawing of
// them to the current place.
func (a *app) add(ctx context.Context, r request) error {
	w, err := a.load(r.World)
	if err != nil {
		return err
	}
	p := w.Here()
	if p == nil {
		return errNotFound
	}
	sc, err := a.store.LoadScene(w.ID, p.ID)
	if err != nil {
		return err
	}
	if sc == nil {
		return errNotFound
	}
	if len(r.Lines) == 0 {
		return errNotUnderstood
	}
	if err := a.preflight(); err != nil {
		return err
	}
	img, box, err := renderStrokes(sc.Prims, r.Lines, 768)
	if err != nil {
		return err
	}
	base := len(sc.Prims)
	d, err := a.runModel(ctx, r.N, w, sc.Key, "ajout", base, Request{User: additionPrompt(w, p, sc, box), Image: img})
	if err != nil {
		return err
	}
	if (d.Head.Understood != nil && !*d.Head.Understood) || len(d.Prims) == 0 {
		// Tokens are booked; the world is untouched.
		if err := a.store.Save(w); err != nil {
			return err
		}
		return errNotUnderstood
	}
	mergeAddition(sc, d)
	sc.Version++
	p.Version = sc.Version
	added := clip(firstNonEmpty(d.Head.Added, "un ajout"), 120)
	p.Additions = append(p.Additions, added)
	p.Objects = objectsOf(sc.Groups)
	newExits := map[string]string{}
	for dir, rumour := range p.Exits {
		newExits[dir] = rumour
	}
	for dir, rumour := range d.Head.Exits {
		if _, ok := newExits[dir]; !ok && strings.TrimSpace(rumour) != "" {
			newExits[dir] = rumour
		}
	}
	for _, g := range d.Groups {
		if dir, ok := strings.CutPrefix(g.ID, "d-sortie-"); ok {
			dir = strings.SplitN(dir, "-", 2)[0]
			if _, known := dirDelta[dir]; known && newExits[dir] == "" {
				newExits[dir] = firstNonEmpty(g.Desc, added)
			}
		}
	}
	w.SetExits(p, newExits, "")
	w.AddLore(d.Head.Lore)
	if err := a.store.SaveScene(w.ID, sc); err != nil {
		return err
	}
	if err := a.store.Save(w); err != nil {
		return err
	}
	// The scene keeps the stats of its first drawing; the frontend shows
	// how long this addition took.
	return a.sendScene(r.N, w, sc, "", false, map[string]any{"ajout": added, "base": base, "stats": d.Stats})
}

// mergeAddition appends the new groups to the scene, renaming ids that
// are already taken so cached details stay attached to their objects.
func mergeAddition(sc *Scene, d *Draft) {
	taken := map[string]bool{}
	for _, g := range sc.Groups {
		taken[g.ID] = true
	}
	rename := map[string]string{}
	for _, g := range d.Groups {
		id := g.ID
		for k := 2; taken[id]; k++ {
			id = fmt.Sprintf("%s-%d", g.ID, k)
		}
		taken[id] = true
		rename[g.ID] = id
		g.ID = id
		sc.Groups = append(sc.Groups, g)
	}
	for _, p := range d.Prims {
		if nid, ok := rename[p.G]; ok {
			p.G = nid
		}
		sc.Prims = append(sc.Prims, p)
	}
	sc.Source += "\n" + d.Source
}
