package main

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Block kinds understood by the frontend.
const (
	kindParagraph = "p"
	kindHeading   = "h"
	kindCode      = "pre"
	kindListItem  = "li"
	kindMeta      = "meta"
	// Header of a comment or a review; the blocks after it at a greater
	// depth are its body, which the frontend collapses on a tap.
	kindComment = "c"
	kindImage   = "img"
	// Diff: header of a changed file (collapsible like a comment), hunk
	// header, added, removed and unchanged lines.
	kindFile    = "file"
	kindHunk    = "hunk"
	kindAdded   = "add"
	kindRemoved = "del"
	kindContext = "ctx"
)

const (
	// Longer blocks are split so that a handful of them always fits in one
	// socket record.
	maxBlockBytes = 6000
	// Text budget of one document.
	maxDocBytes = 600 << 10
)

// block is one unit laid out by the frontend: a piece of plain text or the
// box of an image. Depth is the indentation level (quotes, nested lists,
// comment bodies).
type block struct {
	Kind  string `json:"k"`
	Depth int    `json:"d,omitempty"`
	// Text of the block; the alternative text for an image.
	Text string `json:"t"`
	// Comment and file headers: a short summary shown while collapsed.
	Note string `json:"n,omitempty"`
	// Image blocks: number of the image, from 1, and size of its box in
	// pixels.
	ID int `json:"i,omitempty"`
	W  int `json:"w,omitempty"`
	H  int `json:"h,omitempty"`
}

type blockWriter struct {
	blocks []block
	inline strings.Builder
	// A whitespace run was seen since the last character written to inline.
	pendingSpace bool
	depth        int
	listLevel    int
	tableLevel   int
	// Bullet or number waiting for the first text of a list item.
	itemPrefix string
	// Turns <img> elements into image blocks, with URLs resolved against
	// base.
	wantImages bool
	base       *url.URL
	images     []imageRef
	total      int
	truncated  bool
}

// newDocWriter collects the blocks of a document made of several HTML
// fragments (a body, then comments). Images get numbers from 1 across the
// whole document.
func newDocWriter(base *url.URL) *blockWriter {
	return &blockWriter{wantImages: true, base: base}
}

// fragment appends the blocks of an HTML fragment, indented by depth.
func (w *blockWriter) fragment(fragment string, depth int) {
	nodes, err := html.ParseFragment(strings.NewReader(fragment), &html.Node{
		Type:     html.ElementNode,
		Data:     "div",
		DataAtom: atom.Div,
	})
	w.depth = depth
	if err != nil {
		w.emit(kindParagraph, fragment)
		return
	}
	for _, n := range nodes {
		w.walk(n)
	}
	w.flush(kindParagraph)
}

// add appends a block of plain text, such as a comment header.
func (w *blockWriter) add(b block) {
	w.flush(kindParagraph)
	if w.truncated {
		return
	}
	w.total += len(b.Text)
	w.blocks = append(w.blocks, b)
}

// finish returns the blocks, with a note when the text was cut.
func (w *blockWriter) finish() []block {
	w.flush(kindParagraph)
	if w.truncated {
		w.blocks = append(w.blocks, block{Kind: kindMeta, Text: "[Text truncated]"})
	}
	return w.blocks
}

func (w *blockWriter) walk(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		w.writeText(n.Data)
		return
	case html.DocumentNode:
		w.walkChildren(n)
		return
	case html.ElementNode:
	default:
		return
	}

	switch n.DataAtom {
	case atom.Input:
		// Task list items.
		if attribute(n, "type") == "checkbox" {
			mark := "[ ] "
			if hasAttribute(n, "checked") {
				mark = "[x] "
			}
			w.writeText(mark)
		}
		return
	case atom.Img:
		if strings.Contains(attribute(n, "class"), "emoji") {
			w.writeText(attribute(n, "alt"))
			return
		}
		if w.wantImages {
			w.addImage(n)
		}
		return
	case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Head,
		atom.Svg, atom.Math, atom.Iframe, atom.Object, atom.Embed, atom.Canvas,
		atom.Video, atom.Audio, atom.Map,
		atom.Form, atom.Button, atom.Select, atom.Textarea:
		return
	case atom.Br:
		w.inline.WriteByte('\n')
		w.pendingSpace = false
		return
	case atom.Hr:
		w.flush(kindParagraph)
		return
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		w.flush(kindParagraph)
		w.walkChildren(n)
		w.flush(kindHeading)
		return
	case atom.Pre:
		w.flush(kindParagraph)
		w.emit(kindCode, strings.Trim(strings.ReplaceAll(textContent(n), "\t", "    "), "\n"))
		return
	case atom.Blockquote:
		w.flush(kindParagraph)
		w.depth++
		w.walkChildren(n)
		w.flush(kindParagraph)
		w.depth--
		return
	case atom.Ul, atom.Ol:
		w.walkList(n)
		return
	case atom.Table:
		w.flush(kindParagraph)
		w.tableLevel++
		w.walkChildren(n)
		w.flush(kindParagraph)
		w.tableLevel--
		return
	case atom.Td, atom.Th:
		w.walkChildren(n)
		if w.inline.Len() > 0 {
			w.inline.WriteString(" | ")
			w.pendingSpace = false
		}
		return
	}

	if isBlockElement(n.DataAtom) {
		w.flush(kindParagraph)
		w.walkChildren(n)
		w.flush(kindParagraph)
		return
	}
	w.walkChildren(n)
}

func (w *blockWriter) walkChildren(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.walk(c)
	}
}

func (w *blockWriter) walkList(n *html.Node) {
	w.flush(kindParagraph)
	nested := w.listLevel > 0
	if nested {
		w.depth++
	}
	w.listLevel++
	index := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || c.DataAtom != atom.Li {
			w.walk(c)
			continue
		}
		index++
		w.flush(kindParagraph)
		if n.DataAtom == atom.Ol {
			w.itemPrefix = fmt.Sprintf("%d. ", index)
		} else {
			w.itemPrefix = "• "
		}
		w.walkChildren(c)
		w.flush(kindParagraph)
		w.itemPrefix = ""
	}
	w.listLevel--
	if nested {
		w.depth--
	}
}

// addImage records an image and puts a block where it stands in the text.
// Images that are unreachable, vector drawings, repeated or declared tiny
// are left out.
func (w *blockWriter) addImage(n *html.Node) {
	if w.truncated || len(w.images) >= maxImages {
		return
	}
	source := imageSource(n)
	if source == "" {
		return
	}
	u, err := url.Parse(source)
	if err == nil && w.base != nil {
		u = w.base.ResolveReference(u)
	}
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return
	}
	if strings.HasSuffix(strings.ToLower(u.Path), ".svg") {
		return
	}
	ref := imageRef{URL: u.String(), HintW: intAttribute(n, "width"), HintH: intAttribute(n, "height")}
	if (ref.HintW > 0 && ref.HintW < minImageSide) || (ref.HintH > 0 && ref.HintH < minImageSide) {
		return
	}
	for _, seen := range w.images {
		if seen.URL == ref.URL {
			return
		}
	}
	w.flush(kindParagraph)
	w.images = append(w.images, ref)
	alt := strings.Join(strings.Fields(attribute(n, "alt")), " ")
	w.blocks = append(w.blocks, block{Kind: kindImage, Text: alt, ID: len(w.images)})
}

// writeText appends inline text, collapsing each whitespace run to a space.
func (w *blockWriter) writeText(s string) {
	for _, r := range s {
		if unicode.IsSpace(r) {
			w.pendingSpace = true
			continue
		}
		if w.pendingSpace {
			w.pendingSpace = false
			if text := w.inline.String(); text != "" && !strings.HasSuffix(text, "\n") {
				w.inline.WriteByte(' ')
			}
		}
		w.inline.WriteRune(r)
	}
}

// flush turns the pending inline text into a block of the given kind.
func (w *blockWriter) flush(kind string) {
	text := w.inline.String()
	w.inline.Reset()
	w.pendingSpace = false
	if w.tableLevel > 0 {
		text = strings.Trim(text, " |\n")
	} else {
		text = strings.Trim(text, " \n")
	}
	if text == "" {
		return
	}
	if w.itemPrefix != "" {
		text = w.itemPrefix + text
		w.itemPrefix = ""
		kind = kindListItem
	}
	w.emit(kind, text)
}

// emit appends a block, split into pieces of at most maxBlockBytes.
func (w *blockWriter) emit(kind, text string) {
	for text != "" && !w.truncated {
		piece := text
		if len(piece) > maxBlockBytes {
			piece = text[:splitPoint(text, maxBlockBytes)]
		}
		text = text[len(piece):]
		if kind != kindParagraph && kind != kindHeading && kind != kindListItem {
			// Leading spaces are indentation there.
			text = strings.TrimLeft(text, "\n")
		} else {
			text = strings.TrimLeft(text, " \n")
		}
		piece = strings.TrimRight(piece, " \n")
		if piece == "" {
			continue
		}
		w.total += len(piece)
		if w.total > maxDocBytes {
			w.truncated = true
			return
		}
		w.blocks = append(w.blocks, block{Kind: kind, Depth: w.depth, Text: piece})
	}
}

// splitPoint returns where to cut text so that the first part holds at most
// limit bytes, preferring a line break, then a space, then a rune boundary.
func splitPoint(text string, limit int) int {
	head := text[:limit]
	if i := strings.LastIndexByte(head, '\n'); i > limit/2 {
		return i + 1
	}
	if i := strings.LastIndexByte(head, ' '); i > limit/2 {
		return i + 1
	}
	i := limit
	for i > 0 && !utf8.RuneStart(text[i]) {
		i--
	}
	return i
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		if n.Type == html.ElementNode && n.DataAtom == atom.Br {
			b.WriteByte('\n')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(n)
	return b.String()
}

func isBlockElement(a atom.Atom) bool {
	switch a {
	case atom.Address, atom.Article, atom.Aside, atom.Body, atom.Caption,
		atom.Center, atom.Dd, atom.Details, atom.Dialog, atom.Div, atom.Dl,
		atom.Dt, atom.Fieldset, atom.Figcaption, atom.Figure, atom.Footer,
		atom.Header, atom.Hgroup, atom.Html, atom.Li, atom.Main, atom.Nav,
		atom.P, atom.Section, atom.Summary, atom.Tbody, atom.Tfoot,
		atom.Thead, atom.Tr:
		return true
	}
	return false
}
