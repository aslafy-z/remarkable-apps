// rmpen draws pen strokes on the reMarkable 2 by writing events to the
// digitizer device, for on-device checks of pen-driven apps. Test tool
// only: it is not part of the app. Run it on the tablet while holding the
// screen lock (rm-lock).
//
//	rmpen x0,y0 x1,y1 ... [/ x0,y0 ...]   screen pixels; "/" starts a new stroke
//
// Points are interpolated every 4 px, 5 ms apart; the pen hovers in before
// each stroke and leaves range after the last one. The raw axis mapping
// (raw X runs from the bottom of the screen to the top, raw Y from left to
// right) was checked on the device by the Atelier input spike.
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	device   = "/dev/input/event1"
	screenW  = 1404
	screenH  = 1872
	rawMaxX  = 20966
	rawMaxY  = 15725
	pressure = 2200

	evSyn, evKey, evAbs        = 0, 1, 3
	absX, absY                 = 0x00, 0x01
	absPressure, absDistance   = 0x18, 0x19
	btnToolPen, btnTouch       = 0x140, 0x14a
	synReport                  = 0
	stepPx, stepDelay, hoverMs = 4.0, 5 * time.Millisecond, 120
)

type pen struct {
	f   *os.File
	buf []byte
}

func (p *pen) ev(t, c uint16, v int32) {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint16(b[8:], t)
	binary.LittleEndian.PutUint16(b[10:], c)
	binary.LittleEndian.PutUint32(b[12:], uint32(v))
	p.buf = append(p.buf, b...)
}

func (p *pen) flush() {
	p.ev(evSyn, synReport, 0)
	if _, err := p.f.Write(p.buf); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	p.buf = p.buf[:0]
}

func raw(x, y float64) (int32, int32) {
	return int32(rawMaxX - y*rawMaxX/screenH), int32(x * rawMaxY / screenW)
}

func (p *pen) at(x, y float64, dist, press int32) {
	rx, ry := raw(x, y)
	p.ev(evAbs, absX, rx)
	p.ev(evAbs, absY, ry)
	p.ev(evAbs, absDistance, dist)
	p.ev(evAbs, absPressure, press)
}

func (p *pen) stroke(pts [][2]float64) {
	p.ev(evKey, btnToolPen, 1)
	p.at(pts[0][0], pts[0][1], 20, 0)
	p.flush()
	time.Sleep(hoverMs * time.Millisecond)
	p.at(pts[0][0], pts[0][1], 0, pressure)
	p.ev(evKey, btnTouch, 1)
	p.flush()
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		n := max(1, int(math.Ceil(math.Hypot(b[0]-a[0], b[1]-a[1])/stepPx)))
		for k := 1; k <= n; k++ {
			t := float64(k) / float64(n)
			time.Sleep(stepDelay)
			p.at(a[0]+(b[0]-a[0])*t, a[1]+(b[1]-a[1])*t, 0, pressure)
			p.flush()
		}
	}
	time.Sleep(10 * time.Millisecond)
	last := pts[len(pts)-1]
	p.at(last[0], last[1], 20, 0)
	p.ev(evKey, btnTouch, 0)
	p.flush()
}

func main() {
	var strokes [][][2]float64
	var cur [][2]float64
	for _, a := range os.Args[1:] {
		if a == "/" {
			if len(cur) > 0 {
				strokes = append(strokes, cur)
			}
			cur = nil
			continue
		}
		xs, ys, ok := strings.Cut(a, ",")
		x, err1 := strconv.ParseFloat(xs, 64)
		y, err2 := strconv.ParseFloat(ys, 64)
		if !ok || err1 != nil || err2 != nil {
			fmt.Fprintln(os.Stderr, "bad point", a)
			os.Exit(2)
		}
		cur = append(cur, [2]float64{x, y})
	}
	if len(cur) > 0 {
		strokes = append(strokes, cur)
	}
	f, err := os.OpenFile(device, os.O_WRONLY, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	p := &pen{f: f}
	for i, s := range strokes {
		p.stroke(s)
		if i < len(strokes)-1 {
			time.Sleep(250 * time.Millisecond)
		}
	}
	// Leave hover range.
	p.ev(evAbs, absDistance, 255)
	p.ev(evKey, btnToolPen, 0)
	p.flush()
}
