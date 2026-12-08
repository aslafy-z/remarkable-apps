// Package qtfb is a client for AppLoad's qtfb server: the framebuffer an
// external AppLoad application draws into, shown by the stock UI.
//
// Wire format (rm-appload src/qtfb/common.h, armv7): every message is a
// 24-byte record on a SOCK_SEQPACKET socket, a type byte then a union
// aligned on 4 bytes.
package qtfb

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"time"
)

// Message types and constants of the protocol.
const (
	msgInitialize        = 0
	msgUpdate            = 1
	msgTerminate         = 3
	msgUserInput         = 4
	msgSetRefreshMode    = 5
	msgRequestFullRefres = 6

	fmtRM2FB      = 0
	updateAll     = 0
	updatePartial = 1

	SocketPath = "/tmp/qtfb.sock"
	Width      = 1404
	Height     = 1872
	msgSize    = 24
)

// Refresh modes, mapped by AppLoad's window to xochitl waveforms.
const (
	RefreshUFast   = 0
	RefreshFast    = 1
	RefreshAnimate = 2
	RefreshContent = 3
	RefreshUI      = 4
)

// Input types of UserInput messages.
const (
	TouchPress   = 0x10
	TouchRelease = 0x11
	TouchUpdate  = 0x12
	PenPress     = 0x20
	PenRelease   = 0x21
	PenUpdate    = 0x22
)

// Input is one user input forwarded by AppLoad. For the pen, D is the
// pressure Qt reported times 100; for touch, Dev is the finger id.
type Input struct {
	Type, Dev, X, Y, D int
}

// Conn is a connection to one framebuffer.
type Conn struct {
	fd  int
	Pix []byte // RGB565 little endian, Width x Height
}

// Dial connects to the framebuffer whose key AppLoad put in QTFB_KEY.
// AppLoad accepts several connections to one framebuffer; each receives a
// copy of every input message.
func Dial() (*Conn, error) {
	key, err := strconv.Atoi(os.Getenv("QTFB_KEY"))
	if err != nil {
		return nil, fmt.Errorf("QTFB_KEY: %w", err)
	}
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		return nil, err
	}
	addr := &syscall.SockaddrUnix{Name: SocketPath}
	for i := 0; ; i++ {
		err = syscall.Connect(fd, addr)
		if err == nil || i == 50 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("connect %s: %w", SocketPath, err)
	}
	c := &Conn{fd: fd}
	m := make([]byte, msgSize)
	m[0] = msgInitialize
	binary.LittleEndian.PutUint32(m[4:], uint32(key))
	m[8] = fmtRM2FB
	if err := c.send(m); err != nil {
		return nil, err
	}
	// AppLoad sends no reply when it refuses a connection: wait 3 s at most.
	tv := syscall.Timeval{Sec: 3}
	syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	r := make([]byte, msgSize)
	if _, err := syscall.Read(fd, r); err != nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("init reply: %w", err)
	}
	syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &syscall.Timeval{})
	shmKey := int32(binary.LittleEndian.Uint32(r[4:]))
	size := int(binary.LittleEndian.Uint32(r[8:]))
	f, err := os.OpenFile(fmt.Sprintf("/dev/shm/qtfb_%d", shmKey), os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	pix, err := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	c.Pix = pix
	return c, nil
}

func (c *Conn) send(m []byte) error {
	_, err := syscall.SendmsgN(c.fd, m, nil, nil, syscall.MSG_NOSIGNAL)
	return err
}

// Update asks AppLoad to repaint a rectangle of the framebuffer.
func (c *Conn) Update(x, y, w, h int) error {
	m := make([]byte, msgSize)
	m[0] = msgUpdate
	binary.LittleEndian.PutUint32(m[4:], updatePartial)
	binary.LittleEndian.PutUint32(m[8:], uint32(x))
	binary.LittleEndian.PutUint32(m[12:], uint32(y))
	binary.LittleEndian.PutUint32(m[16:], uint32(w))
	binary.LittleEndian.PutUint32(m[20:], uint32(h))
	return c.send(m)
}

// UpdateAll asks AppLoad to repaint the whole framebuffer.
func (c *Conn) UpdateAll() error {
	m := make([]byte, msgSize)
	m[0] = msgUpdate
	binary.LittleEndian.PutUint32(m[4:], updateAll)
	return c.send(m)
}

// SetRefreshMode picks the waveform for later updates. AppLoad holds the
// connection for one second after this message.
func (c *Conn) SetRefreshMode(mode int) error {
	m := make([]byte, msgSize)
	m[0] = msgSetRefreshMode
	binary.LittleEndian.PutUint32(m[4:], uint32(mode))
	return c.send(m)
}

// FullRefresh asks for a full-screen flashing refresh.
func (c *Conn) FullRefresh() error {
	m := make([]byte, msgSize)
	m[0] = msgRequestFullRefres
	return c.send(m)
}

// Close tells AppLoad the client is leaving.
func (c *Conn) Close() error {
	m := make([]byte, msgSize)
	m[0] = msgTerminate
	c.send(m)
	return syscall.Close(c.fd)
}

// Read blocks for the next input message; other messages are skipped.
func (c *Conn) Read() (Input, error) {
	b := make([]byte, msgSize)
	for {
		n, err := syscall.Read(c.fd, b)
		if err != nil {
			return Input{}, err
		}
		if n == 0 {
			return Input{}, fmt.Errorf("qtfb connection closed")
		}
		if b[0] != msgUserInput {
			continue
		}
		g := func(o int) int { return int(int32(binary.LittleEndian.Uint32(b[o:]))) }
		return Input{Type: g(4), Dev: g(8), X: g(12), Y: g(16), D: g(20)}, nil
	}
}

// Gray565 encodes a grey level as an RGB565 pixel.
func Gray565(v uint8) uint16 {
	return uint16(v>>3)<<11 | uint16(v>>2)<<5 | uint16(v>>3)
}
