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
	kindComment   = "c"
	kindImage     = "img"
	// One row of a table, its cells separated by " | ".
	kindRow = "tr"
	// The link card at the top of an article: a title line, then facts
	// and a summary, one per line.
	kindCard = "card"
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
// comment replies).
type block struct {
	Kind  string `json:"k"`
	Depth int    `json:"d,omitempty"`
	// Text of the block; the alternative text for an image.
	Text string `json:"t"`
	// Replies below a comment header, at any depth.
	Replies int `json:"n,omitempty"`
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
	// Skips page furniture; set when walking a whole page.
	skipChrome bool
	// Turns <img> elements into image blocks, with URLs resolved against
	// base.
	wantImages bool
	base       *url.URL
	images     []imageRef
	total      int
	truncated  bool
}

// htmlToBlocks flattens an HTML tree into text blocks. baseDepth indents
// every block; skipChrome drops navigation, footers and sidebars.
func htmlToBlocks(n *html.Node, baseDepth int, skipChrome bool) []block {
	w := &blockWriter{depth: baseDepth, skipChrome: skipChrome}
	w.walk(n)
	w.flush(kindParagraph)
	if w.truncated {
		w.blocks = append(w.blocks, block{Kind: kindMeta, Depth: baseDepth, Text: "[Text truncated]"})
	}
	return w.blocks
}

// articleToBlocks flattens the tree of an extracted article, keeping its
// images. The ID of an image block is the position of its image in the
// returned list, counted from 1.
func articleToBlocks(n *html.Node, base *url.URL) ([]block, []imageRef) {
	w := &blockWriter{wantImages: true, base: base}
	w.walk(n)
	w.flush(kindParagraph)
	if w.truncated {
		w.blocks = append(w.blocks, block{Kind: kindMeta, Text: "[Text truncated]"})
	}
	return w.blocks, w.images
}

// fragmentToBlocks parses an HTML fragment, such as a comment body.
func fragmentToBlocks(fragment string, baseDepth int) []block {
	nodes, err := html.ParseFragment(strings.NewReader(fragment), &html.Node{
		Type:     html.ElementNode,
		Data:     "div",
		DataAtom: atom.Div,
	})
	if err != nil {
		return []block{{Kind: kindParagraph, Depth: baseDepth, Text: fragment}}
	}
	w := &blockWriter{depth: baseDepth}
	for _, n := range nodes {
		w.walk(n)
	}
	w.flush(kindParagraph)
	return w.blocks
}

// plainToBlocks splits plain text on blank lines, keeping line breaks.
func plainToBlocks(text string) []block {
	w := &blockWriter{}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, part := range strings.Split(text, "\n\n") {
		w.emit(kindCode, strings.Trim(part, "\n"))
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
	case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Head,
		atom.Svg, atom.Math, atom.Iframe, atom.Object, atom.Embed, atom.Canvas,
		atom.Video, atom.Audio, atom.Map,
		atom.Form, atom.Button, atom.Select, atom.Textarea, atom.Input:
		return
	case atom.Img:
		if w.wantImages {
			w.addImage(n)
		}
		return
	case atom.Nav, atom.Footer, atom.Aside:
		if w.skipChrome {
			return
		}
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
		if stackedInline(n) {
			w.walkAsLines(n)
		} else {
			w.walkChildren(n)
		}
		w.flush(kindParagraph)
		return
	}
	w.walkChildren(n)
}

// stackedInline reports whether n is a <div> holding nothing but two or
// more <span> elements. A style sheet lays such spans out one per line;
// read as inline text they would run into each other ("Type: 1Code: 0").
func stackedInline(n *html.Node) bool {
	if n.DataAtom != atom.Div {
		return false
	}
	spans := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch {
		case c.Type == html.ElementNode && c.DataAtom == atom.Span:
			spans++
		case c.Type == html.TextNode && strings.TrimSpace(c.Data) == "",
			c.Type == html.CommentNode:
		default:
			return false
		}
	}
	return spans >= 2
}

// walkAsLines walks the element children of n with a line break between
// them.
func (w *blockWriter) walkAsLines(n *html.Node) {
	first := true
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		if !first {
			w.inline.WriteByte('\n')
			w.pendingSpace = false
		}
		first = false
		w.walk(c)
	}
}

// pruneUnseen removes from a parsed page what a browser would not show:
// hidden elements, and the content of collapsed <details>, of which only
// the summary remains. It runs before the readability pass, which drops
// the class attributes this relies on.
func pruneUnseen(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch {
		case c.Type != html.ElementNode:
		case hiddenElement(c):
			n.RemoveChild(c)
		case c.DataAtom == atom.Details && !hasAttribute(c, "open"):
			collapseDetails(c)
		default:
			pruneUnseen(c)
		}
		c = next
	}
}

// hiddenElement recognises the usual ways of hiding an element: the hidden
// attribute, aria-hidden, an inline display:none, and the "hidden" class of
// the common style frameworks.
func hiddenElement(n *html.Node) bool {
	if n.DataAtom == atom.Html || n.DataAtom == atom.Body {
		return false
	}
	if hasAttribute(n, "hidden") || attribute(n, "aria-hidden") == "true" {
		return true
	}
	style := strings.ReplaceAll(strings.ToLower(attribute(n, "style")), " ", "")
	if strings.Contains(style, "display:none") {
		return true
	}
	for _, class := range strings.Fields(attribute(n, "class")) {
		if class == "hidden" {
			return true
		}
	}
	return false
}

// collapseDetails keeps the summary of a closed <details> and marks that
// something was left out.
func collapseDetails(details *html.Node) {
	var summary *html.Node
	for c := details.FirstChild; c != nil; {
		next := c.NextSibling
		if summary == nil && c.Type == html.ElementNode && c.DataAtom == atom.Summary {
			summary = c
		} else {
			details.RemoveChild(c)
		}
		c = next
	}
	if summary != nil {
		summary.AppendChild(&html.Node{Type: html.TextNode, Data: " […]"})
	}
}

func hasAttribute(n *html.Node, name string) bool {
	for _, a := range n.Attr {
		if a.Key == name {
			return true
		}
	}
	return false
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
	if w.tableLevel > 0 && kind == kindParagraph {
		kind = kindRow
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
		if kind == kindCode {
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

// textLength is the number of text bytes held by blocks.
func textLength(blocks []block) int {
	total := 0
	for _, b := range blocks {
		total += len(b.Text)
	}
	return total
}
