package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"syscall"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
)

const (
	requestTimeout = 20 * time.Second
	// How long the login waits for the phone, as `tailscale up` does not
	// bound it at all.
	loginTimeout = 10 * time.Minute
)

// request is a message from the frontend. Req is echoed in every answer so
// that the frontend can drop answers to requests it has moved on from.
//
// Ops: status, up, down, login, logout, pref (Key, Value), exitnode (ID,
// empty for none), suggest, profile (ID).
type request struct {
	Op    string `json:"op"`
	Req   int    `json:"req"`
	Key   string `json:"key"`
	Value bool   `json:"value"`
	ID    string `json:"id"`
}

type readyEvent struct {
	Ev string `json:"ev"`
}

// loginEvent carries the URL to open on the phone, or the state of a login
// that needs no URL (approval by an admin, finished).
type loginEvent struct {
	Ev    string `json:"ev"`
	Req   int    `json:"req"`
	State string `json:"state"`
	URL   string `json:"url,omitempty"`
}

type doneEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Op      string `json:"op"`
	Message string `json:"message"`
}

type errorEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Op      string `json:"op"`
	Message string `json:"message"`
}

type app struct {
	d   daemon
	now func() time.Time
	// cache keeps the last good status; nil keeps nothing.
	cache *statusCache
	// emit delivers one event to the frontend.
	emit func(v any) error

	mu     sync.Mutex
	login  context.CancelFunc
	watch  context.CancelFunc
	cancel []context.CancelFunc
}

func newApp(d daemon) *app {
	return &app{d: d, now: time.Now}
}

func encodeEvent(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func (a *app) send(v any) {
	if err := a.emit(v); err != nil {
		log.Printf("send: %v", err)
	}
}

// handle runs one request in its own goroutine, so a slow daemon never
// blocks the socket loop.
func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("bad request %q: %v", body, err)
		return
	}
	if r.Op == "login" {
		a.startLogin(r)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	a.mu.Lock()
	a.cancel = append(a.cancel, cancel)
	a.mu.Unlock()
	go func() {
		defer cancel()
		if err := a.run(ctx, r); err != nil {
			a.send(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: describe(err)})
		}
	}()
}

// cancelAll stops what runs for a frontend that went away.
func (a *app) cancelAll() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range a.cancel {
		c()
	}
	a.cancel = nil
	if a.login != nil {
		a.login()
		a.login = nil
	}
	if a.watch != nil {
		a.watch()
		a.watch = nil
	}
}

func (a *app) run(ctx context.Context, r request) error {
	switch r.Op {
	case "status":
	case "up", "down":
		_, err := a.d.EditPrefs(ctx, &ipn.MaskedPrefs{
			Prefs:          ipn.Prefs{WantRunning: r.Op == "up"},
			WantRunningSet: true,
		})
		if err != nil {
			return err
		}
	case "logout":
		if err := a.d.Logout(ctx); err != nil {
			return err
		}
	case "pref":
		mp, err := prefEdit(r.Key, r.Value)
		if err != nil {
			return err
		}
		if _, err := a.d.EditPrefs(ctx, mp); err != nil {
			return err
		}
	case "exitnode":
		_, err := a.d.EditPrefs(ctx, &ipn.MaskedPrefs{
			Prefs:         ipn.Prefs{ExitNodeID: tailcfg.StableNodeID(r.ID)},
			ExitNodeIDSet: true,
			ExitNodeIPSet: true,
		})
		if err != nil {
			return err
		}
	case "suggest":
		s, err := a.d.SuggestExitNode(ctx)
		if err != nil {
			return err
		}
		a.send(doneEvent{Ev: "done", Req: r.Req, Op: "suggest", Message: string(s.ID)})
		return nil
	case "profile":
		if err := a.d.SwitchProfile(ctx, ipn.ProfileID(r.ID)); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown request %q", r.Op)
	}
	ev, err := a.status(ctx)
	if err != nil {
		// Only a status request falls back to the cache: an action that
		// failed has to say so.
		cached, ok := a.cachedStatus()
		if r.Op != "status" || !ok {
			return err
		}
		log.Printf("status: %v; serving the cached copy", err)
		ev = cached
	}
	ev.Req = r.Req
	a.send(ev)
	return nil
}

// cachedStatus returns the last good status marked offline, false when
// there is none.
func (a *app) cachedStatus() (statusEvent, bool) {
	if a.cache == nil {
		return statusEvent{}, false
	}
	ev, ok := a.cache.load()
	if !ok {
		return statusEvent{}, false
	}
	ev.Offline = true
	return ev, true
}

// prefEdit maps a settings toggle of the frontend to the preference it
// changes. Only these keys can be changed from the tablet.
func prefEdit(key string, v bool) (*ipn.MaskedPrefs, error) {
	mp := &ipn.MaskedPrefs{}
	switch key {
	case "routeAll":
		mp.RouteAll, mp.RouteAllSet = v, true
	case "ssh":
		mp.RunSSH, mp.RunSSHSet = v, true
	case "lanAccess":
		mp.ExitNodeAllowLANAccess, mp.ExitNodeAllowLANAccessSet = v, true
	case "shieldsUp":
		mp.ShieldsUp, mp.ShieldsUpSet = v, true
	case "corpDNS":
		mp.CorpDNS, mp.CorpDNSSet = v, true
	default:
		return nil, fmt.Errorf("unknown setting %q", key)
	}
	return mp, nil
}

func (a *app) status(ctx context.Context) (statusEvent, error) {
	st, err := a.d.Status(ctx)
	if err != nil {
		return statusEvent{}, err
	}
	prefs, err := a.d.GetPrefs(ctx)
	if err != nil {
		return statusEvent{}, err
	}
	current, all, err := a.d.ProfileStatus(ctx)
	if err != nil {
		// Profiles are a convenience; the rest of the screen still works.
		log.Printf("profiles: %v", err)
	}
	now := a.now()
	ev := buildStatus(st, prefs, current, all, now)
	ev.SyncedAt = now.Unix()
	if a.cache != nil {
		if err := a.cache.save(ev); err != nil {
			log.Printf("status cache: %v", err)
		}
	}
	return ev, nil
}

// startLogin runs the interactive login of `tailscale up`: watch the bus,
// ask tailscaled to run, start the login, then report the URL to open on
// the phone and the end of the login. A new login replaces the previous one.
func (a *app) startLogin(r request) {
	ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
	a.mu.Lock()
	if a.login != nil {
		a.login()
	}
	a.login = cancel
	a.mu.Unlock()
	go func() {
		defer cancel()
		err := a.runLogin(ctx, r)
		if err != nil && ctx.Err() == nil {
			a.send(errorEvent{Ev: "error", Req: r.Req, Op: "login", Message: describe(err)})
		}
	}()
}

func (a *app) runLogin(ctx context.Context, r request) error {
	started := make(chan struct{})
	watchErr := make(chan error, 1)
	lastURL := ""
	go func() {
		first := true
		err := a.d.Watch(ctx, ipn.NotifyInitialState, func(n ipn.Notify) bool {
			if first {
				first = false
				close(started)
			}
			if n.ErrMessage != nil {
				a.send(errorEvent{Ev: "error", Req: r.Req, Op: "login", Message: *n.ErrMessage})
			}
			if n.BrowseToURL != nil && *n.BrowseToURL != "" && *n.BrowseToURL != lastURL {
				lastURL = *n.BrowseToURL
				a.send(loginEvent{Ev: "login", Req: r.Req, State: "url", URL: lastURL})
			}
			if n.State != nil {
				switch *n.State {
				case ipn.NeedsMachineAuth:
					a.send(loginEvent{Ev: "login", Req: r.Req, State: "approval"})
				case ipn.Running:
					return false
				}
			}
			return true
		})
		watchErr <- err
	}()
	select {
	case <-started:
	case err := <-watchErr:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	_, err := a.d.EditPrefs(reqCtx, &ipn.MaskedPrefs{
		Prefs:          ipn.Prefs{WantRunning: true},
		WantRunningSet: true,
	})
	if err != nil {
		return err
	}
	if err := a.d.StartLoginInteractive(reqCtx); err != nil {
		return err
	}
	err = <-watchErr
	if err == nil {
		a.send(loginEvent{Ev: "login", Req: r.Req, State: "done"})
		sctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		ev, err := a.status(sctx)
		if err != nil {
			return err
		}
		ev.Req = r.Req
		a.send(ev)
		return nil
	}
	return err
}

// startWatch pushes a fresh status whenever tailscaled changes state or
// preferences, so that the screen follows changes made elsewhere (the CLI,
// the admin console). Peer churn is left to Refresh: redrawing a list on
// e-ink every few seconds would flash the screen for little gain.
func (a *app) startWatch() {
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.watch != nil {
		a.watch()
	}
	a.watch = cancel
	a.mu.Unlock()
	go func() {
		for ctx.Err() == nil {
			err := a.d.Watch(ctx, 0, func(n ipn.Notify) bool {
				if n.State == nil && n.Prefs == nil {
					return true
				}
				sctx, cancel := context.WithTimeout(ctx, requestTimeout)
				defer cancel()
				ev, err := a.status(sctx)
				if err == nil {
					a.send(ev)
				}
				return true
			})
			if ctx.Err() != nil {
				return
			}
			log.Printf("watch: %v", err)
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
			}
		}
	}()
}

// describe turns an error into a sentence for the screen.
func describe(err error) string {
	switch {
	case errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ECONNREFUSED):
		return "tailscaled is not running on the tablet."
	case errors.Is(err, context.DeadlineExceeded):
		return "tailscaled did not answer in time."
	}
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 && strings.Contains(msg, "localapi") {
		msg = msg[i+2:]
	}
	return strings.TrimSpace(msg)
}
