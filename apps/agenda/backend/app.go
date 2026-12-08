package main

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"
)

// request is a frontend message. Every request carries a number that the
// answer echoes.
type request struct {
	Op     string `json:"op"`
	Req    int    `json:"req"`
	From   string `json:"from,omitempty"`
	Days   int    `json:"days,omitempty"`
	Key    string `json:"k,omitempty"`
	ID     string `json:"id,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

type calState struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Hidden bool   `json:"hidden"`
	Events int    `json:"events"`
	// Unix seconds of the last download that succeeded, 0 if none.
	Synced int64  `json:"synced"`
	Error  string `json:"error,omitempty"`
	Cached bool   `json:"cached"`
}

type stateEvent struct {
	Ev      string     `json:"ev"`
	Req     int        `json:"req"`
	Cals    []calState `json:"cals"`
	Syncing bool       `json:"syncing"`
	Pairing bool       `json:"pairing"`
	// Grows each time the events change, so the frontend knows to ask
	// for the shown period again.
	Gen int `json:"gen"`
}

type rangeEvent struct {
	Ev   string `json:"ev"`
	Req  int    `json:"req"`
	From string `json:"from"`
	Days []day  `json:"days"`
	Gen  int    `json:"gen"`
}

type detailEvent struct {
	Ev     string `json:"ev"`
	Req    int    `json:"req"`
	Detail detail `json:"detail"`
}

type pairEvent struct {
	Ev    string   `json:"ev"`
	Req   int      `json:"req"`
	URL   string   `json:"url,omitempty"`
	Added []string `json:"added,omitempty"`
}

type errorEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Op      string `json:"op"`
	Message string `json:"message"`
}

type readyEvent struct {
	Ev string `json:"ev"`
}

const (
	// A range answer must fit in one socket record with room to spare.
	maxRangeBytes = 100 << 10
	syncEvery     = 30 * time.Minute
	// Opening the app syncs when the last download is older than this.
	staleAfter = 10 * time.Minute
)

type app struct {
	st   *store
	pair *pairing
	loc  *time.Location
	emit func(v any) error

	mu      sync.Mutex
	syncing bool
	gen     int
	shown   map[string]shown
	stopBg  context.CancelFunc
}

func newApp(st *store, pair *pairing, loc *time.Location) *app {
	a := &app{st: st, pair: pair, loc: loc, emit: func(any) error { return nil }, shown: map[string]shown{}}
	pair.onAdded = func(names []string) {
		a.bump()
		a.send(pairEvent{Ev: "paired", Added: names})
		a.send(a.state(0))
	}
	return a
}

func encodeEvent(v any) ([]byte, error) { return json.Marshal(v) }

func (a *app) send(v any) {
	if err := a.emit(v); err != nil {
		log.Printf("send: %v", err)
	}
}

func (a *app) bump() {
	a.mu.Lock()
	a.gen++
	a.mu.Unlock()
}

func (a *app) state(req int) stateEvent {
	a.mu.Lock()
	ev := stateEvent{Ev: "state", Req: req, Syncing: a.syncing, Gen: a.gen, Cals: []calState{}}
	a.mu.Unlock()
	ev.Pairing = a.pair.running()
	a.st.mu.Lock()
	for _, c := range a.st.cals {
		cs := calState{ID: c.conf.ID, Name: c.name, Hidden: c.conf.Hidden, Events: c.count, Error: c.meta.Error, Cached: c.ix != nil}
		if !c.meta.Synced.IsZero() {
			cs.Synced = c.meta.Synced.Unix()
		}
		ev.Cals = append(ev.Cals, cs)
	}
	a.st.mu.Unlock()
	return ev
}

func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("bad request: %v", err)
		return
	}
	switch r.Op {
	case "state":
		a.send(a.state(r.Req))
	case "range":
		a.send(a.rangeOf(r))
	case "detail":
		a.detail(r)
	case "sync":
		a.syncNow(r.Req)
	case "pair":
		url, err := a.pair.start()
		if err != nil {
			a.send(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: err.Error()})
			return
		}
		a.send(pairEvent{Ev: "pair", Req: r.Req, URL: url})
	case "unpair":
		a.pair.stop()
		a.send(a.state(r.Req))
	case "hide":
		a.change(r, a.st.setHidden(r.ID, r.Hidden))
	case "remove":
		a.change(r, a.st.remove(r.ID))
	default:
		a.send(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: "unknown request"})
	}
}

func (a *app) change(r request, err error) {
	if err != nil {
		a.send(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: err.Error()})
		return
	}
	a.bump()
	a.send(a.state(r.Req))
}

func (a *app) rangeOf(r request) rangeEvent {
	from, err := time.ParseInLocation("2006-01-02", r.From, a.loc)
	if err != nil {
		from = time.Now().In(a.loc)
	}
	n := r.Days
	if n < 1 {
		n = 1
	}
	if n > 62 {
		n = 62
	}
	keys := map[string]shown{}
	a.st.mu.Lock()
	days := buildDays(a.st.cals, from, n, a.loc, keys)
	a.st.mu.Unlock()
	days = fitDays(days, maxRangeBytes)
	a.mu.Lock()
	a.shown = keys
	gen := a.gen
	a.mu.Unlock()
	return rangeEvent{Ev: "range", Req: r.Req, From: dayStart(from, a.loc).Format("2006-01-02"), Days: days, Gen: gen}
}

func (a *app) detail(r request) {
	a.mu.Lock()
	sh, ok := a.shown[r.Key]
	a.mu.Unlock()
	if !ok {
		a.send(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: "événement introuvable, actualisez"})
		return
	}
	name := ""
	a.st.mu.Lock()
	if sh.cal < len(a.st.cals) {
		name = a.st.cals[sh.cal].name
	}
	a.st.mu.Unlock()
	a.send(detailEvent{Ev: "detail", Req: r.Req, Detail: makeDetail(r.Key, sh, name, a.loc)})
}

// syncNow downloads every calendar unless a download is running, then
// pushes the new state.
func (a *app) syncNow(req int) {
	a.mu.Lock()
	if a.syncing {
		a.mu.Unlock()
		a.send(a.state(req))
		return
	}
	a.syncing = true
	a.mu.Unlock()
	a.send(a.state(req))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		a.st.syncAll(ctx)
		a.mu.Lock()
		a.syncing = false
		a.gen++
		a.mu.Unlock()
		a.send(a.state(0))
	}()
}

func (a *app) lastSync() time.Time {
	var newest time.Time
	for _, c := range a.st.calendars() {
		a.st.mu.Lock()
		if c.meta.Synced.After(newest) {
			newest = c.meta.Synced
		}
		a.st.mu.Unlock()
	}
	return newest
}

// connected starts the periodic download while a frontend is open.
func (a *app) connected() {
	a.send(readyEvent{Ev: "ready"})
	if len(a.st.calendars()) > 0 && time.Since(a.lastSync()) > staleAfter {
		a.syncNow(0)
	}
	a.mu.Lock()
	if a.stopBg != nil {
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.stopBg = cancel
	a.mu.Unlock()
	go func() {
		t := time.NewTicker(syncEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if len(a.st.calendars()) > 0 {
					a.syncNow(0)
				}
			}
		}
	}()
}

// disconnected stops the periodic download and closes the pairing page.
func (a *app) disconnected() {
	a.mu.Lock()
	if a.stopBg != nil {
		a.stopBg()
		a.stopBg = nil
	}
	a.mu.Unlock()
	a.pair.stop()
}
