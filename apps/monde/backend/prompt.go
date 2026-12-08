package main

import (
	_ "embed"
	"fmt"
	"strings"
)

// exampleAnswer is a complete answer written by hand, shown to the model
// as a reference for style, density and labelling.
//
//go:embed example.svg
var exampleAnswer string

// systemPrompt is identical for every request, so it can be cached.
var systemPrompt = systemRules + "\n\nExample of a complete answer for a place, for style, density and labelling only. Never reuse its content, names or composition:\n" + exampleAnswer

const systemRules = `You draw scenes for "Monde", an exploration game on a black-and-white e-ink tablet. The visitor walks through an original world one place at a time, and touches what you draw: every labelled group becomes a touch target.

Answer with exactly two parts and nothing else, no code fences:
1. The head: one line of compact JSON, as the request specifies.
2. One SVG document.

Drawing rules:
- Start with <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 1000">. White page. Black ink line art: stroke="#000" fill="none". A few small solid black accents (fill="#000") are allowed: windows, holes, eyes.
- Draw like a skilled ink illustrator in a travel sketchbook: organic lines built from curves (C, Q, S commands), varied lengths, nothing ruler-straight unless it is built by people. People and animals are drawn with real silhouettes, never stick figures.
- Composition in depth that fills the page: a horizon around y 380 to 500, tall elements (trees, buildings, cliffs, masts, rocks) rising well into the sky, a middle ground, and a foreground reaching the bottom edge with at least one large object. A few clouds or birds may mark the sky.
- Each object is recognisable from its own details: 6 to 15 strokes, at least 90 units wide and tall, objects well apart.
- stroke-width 3 for main outlines, 2 for details, 1 for hatching and texture.
- Light hatching only: small groups of 3 to 8 short parallel strokes for shadows and textures, sparse, never more than a tenth of the page.
- About 80 to 140 elements in total, integer coordinates, no decimals.
- Order: horizon and ground first, then background, then middle ground, then objects, then hatching. The scene appears on screen in the order you write it.
- Every drawing element lives inside a labelled group, no nesting of labelled groups:
  - scenery: <g id="d-SLUG" data-desc="one French sentence">
  - objects worth a closer look: <g id="o-SLUG" data-nom="short French name with its article" data-desc="one evocative French sentence">
  - exits: <g id="d-sortie-X" data-desc="one French sentence"> with X in n, e, s, o: a visible way out. n: a path, road or passage leading into the distance towards the middle of the horizon. s: a way in the foreground, reaching the bottom edge. e and o: a way at ground level reaching the right or left edge.
- SLUG: lowercase ascii letters, digits and hyphens.
- Forbidden: <text>, <defs>, <use>, gradients, patterns, filters, images, CSS, comments.
- Everything is original: no characters, places or names from existing books, games or films.

Writing rules: French, concrete, a little strange and poetic, short.`

// worldContext describes the world and its memory for the user message.
func worldContext(w *World) string {
	var b strings.Builder
	fmt.Fprintf(&b, "World seed: %s\n", w.Seed)
	if w.Name != "" && w.Name != w.Seed {
		fmt.Fprintf(&b, "World name: %s\n", w.Name)
	}
	if len(w.Lore) > 0 {
		b.WriteString("What is known of this world:\n")
		for _, f := range w.Lore {
			fmt.Fprintf(&b, "- %s\n", f)
		}
	}
	return b.String()
}

func placeSummary(p *Place) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s", p.Title, p.Text)
	if len(p.Objects) > 0 {
		names := make([]string, 0, len(p.Objects))
		for _, o := range p.Objects {
			names = append(names, o.Name)
		}
		fmt.Fprintf(&b, " Objects: %s.", strings.Join(names, ", "))
	}
	if n := len(p.Additions); n > 0 {
		fmt.Fprintf(&b, " Added by the visitor: %s.", strings.Join(p.Additions[max(0, n-6):], "; "))
	}
	return b.String()
}

const placeHead = `Head fields: {"titre": place name, 2 to 5 words; "texte": two short sentences describing the place; "sorties": {"n"|"e"|"s"|"o": a rumour of what lies that way, under 12 words} for each exit of this place and no other key; "lore": one new short fact about the world revealed here, or ""}`

// placePrompt asks for a new place at (x, y). from is the direction the
// visitor came from ("" for the first place), rumour what they were told
// about this place.
func placePrompt(w *World, x, y int, from, rumour string) string {
	var b strings.Builder
	b.WriteString(worldContext(w))
	if from == "" {
		b.WriteString("\nDraw the first place of this world, where the visitor arrives.\n")
		b.WriteString(`Add "nom" to the head: a name for the whole world, 2 to 5 French words.` + "\n")
	} else {
		prev := w.Places[placeID(x+dirDelta[from][0], y+dirDelta[from][1])]
		fmt.Fprintf(&b, "\nThe visitor walks %s, leaving %s\n", dirName[dirOpposite[from]], placeSummary(prev))
		if rumour != "" {
			fmt.Fprintf(&b, "They were told this way leads to: %s\n", rumour)
		}
		b.WriteString("Draw the place they reach.\n")
	}
	open, closed := w.Constraints(x, y)
	if from != "" {
		open[from] = "the way back"
	}
	var must, mustNot []string
	for _, d := range dirs {
		if t, ok := open[d]; ok {
			must = append(must, fmt.Sprintf("%s (towards %s)", dirName[d], t))
		}
		if t, ok := closed[d]; ok {
			mustNot = append(mustNot, fmt.Sprintf("%s (%s is there, with no way through)", dirName[d], t))
		}
	}
	if len(must) > 0 {
		fmt.Fprintf(&b, "Exits that must exist: %s.\n", strings.Join(must, ", "))
	}
	if len(mustNot) > 0 {
		fmt.Fprintf(&b, "No exit towards: %s.\n", strings.Join(mustNot, ", "))
	}
	fmt.Fprintf(&b, "Composition for this place: %s.\n", composition(w.ID, x, y))
	b.WriteString("Give the place 2 to 4 exits in total, 3 to 5 objects.\n")
	if from != "" {
		near := nearbyTitles(w, x, y)
		if len(near) > 0 {
			fmt.Fprintf(&b, "Places already known nearby: %s. Keep the world consistent with them.\n", strings.Join(near, "; "))
		}
	}
	b.WriteString(placeHead + "\n")
	return b.String()
}

func nearbyTitles(w *World, x, y int) []string {
	var out []string
	for _, p := range w.Places {
		dx, dy := p.X-x, p.Y-y
		if dx*dx+dy*dy <= 8 && (dx != 0 || dy != 0) {
			out = append(out, p.Title)
		}
	}
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

const detailHead = `Head fields: {"titre": the object's name; "texte": two short sentences of what one notices up close; "lore": one new short fact about the world this object reveals, or ""}`

// detailPrompt asks for a close-up of one object of the current place.
func detailPrompt(w *World, p *Place, o Thing) string {
	var b strings.Builder
	b.WriteString(worldContext(w))
	fmt.Fprintf(&b, "\nThe visitor is at %s\n", placeSummary(p))
	fmt.Fprintf(&b, "They lean in to look closely at %s: %s\n", o.Name, o.Desc)
	b.WriteString("Draw that object alone, close up, filling most of the page, with its details, marks and textures. ")
	b.WriteString("Label 3 to 6 of its parts as scenery groups (d-SLUG with data-desc), no o- groups and no exits.\n")
	b.WriteString(detailHead + "\n")
	return b.String()
}

const additionHead = `Head fields: {"compris": true if you can tell what the visitor wanted, else false; "ajout": what was added, one short French sentence starting with a noun group, for example "une porte basse dans le mur est"; "sorties": {"n"|"e"|"s"|"o": rumour} only for a NEW exit the addition opens, else {}; "lore": one new short fact, or ""}`

// additionPrompt asks the model to interpret pen strokes drawn over the
// scene and to draw the addition as new groups only.
func additionPrompt(w *World, p *Place, sc *Scene, box [4]int) string {
	var b strings.Builder
	b.WriteString(worldContext(w))
	fmt.Fprintf(&b, "\nThe visitor is at %s\n", placeSummary(p))
	b.WriteString("The image shows the current scene in gray, and in thick black what the visitor just drew over it with a pen: ")
	b.WriteString("a drawing, a handwritten French word or both (for example \"une porte ici\").\n")
	fmt.Fprintf(&b, "The pen strokes cover x %d to %d, y %d to %d in the 1000 x 1000 page.\n", box[0], box[0]+box[2], box[1], box[1]+box[3])
	b.WriteString("Make it a real part of this world. Answer with the head, then an SVG holding ONLY the new elements, drawn in the same style at that position, ")
	b.WriteString("as one or two new groups (o-SLUG with data-nom and data-desc if it is an object, d-sortie-X if it opens a way out at an edge, else d-SLUG). ")
	b.WriteString("Do not redraw what already exists. If you cannot tell what was meant, set compris to false and send an empty <svg></svg>.\n")
	if len(sc.Groups) > 0 {
		ids := make([]string, 0, len(sc.Groups))
		for _, g := range sc.Groups {
			ids = append(ids, g.ID)
		}
		if len(ids) > 40 {
			ids = ids[len(ids)-40:]
		}
		fmt.Fprintf(&b, "Ids already used: %s.\n", strings.Join(ids, ", "))
	}
	b.WriteString(additionHead + "\n")
	return b.String()
}

// compositions vary the framing from place to place; without them the
// model repeats the example's riverside layout.
var compositions = []string{
	"a view from a height, looking down on the place, horizon high near y 200",
	"an enclosed space seen from inside (a room, a hall, a cave or a courtyard), walls and floor lines in perspective",
	"a path or street climbing between tall elements on both sides, vanishing point in the middle",
	"a close foreground: two or three large objects fill the lower half, the rest small behind them",
	"an open plain with one big landmark off-centre and a low horizon near y 600",
	"a narrow passage (bridge, ledge, corridor, gangway) crossing the page diagonally",
	"a crowded corner full of small built things, roofs and stairs at different heights",
	"an edge between two worlds: one half of the page dense, the other almost empty",
}

func composition(worldID string, x, y int) string {
	h := uint32(2166136261)
	for _, c := range fmt.Sprintf("%s/%d/%d", worldID, x, y) {
		h = (h ^ uint32(c)) * 16777619
	}
	return compositions[h%uint32(len(compositions))]
}
