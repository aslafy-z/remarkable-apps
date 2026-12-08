package main

import (
	"syscall"
	"testing"
	"time"
)

// runLoop starts the backend loop on a socket pair whose other end plays
// AppLoad. The first channel receives the events the app emits; the second
// is closed when the loop returns.
func runLoop(t *testing.T) (int, chan any, chan struct{}) {
	t.Helper()
	c, peer := socketPair(t)
	a := newApp(&github{}, &store{dir: t.TempDir()})
	events := make(chan any, 8)
	a.emit = func(v any) error { events <- v; return nil }
	done := make(chan struct{})
	go func() {
		a.loop(c)
		close(done)
	}()
	return peer, events, done
}

func TestTerminateIsIgnored(t *testing.T) {
	peer, events, done := runLoop(t)
	sendLikeAppLoad(t, peer, msgTerminate, "")
	select {
	case <-done:
		t.Fatal("loop returned on terminate")
	case <-time.After(100 * time.Millisecond):
	}
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	select {
	case ev := <-events:
		if _, ok := ev.(readyEvent); !ok {
			t.Fatalf("got %#v after terminate, want readyEvent", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no ready event after terminate")
	}
}

func TestNewFrontendGetsReady(t *testing.T) {
	peer, events, _ := runLoop(t)
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	select {
	case ev := <-events:
		if _, ok := ev.(readyEvent); !ok {
			t.Fatalf("got %#v, want readyEvent", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no ready event")
	}
}

// The loop only returns on EOF; serve then blocks, so the process stays.
func TestSocketCloseReturns(t *testing.T) {
	peer, _, done := runLoop(t)
	syscall.Close(peer)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("loop still running after the socket closed")
	}
}
