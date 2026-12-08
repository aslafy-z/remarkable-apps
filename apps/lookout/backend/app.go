package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
	_ "time/tzdata"
)

// request is a message from the frontend. Req is echoed in every answer so
// that the frontend drops answers to a request it has moved on from.
//
// Ops and their answers ("ev"):
//
//	home                         home
//	search   query               results
//	object   kind ns name        object
//	logs     ns name container previous page   logs
//	events   warnings fold ns page              events
//	explain  kind ns name        explain (Claude, read-only)
//	pen      strokes width height              pen (Claude reads the handwriting)
//	machine  name                machine (Talos)
//	etcd                         etcd (Talos)
//	sites                        sites (Talos KubeSpan)
//	upgrade                      upgrade (plan only)
//	pin      kind ns name on     pins
//	act      action kind ns name replicas      done
//
// Any op may answer "error" {op, message} instead.
type request struct {
	Op   string `json:"op"`
	Req  int    `json:"req"`
	Kind string `json:"kind"`
	NS   string `json:"ns"`
	Name string `json:"name"`

	Query string `json:"query"`

	Container string `json:"container"`
	Previous  bool   `json:"previous"`
	Page      int    `json:"page"`
	Refresh   bool   `json:"refresh"`

	Warnings bool `json:"warnings"`
	Fold     bool `json:"fold"`

	Strokes [][]float64 `json:"strokes"`
	Width   int         `json:"width"`
	Height  int         `json:"height"`

	On bool `json:"on"`

	Action   string `json:"action"`
	Replicas int    `json:"replicas"`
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

type app struct {
	kube   *kube
	talos  *talosAccess
	claude *claudeAccess
	state  *stateStore
	now    func() time.Time

	emit func(v any) error

	mu      sync.Mutex
	cancels map[string]context.CancelFunc

	index  *searchIndex
	logs   *logCache
	latest *releaseCache
}

func newApp(home string) *app {
	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		kubeconfig = filepath.Join(home, ".kube", "config")
	}
	dir := filepath.Join(home, ".config", "lookout")
	talosconfig := os.Getenv("TALOSCONFIG")
	if talosconfig == "" {
		talosconfig = filepath.Join(dir, "talosconfig")
	}
	keyPath := os.Getenv("LOOKOUT_KEY_FILE")
	if keyPath == "" {
		keyPath = filepath.Join(home, ".config", "croquis", "anthropic-key")
	}
	a := &app{
		kube:    &kube{path: kubeconfig},
		talos:   &talosAccess{path: talosconfig},
		claude:  &claudeAccess{keyPath: keyPath},
		state:   &stateStore{path: filepath.Join(dir, "state.json")},
		now:     time.Now,
		cancels: map[string]context.CancelFunc{},
		logs:    &logCache{},
		latest:  &releaseCache{},
	}
	a.index = &searchIndex{app: a}
	return a
}

var paris = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Paris"); err == nil {
		return l
	}
	return time.UTC
}()

func clock(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(paris).Format("15:04")
}

// slotOf groups ops so that a new request cancels the previous one of the
// same slot only.
func slotOf(op string) string {
	switch op {
	case "act", "pin":
		return op
	case "explain", "pen":
		return "claude"
	case "home":
		return "home"
	}
	return "view"
}

func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("bad request: %v", err)
		return
	}
	slot := slotOf(r.Op)
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout(r.Op))
	a.mu.Lock()
	if prev := a.cancels[slot]; prev != nil {
		prev()
	}
	a.cancels[slot] = cancel
	a.mu.Unlock()
	go func() {
		defer cancel()
		a.serve(ctx, r)
	}()
}

func requestTimeout(op string) time.Duration {
	switch op {
	case "explain", "pen":
		return 120 * time.Second
	}
	return 45 * time.Second
}

func (a *app) cancelAll() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, c := range a.cancels {
		c()
		delete(a.cancels, k)
	}
}

func (a *app) serve(ctx context.Context, r request) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("panic in %s: %v", r.Op, p)
			a.send(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: "erreur interne"})
		}
	}()
	ev, err := a.run(ctx, r)
	if errors.Is(ctx.Err(), context.Canceled) {
		return
	}
	if err != nil {
		log.Printf("%s: %v", r.Op, err)
		a.send(errorEvent{Ev: "error", Req: r.Req, Op: r.Op, Message: describeError(err)})
		return
	}
	a.send(ev)
}

func (a *app) send(v any) {
	if a.emit == nil {
		return
	}
	if err := a.emit(v); err != nil {
		log.Printf("send: %v", err)
	}
}

func (a *app) run(ctx context.Context, r request) (any, error) {
	switch r.Op {
	case "home":
		return a.home(ctx, r)
	case "search":
		return a.search(ctx, r)
	case "object":
		return a.object(ctx, r)
	case "logs":
		return a.readLogs(ctx, r)
	case "events":
		return a.events(ctx, r)
	case "explain":
		return a.explain(ctx, r)
	case "pen":
		return a.pen(ctx, r)
	case "machine":
		return a.machine(ctx, r)
	case "etcd":
		return a.etcd(ctx, r)
	case "sites":
		return a.sites(ctx, r)
	case "upgrade":
		return a.upgrade(ctx, r)
	case "pin":
		return a.pin(r)
	case "act":
		return a.act(ctx, r)
	}
	return nil, fmt.Errorf("unknown op %q", r.Op)
}

// describeError turns an error into a short French sentence for the screen.
func describeError(err error) string {
	var api *apiError
	var netErr net.Error
	switch {
	case errors.Is(err, errNoKubeconfig):
		return "Pas de kubeconfig sur la tablette (mise run kubeconfig)."
	case errors.Is(err, errNoTalosconfig):
		return "Pas de talosconfig sur la tablette (mise run talosconfig)."
	case errors.Is(err, errNoKey):
		return "Pas de clé Anthropic sur la tablette."
	case errors.Is(err, context.DeadlineExceeded):
		return "Pas de réponse à temps."
	case errors.As(err, &api):
		if api.code == 403 {
			return "Refusé par le cluster : " + api.message
		}
		if api.code == 404 {
			return "Introuvable : " + api.message
		}
		return api.Error()
	case errors.As(err, &netErr):
		return "Cluster injoignable : " + err.Error()
	}
	return err.Error()
}
