package main

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The SVG engine answers with an <svg> element whose <desc> holds the keep
// list and the subject, then one element per line. svgStream pulls the
// description and complete elements out of the text as it streams in and
// flattens each element to polylines, so the frontend can draw it at once.

var (
	elementRe = regexp.MustCompile(`(?s)<(path|line|polyline|polygon|circle|ellipse|rect)\b(.*?)/?>`)
	attrRe    = regexp.MustCompile(`([a-zA-Z_:][a-zA-Z0-9_:.-]*)\s*=\s*"([^"]*)"`)
	descRe    = regexp.MustCompile(`(?s)<desc>(.*?)</desc>`)
)

// Limits on one answer: beyond them the rest of the answer is ignored.
const (
	maxElements      = 80
	maxPointsPerPoly = 400
)

// element is one SVG element flattened to polylines, in model space.
type element struct {
	Src    string
	Polys  [][]float64 // x0,y0,x1,y1,... per sub-path
	Closed []bool
	H      bool // class="h": hatching
}

// keepList is the parsed <desc>: which proposal ids stay, and the subject.
type keepList struct {
	All     bool
	IDs     []int
	Subject string
}

type svgStream struct {
	buf      strings.Builder
	consumed int
	count    int
	keep     *keepList
}

// feed appends streamed text. It returns the keep list the first time it
// is complete, and the elements completed by this text. An element that
// arrives before any description means the model skipped it: nothing kept.
func (s *svgStream) feed(text string) (*keepList, []element) {
	s.buf.WriteString(text)
	all := s.buf.String()
	var newKeep *keepList
	if s.keep == nil {
		if m := descRe.FindStringSubmatchIndex(all); m != nil {
			s.keep = parseKeep(all[m[2]:m[3]])
			s.consumed = max(s.consumed, m[1])
			newKeep = s.keep
		}
	}
	var out []element
	for s.count < maxElements {
		loc := elementRe.FindStringSubmatchIndex(all[s.consumed:])
		if loc == nil {
			break
		}
		base := s.consumed
		tag := all[base+loc[2] : base+loc[3]]
		attrs := all[base+loc[4] : base+loc[5]]
		s.consumed = base + loc[1]
		if el, ok := parseElement(tag, attrs); ok {
			if s.keep == nil {
				s.keep = &keepList{}
				newKeep = s.keep
			}
			el.Src = cleanSrc(tag, el, attrs)
			out = append(out, el)
			s.count++
		}
	}
	return newKeep, out
}

// parseKeep reads "keep a1 a4; chat assis".
func parseKeep(desc string) *keepList {
	k := &keepList{}
	head, subject, _ := strings.Cut(desc, ";")
	k.Subject = strings.TrimSpace(subject)
	fields := strings.Fields(head)
	for _, f := range fields {
		switch {
		case f == "*":
			k.All = true
		case strings.HasPrefix(f, "a"):
			if n, err := strconv.Atoi(f[1:]); err == nil {
				k.IDs = append(k.IDs, n)
			}
		}
	}
	return k
}

// cleanSrc rebuilds the element from its geometry attributes only, so the
// stored copy that goes back to the model carries no stray attributes.
func cleanSrc(tag string, el element, raw string) string {
	a := parseAttrs(raw)
	var keys []string
	switch tag {
	case "path":
		keys = []string{"d"}
	case "line":
		keys = []string{"x1", "y1", "x2", "y2"}
	case "polyline", "polygon":
		keys = []string{"points"}
	case "circle":
		keys = []string{"cx", "cy", "r"}
	case "ellipse":
		keys = []string{"cx", "cy", "rx", "ry"}
	case "rect":
		keys = []string{"x", "y", "width", "height"}
	}
	var b strings.Builder
	b.WriteString("<" + tag)
	if el.H {
		b.WriteString(` class="h"`)
	}
	for _, k := range keys {
		b.WriteString(" " + k + `="` + strings.TrimSpace(a[k]) + `"`)
	}
	b.WriteString("/>")
	return b.String()
}

func parseAttrs(raw string) map[string]string {
	m := map[string]string{}
	for _, a := range attrRe.FindAllStringSubmatch(raw, -1) {
		m[strings.ToLower(a[1])] = a[2]
	}
	// style="stroke-width:2" is folded into the attributes.
	if st, ok := m["style"]; ok {
		for decl := range strings.SplitSeq(st, ";") {
			k, v, ok := strings.Cut(decl, ":")
			if ok {
				m[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
			}
		}
	}
	return m
}

func num(m map[string]string, k string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(m[k]), "px"), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func parseElement(tag, raw string) (element, bool) {
	a := parseAttrs(raw)
	el := element{H: strings.TrimSpace(a["class"]) == "h"}
	switch tag {
	case "line":
		el.Polys = [][]float64{{num(a, "x1"), num(a, "y1"), num(a, "x2"), num(a, "y2")}}
		el.Closed = []bool{false}
	case "polyline", "polygon":
		pts := numbers(a["points"])
		if len(pts)%2 == 1 {
			pts = pts[:len(pts)-1]
		}
		el.Polys = [][]float64{pts}
		el.Closed = []bool{tag == "polygon"}
	case "circle":
		r := num(a, "r")
		el.Polys = [][]float64{ellipsePoints(num(a, "cx"), num(a, "cy"), r, r)}
		el.Closed = []bool{true}
	case "ellipse":
		el.Polys = [][]float64{ellipsePoints(num(a, "cx"), num(a, "cy"), num(a, "rx"), num(a, "ry"))}
		el.Closed = []bool{true}
	case "rect":
		x, y, w, h := num(a, "x"), num(a, "y"), num(a, "width"), num(a, "height")
		el.Polys = [][]float64{{x, y, x + w, y, x + w, y + h, x, y + h}}
		el.Closed = []bool{true}
	case "path":
		el.Polys, el.Closed = flattenPath(a["d"])
	}
	// Drop empty, degenerate and non-finite sub-paths; coordinates far off
	// the page are model mistakes.
	var polys [][]float64
	var closed []bool
	for i, p := range el.Polys {
		if len(p) < 4 || !sane(p) {
			continue
		}
		if len(p) > 2*maxPointsPerPoly {
			p = p[:2*maxPointsPerPoly]
		}
		polys = append(polys, p)
		closed = append(closed, el.Closed[i])
	}
	el.Polys, el.Closed = polys, closed
	return el, len(polys) > 0
}

func sane(p []float64) bool {
	for _, v := range p {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e5 {
			return false
		}
	}
	return true
}

func ellipsePoints(cx, cy, rx, ry float64) []float64 {
	if rx <= 0 || ry <= 0 {
		return nil
	}
	n := int(math.Ceil(math.Max(rx, ry) / 2))
	n = min(max(n, 12), 96)
	pts := make([]float64, 0, 2*n)
	for i := 0; i < n; i++ {
		t := 2 * math.Pi * float64(i) / float64(n)
		pts = append(pts, cx+rx*math.Cos(t), cy+ry*math.Sin(t))
	}
	return pts
}

var numberRe = regexp.MustCompile(`[-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?`)

func numbers(s string) []float64 {
	var out []float64
	for _, f := range numberRe.FindAllString(s, -1) {
		v, err := strconv.ParseFloat(f, 64)
		if err == nil {
			out = append(out, v)
		}
	}
	return out
}

// pathTokens splits path data into commands and numbers. Arc flags may be
// written without separators ("a5 5 0 011 1"), which the number regexp
// would read as one number; arcs are re-split in flattenPath.
var pathTokRe = regexp.MustCompile(`[MmLlHhVvCcSsQqTtAaZz]|[-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?`)

// flattenPath converts SVG path data to polylines, one per sub-path.
func flattenPath(d string) ([][]float64, []bool) {
	toks := pathTokRe.FindAllString(d, -1)
	var polys [][]float64
	var closed []bool
	var cur []float64
	var x, y, sx, sy float64
	var lastCtrlX, lastCtrlY float64
	var lastCmd byte
	cmd := byte(0)
	i := 0
	flush := func(isClosed bool) {
		if len(cur) >= 4 {
			polys = append(polys, cur)
			closed = append(closed, isClosed)
		}
		cur = nil
	}
	isCmd := func(t string) bool { return len(t) == 1 && strings.ContainsAny(t, "MmLlHhVvCcSsQqTtAaZz") }
	next := func() (float64, bool) {
		if i >= len(toks) || isCmd(toks[i]) {
			return 0, false
		}
		v, err := strconv.ParseFloat(toks[i], 64)
		i++
		return v, err == nil
	}
	// flag reads one arc flag, which may be glued to the next number.
	flag := func() (float64, bool) {
		if i >= len(toks) || isCmd(toks[i]) {
			return 0, false
		}
		t := toks[i]
		if t[0] != '0' && t[0] != '1' {
			return 0, false
		}
		if len(t) == 1 {
			i++
		} else {
			toks[i] = t[1:]
		}
		return float64(t[0] - '0'), true
	}
	lineTo := func(nx, ny float64) {
		if cur == nil {
			cur = []float64{x, y}
		}
		cur = append(cur, nx, ny)
		x, y = nx, ny
	}
	for i < len(toks) && len(polys) < 64 {
		if isCmd(toks[i]) {
			cmd = toks[i][0]
			i++
		} else if cmd == 0 {
			i++
			continue
		}
		rel := cmd >= 'a'
		ox, oy := 0.0, 0.0
		if rel {
			ox, oy = x, y
		}
		switch cmd {
		case 'M', 'm':
			nx, ok1 := next()
			ny, ok2 := next()
			if !ok1 || !ok2 {
				i = skipToCmd(toks, i, isCmd)
				continue
			}
			flush(false)
			x, y = ox+nx, oy+ny
			sx, sy = x, y
			cur = []float64{x, y}
			// Further pairs are implicit line-tos.
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L', 'l':
			nx, ok1 := next()
			ny, ok2 := next()
			if !ok1 || !ok2 {
				i = skipToCmd(toks, i, isCmd)
				continue
			}
			lineTo(ox+nx, oy+ny)
		case 'H', 'h':
			nx, ok := next()
			if !ok {
				i = skipToCmd(toks, i, isCmd)
				continue
			}
			lineTo(ox+nx, y)
		case 'V', 'v':
			ny, ok := next()
			if !ok {
				i = skipToCmd(toks, i, isCmd)
				continue
			}
			lineTo(x, oy+ny)
		case 'C', 'c', 'S', 's':
			var x1, y1 float64
			if cmd == 'C' || cmd == 'c' {
				a, ok1 := next()
				b, ok2 := next()
				if !ok1 || !ok2 {
					i = skipToCmd(toks, i, isCmd)
					continue
				}
				x1, y1 = ox+a, oy+b
			} else if lastCmd == 'C' || lastCmd == 'S' {
				x1, y1 = 2*x-lastCtrlX, 2*y-lastCtrlY
			} else {
				x1, y1 = x, y
			}
			a, ok1 := next()
			b, ok2 := next()
			c, ok3 := next()
			e, ok4 := next()
			if !ok1 || !ok2 || !ok3 || !ok4 {
				i = skipToCmd(toks, i, isCmd)
				continue
			}
			x2, y2, x3, y3 := ox+a, oy+b, ox+c, oy+e
			x0, y0 := x, y
			n := curveSteps(x0, y0, x1, y1, x2, y2, x3, y3)
			for k := 1; k <= n; k++ {
				t := float64(k) / float64(n)
				u := 1 - t
				lineTo(u*u*u*x0+3*u*u*t*x1+3*u*t*t*x2+t*t*t*x3, u*u*u*y0+3*u*u*t*y1+3*u*t*t*y2+t*t*t*y3)
			}
			lastCtrlX, lastCtrlY = x2, y2
			lastCmd = 'C'
			if cmd == 'S' || cmd == 's' {
				lastCmd = 'S'
			}
			continue
		case 'Q', 'q', 'T', 't':
			var x1, y1 float64
			if cmd == 'Q' || cmd == 'q' {
				a, ok1 := next()
				b, ok2 := next()
				if !ok1 || !ok2 {
					i = skipToCmd(toks, i, isCmd)
					continue
				}
				x1, y1 = ox+a, oy+b
			} else if lastCmd == 'Q' || lastCmd == 'T' {
				x1, y1 = 2*x-lastCtrlX, 2*y-lastCtrlY
			} else {
				x1, y1 = x, y
			}
			a, ok1 := next()
			b, ok2 := next()
			if !ok1 || !ok2 {
				i = skipToCmd(toks, i, isCmd)
				continue
			}
			x2, y2 := ox+a, oy+b
			x0, y0 := x, y
			n := curveSteps(x0, y0, x1, y1, x1, y1, x2, y2)
			for k := 1; k <= n; k++ {
				t := float64(k) / float64(n)
				u := 1 - t
				lineTo(u*u*x0+2*u*t*x1+t*t*x2, u*u*y0+2*u*t*y1+t*t*y2)
			}
			lastCtrlX, lastCtrlY = x1, y1
			lastCmd = 'Q'
			if cmd == 'T' || cmd == 't' {
				lastCmd = 'T'
			}
			continue
		case 'A', 'a':
			rx, ok1 := next()
			ry, ok2 := next()
			rot, ok3 := next()
			large, ok4 := flag()
			sweep, ok5 := flag()
			nx, ok6 := next()
			ny, ok7 := next()
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 {
				i = skipToCmd(toks, i, isCmd)
				continue
			}
			for _, p := range arcPoints(x, y, rx, ry, rot, large != 0, sweep != 0, ox+nx, oy+ny) {
				lineTo(p[0], p[1])
			}
		case 'Z', 'z':
			if cur != nil {
				x, y = sx, sy
				flush(true)
			}
			cmd = 0
		default:
			i++
		}
		lastCmd = 0
	}
	flush(false)
	return polys, closed
}

func skipToCmd(toks []string, i int, isCmd func(string) bool) int {
	for i < len(toks) && !isCmd(toks[i]) {
		i++
	}
	return i
}

// curveSteps picks a number of segments from the length of the control
// polygon: about one segment per 4 units.
func curveSteps(x0, y0, x1, y1, x2, y2, x3, y3 float64) int {
	l := math.Hypot(x1-x0, y1-y0) + math.Hypot(x2-x1, y2-y1) + math.Hypot(x3-x2, y3-y2)
	return min(max(int(l/4), 4), 64)
}

// arcPoints flattens an SVG elliptical arc (endpoint parameterisation, SVG
// spec appendix F.6), excluding the start point.
func arcPoints(x1, y1, rx, ry, rotDeg float64, large, sweep bool, x2, y2 float64) [][2]float64 {
	if rx == 0 || ry == 0 || (x1 == x2 && y1 == y2) {
		return [][2]float64{{x2, y2}}
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	phi := rotDeg * math.Pi / 180
	cos, sin := math.Cos(phi), math.Sin(phi)
	dx, dy := (x1-x2)/2, (y1-y2)/2
	x1p := cos*dx + sin*dy
	y1p := -sin*dx + cos*dy
	lambda := x1p*x1p/(rx*rx) + y1p*y1p/(ry*ry)
	if lambda > 1 {
		s := math.Sqrt(lambda)
		rx, ry = rx*s, ry*s
	}
	num := rx*rx*ry*ry - rx*rx*y1p*y1p - ry*ry*x1p*x1p
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	coef := 0.0
	if den > 0 && num > 0 {
		coef = math.Sqrt(num / den)
	}
	if large == sweep {
		coef = -coef
	}
	cxp := coef * rx * y1p / ry
	cyp := -coef * ry * x1p / rx
	cx := cos*cxp - sin*cyp + (x1+x2)/2
	cy := sin*cxp + cos*cyp + (y1+y2)/2
	angle := func(ux, uy, vx, vy float64) float64 {
		return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	}
	t1 := angle(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	dt := angle((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	n := min(max(int(math.Abs(dt)*math.Max(rx, ry)/4), 4), 96)
	out := make([][2]float64, 0, n)
	for k := 1; k <= n; k++ {
		t := t1 + dt*float64(k)/float64(n)
		ex, ey := rx*math.Cos(t), ry*math.Sin(t)
		out = append(out, [2]float64{cos*ex - sin*ey + cx, sin*ex + cos*ey + cy})
	}
	out[len(out)-1] = [2]float64{x2, y2}
	return out
}
