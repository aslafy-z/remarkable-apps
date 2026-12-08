// Command atelier is the Atelier drawing app for the reMarkable 2, run by
// AppLoad as a qtfb external application. It draws into the qtfb
// framebuffer and reads the pen and the touchscreen from evdev, because
// qtfb forwards the pen without pressure or tilt.
package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/signal"
	"runtime/pprof"
	"sort"
	"sync"
	"syscall"
	"time"

	"atelier/internal/app"
	"atelier/internal/evdev"
	"atelier/internal/paint"
	"atelier/internal/qtfb"
)

const (
	penDev   = "/dev/input/event1"
	touchDev = "/dev/input/event2"
	home     = "/home/root"
	// updateEvery is the shortest time between two screen updates; dirty
	// rectangles are merged meanwhile. Measured on the device: one update
	// per pen report left the ink 165 ms behind the pen (median), 12 to
	// 25 ms of merging brought it to 95-101 ms.
	updateEvery = 20 * time.Millisecond
)

type output struct{ conn *qtfb.Conn }

func (o output) FullRefresh() { o.conn.FullRefresh() }

type qtfbEvent struct {
	in qtfb.Input
	at time.Time
}

func main() {
	log.SetPrefix("[atelier] ")
	log.SetFlags(0)
	conn, err := qtfb.Dial()
	if err != nil {
		log.Fatal(err)
	}
	// A second connection carries only waveform changes: AppLoad sleeps 1 s
	// on a connection after each change, and screen updates go through the
	// first one meanwhile. Without it the window stays in the UI waveform.
	modes, err := qtfb.Dial()
	if err != nil {
		log.Printf("no second qtfb connection, UI waveform only: %v", err)
		modes = nil
	} else {
		go func() {
			// It also receives a copy of every input; drop them.
			for {
				if _, err := modes.Read(); err != nil {
					return
				}
			}
		}()
	}

	touches := newTouchTable()
	go touches.read()

	scr := &paint.Screen{W: qtfb.Width, H: qtfb.Height, Stride: qtfb.Width * 2, Pix: conn.Pix}
	a := app.New(app.Config{
		DataDir:     home + "/.local/share/atelier",
		ExportDir:   home,
		NotebookDir: home + "/.local/share/remarkable/xochitl",
		TouchInfo:   touches.near,
		Screen:      scr,
	}, output{conn})

	pens := make(chan app.PenReport, 4096)
	go readPen(pens)
	// A file named profile in the data directory writes a CPU profile of
	// the session to profile.out next to it.
	if _, err := os.Stat(home + "/.local/share/atelier/profile"); err == nil {
		if pf, err := os.Create(home + "/.local/share/atelier/profile.out"); err == nil {
			pprof.StartCPUProfile(pf)
			defer pprof.StopCPUProfile()
		}
	}
	// A file named trace in the data directory logs every qtfb touch.
	_, err = os.Stat(home + "/.local/share/atelier/trace")
	trace := err == nil
	inputs := make(chan qtfbEvent, 1024)
	go func() {
		for {
			in, err := conn.Read()
			if err != nil {
				log.Printf("qtfb: %v", err)
				close(inputs)
				return
			}
			if trace && in.Type >= qtfb.TouchPress && in.Type <= qtfb.TouchUpdate {
				log.Printf("qtfb touch %#x id %d at %d,%d", in.Type, in.Dev, in.X, in.Y)
			}
			inputs <- qtfbEvent{in, time.Now()}
		}
	}()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)

	// Time from the oldest pen report not yet shown to the update that
	// shows it, logged at exit: the app's share of the ink latency.
	var oldestPen time.Time
	var penLat []float64
	// Waveform policy: UI (greys, clean text) by default, Pen while the pen
	// is near or a finger draws; after a second of calm, back to UI and the
	// areas drawn meanwhile are sent again so they get the quality waveform.
	fast := false
	var calmSince time.Time
	var fastRects []paint.Rect
	waveform := func(now time.Time) {
		if modes == nil {
			return
		}
		want := a.FastWanted(now)
		switch {
		case want && !fast:
			modes.SetRefreshMode(qtfb.RefreshUFast)
			fast = true
			calmSince = time.Time{}
		case want:
			calmSince = time.Time{}
		case fast && calmSince.IsZero():
			calmSince = now
		case fast && now.Sub(calmSince) > time.Second:
			modes.SetRefreshMode(qtfb.RefreshUI)
			fast = false
			// Let AppLoad apply the mode before the repaint request.
			time.Sleep(30 * time.Millisecond)
			for _, r := range fastRects {
				conn.Update(r.X0, r.Y0, r.X1-r.X0, r.Y1-r.Y0)
			}
			fastRects = nil
		}
	}

	// slow logs a loop step that took more than 50 ms (trace file only).
	slow := func(what string, t0 time.Time) {
		if d := time.Since(t0); trace && d > 50*time.Millisecond {
			log.Printf("slow %s: %v", what, d.Round(time.Millisecond))
		}
	}

	var lastSent time.Time
	flush := func(force bool) {
		if !force && time.Since(lastSent) < updateEvery {
			return
		}
		t1 := time.Now()
		rs := a.TakeDirty()
		slow("render", t1)
		if len(rs) == 0 {
			return
		}
		t0 := time.Now()
		defer slow(fmt.Sprintf("update send (%d rects)", len(rs)), t0)
		for _, r := range rs {
			conn.Update(r.X0, r.Y0, r.X1-r.X0, r.Y1-r.Y0)
			if fast {
				fastRects = mergeRects(fastRects, r)
			}
		}
		lastSent = time.Now()
		if !oldestPen.IsZero() {
			penLat = append(penLat, float64(lastSent.Sub(oldestPen).Microseconds())/1000)
			oldestPen = time.Time{}
		}
	}
	flush(true)
	tick := time.NewTicker(updateEvery)
	quit := func() {
		logLatency(penLat)
		a.Close()
		if modes != nil {
			modes.Close()
		}
		flush(true)
		conn.Close()
		pprof.StopCPUProfile()
		os.Exit(0)
	}
	for {
		select {
		case r := <-pens:
			if r.Touch && oldestPen.IsZero() {
				oldestPen = r.Time
			}
			t3 := time.Now()
			a.Pen(r)
			slow("pen", t3)
		case f := <-touches.frames:
			a.TouchFrame(f.contacts, f.at)
		case ev, ok := <-inputs:
			if !ok {
				// AppLoad closed the window.
				quit()
			}
			a.Qtfb(ev.in, ev.at)
		case now := <-tick.C:
			a.Tick(now)
		case s := <-sigs:
			log.Printf("signal %v: saving", s)
			quit()
		}
		// Drain what is already queued before drawing the result, for at
		// most 15 ms so a heavy brush still shows progress and timers run.
		deadline := time.Now().Add(15 * time.Millisecond)
		for drained := false; !drained && time.Now().Before(deadline); {
			select {
			case r := <-pens:
				if r.Touch && oldestPen.IsZero() {
					oldestPen = r.Time
				}
				a.Pen(r)
			case f := <-touches.frames:
				a.TouchFrame(f.contacts, f.at)
			case ev, ok := <-inputs:
				if !ok {
					quit()
				}
				a.Qtfb(ev.in, ev.at)
			default:
				drained = true
			}
		}
		t2 := time.Now()
		waveform(t2)
		slow("waveform", t2)
		if a.Closed() {
			logLatency(penLat)
			flush(true)
			if modes != nil {
				modes.Close()
			}
			conn.Close()
			pprof.StopCPUProfile()
			os.Exit(0)
		}
		flush(false)
	}
}

// mergeRects adds r to a list, merging it with rectangles it overlaps.
func mergeRects(list []paint.Rect, r paint.Rect) []paint.Rect {
	for i := 0; i < len(list); i++ {
		if !list[i].Intersect(r).Empty() {
			r = r.Union(list[i])
			list = append(list[:i], list[i+1:]...)
			i = -1
		}
	}
	return append(list, r)
}

func logLatency(v []float64) {
	if len(v) == 0 {
		return
	}
	sort.Float64s(v)
	log.Printf("pen report to update sent: n %d median %.1f ms p90 %.1f ms max %.1f ms",
		len(v), v[len(v)/2], v[len(v)*9/10], v[len(v)-1])
}

func readFull(r io.Reader, b []byte) error {
	_, err := io.ReadFull(r, b)
	return err
}

// readPen turns digitizer events into one report per SYN.
func readPen(out chan<- app.PenReport) {
	f, err := os.Open(penDev)
	if err != nil {
		log.Printf("pen: %v", err)
		return
	}
	r := bufio.NewReaderSize(f, 64*evdev.Size)
	b := make([]byte, evdev.Size)
	var x, y, p, tx, ty int32
	var touch, pen, rubber bool
	dropping := false
	for {
		if err := readFull(r, b); err != nil {
			log.Printf("pen: %v", err)
			return
		}
		e := evdev.Decode(b)
		if dropping && e.Type != evdev.EvSyn {
			continue
		}
		switch e.Type {
		case evdev.EvKey:
			switch e.Code {
			case evdev.BtnTouch:
				touch = e.Value != 0
			case evdev.BtnToolPen:
				pen = e.Value != 0
			case evdev.BtnToolRubber:
				rubber = e.Value != 0
			}
		case evdev.EvAbs:
			switch e.Code {
			case evdev.AbsX:
				x = e.Value
			case evdev.AbsY:
				y = e.Value
			case evdev.AbsPressure:
				p = e.Value
			case evdev.AbsTiltX:
				tx = e.Value
			case evdev.AbsTiltY:
				ty = e.Value
			}
		case evdev.EvSyn:
			if e.Code == evdev.SynDropped {
				// The kernel lost events: ignore up to the next report,
				// then read the real key state back.
				dropping = true
				continue
			}
			if e.Code != evdev.SynReport {
				continue
			}
			if dropping {
				dropping = false
				if k, err := evdev.Keys(f, evdev.BtnTouch, evdev.BtnToolPen, evdev.BtnToolRubber); err == nil {
					touch, pen, rubber = k[0], k[1], k[2]
				}
			}
			sx, sy := evdev.DefaultPenMap.ToScreen(x, y)
			out <- app.PenReport{X: sx, Y: sy, Pressure: int(p), TiltX: int(tx), TiltY: int(ty),
				Touch: touch, InRange: pen || rubber, Rubber: rubber, Time: e.Time}
		}
	}
}

// touchTable keeps the latest pressure and size of every finger the
// touchscreen reports, for the app to look up by position.
type touchTable struct {
	mu     sync.Mutex
	slots  map[int32]*slot
	frames chan touchFrame // one per touchscreen report
}

type touchFrame struct {
	contacts []app.Contact
	at       time.Time
}

type slot struct{ x, y, pressure, major int32 }

func newTouchTable() *touchTable {
	return &touchTable{slots: map[int32]*slot{}, frames: make(chan touchFrame, 1024)}
}

func (t *touchTable) read() {
	f, err := os.Open(touchDev)
	if err != nil {
		log.Printf("touch: %v", err)
		return
	}
	r := bufio.NewReaderSize(f, 64*evdev.Size)
	b := make([]byte, evdev.Size)
	cur := int32(0)
	for {
		if err := readFull(r, b); err != nil {
			return
		}
		e := evdev.Decode(b)
		if e.Type == evdev.EvSyn && e.Code == evdev.SynReport {
			t.mu.Lock()
			f := touchFrame{at: e.Time}
			for id, s := range t.slots {
				f.contacts = append(f.contacts, app.Contact{Slot: int(id), X: float64(s.x), Y: float64(s.y),
					Pressure: int(s.pressure), Size: int(s.major)})
			}
			t.mu.Unlock()
			select {
			case t.frames <- f:
			default: // the app is behind: drop the frame rather than stall
			}
			continue
		}
		if e.Type != evdev.EvAbs {
			continue
		}
		t.mu.Lock()
		s := t.slots[cur]
		switch e.Code {
		case evdev.AbsMtSlot:
			cur = e.Value
		case evdev.AbsMtTrackingID:
			if e.Value < 0 {
				delete(t.slots, cur)
			} else {
				t.slots[cur] = &slot{}
			}
		case evdev.AbsMtPositionX:
			if s != nil {
				s.x = e.Value
			}
		case evdev.AbsMtPositionY:
			if s != nil {
				// The touchscreen's Y axis is mirrored against the screen.
				s.y = qtfb.Height - 1 - e.Value
			}
		case evdev.AbsMtPressure:
			if s != nil {
				s.pressure = e.Value
			}
		case evdev.AbsMtTouchMajor:
			if s != nil {
				s.major = e.Value
			}
		}
		t.mu.Unlock()
	}
}

// near returns the finger closest to (x, y), within 80 pixels.
func (t *touchTable) near(x, y int) (int, int, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	best, bd := (*slot)(nil), 80.0
	for _, s := range t.slots {
		if d := math.Hypot(float64(int(s.x)-x), float64(int(s.y)-y)); d < bd {
			best, bd = s, d
		}
	}
	if best == nil {
		return 0, 0, false
	}
	return int(best.pressure), int(best.major), true
}
