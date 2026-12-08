package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

const userAgent = "remarkable-lab"

// upstreamClient talks to the lab services. It follows no redirect, so a
// token is only ever sent to the host it was paired with.
func upstreamClient() *http.Client {
	return &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// lab gathers the sources. Answers are cached for a short while so that the
// home page and a section opened right after it share one fetch.
type lab struct {
	store  *store
	http   *http.Client
	ntfy   *ntfyFeed
	reach  *reacher
	loc    *time.Location
	now    func() time.Time
	cacheT time.Duration

	// brief is the incident briefing shared with the Kube app.
	brief *briefer

	mu    sync.Mutex
	cache map[string]cached
	fresh map[string]freshness
	rev   int
}

type cached struct {
	at  time.Time
	val any
	err error
}

func newLab(st *store) *lab {
	l := &lab{
		store:  st,
		http:   upstreamClient(),
		reach:  newReacher(),
		now:    time.Now,
		cacheT: 20 * time.Second,
		cache:  map[string]cached{},
		fresh:  map[string]freshness{},
	}
	l.loc, _ = time.LoadLocation("Europe/Paris")
	if l.loc == nil {
		l.loc = time.Local
	}
	l.ntfy = newNtfyFeed(l.http, l.bump)
	// A briefing that arrives later bumps the revision: the frontend then
	// reloads the home page, which finds it on disk.
	l.brief = newBriefer("lab", &http.Client{Timeout: 100 * time.Second}, l.loc, func(BriefView) { l.bump() })
	l.ntfy.file = filepath.Join(st.home, "cache", "ntfy.json")
	return l
}

func (l *lab) start() { l.ntfy.configure(l.store.get().Ntfy) }

func (l *lab) bump() {
	l.mu.Lock()
	l.rev++
	l.mu.Unlock()
}

func (l *lab) revision() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rev
}

func (l *lab) invalidate(prefix string) {
	l.mu.Lock()
	for k := range l.cache {
		if strings.HasPrefix(k, prefix) {
			delete(l.cache, k)
		}
	}
	l.rev++
	l.mu.Unlock()
}

func (l *lab) cachedCall(key string, fn func() (any, error)) (any, error) {
	l.mu.Lock()
	if c, ok := l.cache[key]; ok && time.Since(c.at) < l.cacheT {
		l.mu.Unlock()
		return c.val, c.err
	}
	l.mu.Unlock()
	val, err := fn()
	l.mu.Lock()
	l.cache[key] = cached{at: time.Now(), val: val, err: err}
	l.mu.Unlock()
	return val, err
}

func (l *lab) goalert() goalertClient {
	c := l.store.get().GoAlert
	return goalertClient{http: l.http, base: c.URL, key: c.Key}
}

func (l *lab) kener() kenerClient {
	return kenerClient{http: l.http, base: l.store.get().Kener.URL}
}

func (l *lab) kube() (*kubeClient, error) {
	return loadKube(l.store.get().Kube.Path)
}

// ---- cached fetches

func (l *lab) gaOverview(ctx context.Context, tab string) (gaOverview, error) {
	statuses := []string{"StatusUnacknowledged", "StatusAcknowledged"}
	first := 100
	if tab == "closed" {
		statuses = []string{"StatusClosed"}
		first = 50
	}
	return fetch(l, "goalert/"+strings.Join(statuses, ","), func() (gaOverview, error) {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return l.goalert().overview(ctx, statuses, first, l.now())
	})
}

func (l *lab) kenerStatus(ctx context.Context) (kenerStatus, error) {
	return fetch(l, "kener", func() (kenerStatus, error) {
		ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		return l.kener().status(ctx)
	})
}

func (l *lab) argoApps(ctx context.Context) ([]argoApp, error) {
	return fetch(l, "argocd", func() ([]argoApp, error) {
		k, err := l.kube()
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return k.argoApps(ctx)
	})
}

type serviceEntry struct {
	App   forecastleApp
	Reach reachResult
}

func (l *lab) services(ctx context.Context) ([]serviceEntry, error) {
	apps, err := fetch(l, "services", func() ([]forecastleApp, error) {
		k, err := l.kube()
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return k.forecastle(ctx, l.store.get().Forecastle)
	})
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, a := range apps {
		if validHTTP(a.URL) {
			urls = append(urls, a.URL)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	res := l.reach.check(ctx, urls)
	out := make([]serviceEntry, len(apps))
	for i, a := range apps {
		out[i] = serviceEntry{App: a, Reach: res[a.URL]}
	}
	return out, nil
}

func validHTTP(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// ---- actions

func (l *lab) alertUpdate(ctx context.Context, ids []int, status string) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("no alert given")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	n, err := l.goalert().update(ctx, ids, status)
	l.invalidate("goalert")
	return n, err
}
