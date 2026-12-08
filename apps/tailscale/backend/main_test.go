package main

import (
	"encoding/binary"
	"encoding/json"
	"syscall"
	"testing"
	"time"
)

// startLoop runs runAppLoad over a socketpair whose other end the test
// drives as AppLoad.
func startLoop(t *testing.T) (peer int, done chan error) {
	t.Helper()
	c, peer := socketPair(t)
	a, _, _ := newTestApp()
	done = make(chan error, 1)
	go func() { done <- runAppLoad(c, a) }()
	// Runs before socketPair closes the descriptors: end the loop first.
	t.Cleanup(func() {
		syscall.Shutdown(peer, syscall.SHUT_RDWR)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("the AppLoad loop did not return")
		}
	})
	return peer, done
}

// readEvent reads one application message the backend sent to AppLoad.
func readEvent(t *testing.T, fd int) map[string]any {
	t.Helper()
	tv := syscall.Timeval{Sec: 2}
	if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv); err != nil {
		t.Fatal(err)
	}
	header := make([]byte, 64)
	n, err := syscall.Read(fd, header)
	if err != nil || n != headerSize {
		t.Fatalf("header record: n=%d err=%v", n, err)
	}
	if typ := int32(binary.LittleEndian.Uint32(header[0:4])); typ != msgApp {
		t.Fatalf("type %d, want %d", typ, msgApp)
	}
	body := make([]byte, maxRecordLength)
	n, err = syscall.Read(fd, body)
	if err != nil {
		t.Fatalf("body record: %v", err)
	}
	var ev map[string]any
	if err := json.Unmarshal(body[:n], &ev); err != nil {
		t.Fatalf("event %q: %v", body[:n], err)
	}
	return ev
}

// waitEvent reads events until one matches.
func waitEvent(t *testing.T, fd int, match func(map[string]any) bool) {
	t.Helper()
	for i := 0; i < 20; i++ {
		if match(readEvent(t, fd)) {
			return
		}
	}
	t.Fatal("no matching event")
}

func TestLoopIgnoresTerminate(t *testing.T) {
	peer, done := startLoop(t)
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	waitEvent(t, peer, func(ev map[string]any) bool { return ev["ev"] == "ready" })
	sendLikeAppLoad(t, peer, msgTerminate, "")
	select {
	case err := <-done:
		t.Fatalf("loop returned on terminate: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	// Requests are still answered after terminate.
	sendLikeAppLoad(t, peer, msgApp, `{"op":"status","req":7}`)
	waitEvent(t, peer, func(ev map[string]any) bool { return ev["req"] == float64(7) })
}

func TestLoopReturnsAtEndOfSocket(t *testing.T) {
	peer, done := startLoop(t)
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	syscall.Shutdown(peer, syscall.SHUT_RDWR)
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("loop returned %v, want nil", err)
		}
		done <- nil
	case <-time.After(2 * time.Second):
		t.Fatal("loop did not return at the end of the socket")
	}
}
