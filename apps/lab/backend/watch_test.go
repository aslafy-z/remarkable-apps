package main

import (
	"syscall"
	"testing"
	"time"
)

// drain survives AppLoad's terminate message and the last frontend leaving,
// and only returns when the socket ends; the process itself never exits.
func TestDrainIgnoresTerminateAndIdle(t *testing.T) {
	c, peer := socketPair(t)
	done := make(chan struct{})
	go func() { drain(c); close(done) }()
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	sendLikeAppLoad(t, peer, msgLostCoordinator, "0")
	sendLikeAppLoad(t, peer, msgTerminate, "close")
	select {
	case <-done:
		t.Fatal("drain returned before the socket ended")
	case <-time.After(150 * time.Millisecond):
	}
	syscall.Close(peer)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("drain did not return after the socket ended")
	}
}
