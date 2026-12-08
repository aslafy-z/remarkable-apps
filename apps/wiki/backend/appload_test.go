package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"syscall"
	"testing"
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

func TestRecv(t *testing.T) {
	c, peer := socketPair(t)
	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	sendLikeAppLoad(t, peer, msgApp, "")
	sendLikeAppLoad(t, peer, msgApp, `{"op":"stories"}`)
	sendLikeAppLoad(t, peer, msgTerminate, "close")
	syscall.Close(peer)

	want := []struct {
		typ  int32
		body string
	}{
		{msgNewCoordinator, "1"},
		{msgApp, ""},
		{msgApp, `{"op":"stories"}`},
		{msgTerminate, "close"},
	}
	for i, w := range want {
		typ, body, err := c.recv()
		if err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
		if typ != w.typ || string(body) != w.body {
			t.Errorf("message %d: got (%d, %q), want (%d, %q)", i, typ, body, w.typ, w.body)
		}
	}
	if _, _, err := c.recv(); err != io.EOF {
		t.Errorf("after close: got %v, want io.EOF", err)
	}
}

func TestSend(t *testing.T) {
	c, peer := socketPair(t)
	body := []byte(`{"ev":"ready"}`)
	if err := c.send(msgApp, body); err != nil {
		t.Fatal(err)
	}

	// AppLoad reads the header and the body as two separate records.
	header := make([]byte, 64)
	n, err := syscall.Read(peer, header)
	if err != nil || n != headerSize {
		t.Fatalf("header record: n=%d err=%v", n, err)
	}
	if typ := int32(binary.LittleEndian.Uint32(header[0:4])); typ != msgApp {
		t.Errorf("type: got %d", typ)
	}
	if length := binary.LittleEndian.Uint32(header[4:8]); int(length) != len(body) {
		t.Errorf("length: got %d, want %d", length, len(body))
	}
	got := make([]byte, 64)
	n, err = syscall.Read(peer, got)
	if err != nil || !bytes.Equal(got[:n], body) {
		t.Errorf("body record: %q err=%v", got[:n], err)
	}
}

func TestSendRejectsOversizedBody(t *testing.T) {
	c, _ := socketPair(t)
	if err := c.send(msgApp, make([]byte, maxRecordLength+1)); err == nil {
		t.Error("want an error for a body larger than one record")
	}
}
