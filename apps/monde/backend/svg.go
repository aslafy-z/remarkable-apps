package main

import (
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"
)

// Scene coordinates: every scene is drawn in a 1000 x 1000 box. The model
// is asked for viewBox="0 0 1000 1000"; another viewBox is scaled into it.
const sceneSize = 1000

// Prim is one drawable item of a scene: a polyline in scene coordinates.
// Curves, circles and arcs are flattened by the parser, so the frontend
// only draws straight segments.
type Prim struct {
	// Points, x0 y0 x1 y1 ..., rounded to whole scene units.
	P []int `json:"p"`
	// Stroke width in scene units, 0 for no stroke.
	W float64 `json:"w"`
	// Fill gray level 0 (black) to 255 (white), -1 for no fill.
	F int `json:"f"`
	// Stroke gray level, 0 is black.
	S int `json:"s"`
	// Closed path.
	Z bool `json:"z,omitempty"`
	// Labelled group the item belongs to ("" when none).
	G string `json:"g,omitempty"`
}

// Group is a labelled <g> of the scene: an object the visitor can look at
// ("o-..." ids) or a piece of scenery with a description ("d-..." ids).
type Group struct {
	ID   string `json:"id"`
	Name string `json:"nom,omitempty"`
	Desc string `json:"desc,omitempty"`
	// Bounding box in scene units: x, y, width, height.
	Box [4]int `json:"box"`
}

// IsObject reports whether the group is an object one can look closer at.
func (g Group) IsObject() bool { return strings.HasPrefix(g.ID, "o-") }

type affine [6]float64 // a b c d e f, as in SVG matrix(a,b,c,d,e,f)

var identity = affine{1, 0, 0, 1, 0, 0}

func (m affine) mul(n affine) affine {
	return affine{
		m[0]*n[0] + m[2]*n[1],
		m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3],
		m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4],
		m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

func (m affine) apply(x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

// scale is the mean linear scale of the transform, used for stroke widths.
func (m affine) scale() float64 {
	return math.Sqrt(math.Abs(m[0]*m[3] - m[1]*m[2]))
}

// parseTransform reads an SVG transform list. Unknown parts are ignored.
func parseTransform(s string) affine {
	m := identity
	for {
		s = strings.TrimLeft(s, " ,\t\n")
		open := strings.IndexByte(s, '(')
		if open < 0 {
			return m
		}
		closing := strings.IndexByte(s[open:], ')')
		if closing < 0 {
			return m
		}
		name := strings.TrimSpace(s[:open])
		args := numbers(s[open+1 : open+closing])
		s = s[open+closing+1:]
		var t affine
		switch {
		case name == "translate" && len(args) >= 1:
			ty := 0.0
			if len(args) > 1 {
				ty = args[1]
			}
			t = affine{1, 0, 0, 1, args[0], ty}
		case name == "scale" && len(args) >= 1:
			sy := args[0]
			if len(args) > 1 {
				sy = args[1]
			}
			t = affine{args[0], 0, 0, sy, 0, 0}
		case name == "rotate" && len(args) >= 1:
			r := args[0] * math.Pi / 180
			c, sn := math.Cos(r), math.Sin(r)
			t = affine{c, sn, -sn, c, 0, 0}
			if len(args) >= 3 {
				cx, cy := args[1], args[2]
				t = affine{1, 0, 0, 1, cx, cy}.mul(t).mul(affine{1, 0, 0, 1, -cx, -cy})
			}
		case name == "matrix" && len(args) >= 6:
			t = affine{args[0], args[1], args[2], args[3], args[4], args[5]}
		case name == "skewX" && len(args) >= 1:
			t = affine{1, 0, math.Tan(args[0] * math.Pi / 180), 1, 0, 0}
		case name == "skewY" && len(args) >= 1:
			t = affine{1, math.Tan(args[0] * math.Pi / 180), 0, 1, 0, 0}
		default:
			continue
		}
		m = m.mul(t)
	}
}

// numbers splits a list of SVG numbers ("1.5-2e3,4 .5.5").
func numbers(s string) []float64 {
	var out []float64
	i := 0
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		j := scanNumber(s, i)
		if j == i {
			i++
			continue
		}
		if v, err := strconv.ParseFloat(s[i:j], 64); err == nil {
			out = append(out, v)
		}
		i = j
	}
	return out
}

// scanNumber returns the end of the number starting at i, or i.
func scanNumber(s string, i int) int {
	j := i
	if j < len(s) && (s[j] == '+' || s[j] == '-') {
		j++
	}
	digits, dot := 0, false
	for j < len(s) {
		c := s[j]
		if c >= '0' && c <= '9' {
			digits++
		} else if c == '.' && !dot {
			dot = true
		} else {
			break
		}
		j++
	}
	if digits == 0 {
		return i
	}
	if j < len(s) && (s[j] == 'e' || s[j] == 'E') {
		k := j + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if k < len(s) && s[k] >= '0' && s[k] <= '9' {
			for k < len(s) && s[k] >= '0' && s[k] <= '9' {
				k++
			}
			j = k
		}
	}
	return j
}

// style is the paint state inherited down the element tree.
type style struct {
	stroke      int // gray, -1 none
	fill        int // gray, -1 none
	fillSet     bool
	strokeWidth float64
}

// gray maps an SVG paint to a gray level: -1 for none, 0 black, 255 white.
// Colours are reduced to their luminance; the model is asked for black
// only, so anything else is a rare fallback.
func gray(v string) (int, bool) {
	v = strings.TrimSpace(strings.ToLower(v))
	switch v {
	case "":
		return 0, false
	case "none", "transparent":
		return -1, true
	case "black", "currentcolor":
		return 0, true
	case "white":
		return 255, true
	case "gray", "grey":
		return 128, true
	case "lightgray", "lightgrey":
		return 211, true
	case "darkgray", "darkgrey":
		return 169, true
	}
	if strings.HasPrefix(v, "#") {
		h := v[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) == 6 {
			if n, err := strconv.ParseUint(h, 16, 32); err == nil {
				r, g, b := float64(n>>16&255), float64(n>>8&255), float64(n&255)
				return int(0.299*r + 0.587*g + 0.114*b + 0.5), true
			}
		}
	}
	if strings.HasPrefix(v, "rgb(") {
		a := numbers(strings.TrimSuffix(v[4:], ")"))
		if len(a) == 3 {
			return int(0.299*a[0] + 0.587*a[1] + 0.114*a[2] + 0.5), true
		}
	}
	return 0, true
}

// attrs flattens an element's attributes, with the "style" property list
// merged in (style wins, as in SVG).
func attrs(e xml.StartElement) map[string]string {
	m := make(map[string]string, len(e.Attr))
	for _, a := range e.Attr {
		m[a.Name.Local] = a.Value
	}
	if st, ok := m["style"]; ok {
		for decl := range strings.SplitSeq(st, ";") {
			k, v, ok := strings.Cut(decl, ":")
			if ok {
				m[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	return m
}

func (s style) with(a map[string]string) style {
	if g, ok := gray(a["stroke"]); ok {
		s.stroke = g
	}
	if g, ok := gray(a["fill"]); ok {
		s.fill, s.fillSet = g, true
	}
	if w := numbers(a["stroke-width"]); len(w) > 0 {
		s.strokeWidth = w[0]
	}
	return s
}

type frame struct {
	m     affine
	st    style
	group string // innermost labelled group id
}

// SceneParser reads SVG from a stream and reports each drawable item as
// soon as its tag is complete, so the scene can be drawn while the model
// is still writing it.
type SceneParser struct {
	OnPrim  func(Prim)
	OnGroup func(Group)
	// Title read from the data-titre attribute of the root <svg>.
	Title string

	stack  []frame
	groups map[string]*Group
	order  []string
	done   map[string]bool
	// Elements whose subtree is skipped (<defs>, <text>, ...).
	skip int
}

// Groups returns the labelled groups in document order, with their boxes.
func (p *SceneParser) Groups() []Group {
	out := make([]Group, 0, len(p.order))
	for _, id := range p.order {
		g := p.groups[id]
		if g.Box[2] > 0 || g.Box[3] > 0 {
			out = append(out, *g)
		}
	}
	return out
}

// Parse consumes r until EOF or until </svg>. Malformed XML ends the parse
// without error: whatever was drawn so far is kept.
func (p *SceneParser) Parse(r io.Reader) error {
	p.groups = map[string]*Group{}
	p.done = map[string]bool{}
	p.stack = []frame{{m: identity, st: style{stroke: -1, fill: 0, strokeWidth: 1}}}
	d := xml.NewDecoder(r)
	d.Strict = false
	d.AutoClose = xml.HTMLAutoClose
	d.Entity = xml.HTMLEntity
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return nil
		}
		switch t := tok.(type) {
		case xml.StartElement:
			p.start(t)
		case xml.EndElement:
			if p.end(t) {
				return nil
			}
		}
	}
}

func (p *SceneParser) top() frame { return p.stack[len(p.stack)-1] }

func (p *SceneParser) start(e xml.StartElement) {
	name := e.Name.Local
	if p.skip > 0 {
		p.skip++
		return
	}
	switch name {
	case "defs", "text", "title", "desc", "style", "script", "clipPath", "mask", "pattern", "symbol", "marker", "metadata":
		p.skip = 1
		return
	}
	a := attrs(e)
	f := p.top()
	f.st = f.st.with(a)
	if t, ok := a["transform"]; ok {
		f.m = f.m.mul(parseTransform(t))
	}
	switch name {
	case "svg":
		if len(p.stack) == 1 {
			p.Title = strings.TrimSpace(a["data-titre"])
			if vb := numbers(a["viewBox"]); len(vb) == 4 && vb[2] > 0 && vb[3] > 0 {
				s := math.Min(sceneSize/vb[2], sceneSize/vb[3])
				f.m = affine{s, 0, 0, s, -vb[0] * s, -vb[1] * s}
			}
		}
		p.stack = append(p.stack, f)
		return
	case "g", "a":
		if id := cleanID(a["id"]); labelled(id) && len(id) > 2 {
			if _, seen := p.groups[id]; !seen {
				p.groups[id] = &Group{ID: id, Box: [4]int{0, 0, 0, 0}}
				p.order = append(p.order, id)
			}
			g := p.groups[id]
			if v := strings.TrimSpace(a["data-nom"]); v != "" {
				g.Name = v
			}
			if v := strings.TrimSpace(a["data-desc"]); v != "" {
				g.Desc = v
			}
			f.group = id
		}
		p.stack = append(p.stack, f)
		return
	}
	// A shape. Self-closing tags arrive as start + end: push a frame so the
	// end pops it like any element.
	p.stack = append(p.stack, f)
	id := cleanID(a["id"])
	if labelled(id) && len(id) > 2 && f.group == "" {
		// A lone labelled shape acts as its own group.
		if _, seen := p.groups[id]; !seen {
			p.groups[id] = &Group{ID: id, Name: strings.TrimSpace(a["data-nom"]), Desc: strings.TrimSpace(a["data-desc"])}
			p.order = append(p.order, id)
		}
		f.group = id
	}
	for _, pts := range shapePoints(name, a) {
		p.emit(f, pts.pts, pts.closed)
	}
}

func (p *SceneParser) end(e xml.EndElement) bool {
	if p.skip > 0 {
		p.skip--
		return false
	}
	if len(p.stack) > 1 {
		p.stack = p.stack[:len(p.stack)-1]
	}
	if e.Name.Local == "svg" && len(p.stack) == 1 {
		return true
	}
	if e.Name.Local == "g" || e.Name.Local == "a" {
		// Report a group once its last child is in.
		for _, id := range p.order {
			if g := p.groups[id]; p.OnGroup != nil && !p.done[id] && !p.inOpenGroup(id) && g.Box != [4]int{} {
				p.done[id] = true
				p.OnGroup(*g)
			}
		}
	}
	return false
}

func (p *SceneParser) inOpenGroup(id string) bool {
	for _, f := range p.stack {
		if f.group == id {
			return true
		}
	}
	return false
}

// labelled reports whether an id names an object or a piece of scenery.
func labelled(id string) bool {
	return strings.HasPrefix(id, "o-") || strings.HasPrefix(id, "d-")
}

var accents = strings.NewReplacer("à", "a", "â", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ç", "c", "œ", "oe", "æ", "ae", "_", "-", " ", "-")

// cleanID turns a model's group id into a safe file-name part: lowercase
// ascii letters, digits and hyphens, at most 40 characters.
func cleanID(id string) string {
	id = accents.Replace(strings.ToLower(strings.TrimSpace(id)))
	var b strings.Builder
	for _, c := range id {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' {
			b.WriteRune(c)
		}
	}
	out := b.String()
	if len(out) > 40 {
		out = out[:40]
	}
	return strings.TrimRight(out, "-")
}

func (p *SceneParser) emit(f frame, pts []float64, closed bool) {
	if len(pts) < 4 {
		return
	}
	stroke := f.st.stroke
	fill := f.st.fill
	// SVG fills black by default. The model is told to write fill="none"
	// but sometimes forgets it on stroked shapes, which would paint large
	// black areas: a stroked shape without any fill attribute is not
	// filled. A shape with neither attribute keeps the black default.
	if !f.st.fillSet && stroke >= 0 {
		fill = -1
	}
	if !closed {
		fill = -1
	}
	if stroke < 0 && fill < 0 {
		return
	}
	// White fills only hide what is behind them; the page is white and
	// hiding is not drawn, so they are dropped unless stroked.
	if fill >= 250 {
		fill = -1
		if stroke < 0 {
			return
		}
	}
	out := make([]int, 0, len(pts))
	var minX, minY, maxX, maxY float64 = math.MaxFloat64, math.MaxFloat64, -math.MaxFloat64, -math.MaxFloat64
	lastX, lastY := math.NaN(), math.NaN()
	for i := 0; i+1 < len(pts); i += 2 {
		x, y := f.m.apply(pts[i], pts[i+1])
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			continue
		}
		// Keep drawings near the page: far points would make huge canvases.
		x, y = math.Max(-100, math.Min(1100, x)), math.Max(-100, math.Min(1100, y))
		ix, iy := math.Round(x), math.Round(y)
		if ix == lastX && iy == lastY {
			continue
		}
		lastX, lastY = ix, iy
		out = append(out, int(ix), int(iy))
		minX, minY = math.Min(minX, x), math.Min(minY, y)
		maxX, maxY = math.Max(maxX, x), math.Max(maxY, y)
	}
	if len(out) < 4 && !(len(out) == 2 && fill >= 0) {
		if len(out) == 2 {
			// A dot: keep it as a zero-length segment.
			out = append(out, out[0], out[1])
		} else {
			return
		}
	}
	w := 0.0
	if stroke >= 0 {
		w = math.Round(f.st.strokeWidth*f.m.scale()*10) / 10
		if w <= 0 || math.IsNaN(w) {
			w = 1
		}
		w = math.Min(w, 40)
	}
	prim := Prim{P: out, W: w, F: fill, S: max(stroke, 0), Z: closed, G: f.group}
	if f.group != "" {
		g := p.groups[f.group]
		grow(&g.Box, minX, minY, maxX, maxY)
	}
	if p.OnPrim != nil {
		p.OnPrim(prim)
	}
}

func grow(b *[4]int, minX, minY, maxX, maxY float64) {
	x0, y0 := int(math.Floor(minX)), int(math.Floor(minY))
	x1, y1 := int(math.Ceil(maxX)), int(math.Ceil(maxY))
	if b[2] == 0 && b[3] == 0 && b[0] == 0 && b[1] == 0 {
		*b = [4]int{x0, y0, x1 - x0, y1 - y0}
		return
	}
	bx1, by1 := b[0]+b[2], b[1]+b[3]
	nx0, ny0 := min(b[0], x0), min(b[1], y0)
	*b = [4]int{nx0, ny0, max(bx1, x1) - nx0, max(by1, y1) - ny0}
}

type subpath struct {
	pts    []float64
	closed bool
}

// shapePoints flattens one basic shape into polylines in user units.
func shapePoints(name string, a map[string]string) []subpath {
	num := func(k string) float64 {
		v := numbers(a[k])
		if len(v) == 0 {
			return 0
		}
		return v[0]
	}
	switch name {
	case "line":
		return []subpath{{pts: []float64{num("x1"), num("y1"), num("x2"), num("y2")}}}
	case "polyline", "polygon":
		v := numbers(a["points"])
		if len(v)%2 == 1 {
			v = v[:len(v)-1]
		}
		return []subpath{{pts: v, closed: name == "polygon"}}
	case "rect":
		x, y, w, h := num("x"), num("y"), num("width"), num("height")
		if w <= 0 || h <= 0 {
			return nil
		}
		return []subpath{{pts: []float64{x, y, x + w, y, x + w, y + h, x, y + h}, closed: true}}
	case "circle":
		r := num("r")
		return []subpath{{pts: ellipse(num("cx"), num("cy"), r, r), closed: true}}
	case "ellipse":
		return []subpath{{pts: ellipse(num("cx"), num("cy"), num("rx"), num("ry")), closed: true}}
	case "path":
		return parsePath(a["d"])
	}
	return nil
}

func ellipse(cx, cy, rx, ry float64) []float64 {
	if rx <= 0 || ry <= 0 {
		return nil
	}
	n := segmentsFor(math.Max(rx, ry) * 2 * math.Pi)
	out := make([]float64, 0, 2*n)
	for i := range n {
		t := 2 * math.Pi * float64(i) / float64(n)
		out = append(out, cx+rx*math.Cos(t), cy+ry*math.Sin(t))
	}
	return out
}

// segmentsFor picks how many straight pieces approximate a curve of the
// given length (in user units): about one every 8 units, 4 to 48.
func segmentsFor(length float64) int {
	n := int(length / 8)
	return max(4, min(48, n))
}

// parsePath flattens SVG path data into polylines.
func parsePath(d string) []subpath {
	var out []subpath
	var cur []float64
	var x, y, sx, sy float64
	var lastCtrlX, lastCtrlY float64
	var lastCmd byte
	flush := func(closed bool) {
		if len(cur) >= 4 {
			out = append(out, subpath{pts: cur, closed: closed})
		}
		cur = nil
	}
	i := 0
	var cmd byte
	readN := func(n int) ([]float64, bool) {
		vals := make([]float64, 0, n)
		for len(vals) < n {
			for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\n' || d[i] == '\t' || d[i] == '\r') {
				i++
			}
			// Arc flags may be written without separators ("a5 5 0 016 6").
			if (cmd == 'a' || cmd == 'A') && (len(vals) == 3 || len(vals) == 4) && i < len(d) && (d[i] == '0' || d[i] == '1') {
				vals = append(vals, float64(d[i]-'0'))
				i++
				continue
			}
			j := scanNumber(d, i)
			if j == i {
				return nil, false
			}
			v, err := strconv.ParseFloat(d[i:j], 64)
			if err != nil {
				return nil, false
			}
			vals = append(vals, v)
			i = j
		}
		return vals, true
	}
	for i < len(d) {
		c := d[i]
		if c == ' ' || c == ',' || c == '\n' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			cmd = c
			i++
			if cmd == 'z' || cmd == 'Z' {
				if len(cur) >= 2 {
					flush(true)
				}
				x, y = sx, sy
				lastCmd = 'z'
				continue
			}
		} else if cmd == 0 {
			i++
			continue
		}
		rel := cmd >= 'a'
		ox, oy := 0.0, 0.0
		if rel {
			ox, oy = x, y
		}
		switch cmd | 0x20 {
		case 'm':
			v, ok := readN(2)
			if !ok {
				return finish(out, cur)
			}
			flush(false)
			x, y = ox+v[0], oy+v[1]
			sx, sy = x, y
			cur = []float64{x, y}
			// Further pairs after a moveto are linetos.
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'l':
			v, ok := readN(2)
			if !ok {
				return finish(out, cur)
			}
			x, y = ox+v[0], oy+v[1]
			cur = appendStart(cur, sx, sy, &x, &y)
		case 'h':
			v, ok := readN(1)
			if !ok {
				return finish(out, cur)
			}
			x = ox + v[0]
			cur = appendStart(cur, sx, sy, &x, &y)
		case 'v':
			v, ok := readN(1)
			if !ok {
				return finish(out, cur)
			}
			if rel {
				y = y + v[0]
			} else {
				y = v[0]
			}
			cur = appendStart(cur, sx, sy, &x, &y)
		case 'c', 's':
			n := 6
			if cmd|0x20 == 's' {
				n = 4
			}
			v, ok := readN(n)
			if !ok {
				return finish(out, cur)
			}
			var x1, y1 float64
			if n == 4 {
				x1, y1 = x, y
				if lastCmd == 'c' || lastCmd == 's' {
					x1, y1 = 2*x-lastCtrlX, 2*y-lastCtrlY
				}
				v = append([]float64{x1 - ox, y1 - oy}, v...)
			}
			x1, y1 = ox+v[0], oy+v[1]
			x2, y2 := ox+v[2], oy+v[3]
			ex, ey := ox+v[4], oy+v[5]
			if len(cur) == 0 {
				cur = []float64{x, y}
			}
			n2 := segmentsFor(math.Hypot(x1-x, y1-y) + math.Hypot(x2-x1, y2-y1) + math.Hypot(ex-x2, ey-y2))
			for k := 1; k <= n2; k++ {
				t := float64(k) / float64(n2)
				u := 1 - t
				px := u*u*u*x + 3*u*u*t*x1 + 3*u*t*t*x2 + t*t*t*ex
				py := u*u*u*y + 3*u*u*t*y1 + 3*u*t*t*y2 + t*t*t*ey
				cur = append(cur, px, py)
			}
			lastCtrlX, lastCtrlY = x2, y2
			x, y = ex, ey
			lastCmd = cmd | 0x20
			continue
		case 'q', 't':
			var x1, y1, ex, ey float64
			if cmd|0x20 == 'q' {
				v, ok := readN(4)
				if !ok {
					return finish(out, cur)
				}
				x1, y1, ex, ey = ox+v[0], oy+v[1], ox+v[2], oy+v[3]
			} else {
				v, ok := readN(2)
				if !ok {
					return finish(out, cur)
				}
				x1, y1 = x, y
				if lastCmd == 'q' || lastCmd == 't' {
					x1, y1 = 2*x-lastCtrlX, 2*y-lastCtrlY
				}
				ex, ey = ox+v[0], oy+v[1]
			}
			if len(cur) == 0 {
				cur = []float64{x, y}
			}
			n2 := segmentsFor(math.Hypot(x1-x, y1-y) + math.Hypot(ex-x1, ey-y1))
			for k := 1; k <= n2; k++ {
				t := float64(k) / float64(n2)
				u := 1 - t
				cur = append(cur, u*u*x+2*u*t*x1+t*t*ex, u*u*y+2*u*t*y1+t*t*ey)
			}
			lastCtrlX, lastCtrlY = x1, y1
			x, y = ex, ey
			lastCmd = cmd | 0x20
			continue
		case 'a':
			v, ok := readN(7)
			if !ok {
				return finish(out, cur)
			}
			ex, ey := ox+v[5], oy+v[6]
			if len(cur) == 0 {
				cur = []float64{x, y}
			}
			cur = append(cur, arcPoints(x, y, v[0], v[1], v[2], v[3] != 0, v[4] != 0, ex, ey)...)
			x, y = ex, ey
		default:
			// Unknown command: stop here, keep what was read.
			return finish(out, cur)
		}
		lastCmd = cmd | 0x20
	}
	return finish(out, cur)
}

func appendStart(cur []float64, sx, sy float64, x, y *float64) []float64 {
	if len(cur) == 0 {
		cur = []float64{sx, sy}
	}
	return append(cur, *x, *y)
}

func finish(out []subpath, cur []float64) []subpath {
	if len(cur) >= 4 {
		out = append(out, subpath{pts: cur})
	}
	return out
}

// arcPoints flattens an SVG elliptical arc (endpoint parameterisation),
// excluding the start point.
func arcPoints(x1, y1, rx, ry, phiDeg float64, large, sweep bool, x2, y2 float64) []float64 {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 || (x1 == x2 && y1 == y2) {
		return []float64{x2, y2}
	}
	phi := phiDeg * math.Pi / 180
	cp, sp := math.Cos(phi), math.Sin(phi)
	dx, dy := (x1-x2)/2, (y1-y2)/2
	x1p := cp*dx + sp*dy
	y1p := -sp*dx + cp*dy
	lam := x1p*x1p/(rx*rx) + y1p*y1p/(ry*ry)
	if lam > 1 {
		s := math.Sqrt(lam)
		rx, ry = rx*s, ry*s
	}
	num := rx*rx*ry*ry - rx*rx*y1p*y1p - ry*ry*x1p*x1p
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	co := 0.0
	if den != 0 && num > 0 {
		co = math.Sqrt(num / den)
	}
	if large == sweep {
		co = -co
	}
	cxp := co * rx * y1p / ry
	cyp := -co * ry * x1p / rx
	cx := cp*cxp - sp*cyp + (x1+x2)/2
	cy := sp*cxp + cp*cyp + (y1+y2)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	t1 := ang(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	dt := ang((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	n := segmentsFor(math.Abs(dt) * math.Max(rx, ry))
	out := make([]float64, 0, 2*n)
	for k := 1; k <= n; k++ {
		t := t1 + dt*float64(k)/float64(n)
		ex, ey := rx*math.Cos(t), ry*math.Sin(t)
		out = append(out, cp*ex-sp*ey+cx, sp*ex+cp*ey+cy)
	}
	out[len(out)-2], out[len(out)-1] = x2, y2
	return out
}
