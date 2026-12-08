// Command qtfbspike is the qtfb half of the input spike: it reads the pen
// and the touchscreen from evdev directly, draws pressure-sized dots into
// the qtfb framebuffer and logs what AppLoad forwards through qtfb, so the
// two sources can be compared. A finger tap in the top right corner quits.
package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"atelier/internal/evdev"
	"atelier/internal/qtfb"
)

var (
	mu   sync.Mutex
	conn *qtfb.Conn
	lat  []float64

	// Spike settings, read from /home/root/atelier-spike.conf (key=value):
	// refresh (qtfb refresh mode), interval (minimum ms between two
	// updates, dirty rectangles merged meanwhile), full (1: every update
	// repaints the whole framebuffer).
	conf = map[string]string{}

	dirty    bool
	dx0, dy0 int
	dx1, dy1 int
	lastSent time.Time
	kick     = make(chan struct{}, 1)
)

func confInt(k string, def int) int {
	if v, err := strconv.Atoi(conf[k]); err == nil {
		return v
	}
	return def
}

func readConf() {
	b, err := os.ReadFile("/home/root/atelier-spike.conf")
	if err != nil {
		return
	}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			conf[k] = v
		}
	}
}

// markDirty merges a rectangle into the pending update and wakes the
// flusher. Called with mu held.
func markDirty(x, y, w, h int) {
	if !dirty {
		dx0, dy0, dx1, dy1 = x, y, x+w, y+h
		dirty = true
	} else {
		dx0, dy0 = min(dx0, x), min(dy0, y)
		dx1, dy1 = max(dx1, x+w), max(dy1, y+h)
	}
	select {
	case kick <- struct{}{}:
	default:
	}
}

func flusher() {
	iv := time.Duration(confInt("interval", 0)) * time.Millisecond
	full := confInt("full", 0) == 1
	for range kick {
		if wait := iv - time.Since(lastSent); wait > 0 {
			time.Sleep(wait)
		}
		mu.Lock()
		if dirty {
			if full {
				conn.UpdateAll()
			} else {
				conn.Update(dx0, dy0, dx1-dx0, dy1-dy0)
			}
			dirty = false
			lastSent = time.Now()
		}
		mu.Unlock()
	}
}

func main() {
	log.SetPrefix("[atelier-spike] ")
	log.SetFlags(log.Lmicroseconds)
	c, err := qtfb.Dial()
	if err != nil {
		log.Fatal(err)
	}
	conn = c
	readConf()
	log.Printf("conf %v", conf)
	if m := confInt("refresh", -1); m >= 0 {
		c.SetRefreshMode(m)
	}
	go flusher()
	fill(0, 0, qtfb.Width, qtfb.Height, 255)
	fill(qtfb.Width-150, 0, 150, 150, 0)
	c.UpdateAll()
	go pen()
	go touch()
	go func() {
		time.Sleep(10 * time.Minute)
		quit()
	}()
	n := 0
	for {
		in, err := c.Read()
		if err != nil {
			log.Fatal(err)
		}
		if n < 3 {
			log.Printf("qtfb input type %#x dev %d at %d,%d d %d", in.Type, in.Dev, in.X, in.Y, in.D)
			n++
		}
		if in.Type == qtfb.TouchRelease && in.X > qtfb.Width-150 && in.Y < 150 {
			quit()
		}
	}
}

func quit() {
	mu.Lock()
	sort.Float64s(lat)
	if len(lat) > 0 {
		log.Printf("event to update sent: n %d median %.2f ms p90 %.2f ms", len(lat), lat[len(lat)/2], lat[len(lat)*9/10])
	}
	conn.Close()
	os.Exit(0)
}

func fill(x, y, w, h int, g uint8) {
	v := qtfb.Gray565(g)
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			o := (j*qtfb.Width + i) * 2
			conn.Pix[o] = byte(v)
			conn.Pix[o+1] = byte(v >> 8)
		}
	}
}

func disc(cx, cy, r float64, g uint8) (int, int, int, int) {
	x0, y0 := int(cx-r)-1, int(cy-r)-1
	x1, y1 := int(cx+r)+1, int(cy+r)+1
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= qtfb.Width {
		x1 = qtfb.Width - 1
	}
	if y1 >= qtfb.Height {
		y1 = qtfb.Height - 1
	}
	v := qtfb.Gray565(g)
	for j := y0; j <= y1; j++ {
		for i := x0; i <= x1; i++ {
			dx, dy := float64(i)-cx, float64(j)-cy
			if dx*dx+dy*dy <= r*r {
				o := (j*qtfb.Width + i) * 2
				conn.Pix[o] = byte(v)
				conn.Pix[o+1] = byte(v >> 8)
			}
		}
	}
	return x0, y0, x1 - x0 + 1, y1 - y0 + 1
}

func pen() {
	f, err := os.Open("/dev/input/event1")
	if err != nil {
		log.Print(err)
		return
	}
	r := bufio.NewReader(f)
	b := make([]byte, evdev.Size)
	var x, y, p, tx, ty int32
	touching, rubber := false, false
	n := 0
	for {
		if _, err := ioFull(r, b); err != nil {
			log.Print(err)
			return
		}
		e := evdev.Decode(b)
		switch e.Type {
		case evdev.EvKey:
			switch e.Code {
			case evdev.BtnTouch:
				touching = e.Value == 1
			case evdev.BtnToolRubber:
				rubber = e.Value == 1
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
			if !touching {
				continue
			}
			sx, sy := evdev.DefaultPenMap.ToScreen(x, y)
			if n < 3 {
				log.Printf("evdev pen raw %d,%d -> %.0f,%.0f p %d tilt %d,%d rubber %v", x, y, sx, sy, p, tx, ty, rubber)
				n++
			}
			g := uint8(0)
			if rubber {
				g = 255
			}
			mu.Lock()
			markDirty(disc(sx, sy, 1+float64(p)/4095*14, g))
			lat = append(lat, float64(time.Since(e.Time).Microseconds())/1000)
			mu.Unlock()
		}
	}
}

func touch() {
	f, err := os.Open("/dev/input/event2")
	if err != nil {
		log.Print(err)
		return
	}
	r := bufio.NewReader(f)
	b := make([]byte, evdev.Size)
	n := 0
	var line string
	for {
		if _, err := ioFull(r, b); err != nil {
			return
		}
		e := evdev.Decode(b)
		if e.Type == evdev.EvSyn {
			if n < 60 && line != "" {
				log.Printf("evdev touch%s", line)
				n++
			}
			line = ""
			continue
		}
		if e.Type == evdev.EvAbs {
			line += fmt.Sprintf(" %#x=%d", e.Code, e.Value)
		}
	}
}

func ioFull(r *bufio.Reader, b []byte) (int, error) {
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
