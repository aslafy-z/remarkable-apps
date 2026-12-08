package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The offline pack: answers fetched ahead of a flight by a "prep" run, in
// <cache>/pack. It uses the file format and the keys of the browsing
// cache, so a prefetched view replays exactly like a visited one, but the
// browsing cache's pruning only looks at the files of <cache> itself and
// never evicts it. A complete run replaces the previous pack.

// Bounds of the pack and of a run; variables so that tests shrink them.
var (
	maxPackBytes int64 = 100 << 20
	maxPackFiles       = 4000
	// A run started on open is skipped while the last complete or
	// cancelled one is younger than packMaxAge, or the last failed one
	// younger than retryAfterFailure.
	packMaxAge        = 6 * time.Hour
	retryAfterFailure = 15 * time.Minute
	// GitHub allows 30 searches a minute; the prefetch keeps below that so
	// that the user's own browsing still gets through.
	searchPace = 2500 * time.Millisecond
	// Wait before the one retry of an item refused by the rate limit.
	rateLimitWait = 30 * time.Second
	// Wait before the one retry of an item that met a network error: a
	// single lost request on hotel Wi-Fi must not end the run.
	networkRetryWait = 5 * time.Second
	prepWorkers      = 3
	// Progress events are sent at most this often, or at each tenth of
	// the run: each one redraws the e-ink screen.
	prepEmitEvery = 15 * time.Second
)

// Pages of each list prefetched, at the frontend's page size.
const (
	inboxPages = 8
	workPages  = 4
	packRepos  = 20
	// Discovery: star lists prefetched, READMEs of their repositories,
	// and history entries whose documents are prefetched.
	packStarLists    = 10
	packStarListDocs = 40
	packHistory      = 30
	prepLimit        = 30 * time.Minute
	stateFile        = ".state.json"
	// Rows per list page on the rM2 (RowList.rowsFit at full screen), for
	// a run started from the command line.
	defaultPrepPer = 15
)

// packState is what the last complete run left, kept in the pack
// directory under a hidden name so that pruning never removes it.
type packState struct {
	// End of the last complete run, Unix seconds; 0 before the first.
	At     int64 `json:"at"`
	Items  int   `json:"items"`
	Bytes  int64 `json:"bytes"`
	Failed int   `json:"failed"`
	// End of the last run that did not complete, and why: cancelled or
	// failed.
	TriedAt int64  `json:"triedAt,omitempty"`
	Outcome string `json:"outcome,omitempty"`
}

// prepEvent reports the pack: the run in progress, or the last complete
// one.
type prepEvent struct {
	Ev      string `json:"ev"`
	Running bool   `json:"running"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	// Bytes written by the run in progress, or the size of the pack.
	Bytes  int64 `json:"bytes"`
	At     int64 `json:"at"`
	Items  int   `json:"items"`
	Failed int   `json:"failed"`
	// Why the last run stopped early, in French for the screen.
	Message string `json:"message,omitempty"`
}

// prefetcher holds the run in progress. Runs live outside the request
// slots: closing the window does not stop one.
type prefetcher struct {
	mu       sync.Mutex
	cancel   context.CancelFunc
	finished chan struct{}
	progress prepEvent
	lastEmit time.Time
	// Done count of the last event sent, for the tenth-of-run steps.
	lastDone int
}

func (a *app) packCache() *viewCache {
	if a.cache == nil {
		return nil
	}
	return &viewCache{dir: filepath.Join(a.cache.dir, "pack"), pack: true}
}

func (a *app) loadPackState() packState {
	var st packState
	if pc := a.packCache(); pc != nil {
		if data, err := os.ReadFile(filepath.Join(pc.dir, stateFile)); err == nil {
			json.Unmarshal(data, &st)
		}
	}
	return st
}

func (a *app) savePackState(st packState) error {
	pc := a.packCache()
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp := filepath.Join(pc.dir, ".state.new")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(pc.dir, stateFile))
}

// prepOp answers the requests about the pack: prep (start a run, or with
// Auto only when the pack is stale), cancelPrep and prepStatus.
func (a *app) prepOp(r request) {
	switch r.Op {
	case "prepStatus":
		a.emitPrep(true)
	case "cancelPrep":
		a.prep.mu.Lock()
		if a.prep.cancel != nil {
			a.prep.cancel()
		}
		a.prep.mu.Unlock()
	case "prep":
		if !a.startPrep(r.Auto, r.Per) {
			a.emitPrep(true)
		}
	}
}

// startPrep starts a run unless one is running, nobody is signed in, the
// offline switch is on, or auto is set and the pack does not need one.
// It reports whether it started one.
func (a *app) startPrep(auto bool, per int) bool {
	if a.cache == nil || a.store.load() == nil || a.gh.forcedOffline() {
		return false
	}
	if auto && !packStale(a.loadPackState(), time.Now()) {
		return false
	}
	a.prep.mu.Lock()
	defer a.prep.mu.Unlock()
	if a.prep.cancel != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), prepLimit)
	finished := make(chan struct{})
	a.prep.cancel, a.prep.finished = cancel, finished
	a.prep.lastDone = 0
	st := a.loadPackState()
	a.prep.progress = prepEvent{Ev: "prep", Running: true, At: st.At, Items: st.Items}
	go func() {
		defer close(finished)
		defer cancel()
		a.runPrep(ctx, per, auto)
	}()
	return true
}

// packStale tells whether a run started on open should go ahead.
func packStale(st packState, now time.Time) bool {
	if now.Sub(time.Unix(st.At, 0)) < packMaxAge {
		return false
	}
	switch st.Outcome {
	case "cancelled":
		return now.Sub(time.Unix(st.TriedAt, 0)) >= packMaxAge
	case "failed":
		return now.Sub(time.Unix(st.TriedAt, 0)) >= retryAfterFailure
	}
	return true
}

// stopPrep cancels the run in progress and waits for its workers.
func (a *app) stopPrep() {
	a.prep.mu.Lock()
	cancel, finished := a.prep.cancel, a.prep.finished
	a.prep.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-finished
}

func (a *app) setAttached(on bool) {
	a.prep.mu.Lock()
	a.attached = on
	a.prep.mu.Unlock()
}

// emitPrep sends the progress to an attached frontend, at most every
// prepEmitEvery or tenth of the run, unless forced.
func (a *app) emitPrep(force bool) {
	a.prep.mu.Lock()
	ev := a.prep.progress
	running := a.prep.cancel != nil
	step := ev.Total >= 20 && (ev.Done-a.prep.lastDone)*10 >= ev.Total
	if !force && (!a.attached || (!step && time.Since(a.prep.lastEmit) < prepEmitEvery)) {
		a.prep.mu.Unlock()
		return
	}
	a.prep.lastEmit, a.prep.lastDone = time.Now(), ev.Done
	a.prep.mu.Unlock()
	if !running {
		st := a.loadPackState()
		message := ev.Message
		ev = prepEvent{Ev: "prep", At: st.At, Items: st.Items, Bytes: st.Bytes, Failed: st.Failed, Message: message}
	}
	if a.emit != nil {
		a.emit(ev)
	}
}

func (a *app) updatePrep(change func(*prepEvent)) {
	a.prep.mu.Lock()
	change(&a.prep.progress)
	a.prep.mu.Unlock()
	a.emitPrep(false)
}

// prepJob is one answer to fetch into the pack.
type prepJob struct {
	r    request
	view func(context.Context, request) error
}

// prepRun is the state of one run, shared by its workers.
type prepRun struct {
	a       *app
	pack    *viewCache
	ctx     context.Context
	stop    context.CancelCauseFunc
	started time.Time
	mu      sync.Mutex
	seen    map[string]bool
	bytes   int64
	files   int
	// A list page failed: what it leads to is unknown, so the previous
	// pack is kept whole and the run is not complete.
	listFailed bool
	// Items refused by the rate limit after their retry.
	limited int
}

// fatalError ends a run: GitHub cannot be reached or refuses the token.
type fatalError struct{ message string }

func (e *fatalError) Error() string { return e.message }

var (
	errPackFull    = errors.New("pack full")
	errRateLimited = &fatalError{"Limite de GitHub atteinte : réessaie plus tard."}
	errPrepTooLong = &fatalError{"Préparation trop longue (30 min) : arrêtée."}
	errNoSpace     = &fatalError{"Espace insuffisant : moins de 1,5 Go libre sur la tablette."}
)

func (a *app) runPrep(ctx context.Context, per int, auto bool) {
	if per <= 0 {
		per = defaultPer
	}
	pc := a.packCache()
	if err := os.MkdirAll(pc.dir, 0o700); err != nil {
		a.finishPrep("Impossible d'écrire le pack : "+err.Error(), "failed", nil, 0, time.Now())
		return
	}
	if !roomFor(pc.dir, 0) {
		a.finishPrep(errNoSpace.message, "failed", nil, 0, time.Now())
		return
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	ctx = context.WithValue(ctx, pacerKey{}, &pacer{every: searchPace})
	run := &prepRun{a: a, pack: pc, ctx: ctx, stop: stop, started: time.Now(), seen: map[string]bool{}}

	listReq := func(list, filter string, page int) request {
		// Exactly what main.qml's requestList sends, so that the key
		// matches a visit.
		return request{Op: "list", List: list, Filter: filter, State: "open", Page: page, Per: per}
	}
	if !auto {
		// A run started on open follows a fresh home page, already
		// cached.
		run.fetch(prepJob{request{Op: "home"}, a.home})
	}

	var inbox, work, repos []row
	for page := 1; page <= inboxPages; page++ {
		ev, ok := run.fetchList(listReq("inbox", "", page))
		inbox = append(inbox, ev.Items...)
		if !ok || !ev.More {
			break
		}
	}
	for _, l := range []struct{ list, filter string }{{"pulls", "review"}, {"pulls", "created"}, {"issues", "assigned"}} {
		for page := 1; page <= workPages; page++ {
			ev, ok := run.fetchList(listReq(l.list, l.filter, page))
			work = append(work, ev.Items...)
			if !ok || !ev.More {
				break
			}
		}
	}
	for page := 1; len(repos) < packRepos; page++ {
		ev, ok := run.fetchList(listReq("repos", "", page))
		repos = append(repos, ev.Items...)
		if !ok || !ev.More {
			break
		}
	}
	if len(repos) > packRepos {
		repos = repos[:packRepos]
	}

	// Most wanted first, so that a pack cut short by its bound or a
	// cancel holds the reviews: the work lists start with review
	// requests.
	var docs []prepJob
	var pulls []request
	for _, rw := range append(append(work, inbox...), repos...) {
		r := opensRequest(rw, per)
		if r.Op == "thread" {
			docs = append(docs, prepJob{r, a.thread})
			if rw.Type == "pr" {
				files := request{Op: "files", Repo: rw.Repo, Number: rw.Number}
				docs = append(docs, prepJob{files, a.files})
				pulls = append(pulls, r)
			}
		} else {
			docs = append(docs, prepJob{r, a.repo})
		}
	}
	run.fetchAll(docs)

	// Issues a pull request closes, read from its stored head.
	var linked []prepJob
	for _, r := range pulls {
		for _, ref := range run.linkedIssues(r) {
			linked = append(linked, prepJob{request{Op: "thread", Repo: ref.Repo, Number: ref.Number}, a.thread})
		}
	}
	run.fetchAll(linked)

	run.fetchAll(run.discovery(per))

	message, outcome := "", ""
	cause := context.Cause(ctx)
	var fatal *fatalError
	switch {
	case errors.As(cause, &fatal):
		message, outcome = fatal.message, "failed"
	case errors.Is(cause, errPackFull):
		message = fmt.Sprintf("Pack plein (%d Mo) : la suite n'est pas prise.", maxPackBytes>>20)
	case errors.Is(cause, context.DeadlineExceeded):
		message, outcome = errPrepTooLong.message, "failed"
	case cause != nil:
		message, outcome = "Préparation annulée.", "cancelled"
	case run.listFailed:
		message, outcome = "Une liste n'a pas pu être lue : pack précédent gardé, nouvel essai dans 15 min.", "failed"
	}
	a.finishPrep(message, outcome, run.keys(), run.failed(), run.started)
}

// keys returns the keys of every request the run tried.
func (run *prepRun) keys() map[string]bool {
	run.mu.Lock()
	defer run.mu.Unlock()
	keys := make(map[string]bool, len(run.seen))
	for k := range run.seen {
		keys[k] = true
	}
	return keys
}

// failed counts the items that could not be fetched.
func (run *prepRun) failed() int {
	run.a.prep.mu.Lock()
	defer run.a.prep.mu.Unlock()
	return run.a.prep.progress.Failed
}

// finishPrep ends a run. A complete run (outcome "") drops the pack
// answers of requests it did not plan (an item that failed keeps its older
// copy), then, over the bounds, older copies it did not rewrite; it never
// prunes what it wrote, which is the most wanted first. Any run keeps the
// message for the frontend.
func (a *app) finishPrep(message, outcome string, planned map[string]bool, failed int, started time.Time) {
	pc := a.packCache()
	st := a.loadPackState()
	if outcome == "" {
		removeUnplanned(pc.dir, planned)
		if files, bytes := dirUsage(pc.dir); files > maxPackFiles || bytes > maxPackBytes {
			removeOlder(pc.dir, started)
		}
		files, bytes := dirUsage(pc.dir)
		st = packState{At: time.Now().Unix(), Items: files, Bytes: bytes, Failed: failed}
		log.Printf("pack ready: %d answers, %d bytes, %d failed", files, bytes, failed)
	} else {
		st.TriedAt, st.Outcome = time.Now().Unix(), outcome
		log.Printf("pack run stopped: %s", message)
	}
	if err := a.savePackState(st); err != nil {
		log.Printf("pack state: %v", err)
	}
	a.prep.mu.Lock()
	a.prep.cancel = nil
	a.prep.progress.Running = false
	a.prep.progress.Message = message
	a.prep.mu.Unlock()
	a.emitPrep(true)
}

// discovery fetches the explore lists into the pack and returns the
// documents their rows open, with those of the bookmarks and of the
// newest history entries. A failed explore list does not fail the run:
// the work set is what the pack is for.
func (run *prepRun) discovery(per int) []prepJob {
	a := run.a
	explore := func(filter, query string, page int) listEvent {
		ev, _ := run.fetchPage(request{Op: "list", List: "explore", Filter: filter, Query: query, State: "open", Page: page, Per: per}, false)
		return ev
	}
	trending := explore("", "", 1)
	if trending.More {
		explore("", "", 2)
	}
	foryou := explore("foryou", "", 1)
	releases := explore("releases", "", 1)
	lists := explore("lists", "", 1)
	explore("topics", "", 1)
	explore("collections", "", 1)
	var starred []row
	for i, rw := range lists.Items {
		if i == packStarLists {
			break
		}
		starred = append(starred, explore("starlist", rw.Ref, 1).Items...)
	}
	if len(starred) > packStarListDocs {
		starred = starred[:packStarListDocs]
	}
	var rows []row
	rows = append(rows, trending.Items...)
	rows = append(rows, foryou.Items...)
	rows = append(rows, releases.Items...)
	rows = append(rows, starred...)
	for _, e := range a.bookmarks.entries() {
		rows = append(rows, e.row)
	}
	history := a.history.entries()
	for _, e := range history[:min(packHistory, len(history))] {
		rows = append(rows, e.row)
	}
	var jobs []prepJob
	for _, rw := range rows {
		r := opensRequest(rw, per)
		if isLocalList(r) {
			continue
		}
		jobs = append(jobs, prepJob{r, a.viewOf(r.Op)})
	}
	return jobs
}

// viewOf is the view that answers a read op.
func (a *app) viewOf(op string) func(context.Context, request) error {
	switch op {
	case "thread":
		return a.thread
	case "files":
		return a.files
	case "release":
		return a.release
	case "list":
		return a.list
	case "home":
		return a.home
	}
	return a.repo
}

// fetchList fetches one page of a list of the work set into the pack and
// returns it.
func (run *prepRun) fetchList(r request) (listEvent, bool) {
	return run.fetchPage(r, true)
}

// fetchPage fetches one page of a list into the pack and returns it. A
// failed page of the work set (critical) keeps the previous pack whole.
func (run *prepRun) fetchPage(r request, critical bool) (listEvent, bool) {
	run.a.updatePrep(func(p *prepEvent) { p.Total++ })
	v, ok := run.fetch(prepJob{r, run.a.list})
	if !ok || len(v.Events) == 0 {
		if critical && run.ctx.Err() == nil {
			run.mu.Lock()
			run.listFailed = true
			run.mu.Unlock()
		}
		return listEvent{}, false
	}
	ev, err := decodeView(v.Events[0])
	if err != nil {
		return listEvent{}, false
	}
	l, ok := ev.(listEvent)
	return l, ok
}

// fetchAll fetches documents with a few workers. The progress total
// grows by the whole batch at once, so the screen shows a real count.
func (run *prepRun) fetchAll(jobs []prepJob) {
	fresh := map[string]bool{}
	run.mu.Lock()
	for _, job := range jobs {
		if key := cacheKey(job.r); !run.seen[key] {
			fresh[key] = true
		}
	}
	run.mu.Unlock()
	run.a.updatePrep(func(p *prepEvent) { p.Total += len(fresh) })
	queue := make(chan prepJob)
	var wg sync.WaitGroup
	for range prepWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range queue {
				run.fetch(job)
			}
		}()
	}
	for _, job := range jobs {
		if run.ctx.Err() != nil {
			break
		}
		queue <- job
	}
	close(queue)
	wg.Wait()
}

// fetch runs one view quietly and saves its answer in the pack. A request
// already fetched by this run is skipped. It returns the answer and
// whether it was saved.
func (run *prepRun) fetch(job prepJob) (cachedView, bool) {
	key := cacheKey(job.r)
	run.mu.Lock()
	if run.seen[key] || run.ctx.Err() != nil {
		run.mu.Unlock()
		return cachedView{}, false
	}
	run.seen[key] = true
	run.mu.Unlock()

	v, err := run.get(job)
	saved := false
	if err == nil {
		// Stop before the answer that would pass the bounds: what the run
		// already wrote is the most wanted part.
		size := int64(0)
		if data, merr := json.Marshal(v); merr == nil {
			size = int64(len(data))
		}
		run.mu.Lock()
		full := run.bytes+size > maxPackBytes || run.files+1 > maxPackFiles
		run.mu.Unlock()
		if full {
			run.stop(errPackFull)
			return v, false
		}
		var n int64
		n, err = run.pack.saveSized(job.r, v)
		if errors.Is(err, errLowSpace) {
			run.stop(errNoSpace)
			return v, false
		}
		if err == nil {
			saved = true
			run.mu.Lock()
			run.bytes += n
			run.files++
			run.mu.Unlock()
		}
	}
	if err != nil && run.ctx.Err() == nil {
		code, message := describeError(err)
		switch code {
		case "network":
			run.stop(&fatalError{"Pas de réseau : préparation arrêtée."})
		case "auth":
			run.stop(&fatalError{"GitHub refuse la connexion : reconnecte-toi."})
		default:
			log.Printf("pack %s %s%s#%d %s: %s", job.r.Op, job.r.List, job.r.Repo, job.r.Number, strings.TrimSpace(job.r.Filter+" "+job.r.Query), message)
		}
	}
	run.mu.Lock()
	bytes := run.bytes
	run.mu.Unlock()
	run.a.updatePrep(func(p *prepEvent) {
		p.Done++
		p.Bytes = bytes
		if err != nil && run.ctx.Err() == nil {
			p.Failed++
		}
	})
	return v, saved
}

// get runs a view with a quiet recorder, retrying once after a rate
// limit refusal or a network error (not with the offline switch on).
func (run *prepRun) get(job prepJob) (cachedView, error) {
	for attempt := 0; ; attempt++ {
		v, keep, err := run.a.record(run.ctx, job.r, job.view, true)
		if err == nil && !keep {
			err = errors.New("incomplete answer")
		}
		if err == nil {
			return v, nil
		}
		code, _ := describeError(err)
		if code == "network" && attempt == 0 && !errors.Is(err, errForcedOffline) {
			select {
			case <-time.After(networkRetryWait):
				continue
			case <-run.ctx.Done():
				return v, run.ctx.Err()
			}
		}
		if code == "ratelimit" {
			if attempt == 0 {
				select {
				case <-time.After(rateLimitWait):
					continue
				case <-run.ctx.Done():
					return v, run.ctx.Err()
				}
			}
			// Still refused after the wait: the rest would be refused too.
			run.stop(errRateLimited)
		}
		return v, err
	}
}

// linkedIssues reads the issues a stored pull request closes.
func (run *prepRun) linkedIssues(r request) []linkRef {
	v, err := run.pack.load(r)
	if err != nil || len(v.Events) == 0 {
		return nil
	}
	var first struct {
		Head struct {
			Linked []linkRef `json:"linked"`
		} `json:"head"`
	}
	if json.Unmarshal(v.Events[0], &first) != nil {
		return nil
	}
	return first.Head.Linked
}

// opensRequest is what the frontend opens for a row (see openItem in
// main.qml): a pull request or an issue as a conversation, a release
// with its tag as the release, a person, topic, collection, star list or
// hub section as the first page of its explore list at per rows, and
// anything else as its repository.
func opensRequest(rw row, per int) request {
	list := func(filter, query string) request {
		return request{Op: "list", List: "explore", Filter: filter, Query: query, State: "open", Page: 1, Per: per}
	}
	switch rw.Type {
	case "pr", "issue":
		if rw.Number > 0 {
			return request{Op: "thread", Repo: rw.Repo, Number: rw.Number}
		}
	case "release":
		if rw.Ref != "" {
			return request{Op: "release", Repo: rw.Repo, Query: rw.Ref}
		}
	case "user":
		return list("user", rw.Login)
	case "topic", "collection", "starlist":
		return list(rw.Type, rw.Ref)
	case "section":
		return list(rw.Ref, "")
	}
	return request{Op: "repo", Repo: rw.Repo}
}

// available tells whether the document a row opens is stored. Local
// lists always are.
func (a *app) available(r request) bool {
	if isLocalList(r) {
		return true
	}
	for _, c := range []*viewCache{a.cache, a.packCache()} {
		if c != nil && c.has(r) {
			return true
		}
	}
	return false
}

// withAvail completes a home page or a list as it is sent: which rows
// open a stored document (avail) and which are bookmarked (kept), and on
// the home page the Recent rows from the history. None of it is cached:
// it changes as the pack fills and as things are kept or opened. Rows
// that open a list are marked at the frontend's page size, Per (15 when
// the request has none, as for home).
func (a *app) withAvail(v any, r request) any {
	per := r.Per
	if per <= 0 {
		per = defaultPrepPer
	}
	kept := a.keptKeys()
	marks := func(avail, keep map[string]bool, rows []row) {
		for _, rw := range rows {
			avail[rw.Key] = a.available(opensRequest(rw, per))
			if kept[savedKey(rw)] {
				keep[rw.Key] = true
			}
		}
	}
	switch ev := v.(type) {
	case homeEvent:
		ev.Recent = a.recent()
		ev.Avail, ev.Kept = map[string]bool{}, map[string]bool{}
		marks(ev.Avail, ev.Kept, ev.Latest)
		marks(ev.Avail, ev.Kept, ev.Recent)
		for _, ref := range r.Refs {
			ev.Avail[ref.Key] = a.available(opensRequest(row{Type: ref.Type, Repo: ref.Repo, Number: ref.Number}, per))
		}
		return ev
	case listEvent:
		ev.Avail, ev.Kept = map[string]bool{}, map[string]bool{}
		marks(ev.Avail, ev.Kept, ev.Items)
		return ev
	}
	return v
}

// removeOlder removes the answers of dir written before t.
func removeOlder(dir string, t time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(t) {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// removeUnplanned removes the answers of dir whose key is not planned.
func removeUnplanned(dir string, planned map[string]bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") && !planned[e.Name()] {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// dirUsage counts the answers of dir and their bytes.
func dirUsage(dir string) (int, int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	files, bytes := 0, int64(0)
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if info, err := e.Info(); err == nil {
			files++
			bytes += info.Size()
		}
	}
	return files, bytes
}

// pacer spaces the search requests of a prefetch.
type pacer struct {
	mu    sync.Mutex
	next  time.Time
	every time.Duration
}

type pacerKey struct{}

// pace waits for the search slot of a prefetch; browsing has no pacer and
// never waits.
func pace(ctx context.Context) error {
	p, _ := ctx.Value(pacerKey{}).(*pacer)
	if p == nil {
		return nil
	}
	p.mu.Lock()
	now := time.Now()
	at := p.next
	if at.Before(now) {
		at = now
	}
	p.next = at.Add(p.every)
	p.mu.Unlock()
	select {
	case <-time.After(time.Until(at)):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
