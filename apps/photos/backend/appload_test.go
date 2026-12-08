package main

import (
	"encoding/binary"
	"strings"
	"syscall"
	"testing"
	"time"
)

// socketPair returns a conn and the raw descriptor of its peer, which plays
// the role of AppLoad.
func socketPair(t *testing.T) (*conn, int) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Close(fds[0]) })
	return &conn{fd: fds[0]}, fds[1]
}

// sendLikeAppLoad mirrors appload::management::sendMessageTo: header and
// body are two sends, and the body is sent even when it is empty.
func sendLikeAppLoad(t *testing.T, fd int, typ int32, body string) {
	t.Helper()
	header := make([]byte, headerSize)
	binary.LittleEndian.PutUint32(header[0:4], uint32(typ))
	binary.LittleEndian.PutUint32(header[4:8], uint32(len(body)))
	if err := syscall.Sendto(fd, header, 0, nil); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Sendto(fd, []byte(body), 0, nil); err != nil {
		t.Fatal(err)
	}
}

func watchResult(c *conn) chan string {
	out := make(chan string, 1)
	go func() { out <- watch(c) }()
	return out
}

func TestIgnoresTerminateAndLastWindowClosing(t *testing.T) {
	c, peer := socketPair(t)
	got := watchResult(c)
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	sendLikeAppLoad(t, peer, msgLostCoordinator, "0")
	sendLikeAppLoad(t, peer, msgTerminate, "")
	select {
	case reason := <-got:
		t.Fatalf("stopped watching: %s", reason)
	case <-time.After(300 * time.Millisecond):
	}
	syscall.Close(peer)
	select {
	case reason := <-got:
		if !strings.Contains(reason, "closed") {
			t.Fatalf("reason %q", reason)
		}
	case <-time.After(time.Second):
		t.Fatal("socket close not noticed")
	}
}
