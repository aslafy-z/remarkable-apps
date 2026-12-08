package main

import (
	"errors"
	"io"
	"syscall"
	"testing"
	"time"
)

func TestReceiveIgnoresTerminateAndPassesMessagesOn(t *testing.T) {
	c, peer := socketPair(t)
	got := make(chan int32, 8)
	returned := make(chan error, 1)
	go func() { returned <- receive(c, func(typ int32, _ []byte) { got <- typ }) }()

	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	sendLikeAppLoad(t, peer, msgTerminate, "")
	sendLikeAppLoad(t, peer, msgApp, `{"op":"stories"}`)
	sendLikeAppLoad(t, peer, msgLostCoordinator, "0")

	for _, want := range []int32{msgNewCoordinator, msgApp, msgLostCoordinator} {
		select {
		case typ := <-got:
			if typ != want {
				t.Fatalf("got message %d, want %d", typ, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("message %d not handled", want)
		}
	}
	select {
	case err := <-returned:
		t.Fatalf("receive returned after terminate: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestReceiveReturnsOnEOF(t *testing.T) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	c, peer := &conn{fd: fds[0]}, fds[1]
	t.Cleanup(c.close)
	returned := make(chan error, 1)
	go func() { returned <- receive(c, func(int32, []byte) {}) }()
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	syscall.Close(peer)
	// The test process surviving to this point shows that EOF does not exit.
	select {
	case err := <-returned:
		if !errors.Is(err, io.EOF) {
			t.Errorf("receive returned %v, want io.EOF", err)
		}
	case <-time.After(time.Second):
		t.Fatal("receive did not return on EOF")
	}
}
