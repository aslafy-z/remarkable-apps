package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A lab read once while reachable shows the same data, marked offline,
// after a restart with the services gone.
func TestOfflineFallsBackToTheLastGoodData(t *testing.T) {
	ntfySaveDelay = 10 * time.Millisecond
	f := startFake()
	home := t.TempDir()
	st := f.store(home)
	l := newLab(st)
	l.now = f.now
	l.start()
	ctx := context.Background()
	waitFor(t, "ntfy", func() bool { return len(l.ntfy.snapshot().Messages) == 6 })
	for _, sec := range []string{"alerts", "status", "argocd", "services"} {
		v := l.view(ctx, sec, map[string]string{"alerts": "open", "status": "monitors", "argocd": "all", "services": "all"}[sec], nil)
		if v.Error != "" || !strings.HasPrefix(v.Synced, "synchro ") {
			t.Fatalf("%s online: error %q, synced %q", sec, v.Error, v.Synced)
		}
	}
	if s := l.view(ctx, "ntfy", "all", nil).Synced; s != "synchro live" {
		t.Fatalf("ntfy synced %q", s)
	}
	time.Sleep(100 * time.Millisecond)
	l.ntfy.stop()
	f.Close()

	again := newLab(openStore(home))
	again.now = f.now
	again.start()
	defer again.ntfy.stop()
	want := map[string]int{"alerts": 3, "status": 3, "argocd": 5, "services": 6}
	for sec, n := range want {
		tab := map[string]string{"alerts": "open", "status": "monitors", "argocd": "all", "services": "all"}[sec]
		v := again.view(ctx, sec, tab, nil)
		if v.Error != "" || len(v.Rows) != n || !strings.HasPrefix(v.Synced, "hors ligne · ") {
			t.Fatalf("%s offline: error %q, %d rows, synced %q", sec, v.Error, len(v.Rows), v.Synced)
		}
	}
	waitFor(t, "ntfy offline", func() bool { return again.ntfy.snapshot().Err != "" })
	v := again.view(ctx, "ntfy", "all", nil)
	if len(v.Rows) != 6 || !strings.HasPrefix(v.Synced, "hors ligne · ") {
		t.Fatalf("ntfy offline: %d rows, synced %q", len(v.Rows), v.Synced)
	}
	cards := again.home(ctx)
	if cards[0].Value != "3" || !strings.HasPrefix(cards[0].Synced, "hors ligne") {
		t.Fatalf("alerts card offline: %+v", cards[0])
	}
}

// Missing credentials are reported even when old data exists.
func TestOfflineDoesNotHideAMissingKey(t *testing.T) {
	l, _ := newTestLab(t)
	ctx := context.Background()
	if v := l.view(ctx, "alerts", "open", nil); v.Error != "" {
		t.Fatal(v.Error)
	}
	_ = l.store.update(func(c *Config) { c.GoAlert.Key = "" })
	l.invalidate("")
	v := l.view(ctx, "alerts", "open", nil)
	if !strings.Contains(v.Error, "Not paired") || len(v.Rows) != 0 {
		t.Fatalf("error %q, %d rows", v.Error, len(v.Rows))
	}
}
