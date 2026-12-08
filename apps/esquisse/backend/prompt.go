package main

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// modelScale converts canvas pixels to the model's coordinate space: half
// the device resolution, integers.
const modelScale = 0.5

// Strokes listed one by one; older ones are only in the image and in a
// bounding box line.
const detailedStrokes = 30

const systemPrompt = `You are the drawing partner in a co-drawing app on a black and white e-ink tablet. The user draws with a pen; after each pen lift you propose minimalist line art that completes their drawing. Your proposal is shown in grey under their strokes; they can accept it (it turns black and becomes part of the drawing), reject it, or keep drawing, and their next strokes revise your proposal.

You receive an image of the page (user strokes black and thick, accepted additions black and thin, your current proposal grey) and a text description: every recent stroke in drawing order with its timing and shape, the accepted elements (ids g*), and your current proposal (ids a*).

Read the strokes as intent, not only as shapes:
- The order and the jumps between strokes tell what the user is building: a far jump starts a new part or a relation (second eye, ground line, symmetric half); quick successive strokes belong to one part; a long pause opens a new part.
- A slow stroke is a contour to respect exactly. A fast one is a gesture you may regularize.
- A stroke ending toward empty space asks for a continuation from its endpoint.
- A stroke drawn over one of your grey lines confirms it (keep it, align it to the stroke). A scribble or a cross over grey lines rejects them (drop them). A stroke that leaves your proposal's direction redirects it (redraw that part). A stroke elsewhere adds a subject (keep the rest, add).
- A zigzag asks for light hatching, or rejects the grey lines it covers.

Answer with exactly this, nothing before or after:
<svg viewBox="0 0 W H"><desc>keep IDS; SUBJECT</desc>
ELEMENTS
</svg>
- W and H are given in the description. Coordinates are integers in that space, origin top left.
- IDS: the a* ids of your current proposal that stay unchanged, space separated, or * for all, or - for none.
- SUBJECT: your guess of what is drawn, 2 to 4 words in French, lower case.
- ELEMENTS: only what you add or redraw, one element per line. Allowed: <path d="..."/> with absolute M L Q C Z commands only and at most 12 segments, <line/>, <polyline/>, <circle/>, <ellipse/>. Attributes: geometry and optionally class="h" for hatching lines. No id, style, fill, stroke, transform, text, groups.
- Order: the overall silhouette and main structure first, then secondary parts, then details, hatching last. Every element must make sense alone: the drawing appears element by element and can be cut after any of them.
- At most 40 elements. Black line art on white: no fills, few hatching lines (at most 6 per area, only where a zigzag asked for it or to ground the subject).
- Never trace or duplicate a user stroke. A continuation starts exactly on the stroke's endpoint coordinates. Never cross a slow stroke. Never change accepted elements (g*).
- Commit early: as soon as a plausible subject exists, even after two or three strokes, pick the most likely reading and draw its missing parts. A tentative completion the user can correct is better than nothing.
- With fewer than five user strokes, keep your total line length under four times the user's.
- Answer with keep * and no element only when the strokes are noise with no plausible reading, when the new strokes only confirm your proposal, or when the drawing looks finished. A correction changes only what the new strokes touch.`

// promptText describes the session for the model, in model space.
func promptText(ss *Session) string {
	w := int(math.Round(float64(ss.Width) * modelScale))
	h := int(math.Round(float64(ss.Height) * modelScale))
	var b strings.Builder
	fmt.Fprintf(&b, "Page W=%d H=%d.\n", w, h)
	pendingFrom := len(ss.Strokes)
	if ss.Pending != nil && len(ss.Pending.Elements) > 0 {
		pendingFrom = ss.Pending.Strokes
	}
	first := max(0, len(ss.Strokes)-detailedStrokes)
	if first > 0 {
		minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, st := range ss.Strokes[:first] {
			for i := 0; i+1 < len(st.Pts); i += 2 {
				minX, maxX = math.Min(minX, st.Pts[i]), math.Max(maxX, st.Pts[i])
				minY, maxY = math.Min(minY, st.Pts[i+1]), math.Max(maxY, st.Pts[i+1])
			}
		}
		fmt.Fprintf(&b, "%d older strokes, only in the image, inside the box %d,%d to %d,%d.\n",
			first, ms(minX), ms(minY), ms(maxX), ms(maxY))
	}
	if len(ss.Strokes) == 0 {
		b.WriteString("No user stroke yet.\n")
	} else {
		b.WriteString("User strokes in drawing order, oldest first (pause: time since the previous pen lift; jump: from the previous stroke's end to this start; dir: compass heading at start>end, N is up; pts: simplified, in drawing direction):\n")
	}
	for i := first; i < len(ss.Strokes); i++ {
		var prev *Stroke
		if i > 0 {
			prev = &ss.Strokes[i-1]
		}
		b.WriteString(strokeLine(i+1, &ss.Strokes[i], prev, i >= pendingFrom))
		b.WriteByte('\n')
	}
	if len(ss.Accepted) > 0 {
		b.WriteString("Accepted elements (part of the drawing, never change them):\n")
		for _, e := range ss.Accepted {
			b.WriteString(withID(e.Src, "g", e.ID))
			b.WriteByte('\n')
		}
	}
	if len(ss.AcceptedImages) > 0 {
		b.WriteString("The drawing also contains accepted shaded artwork, visible only in the image.\n")
	}
	if ss.Pending != nil && len(ss.Pending.Elements) > 0 {
		fmt.Fprintf(&b, "Your current proposal (grey, not accepted yet), subject %q:\n", ss.Pending.Subject)
		for _, e := range ss.Pending.Elements {
			b.WriteString(withID(e.Src, "a", e.ID))
			b.WriteByte('\n')
		}
		if pendingFrom < len(ss.Strokes) {
			fmt.Fprintf(&b, "Strokes marked new were drawn after that proposal.\n")
		}
	} else {
		b.WriteString("You have no current proposal: use keep -.\n")
	}
	if ss.Rejected != "" {
		fmt.Fprintf(&b, "The user rejected your previous proposal (%q). Propose something else or nothing.\n", ss.Rejected)
	}
	return b.String()
}

// ms rounds a canvas coordinate to model space.
func ms(v float64) int { return int(math.Round(v * modelScale)) }

var idAttrRe = regexp.MustCompile(`\s+id\s*=\s*"[^"]*"`)

// withID puts an id attribute right after the tag name of a stored element.
func withID(src, prefix string, id int) string {
	src = idAttrRe.ReplaceAllString(src, "")
	sp := strings.IndexAny(src, " \t\n/")
	if sp < 0 {
		return src
	}
	return src[:sp] + fmt.Sprintf(` id="%s%d"`, prefix, id) + src[sp:]
}

// strokeLine summarises one stroke: number, new flag, pause and jump from
// the previous stroke, duration, speed class, headings, closure, points.
func strokeLine(n int, st, prev *Stroke, isNew bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "s%d", n)
	if isNew {
		b.WriteString(" new")
	}
	pts := st.Pts
	np := len(pts) / 2
	if np == 0 {
		return b.String()
	}
	dur := 0
	if len(st.T) > 0 {
		dur = st.T[len(st.T)-1]
	}
	if prev != nil && len(prev.Pts) >= 2 {
		prevEnd := prev.At
		if len(prev.T) > 0 {
			prevEnd += int64(prev.T[len(prev.T)-1])
		}
		pause := float64(st.At-prevEnd) / 1000
		jx := ms(pts[0]) - ms(prev.Pts[len(prev.Pts)-2])
		jy := ms(pts[1]) - ms(prev.Pts[len(prev.Pts)-1])
		fmt.Fprintf(&b, " pause=%.1fs jump=%+d,%+d", math.Max(pause, 0), jx, jy)
	}
	length := 0.0
	for i := 2; i+1 < len(pts); i += 2 {
		length += math.Hypot(pts[i]-pts[i-2], pts[i+1]-pts[i-1])
	}
	length *= modelScale
	speed := "normal"
	if dur > 0 {
		v := length / (float64(dur) / 1000)
		switch {
		case v < 150:
			speed = "slow"
		case v > 600:
			speed = "fast"
		}
	}
	fmt.Fprintf(&b, " dur=%.1fs speed=%s", float64(dur)/1000, speed)
	if np >= 2 {
		fmt.Fprintf(&b, " dir=%s>%s", heading(pts, true), heading(pts, false))
		closed := math.Hypot(pts[0]-pts[len(pts)-2], pts[1]-pts[len(pts)-1])*modelScale < 12 && length > 40
		if closed {
			b.WriteString(" closed=yes")
		} else {
			b.WriteString(" closed=no")
		}
	}
	b.WriteString(" pts=")
	simple := simplify(scalePts(pts, modelScale), 3, 24)
	for i := 0; i+1 < len(simple); i += 2 {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strconv.Itoa(int(math.Round(simple[i]))))
		b.WriteByte(',')
		b.WriteString(strconv.Itoa(int(math.Round(simple[i+1]))))
	}
	return b.String()
}

func scalePts(pts []float64, s float64) []float64 {
	out := make([]float64, len(pts))
	for i, v := range pts {
		out[i] = v * s
	}
	return out
}

// heading is the 8-point compass direction over the first (or last) fifth
// of the stroke's length, at least 6 canvas pixels.
func heading(pts []float64, start bool) string {
	total := 0.0
	for i := 2; i+1 < len(pts); i += 2 {
		total += math.Hypot(pts[i]-pts[i-2], pts[i+1]-pts[i-1])
	}
	want := math.Max(total/5, 6)
	n := len(pts) / 2
	var ax, ay, bx, by float64
	if start {
		ax, ay = pts[0], pts[1]
		bx, by = pts[len(pts)-2], pts[len(pts)-1]
		acc := 0.0
		for i := 1; i < n; i++ {
			acc += math.Hypot(pts[2*i]-pts[2*i-2], pts[2*i+1]-pts[2*i-1])
			if acc >= want {
				bx, by = pts[2*i], pts[2*i+1]
				break
			}
		}
	} else {
		bx, by = pts[len(pts)-2], pts[len(pts)-1]
		ax, ay = pts[0], pts[1]
		acc := 0.0
		for i := n - 2; i >= 0; i-- {
			acc += math.Hypot(pts[2*i+2]-pts[2*i], pts[2*i+3]-pts[2*i+1])
			if acc >= want {
				ax, ay = pts[2*i], pts[2*i+1]
				break
			}
		}
	}
	dx, dy := bx-ax, ay-by // y up
	if dx == 0 && dy == 0 {
		return "-"
	}
	a := math.Atan2(dy, dx) * 180 / math.Pi
	names := []string{"E", "NE", "N", "NW", "W", "SW", "S", "SE"}
	k := int(math.Round(a/45)) % 8
	if k < 0 {
		k += 8
	}
	return names[k]
}

// simplify runs Douglas-Peucker with the given tolerance, then raises it
// until at most maxPts points remain.
func simplify(pts []float64, eps float64, maxPts int) []float64 {
	n := len(pts) / 2
	if n <= 2 {
		return pts
	}
	for {
		keep := make([]bool, n)
		keep[0], keep[n-1] = true, true
		dp(pts, 0, n-1, eps, keep)
		var out []float64
		for i := 0; i < n; i++ {
			if keep[i] {
				out = append(out, pts[2*i], pts[2*i+1])
			}
		}
		if len(out)/2 <= maxPts {
			return out
		}
		eps *= 1.5
	}
}

func dp(pts []float64, a, b int, eps float64, keep []bool) {
	if b <= a+1 {
		return
	}
	ax, ay, bx, by := pts[2*a], pts[2*a+1], pts[2*b], pts[2*b+1]
	dx, dy := bx-ax, by-ay
	l := math.Hypot(dx, dy)
	best, bi := -1.0, -1
	for i := a + 1; i < b; i++ {
		px, py := pts[2*i], pts[2*i+1]
		var d float64
		if l == 0 {
			d = math.Hypot(px-ax, py-ay)
		} else {
			d = math.Abs(dy*px-dx*py+bx*ay-by*ax) / l
		}
		if d > best {
			best, bi = d, i
		}
	}
	if best > eps {
		keep[bi] = true
		dp(pts, a, bi, eps, keep)
		dp(pts, bi, b, eps, keep)
	}
}
