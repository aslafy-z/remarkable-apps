// Command probe measures the reMarkable 2 input devices and the latency
// from an injected pen event to ink in xochitl's screen buffer. It runs on
// the tablet (armv7, static) and is a development tool, not part of the app.
//
//	probe caps                     axes and ranges of event1 and event2
//	probe log DEV SECONDS          raw events of /dev/input/DEV
//	probe touchstats SECONDS       finger pressure and contact size stats
//	probe penstats SECONDS         report rate, pressure and tilt per stroke
//	probe fb                       address of the screen buffer
//	probe penraw RX RY P           one raw pen dot
//	probe dot X Y [P] [TX TY]      a short pen stroke at screen pixels
//	probe latency N                time from pen down to ink, N samples
//	probe line                     lag of ink behind a 1 s pen stroke
//	probe wave X0 Y0 X1 Y1 P0 P1 TX TY [rubber]
//	                               wavy stroke, pressure ramp P0..P1 (0..4095),
//	                               raw tilt TX TY, optionally the eraser end
//	probe swipe X1 Y1 X2 Y2 MS     one-finger drag
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"atelier/internal/evdev"
)

const (
	penDev   = "/dev/input/event1"
	touchDev = "/dev/input/event2"
	W, H     = evdev.ScreenW, evdev.ScreenH
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	a := os.Args[2:]
	var err error
	switch os.Args[1] {
	case "caps":
		err = caps()
	case "log":
		err = logEvents(a[0], atof(a[1]))
	case "touchstats":
		err = touchStats(atof(a[0]))
	case "penstats":
		err = penStats(atof(a[0]))
	case "fb":
		var f *frame
		f, err = findFrame()
		if err == nil {
			fmt.Printf("pid %d addr %#x\n", f.pid, f.addr)
		}
	case "penraw":
		err = penDot(int32(atof(a[0])), int32(atof(a[1])), int32(atof(a[2])), 0, 0)
	case "dot":
		p, tx, ty := 2000.0, 0.0, 0.0
		if len(a) > 2 {
			p = atof(a[2])
		}
		if len(a) > 4 {
			tx, ty = atof(a[3]), atof(a[4])
		}
		err = stroke(atof(a[0]), atof(a[1]), int32(p), int32(tx), int32(ty), 12, 3)
	case "latency":
		err = latency(int(atof(a[0])))
	case "line":
		err = lineLag()
	case "wave":
		err = wave(a)
	case "swipe":
		err = touchSwipe(atof(a[0]), atof(a[1]), atof(a[2]), atof(a[3]), atof(a[4]))
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: probe caps|log|touchstats|fb|penraw|dot|latency|line")
	os.Exit(2)
}

func atof(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bad number", s)
		os.Exit(2)
	}
	return v
}

func caps() error {
	names := map[int]string{
		evdev.AbsX: "X", evdev.AbsY: "Y", evdev.AbsPressure: "PRESSURE",
		evdev.AbsDistance: "DISTANCE", evdev.AbsTiltX: "TILT_X", evdev.AbsTiltY: "TILT_Y",
		evdev.AbsMtSlot: "MT_SLOT", evdev.AbsMtTouchMajor: "MT_TOUCH_MAJOR",
		evdev.AbsMtTouchMinor: "MT_TOUCH_MINOR", evdev.AbsMtOrientation: "MT_ORIENTATION",
		evdev.AbsMtPositionX: "MT_POSITION_X", evdev.AbsMtPositionY: "MT_POSITION_Y",
		evdev.AbsMtTrackingID: "MT_TRACKING_ID", evdev.AbsMtPressure: "MT_PRESSURE",
	}
	for _, dev := range []string{penDev, touchDev} {
		f, err := os.Open(dev)
		if err != nil {
			return err
		}
		fmt.Printf("%s %q\n", dev, evdev.Name(f))
		var axes []int
		for k := range names {
			axes = append(axes, k)
		}
		sort.Ints(axes)
		for _, ax := range axes {
			ai, err := evdev.Abs(f, ax)
			if err != nil {
				continue
			}
			if ai.Maximum == 0 && ai.Minimum == 0 {
				continue
			}
			fmt.Printf("  %-16s min %6d max %6d fuzz %d res %d value %d\n", names[ax], ai.Minimum, ai.Maximum, ai.Fuzz, ai.Resolution, ai.Value)
		}
		f.Close()
	}
	return nil
}

func logEvents(dev string, secs float64) error {
	f, err := os.Open("/dev/input/" + dev)
	if err != nil {
		return err
	}
	go func() { time.Sleep(time.Duration(secs * float64(time.Second))); os.Exit(0) }()
	r := bufio.NewReader(f)
	buf := make([]byte, evdev.Size)
	for {
		if _, err := ioReadFull(r, buf); err != nil {
			return err
		}
		e := evdev.Decode(buf)
		fmt.Printf("%d.%06d %d %#x %d\n", e.Time.Unix(), e.Time.Nanosecond()/1000, e.Type, e.Code, e.Value)
	}
}

func ioReadFull(r *bufio.Reader, b []byte) (int, error) {
	n := 0
	for n < len(b) {
		m, err := r.Read(b[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// touchStats aggregates, per finger contact, the pressure and contact size
// the touchscreen reports. Contacts injected by rm-tap (pressure 80, major
// 20 at every point) are skipped.
func touchStats(secs float64) error {
	f, err := os.Open(touchDev)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(time.Duration(secs * float64(time.Second)))
	go func() { time.Sleep(time.Until(deadline)); f.Close() }()
	type contact struct{ p, maj, min, ori []int32 }
	slots := map[int32]*contact{}
	slot := int32(0)
	var done []*contact
	stat := func(v []int32) string {
		if len(v) == 0 {
			return "-"
		}
		s := append([]int32(nil), v...)
		sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
		return fmt.Sprintf("n%d min %d med %d max %d", len(s), s[0], s[len(s)/2], s[len(s)-1])
	}
	r := bufio.NewReader(f)
	buf := make([]byte, evdev.Size)
	for {
		if _, err := ioReadFull(r, buf); err != nil {
			break
		}
		e := evdev.Decode(buf)
		if e.Type != evdev.EvAbs {
			continue
		}
		c := slots[slot]
		switch e.Code {
		case evdev.AbsMtSlot:
			slot = e.Value
		case evdev.AbsMtTrackingID:
			if e.Value < 0 {
				if c != nil {
					done = append(done, c)
					if !(len(c.p) > 0 && allEq(c.p, 80) && allEq(c.maj, 20)) {
						// Printed as it ends, so a reboot loses nothing.
						fmt.Printf("contact: pressure [%s] major [%s] minor [%s] orientation [%s]\n",
							stat(c.p), stat(c.maj), stat(c.min), stat(c.ori))
					}
				}
				delete(slots, slot)
			} else {
				slots[slot] = &contact{}
			}
		case evdev.AbsMtPressure:
			if c != nil {
				c.p = append(c.p, e.Value)
			}
		case evdev.AbsMtTouchMajor:
			if c != nil {
				c.maj = append(c.maj, e.Value)
			}
		case evdev.AbsMtTouchMinor:
			if c != nil {
				c.min = append(c.min, e.Value)
			}
		case evdev.AbsMtOrientation:
			if c != nil {
				c.ori = append(c.ori, e.Value)
			}
		}
	}
	real := 0
	for _, c := range done {
		if len(c.p) > 0 && allEq(c.p, 80) && allEq(c.maj, 20) {
			continue
		}
		real++
		fmt.Printf("contact %d: pressure [%s] major [%s] minor [%s] orientation [%s]\n", real, stat(c.p), stat(c.maj), stat(c.min), stat(c.ori))
	}
	fmt.Printf("%d real contacts, %d injected skipped\n", real, len(done)-real)
	return nil
}

func allEq(v []int32, x int32) bool {
	for _, a := range v {
		if a != x {
			return false
		}
	}
	return true
}

// --- pen injection ---

type injector struct {
	f   *os.File
	buf bytes.Buffer
}

func newInjector() (*injector, error) {
	f, err := os.OpenFile(penDev, os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	return &injector{f: f}, nil
}

func (in *injector) ev(t, c uint16, v int32) {
	in.buf.Write(evdev.Event{Type: t, Code: c, Value: v}.Encode())
}

func (in *injector) flush() error {
	in.ev(evdev.EvSyn, evdev.SynReport, 0)
	_, err := in.f.Write(in.buf.Bytes())
	in.buf.Reset()
	return err
}

func (in *injector) down(rx, ry, p, tx, ty int32) error {
	in.ev(evdev.EvKey, evdev.BtnToolPen, 1)
	in.ev(evdev.EvAbs, evdev.AbsX, rx)
	in.ev(evdev.EvAbs, evdev.AbsY, ry)
	in.ev(evdev.EvAbs, evdev.AbsDistance, 0)
	in.ev(evdev.EvAbs, evdev.AbsTiltX, tx)
	in.ev(evdev.EvAbs, evdev.AbsTiltY, ty)
	in.ev(evdev.EvAbs, evdev.AbsPressure, p)
	in.ev(evdev.EvKey, evdev.BtnTouch, 1)
	return in.flush()
}

func (in *injector) move(rx, ry, p int32) error {
	in.ev(evdev.EvAbs, evdev.AbsX, rx)
	in.ev(evdev.EvAbs, evdev.AbsY, ry)
	in.ev(evdev.EvAbs, evdev.AbsPressure, p)
	return in.flush()
}

func (in *injector) up() error {
	in.ev(evdev.EvAbs, evdev.AbsPressure, 0)
	in.ev(evdev.EvKey, evdev.BtnTouch, 0)
	if err := in.flush(); err != nil {
		return err
	}
	in.ev(evdev.EvAbs, evdev.AbsDistance, 60)
	in.ev(evdev.EvKey, evdev.BtnToolPen, 0)
	return in.flush()
}

func penDot(rx, ry, p, tx, ty int32) error {
	in, err := newInjector()
	if err != nil {
		return err
	}
	if err := in.down(rx, ry, p, tx, ty); err != nil {
		return err
	}
	time.Sleep(20 * time.Millisecond)
	return in.up()
}

// stroke draws n points going right by step pixels from (x, y), 4 ms apart.
func stroke(x, y float64, p, tx, ty int32, n int, step float64) error {
	in, err := newInjector()
	if err != nil {
		return err
	}
	m := evdev.DefaultPenMap
	rx, ry := m.ToRaw(x, y)
	if err := in.down(rx, ry, p, tx, ty); err != nil {
		return err
	}
	for i := 1; i <= n; i++ {
		time.Sleep(4 * time.Millisecond)
		rx, ry = m.ToRaw(x+float64(i)*step, y)
		if err := in.move(rx, ry, p); err != nil {
			return err
		}
	}
	time.Sleep(10 * time.Millisecond)
	return in.up()
}

// --- screen buffer ---

type frame struct {
	pid  int
	mem  *os.File
	addr int64 // address of pixel (0, 0)
}

func xochitlPid() (int, error) {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return 0, err
	}
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/comm")
		if err == nil && strings.TrimSpace(string(b)) == "xochitl" {
			return pid, nil
		}
	}
	return 0, fmt.Errorf("xochitl not running")
}

// findFrame locates xochitl's ARGB32 screen image the way rm-screenshot
// does: anonymous rw mappings nearest after /dev/fb0, first run of a whole
// frame of pixels whose alpha byte is 0xff.
func findFrame() (*frame, error) {
	pid, err := xochitlPid()
	if err != nil {
		return nil, err
	}
	maps, err := os.ReadFile(fmt.Sprintf("/proc/%d/maps", pid))
	if err != nil {
		return nil, err
	}
	need := int64(W * H * 4)
	type rng struct{ s, e int64 }
	var fbEnd int64
	var cands []rng
	for _, line := range strings.Split(string(maps), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		var s, e int64
		fmt.Sscanf(f[0], "%x-%x", &s, &e)
		if f[len(f)-1] == "/dev/fb0" {
			fbEnd = e
		}
		if strings.HasPrefix(f[1], "rw-p") && len(f) == 5 && e-s >= need && e-s <= 64<<20 {
			cands = append(cands, rng{s, e})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		bi, bj := cands[i].s < fbEnd, cands[j].s < fbEnd
		if bi != bj {
			return !bi
		}
		return abs64(cands[i].s-fbEnd) < abs64(cands[j].s-fbEnd)
	})
	mem, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid))
	if err != nil {
		return nil, err
	}
	for _, c := range cands {
		data := make([]byte, c.e-c.s)
		if _, err := mem.ReadAt(data, c.s); err != nil {
			continue
		}
		for _, phase := range []int{3, 0, 1, 2} {
			run := 0
			for i := phase; i < len(data); i += 4 {
				if data[i] == 0xff {
					run++
					if run == W*H {
						start := int64(i-4*(run-1)) - 3
						return &frame{pid: pid, mem: mem, addr: c.s + start}, nil
					}
				} else {
					run = 0
				}
			}
		}
	}
	mem.Close()
	return nil, fmt.Errorf("screen buffer not found")
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// box reads the pixels of a rectangle, row after row.
func (f *frame) box(x, y, w, h int) []byte {
	out := make([]byte, 0, w*h*4)
	row := make([]byte, w*4)
	for j := 0; j < h; j++ {
		f.mem.ReadAt(row, f.addr+int64(((y+j)*W+x)*4))
		out = append(out, row...)
	}
	return out
}

// latency injects n pen-down strokes at spread positions and reports the
// time from the first event written to the first changed pixel nearby.
func latency(n int) error {
	f, err := findFrame()
	if err != nil {
		return err
	}
	in, err := newInjector()
	if err != nil {
		return err
	}
	m := evdev.DefaultPenMap
	var res []float64
	for i := 0; i < n; i++ {
		x := 200 + float64((i%6)*150)
		y := 500 + float64((i/6)*120)
		bx, by := int(x)-8, int(y)-8
		before := f.box(bx, by, 60, 16)
		rx, ry := m.ToRaw(x, y)
		t0 := time.Now()
		in.down(rx, ry, 2500, 0, 0)
		var got time.Duration = -1
		k := 1
		next := t0.Add(4 * time.Millisecond)
		for time.Since(t0) < time.Second {
			if time.Now().After(next) && k <= 10 {
				rx, ry = m.ToRaw(x+float64(k)*4, y)
				in.move(rx, ry, 2500)
				k++
				next = next.Add(4 * time.Millisecond)
			}
			if !bytes.Equal(before, f.box(bx, by, 60, 16)) {
				got = time.Since(t0)
				break
			}
			time.Sleep(300 * time.Microsecond)
		}
		for ; k <= 10; k++ {
			rx, ry = m.ToRaw(x+float64(k)*4, y)
			in.move(rx, ry, 2500)
		}
		in.up()
		if got < 0 {
			fmt.Printf("sample %d at %.0f,%.0f: no ink within 1 s\n", i, x, y)
		} else {
			ms := float64(got.Microseconds()) / 1000
			res = append(res, ms)
			fmt.Printf("sample %d at %.0f,%.0f: %.1f ms\n", i, x, y, ms)
		}
		time.Sleep(400 * time.Millisecond)
	}
	summary("pen down to ink", res)
	return nil
}

func summary(what string, v []float64) {
	if len(v) == 0 {
		fmt.Println(what + ": no data")
		return
	}
	sort.Float64s(v)
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	fmt.Printf("%s: n %d min %.1f median %.1f p90 %.1f max %.1f mean %.1f ms\n", what, len(v), v[0], v[len(v)/2], v[len(v)*9/10], v[len(v)-1], sum/float64(len(v)))
}

// lineLag draws a 1 s horizontal stroke at 600 px/s (a point every 4 ms)
// and measures, column by column, how long after its event the ink shows.
func lineLag() error {
	f, err := findFrame()
	if err != nil {
		return err
	}
	in, err := newInjector()
	if err != nil {
		return err
	}
	m := evdev.DefaultPenMap
	const y, x0, x1 = 1300, 150, 750
	before := f.box(x0, y-4, x1-x0+20, 9)
	evAt := make([]time.Time, x1-x0+20)
	inkAt := make([]time.Time, x1-x0+20)
	t0 := time.Now()
	rx, ry := m.ToRaw(x0, y)
	in.down(rx, ry, 2500, 0, 0)
	evAt[0] = t0
	steps := 250
	next := t0
	k := 0
	stopPoll := t0.Add(2 * time.Second)
	for time.Now().Before(stopPoll) {
		now := time.Now()
		if k < steps && !now.Before(next) {
			k++
			x := x0 + float64(k)*float64(x1-x0)/float64(steps)
			rx, ry = m.ToRaw(x, y)
			in.move(rx, ry, 2500)
			for c := int(x) - x0; c >= 0 && c < len(evAt) && evAt[c].IsZero(); c-- {
				evAt[c] = time.Now()
			}
			next = next.Add(4 * time.Millisecond)
			if k == steps {
				in.up()
			}
		}
		cur := f.box(x0, y-4, x1-x0+20, 9)
		tn := time.Now()
		for c := range inkAt {
			if !inkAt[c].IsZero() {
				continue
			}
			for r := 0; r < 9; r++ {
				o := (r*(x1-x0+20) + c) * 4
				if !bytes.Equal(before[o:o+4], cur[o:o+4]) {
					inkAt[c] = tn
					break
				}
			}
		}
		time.Sleep(500 * time.Microsecond)
	}
	var lag []float64
	inked := 0
	for c := 0; c < x1-x0; c++ {
		if inkAt[c].IsZero() || evAt[c].IsZero() {
			continue
		}
		inked++
		lag = append(lag, math.Max(0, float64(inkAt[c].Sub(evAt[c]).Microseconds())/1000))
	}
	fmt.Printf("columns inked %d of %d\n", inked, x1-x0)
	summary("event to ink along a 600 px/s stroke", lag)
	return nil
}

// penStats summarises each real pen contact: tool, reports per second,
// pressure and tilt ranges. Injected strokes (constant pressure, zero
// tilt) are skipped.
func penStats(secs float64) error {
	f, err := os.Open(penDev)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(time.Duration(secs * float64(time.Second)))
	go func() { time.Sleep(time.Until(deadline)); f.Close() }()
	r := bufio.NewReader(f)
	buf := make([]byte, evdev.Size)
	tool := "pen"
	touching := false
	var t0, tl time.Time
	var reports int
	var p, tx, ty []int32
	var curTx, curTy int32
	n := 0
	for {
		if _, err := ioReadFull(r, buf); err != nil {
			break
		}
		e := evdev.Decode(buf)
		switch {
		case e.Type == evdev.EvKey && e.Code == evdev.BtnToolRubber && e.Value == 1:
			tool = "rubber"
		case e.Type == evdev.EvKey && e.Code == evdev.BtnToolPen && e.Value == 1:
			tool = "pen"
		case e.Type == evdev.EvKey && e.Code == evdev.BtnTouch:
			if e.Value == 1 {
				touching, t0, reports, p, tx, ty = true, e.Time, 0, nil, nil, nil
			} else if touching {
				touching = false
				if len(p) > 1 && !(allEq(p, p[0]) && allEq(tx, 0)) {
					n++
					d := tl.Sub(t0).Seconds()
					rate := 0.0
					if d > 0 {
						rate = float64(reports) / d
					}
					fmt.Printf("stroke %d %s: %d reports in %.0f ms (%.0f/s) pressure %d..%d tiltX %d..%d tiltY %d..%d\n",
						n, tool, reports, d*1000, rate, minI(p), maxI(p), minI(tx), maxI(tx), minI(ty), maxI(ty))
				}
			}
		case e.Type == evdev.EvAbs && e.Code == evdev.AbsPressure && touching:
			p = append(p, e.Value)
		case e.Type == evdev.EvAbs && e.Code == evdev.AbsTiltX:
			curTx = e.Value
		case e.Type == evdev.EvAbs && e.Code == evdev.AbsTiltY:
			curTy = e.Value
		case e.Type == evdev.EvSyn && touching:
			reports++
			tl = e.Time
			tx = append(tx, curTx)
			ty = append(ty, curTy)
		}
	}
	fmt.Printf("%d real strokes\n", n)
	return nil
}

func minI(v []int32) int32 {
	m := int32(math.MaxInt32)
	for _, x := range v {
		if x < m {
			m = x
		}
	}
	return m
}

func maxI(v []int32) int32 {
	m := int32(math.MinInt32)
	for _, x := range v {
		if x > m {
			m = x
		}
	}
	return m
}

// touchSwipe drags one finger from (x1, y1) to (x2, y2) over ms
// milliseconds, a point every 10 ms, so Qt sees a real drag.
func touchSwipe(x1, y1, x2, y2, ms float64) error {
	f, err := os.OpenFile(touchDev, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	ev := func(t, c uint16, v int32) { b.Write(evdev.Event{Type: t, Code: c, Value: v}.Encode()) }
	send := func() { ev(evdev.EvSyn, evdev.SynReport, 0); f.Write(b.Bytes()); b.Reset() }
	n := int(ms / 10)
	if n < 2 {
		n = 2
	}
	ev(evdev.EvAbs, evdev.AbsMtSlot, 0)
	ev(evdev.EvAbs, evdev.AbsMtTrackingID, 4243)
	for i := 0; i <= n; i++ {
		x := x1 + (x2-x1)*float64(i)/float64(n)
		y := y1 + (y2-y1)*float64(i)/float64(n)
		ev(evdev.EvAbs, evdev.AbsMtPositionX, int32(x))
		ev(evdev.EvAbs, evdev.AbsMtPositionY, int32(H-1-y))
		ev(evdev.EvAbs, evdev.AbsMtPressure, 80)
		ev(evdev.EvAbs, evdev.AbsMtTouchMajor, 20)
		send()
		time.Sleep(10 * time.Millisecond)
	}
	ev(evdev.EvAbs, evdev.AbsMtTrackingID, -1)
	send()
	return nil
}

func wave(a []string) error {
	if len(a) < 8 {
		usage()
	}
	v := make([]float64, 8)
	for i := range v {
		v[i] = atof(a[i])
	}
	rubber := len(a) > 8 && a[8] == "rubber"
	in, err := newInjector()
	if err != nil {
		return err
	}
	tool := uint16(evdev.BtnToolPen)
	if rubber {
		tool = evdev.BtnToolRubber
	}
	m := evdev.DefaultPenMap
	// Hover first, like a real pen coming down.
	rx, ry := m.ToRaw(v[0], v[1])
	in.ev(evdev.EvKey, tool, 1)
	in.ev(evdev.EvAbs, evdev.AbsX, rx)
	in.ev(evdev.EvAbs, evdev.AbsY, ry)
	in.ev(evdev.EvAbs, evdev.AbsDistance, 20)
	in.ev(evdev.EvAbs, evdev.AbsTiltX, int32(v[6]))
	in.ev(evdev.EvAbs, evdev.AbsTiltY, int32(v[7]))
	in.flush()
	time.Sleep(30 * time.Millisecond)
	n := 150
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		x := v[0] + (v[2]-v[0])*t
		y := v[1] + (v[3]-v[1])*t + 25*math.Sin(t*4*math.Pi)
		p := int32(v[4] + (v[5]-v[4])*t)
		rx, ry := m.ToRaw(x, y)
		in.ev(evdev.EvAbs, evdev.AbsX, rx)
		in.ev(evdev.EvAbs, evdev.AbsY, ry)
		in.ev(evdev.EvAbs, evdev.AbsDistance, 0)
		in.ev(evdev.EvAbs, evdev.AbsPressure, p)
		if i == 0 {
			in.ev(evdev.EvKey, evdev.BtnTouch, 1)
		}
		in.flush()
		time.Sleep(5 * time.Millisecond)
	}
	in.ev(evdev.EvAbs, evdev.AbsPressure, 0)
	in.ev(evdev.EvKey, evdev.BtnTouch, 0)
	in.flush()
	time.Sleep(20 * time.Millisecond)
	in.ev(evdev.EvKey, tool, 0)
	return in.flush()
}
