package main

import (
	"encoding/binary"
	"io"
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
	t.Cleanup(func() {
		syscall.Close(fds[0])
		syscall.Close(fds[1])
	})
	return &conn{fd: fds[0]}, fds[1]
}

// sendLikeAppLoad mirrors appload::management::sendMessageTo: the header and
// the body are two sends, and the body is sent even when it is empty.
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

func TestRecvReadsAppLoadRecords(t *testing.T) {
	c, peer := socketPair(t)
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	sendLikeAppLoad(t, peer, msgApp, "")
	sendLikeAppLoad(t, peer, msgLostCoordinator, "0")
	sendLikeAppLoad(t, peer, msgTerminate, "")
	syscall.Close(peer)

	want := []struct {
		typ  int32
		body string
	}{{msgNewCoordinator, "1"}, {msgApp, ""}, {msgLostCoordinator, "0"}, {msgTerminate, ""}}
	for i, w := range want {
		typ, body, err := c.recv()
		if err != nil || typ != w.typ || string(body) != w.body {
			t.Fatalf("message %d: got (%d, %q, %v), want (%d, %q)", i, typ, body, err, w.typ, w.body)
		}
	}
	if _, _, err := c.recv(); err != io.EOF {
		t.Fatalf("after close: got %v, want io.EOF", err)
	}
}

// readAppLoadUntilEnd runs readAppLoad over a socket pair and reports the
// messages it handled once it returns. The test process would stop if
// readAppLoad called os.Exit, so returning at all proves it does not.
func readAppLoadUntilEnd(t *testing.T, send func(peer int)) ([]int32, error) {
	t.Helper()
	c, peer := socketPair(t)
	var got []int32
	done := make(chan error, 1)
	go func() { done <- readAppLoad(c, func(typ int32, _ []byte) { got = append(got, typ) }) }()
	send(peer)
	select {
	case err := <-done:
		return got, err
	case <-time.After(2 * time.Second):
		t.Fatal("readAppLoad did not return after the socket ended")
	}
	return nil, nil
}

func TestReadAppLoadIgnoresTerminate(t *testing.T) {
	got, err := readAppLoadUntilEnd(t, func(peer int) {
		sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
		sendLikeAppLoad(t, peer, msgTerminate, "")
		sendLikeAppLoad(t, peer, msgApp, "after terminate")
		syscall.Close(peer)
	})
	if err != io.EOF {
		t.Fatalf("got %v, want io.EOF", err)
	}
	want := []int32{msgNewCoordinator, msgApp}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("handled %v, want %v", got, want)
	}
}

func TestReadAppLoadReturnsOnEOF(t *testing.T) {
	got, err := readAppLoadUntilEnd(t, func(peer int) {
		sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
		sendLikeAppLoad(t, peer, msgLostCoordinator, "0")
		syscall.Close(peer)
	})
	if err != io.EOF {
		t.Fatalf("got %v, want io.EOF", err)
	}
	if len(got) != 2 || got[0] != msgNewCoordinator || got[1] != msgLostCoordinator {
		t.Fatalf("handled %v", got)
	}
}
