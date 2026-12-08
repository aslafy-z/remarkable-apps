package main

import (
	"encoding/binary"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// listenAppLoad plays AppLoad's listening socket and returns the accepted
// connection's descriptor.
func listenAppLoad(t *testing.T) (string, chan int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.sock")
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: path}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(fd, 1); err != nil {
		t.Fatal(err)
	}
	accepted := make(chan int, 1)
	go func() {
		nfd, _, err := syscall.Accept(fd)
		syscall.Close(fd)
		if err == nil {
			accepted <- nfd
		}
	}()
	return path, accepted
}

func sendMsg(t *testing.T, fd int, typ int32, body string) {
	t.Helper()
	h := make([]byte, 8)
	binary.LittleEndian.PutUint32(h[0:4], uint32(typ))
	binary.LittleEndian.PutUint32(h[4:8], uint32(len(body)))
	if _, err := syscall.Write(fd, h); err != nil {
		t.Fatal(err)
	}
	if _, err := syscall.Write(fd, []byte(body)); err != nil {
		t.Fatal(err)
	}
}

// The companion survives AppLoad's terminate message and a closed socket:
// watchAppLoad returns instead of exiting the process (an os.Exit would end
// this test binary).
func TestCompanionNeverExitsOnAppLoadEvents(t *testing.T) {
	path, accepted := listenAppLoad(t)
	done := make(chan struct{})
	go func() { watchAppLoad(path); close(done) }()
	fd := <-accepted
	sendMsg(t, fd, msgNewCoordinator, "1")
	sendMsg(t, fd, msgLostCoordinator, "0")
	sendMsg(t, fd, msgTerminate, "")
	select {
	case <-done:
		t.Fatal("watchAppLoad stopped on terminate")
	case <-time.After(200 * time.Millisecond):
	}
	syscall.Close(fd)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("watchAppLoad did not return after the socket closed")
	}
}
