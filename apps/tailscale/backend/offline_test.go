package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

// goneDaemon is the fake tailscaled whose LocalAPI disappears once down is
// set.
type goneDaemon struct {
	*fakeDaemon
	down atomic.Bool
}

func (g *goneDaemon) err() error {
	return fmt.Errorf("Get \"http://local-tailscaled.sock/localapi/v0/status\": %w", syscall.ECONNREFUSED)
}

func (g *goneDaemon) Status(ctx context.Context) (*ipnstate.Status, error) {
	if g.down.Load() {
		return nil, g.err()
	}
	return g.fakeDaemon.Status(ctx)
}

func (g *goneDaemon) GetPrefs(ctx context.Context) (*ipn.Prefs, error) {
	if g.down.Load() {
		return nil, g.err()
	}
	return g.fakeDaemon.GetPrefs(ctx)
}

func (g *goneDaemon) EditPrefs(ctx context.Context, mp *ipn.MaskedPrefs) (*ipn.Prefs, error) {
	if g.down.Load() {
		return nil, g.err()
	}
	return g.fakeDaemon.EditPrefs(ctx, mp)
}

func newOfflineApp(dir string, d daemon, now time.Time) (*app, *collector) {
	a := newApp(d)
	a.now = func() time.Time { return now }
	a.cache = newStatusCache(dir)
	c := newCollector()
	a.emit = c.emit
	return a, c
}

func statusFor(req int) func(map[string]any) bool {
	return func(e map[string]any) bool { return e["ev"] == "status" && e["req"] == float64(req) }
}

func TestOfflineServesLastGoodStatus(t *testing.T) {
	dir := t.TempDir()
	g := &goneDaemon{fakeDaemon: newFake()}
	a, c := newOfflineApp(dir, g, testNow)
	ctx := context.Background()

	if err := a.run(ctx, request{Op: "status", Req: 1}); err != nil {
		t.Fatal(err)
	}
	fresh := c.wait(t, statusFor(1))
	if fresh["offline"] != false || fresh["syncedAt"] != float64(testNow.Unix()) {
		t.Fatalf("fresh status: offline=%v syncedAt=%v", fresh["offline"], fresh["syncedAt"])
	}
	if _, err := os.Stat(filepath.Join(dir, "status.json")); err != nil {
		t.Fatalf("no cache written: %v", err)
	}

	g.down.Store(true)
	a.now = func() time.Time { return testNow.Add(time.Hour) }
	if err := a.run(ctx, request{Op: "status", Req: 2}); err != nil {
		t.Fatalf("status with tailscaled gone: %v", err)
	}
	cached := c.wait(t, statusFor(2))
	if cached["offline"] != true || cached["syncedAt"] != float64(testNow.Unix()) {
		t.Fatalf("cached status: offline=%v syncedAt=%v", cached["offline"], cached["syncedAt"])
	}
	if cached["state"] != fresh["state"] || len(cached["peers"].([]any)) != len(fresh["peers"].([]any)) {
		t.Fatalf("cached status differs from the last good one: %v", cached)
	}

	// Actions are never answered from the cache.
	if err := a.run(ctx, request{Op: "pref", Key: "ssh", Value: true, Req: 3}); err == nil {
		t.Fatal("an action succeeded with tailscaled gone")
	}
	if err := a.run(ctx, request{Op: "down", Req: 4}); err == nil {
		t.Fatal("down succeeded with tailscaled gone")
	}

	// A backend started while tailscaled is gone shows the cached copy.
	b, bc := newOfflineApp(dir, g, testNow.Add(2*time.Hour))
	if err := b.run(ctx, request{Op: "status", Req: 1}); err != nil {
		t.Fatalf("status at startup: %v", err)
	}
	if ev := bc.wait(t, statusFor(1)); ev["offline"] != true {
		t.Fatalf("startup status not marked offline: %v", ev["offline"])
	}
}

func TestOfflineWithoutCacheFails(t *testing.T) {
	g := &goneDaemon{fakeDaemon: newFake()}
	g.down.Store(true)
	a, _ := newOfflineApp(t.TempDir(), g, testNow)
	err := a.run(context.Background(), request{Op: "status", Req: 1})
	if err == nil {
		t.Fatal("status succeeded with no cache and tailscaled gone")
	}
	if got := describe(err); got != "tailscaled is not running on the tablet." {
		t.Errorf("error %q", got)
	}
}
