// Package evdev reads and writes Linux input events as the reMarkable 2
// kernel (armv7) lays them out: a 32-bit timeval, type, code and value,
// 16 bytes per event.
package evdev

import (
	"encoding/binary"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// Event types and codes used by the tablet's digitizer and touchscreen.
const (
	EvSyn = 0x00
	EvKey = 0x01
	EvAbs = 0x03

	SynReport = 0x00

	AbsX        = 0x00
	AbsY        = 0x01
	AbsPressure = 0x18
	AbsDistance = 0x19
	AbsTiltX    = 0x1a
	AbsTiltY    = 0x1b

	AbsMtSlot        = 0x2f
	AbsMtTouchMajor  = 0x30
	AbsMtTouchMinor  = 0x31
	AbsMtOrientation = 0x34
	AbsMtPositionX   = 0x35
	AbsMtPositionY   = 0x36
	AbsMtTrackingID  = 0x39
	AbsMtPressure    = 0x3a

	BtnToolPen    = 0x140
	BtnToolRubber = 0x141
	BtnTouch      = 0x14a
	BtnStylus     = 0x14b
	BtnStylus2    = 0x14c
)

// Size is the size of one event on the tablet.
const Size = 16

// Event is one input event. Time is the kernel timestamp.
type Event struct {
	Time  time.Time
	Type  uint16
	Code  uint16
	Value int32
}

// Encode returns the 16-byte armv7 layout of e.
func (e Event) Encode() []byte {
	b := make([]byte, Size)
	var sec, usec int64
	if !e.Time.IsZero() {
		sec = e.Time.Unix()
		usec = int64(e.Time.Nanosecond() / 1000)
	}
	binary.LittleEndian.PutUint32(b[0:], uint32(sec))
	binary.LittleEndian.PutUint32(b[4:], uint32(usec))
	binary.LittleEndian.PutUint16(b[8:], e.Type)
	binary.LittleEndian.PutUint16(b[10:], e.Code)
	binary.LittleEndian.PutUint32(b[12:], uint32(e.Value))
	return b
}

// Decode parses one 16-byte event.
func Decode(b []byte) Event {
	sec := int64(binary.LittleEndian.Uint32(b[0:]))
	usec := int64(binary.LittleEndian.Uint32(b[4:]))
	return Event{
		Time:  time.Unix(sec, usec*1000),
		Type:  binary.LittleEndian.Uint16(b[8:]),
		Code:  binary.LittleEndian.Uint16(b[10:]),
		Value: int32(binary.LittleEndian.Uint32(b[12:])),
	}
}

// AbsInfo mirrors struct input_absinfo.
type AbsInfo struct {
	Value, Minimum, Maximum, Fuzz, Flat, Resolution int32
}

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

// Abs reads the range of one absolute axis (EVIOCGABS).
func Abs(f *os.File, axis int) (AbsInfo, error) {
	var ai AbsInfo
	req := uintptr(0x80184540) + uintptr(axis)
	err := ioctl(f.Fd(), req, unsafe.Pointer(&ai))
	return ai, err
}

// SynDropped is the SYN code the kernel sends when its buffer overflowed.
const SynDropped = 3

// Keys reads the current key state (EVIOCGKEY) and reports whether each of
// the given codes is down.
func Keys(f *os.File, codes ...int) ([]bool, error) {
	buf := make([]byte, 96)
	req := uintptr(0x80000000) | uintptr(len(buf))<<16 | 0x4518
	if err := ioctl(f.Fd(), req, unsafe.Pointer(&buf[0])); err != nil {
		return nil, err
	}
	out := make([]bool, len(codes))
	for i, c := range codes {
		out[i] = buf[c/8]&(1<<(c%8)) != 0
	}
	return out, nil
}

// Name reads the device name (EVIOCGNAME).
func Name(f *os.File) string {
	buf := make([]byte, 256)
	req := uintptr(0x80000000) | uintptr(len(buf))<<16 | 0x4506
	if err := ioctl(f.Fd(), req, unsafe.Pointer(&buf[0])); err != nil {
		return fmt.Sprint("?", err)
	}
	for i, c := range buf {
		if c == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}
