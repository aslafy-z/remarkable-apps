package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"syscall"
	"time"
)

// Message types of the AppLoad backend protocol. Negative types are reserved
// by AppLoad, positive ones belong to the application.
const (
	msgTerminate       int32 = -1
	msgNewCoordinator  int32 = -2
	msgLostCoordinator int32 = -3
	msgApp             int32 = 1
)

const (
	headerSize = 8
	// AppLoad drops the connection on longer messages.
	maxMessageLength = 10 << 20
	// A message body travels as a single SOCK_SEQPACKET record, which the
	// kernel caps at the socket send buffer (180224 bytes on the rM2).
	maxRecordLength = 120 << 10
)

// conn is the backend end of an AppLoad socket. Every message is two
// records: an 8-byte header (type, body length, both little-endian int32)
// followed by the UTF-8 body.
type conn struct {
	fd     int
	sendMu sync.Mutex
	// Under sendMu: the fd is closed and must not be written.
	closed bool
	// Set after an empty message: AppLoad follows its header with a
	// zero-length record that has to be skipped before the next header.
	skipEmpty bool
}

// dial connects to the socket AppLoad passes as the first argument. AppLoad
// binds it on a separate thread, so the socket may appear slightly late.
func dial(path string) (*conn, error) {
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("socket: %w", err)
	}
	addr := &syscall.SockaddrUnix{Name: path}
	deadline := time.Now().Add(5 * time.Second)
	for {
		err = syscall.Connect(fd, addr)
		if err == nil {
			return &conn{fd: fd}, nil
		}
		if err == syscall.EINTR {
			continue
		}
		notReady := err == syscall.ENOENT || err == syscall.ECONNREFUSED
		if notReady && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		syscall.Close(fd)
		return nil, fmt.Errorf("connect %s: %w", path, err)
	}
}

func (c *conn) readRecord(buf []byte) (int, error) {
	for {
		n, err := syscall.Read(c.fd, buf)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return 0, err
		}
		return n, nil
	}
}

func (c *conn) writeRecord(buf []byte) error {
	for {
		err := syscall.Sendto(c.fd, buf, syscall.MSG_NOSIGNAL, nil)
		if err == syscall.EINTR {
			continue
		}
		return err
	}
}

// recv blocks until the next message. It returns io.EOF once AppLoad closes
// the socket.
func (c *conn) recv() (int32, []byte, error) {
	var header [headerSize]byte
	n, err := c.readRecord(header[:])
	if err != nil {
		return 0, nil, err
	}
	if n == 0 && c.skipEmpty {
		c.skipEmpty = false
		n, err = c.readRecord(header[:])
		if err != nil {
			return 0, nil, err
		}
	}
	c.skipEmpty = false
	if n == 0 {
		return 0, nil, io.EOF
	}
	if n != headerSize {
		return 0, nil, fmt.Errorf("short header: %d bytes", n)
	}
	typ := int32(binary.LittleEndian.Uint32(header[0:4]))
	length := int32(binary.LittleEndian.Uint32(header[4:8]))
	if length < 0 || length > maxMessageLength {
		return 0, nil, fmt.Errorf("invalid message length %d", length)
	}
	if length == 0 {
		c.skipEmpty = true
		return typ, nil, nil
	}
	body := make([]byte, length)
	n, err = c.readRecord(body)
	if err != nil {
		return 0, nil, err
	}
	if n == 0 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	return typ, body[:n], nil
}

func (c *conn) send(typ int32, body []byte) error {
	if len(body) > maxRecordLength {
		return errors.New("message too large for one record")
	}
	var header [headerSize]byte
	binary.LittleEndian.PutUint32(header[0:4], uint32(typ))
	binary.LittleEndian.PutUint32(header[4:8], uint32(len(body)))
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if c.closed {
		// A prefetch or a draft send outlives the socket; its fd number
		// may already belong to another connection.
		return errors.New("socket closed")
	}
	if err := c.writeRecord(header[:]); err != nil {
		return err
	}
	if len(body) == 0 {
		return nil
	}
	return c.writeRecord(body)
}

func (c *conn) close() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	c.closed = true
	syscall.Close(c.fd)
}
