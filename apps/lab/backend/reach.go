package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// reachResult says whether the tablet, where it stands now, gets an HTTP
// answer from a service. Services limited to the LAN or the tailnet only
// answer when the tablet is on one of them.
type reachResult struct {
	OK     bool
	Label  string
	Detail string
	At     time.Time
}

type reacher struct {
	client *http.Client
	ttl    time.Duration

	mu    sync.Mutex
	cache map[string]reachResult
}

func newReacher() *reacher {
	return &reacher{
		client: &http.Client{
			Timeout: 6 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		ttl:   2 * time.Minute,
		cache: map[string]reachResult{},
	}
}

func (r *reacher) forget(url string) {
	r.mu.Lock()
	delete(r.cache, url)
	r.mu.Unlock()
}

// check returns the cached answer for each URL and probes the stale ones,
// eight at a time.
func (r *reacher) check(ctx context.Context, urls []string) map[string]reachResult {
	out := map[string]reachResult{}
	var todo []string
	r.mu.Lock()
	for _, u := range urls {
		if res, ok := r.cache[u]; ok && time.Since(res.At) < r.ttl {
			out[u] = res
		} else {
			todo = append(todo, u)
		}
	}
	r.mu.Unlock()

	var wg sync.WaitGroup
	var mu sync.Mutex
	sem := make(chan struct{}, 8)
	for _, u := range todo {
		wg.Add(1)
		u := u
		safeGo("reach", func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res := r.probe(ctx, u)
			mu.Lock()
			out[u] = res
			mu.Unlock()
			if ctx.Err() == nil {
				r.mu.Lock()
				r.cache[u] = res
				r.mu.Unlock()
			}
		})
	}
	wg.Wait()
	return out
}

func (r *reacher) probe(ctx context.Context, u string) reachResult {
	start := time.Now()
	res := reachResult{At: start}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		res.Label, res.Detail = "bad url", err.Error()
		return res
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := r.client.Do(req)
	took := time.Since(start).Round(time.Millisecond)
	if err != nil {
		res.Label, res.Detail = classifyNetError(err), shortError(err)
		return res
	}
	resp.Body.Close()
	res.Detail = fmt.Sprintf("%s in %s", resp.Status, took)
	switch {
	case resp.StatusCode >= 500:
		res.Label = fmt.Sprintf("HTTP %d", resp.StatusCode)
	case resp.StatusCode == http.StatusNotFound:
		// The gateways answer 404 for a host that is not routed on this
		// tier, which is what a LAN-only service looks like from outside.
		res.Label = "not routed"
	default:
		res.OK = true
		res.Label = "up"
	}
	return res
}

func classifyNetError(err error) string {
	var dnsErr *net.DNSError
	switch {
	case errors.As(err, &dnsErr):
		return "no dns"
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout"):
		return "timeout"
	case strings.Contains(err.Error(), "certificate"):
		return "tls error"
	default:
		return "no route"
	}
}
