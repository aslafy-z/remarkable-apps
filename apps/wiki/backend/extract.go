package main

// Reduction of a ZIM article (MediaWiki, Wikivoyage, DevDocs HTML) to the
// blocks the frontend lays out on its line grid. Text blocks are Qt
// StyledText: escaped text plus <b>, <i> and <a href> for internal links.

import (
	"net/url"
	"path"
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
	// Caption under an image.
	kindCaption = "cap"
	kindImage   = "img"
	// One row of a table: "<b>key</b> : value" for two cells, else the
	// cells separated by " | ".
	kindRow = "tr"
)

const (
	// A StyledText block longer than this is sent as plain pieces, so that
	// a few blocks always fit in one socket record.
	maxBlockBytes = 12000
	// Text budget of one document.
	maxDocBytes = 900 << 10
	// Images kept per article.
	maxImages = 150
	// Images declared smaller than this (CSS pixels) are icons or flags.
	minImageSide = 40
)

// block is one unit laid out by the frontend.
type block struct {
	Kind  string `json:"k"`
	Depth int    `json:"d,omitempty"`
	// StyledText, plain text for code; alternative text for an image.
	Text string `json:"t"`
	// Heading level, 1 to 6.
	Level int `json:"l,omitempty"`
	// Anchor names (HTML ids) that point at this block, space-separated.
	Anchors string `json:"a,omitempty"`
	// Image blocks: number of the image, from 1, and size of its box in
	// pixels.
	ID int `json:"i,omitempty"`
	W  int `json:"w,omitempty"`
	H  int `json:"h,omitempty"`
}

// imageRef is an image of an article: its entry in the archive and the
// size its element declares, 0 when absent.
type imageRef struct {
	NS    byte
	Path  string
	HintW int
	HintH int
}

// linkResolver turns an href of the article into a link target for the
// frontend: "#anchor" within the page, an escaped "ns/path#anchor" inside
// the archive, or "" for a link that cannot be followed offline.
type linkResolver struct {
	newScheme bool
	// Namespace and path of the article.
	ns   byte
	path string
}

// base is the URL path the article is served at by kiwix-serve, against
// which its relative links resolve.
func (r linkResolver) base() *url.URL {
	if r.newScheme {
		return &url.URL{Path: "/" + r.path}
	}
	return &url.URL{Path: "/" + string(r.ns) + "/" + r.path}
}

// target resolves href to the namespace and path of an entry, plus the
// fragment. ok is false for external or unusable links.
func (r linkResolver) target(href string) (ns byte, p, frag string, ok bool) {
	href = strings.TrimSpace(href)
	if href == "" {
		return 0, "", "", false
	}
	u, err := url.Parse(href)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return 0, "", "", false
	}
	if u.Path == "" {
		return r.ns, r.path, u.Fragment, true
	}
	resolved := r.base().ResolveReference(&url.URL{Path: u.Path})
	full := strings.TrimPrefix(path.Clean(resolved.Path), "/")
	if r.newScheme {
		return 'C', full, u.Fragment, full != ""
	}
	nsPart, rest, found := strings.Cut(full, "/")
	if !found || len(nsPart) != 1 || rest == "" {
		return 0, "", "", false
	}
	return nsPart[0], rest, u.Fragment, true
}

// link returns the href written into StyledText.
func (r linkResolver) link(href string) string {
	ns, p, frag, ok := r.target(href)
	if !ok {
		return ""
	}
	if ns == r.ns && p == r.path {
		if frag == "" {
			return ""
		}
		return "#" + url.PathEscape(frag)
	}
	out := url.PathEscape(string(ns) + "/" + p)
	if frag != "" {
		out += "#" + url.PathEscape(frag)
	}
	return out
}

// parseLink decodes a link written by link.
func parseLink(link string) (ns byte, p, frag string, ok bool) {
	target, fragment, _ := strings.Cut(link, "#")
	full, err := url.PathUnescape(target)
	if err != nil {
		return 0, "", "", false
	}
	frag, _ = url.PathUnescape(fragment)
	nsPart, rest, found := strings.Cut(full, "/")
	if !found || len(nsPart) != 1 || rest == "" {
		return 0, "", "", false
	}
	return nsPart[0], rest, frag, true
}

// openTag is an inline element whose StyledText tag may not be written yet:
// tags are only opened once text follows, and are closed and reopened
// around block boundaries so every block is well-formed.
type openTag struct {
	open, close string
	written     bool
}

type blockWriter struct {
	links  linkResolver
	title  string
	blocks []block
	images []imageRef
	seen   map[string]int

	inline  strings.Builder
	hasText bool
	// A whitespace run was seen since the last character written.
	pendingSpace bool
	tags         []openTag
	anchors      []string

	depth      int
	listLevel  int
	tableLevel int
	// Inside a table cell, where block elements only break the line.
	inCell int
	// Cells of the table row being read.
	cells []string
	// Bullet or number waiting for the first text of a list item.
	itemPrefix string
	// The <h1> repeating the title was skipped.
	skippedTitle bool

	total     int
	truncated bool
}

// articleToBlocks flattens a parsed article. title is the entry title,
// whose repetition as the first <h1> is dropped.
func articleToBlocks(doc *html.Node, links linkResolver, title string) ([]block, []imageRef) {
	w := &blockWriter{links: links, title: title, seen: map[string]int{}}
	root := doc
	if body := findElement(doc, atom.Body); body != nil {
		root = body
	}
	w.walk(root)
	w.flush(kindParagraph)
	if w.truncated {
		w.blocks = append(w.blocks, block{Kind: kindMeta, Text: "[Texte tronqué]"})
	}
	return w.blocks, w.images
}

func findElement(n *html.Node, a atom.Atom) *html.Node {
	if n.Type == html.ElementNode && n.DataAtom == a {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findElement(c, a); found != nil {
			return found
		}
	}
	return nil
}

// documentTitle returns the text of <title>.
func documentTitle(doc *html.Node) string {
	if t := findElement(doc, atom.Title); t != nil {
		return strings.Join(strings.Fields(textContent(t)), " ")
	}
	return ""
}

// Classes of page furniture: edit links, reference markers, navigation
// boxes, portals and maintenance banners.
var skippedClasses = map[string]bool{
	"mw-editsection": true, "reference": true, "mw-ref": true, "navbox": true,
	"navbox-container": true, "navbox-styles": true, "noprint": true,
	"bandeau-portail": true, "bandeau-container": true, "metadata": true,
	"mw-cite-backlink": true, "printfooter": true, "catlinks": true,
	"mw-empty-elt": true, "error": true, "homonymie": true, "autres-projets": true,
	"mw-jump-link": true, "mw-kartographer-maplink": true,
	"_hidden": true,
}

func skipped(n *html.Node) bool {
	if hasAttribute(n, "hidden") || attribute(n, "aria-hidden") == "true" {
		return true
	}
	style := strings.ReplaceAll(strings.ToLower(attribute(n, "style")), " ", "")
	if strings.Contains(style, "display:none") {
		return true
	}
	for _, class := range strings.Fields(attribute(n, "class")) {
		if skippedClasses[class] {
			return true
		}
	}
	return false
}

func hasClassPrefix(n *html.Node, prefix string) bool {
	for _, class := range strings.Fields(attribute(n, "class")) {
		if strings.HasPrefix(class, prefix) {
			return true
		}
	}
	return false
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
	if skipped(n) {
		return
	}
	if id := attribute(n, "id"); id != "" && len(w.anchors) < 4 {
		w.anchors = append(w.anchors, id)
	}
	if w.inCell > 0 && n.DataAtom != atom.Table && n.DataAtom != atom.Img && n.DataAtom != atom.A &&
		(isBlockElement(n.DataAtom) || n.DataAtom == atom.Ul || n.DataAtom == atom.Ol || n.DataAtom == atom.Br ||
			n.DataAtom == atom.Pre || isHeading(n.DataAtom)) {
		w.cellBreak()
		w.walkChildren(n)
		w.cellBreak()
		return
	}

	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Head,
		atom.Svg, atom.Math, atom.Iframe, atom.Object, atom.Embed, atom.Canvas,
		atom.Video, atom.Audio, atom.Map, atom.Link, atom.Meta,
		atom.Form, atom.Button, atom.Select, atom.Textarea, atom.Input:
		return
	case atom.Img:
		w.image(n)
		return
	case atom.Br:
		w.writeMarkup("<br>")
		w.pendingSpace = false
		return
	case atom.Hr:
		w.flush(kindParagraph)
		return
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		w.heading(n)
		return
	case atom.Pre:
		w.flush(kindParagraph)
		w.emit(kindCode, strings.Trim(strings.ReplaceAll(textContent(n), "\t", "    "), "\n"), 0)
		return
	case atom.Blockquote, atom.Dd:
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
		w.table(n)
		return
	case atom.Figcaption:
		w.flush(kindParagraph)
		w.walkChildren(n)
		w.flush(kindCaption)
		return
	case atom.A:
		target := w.links.link(attribute(n, "href"))
		if target == "" || w.insideLink() {
			w.walkChildren(n)
			return
		}
		w.inlineElement(n, `<a href="`+target+`">`, "</a>")
		return
	case atom.B, atom.Strong:
		w.inlineElement(n, "<b>", "</b>")
		return
	case atom.I, atom.Em, atom.Cite, atom.Var:
		w.inlineElement(n, "<i>", "</i>")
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

// insideLink reports whether an <a> is open: StyledText links do not nest.
func (w *blockWriter) insideLink() bool {
	for _, t := range w.tags {
		if strings.HasPrefix(t.open, "<a ") {
			return true
		}
	}
	return false
}

func (w *blockWriter) inlineElement(n *html.Node, open, close string) {
	w.tags = append(w.tags, openTag{open: open, close: close})
	w.walkChildren(n)
	top := w.tags[len(w.tags)-1]
	w.tags = w.tags[:len(w.tags)-1]
	if top.written {
		w.inline.WriteString(top.close)
	}
}

func (w *blockWriter) heading(n *html.Node) {
	w.flush(kindParagraph)
	level := int(n.Data[1] - '0')
	text := strings.Join(strings.Fields(textContent(n)), " ")
	if level == 1 && !w.skippedTitle && text == w.title {
		w.skippedTitle = true
		w.anchors = nil
		return
	}
	// Headings are plain bold text; their links would only be noise.
	w.collectAnchors(n)
	if text != "" {
		w.emit(kindHeading, escapeText(text), level)
	}
}

// collectAnchors records the ids inside n, such as the mw-headline span
// of older MediaWiki headings.
func (w *blockWriter) collectAnchors(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		if id := attribute(c, "id"); id != "" && len(w.anchors) < 4 {
			w.anchors = append(w.anchors, id)
		}
		w.collectAnchors(c)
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
		if skipped(c) {
			continue
		}
		index++
		w.flush(kindParagraph)
		if n.DataAtom == atom.Ol {
			w.itemPrefix = itoa(index) + ". "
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

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// table writes each row as one block. Rows of two cells, as in an infobox,
// read "key : value"; others separate their cells with " | ". A caption
// comes first. Images in cells are placed before the row.
func (w *blockWriter) table(n *html.Node) {
	w.flush(kindParagraph)
	w.tableLevel++
	var visit func(*html.Node)
	visit = func(c *html.Node) {
		for ; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || skipped(c) {
				continue
			}
			switch c.DataAtom {
			case atom.Caption:
				w.walkChildren(c)
				w.flush(kindCaption)
			case atom.Tr:
				w.row(c)
			case atom.Thead, atom.Tbody, atom.Tfoot:
				visit(c.FirstChild)
			}
		}
	}
	visit(n.FirstChild)
	w.tableLevel--
}

func (w *blockWriter) row(tr *html.Node) {
	var cells []string
	for c := tr.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || (c.DataAtom != atom.Td && c.DataAtom != atom.Th) || skipped(c) {
			continue
		}
		// A nested table, as in the infoboxes of French Wikipedia, is laid
		// out on its own rows.
		if findElement(c, atom.Table) != nil && c.FirstChild != nil {
			if len(cells) > 0 {
				w.emitRow(cells)
				cells = nil
			}
			w.walkChildren(c)
			w.flush(kindParagraph)
			continue
		}
		w.inCell++
		w.walkChildren(c)
		w.inCell--
		text := w.takeInline()
		if c.DataAtom == atom.Th && text != "" && !strings.HasPrefix(text, "<b>") {
			text = "<b>" + text + "</b>"
		}
		cells = append(cells, text)
	}
	w.emitRow(cells)
}

func (w *blockWriter) emitRow(cells []string) {
	var kept []string
	for _, c := range cells {
		if c != "" {
			kept = append(kept, c)
		}
	}
	switch len(kept) {
	case 0:
		return
	case 1:
		// A label whose value is empty says nothing.
		if len(cells) > 1 {
			return
		}
		w.emit(kindRow, kept[0], 0)
	case 2:
		w.emit(kindRow, kept[0]+" : "+kept[1], 0)
	default:
		w.emit(kindRow, strings.Join(kept, " | "), 0)
	}
}

// takeInline returns the pending inline text, with open tags closed, and
// clears it.
func (w *blockWriter) takeInline() string {
	for i := len(w.tags) - 1; i >= 0; i-- {
		if w.tags[i].written {
			w.inline.WriteString(w.tags[i].close)
			w.tags[i].written = false
		}
	}
	text := w.inline.String()
	w.inline.Reset()
	w.pendingSpace = false
	if !w.hasText {
		return ""
	}
	w.hasText = false
	return trimMarkup(text)
}

// trimMarkup removes leading and trailing spaces and line breaks.
func trimMarkup(s string) string {
	for {
		t := strings.TrimSpace(s)
		t = strings.TrimPrefix(t, "<br>")
		t = strings.TrimSuffix(t, "<br>")
		if t == s {
			return s
		}
		s = t
	}
}

// image records an image and puts a block where it stands. Math formulas
// become their TeX source in italics instead.
func (w *blockWriter) image(n *html.Node) {
	alt := strings.Join(strings.Fields(attribute(n, "alt")), " ")
	if len(alt) > 300 {
		alt = alt[:splitPoint(alt, 300)] + "…"
	}
	if hasClassPrefix(n, "mwe-math") {
		if tex := cleanTeX(alt); tex != "" {
			if w.pendingSpace && w.hasText {
				w.inline.WriteByte(' ')
			}
			w.pendingSpace = false
			w.writeMarkup("<i>" + escapeText(tex) + "</i>")
			w.hasText = true
		}
		return
	}
	if w.truncated || len(w.images) >= maxImages {
		return
	}
	ns, p, _, ok := w.links.target(imageSource(n))
	if !ok {
		return
	}
	ref := imageRef{NS: ns, Path: p, HintW: intAttribute(n, "width"), HintH: intAttribute(n, "height")}
	if (ref.HintW > 0 && ref.HintW < minImageSide) || (ref.HintH > 0 && ref.HintH < minImageSide) {
		return
	}
	key := string(ns) + "/" + p
	if _, dup := w.seen[key]; dup {
		return
	}
	if w.tableLevel > 0 {
		// The row in progress keeps its text; the image goes before it.
		pending := w.inline.String()
		hasText := w.hasText
		w.inline.Reset()
		w.hasText = false
		w.addImageBlock(ref, key, alt)
		w.inline.WriteString(pending)
		w.hasText = hasText
		return
	}
	w.flush(kindParagraph)
	w.addImageBlock(ref, key, alt)
}

func (w *blockWriter) addImageBlock(ref imageRef, key, alt string) {
	w.images = append(w.images, ref)
	w.seen[key] = len(w.images)
	w.blocks = append(w.blocks, block{Kind: kindImage, Text: alt, ID: len(w.images), Anchors: w.takeAnchors()})
}

// cleanTeX strips the wrapper MediaWiki puts around the TeX of a formula.
func cleanTeX(alt string) string {
	s := strings.TrimSpace(alt)
	for _, wrap := range []string{"{\\displaystyle", "{\\textstyle", "{\\scriptstyle"} {
		if strings.HasPrefix(s, wrap) && strings.HasSuffix(s, "}") {
			s = strings.TrimSpace(s[len(wrap) : len(s)-1])
		}
	}
	return s
}

func imageSource(n *html.Node) string {
	for _, name := range []string{"src", "data-src"} {
		if v := strings.TrimSpace(attribute(n, name)); v != "" && !strings.HasPrefix(v, "data:") {
			return v
		}
	}
	return ""
}

func attribute(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func hasAttribute(n *html.Node, name string) bool {
	for _, a := range n.Attr {
		if a.Key == name {
			return true
		}
	}
	return false
}

func intAttribute(n *html.Node, name string) int {
	v := strings.TrimSuffix(strings.TrimSpace(attribute(n, name)), "px")
	total := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return 0
		}
		total = total*10 + int(r-'0')
	}
	return total
}

var textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func escapeText(s string) string { return textEscaper.Replace(s) }

// writeMarkup appends markup after opening the pending inline tags.
func (w *blockWriter) writeMarkup(s string) {
	w.openPending()
	w.inline.WriteString(s)
}

func (w *blockWriter) openPending() {
	for i := range w.tags {
		if !w.tags[i].written {
			w.inline.WriteString(w.tags[i].open)
			w.tags[i].written = true
		}
	}
}

// writeText appends inline text, collapsing each whitespace run to a space.
func (w *blockWriter) writeText(s string) {
	for _, r := range s {
		if unicode.IsSpace(r) && r != ' ' {
			w.pendingSpace = true
			continue
		}
		if w.pendingSpace {
			w.pendingSpace = false
			if w.hasText {
				w.inline.WriteByte(' ')
			}
		}
		w.openPending()
		switch r {
		case '&':
			w.inline.WriteString("&amp;")
		case '<':
			w.inline.WriteString("&lt;")
		case '>':
			w.inline.WriteString("&gt;")
		case ' ':
			w.inline.WriteString("&nbsp;")
		default:
			w.inline.WriteRune(r)
		}
		w.hasText = true
	}
}

func (w *blockWriter) takeAnchors() string {
	a := strings.Join(w.anchors, " ")
	w.anchors = nil
	return a
}

// flush turns the pending inline text into a block of the given kind.
func (w *blockWriter) flush(kind string) {
	text := w.takeInline()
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
	w.emit(kind, text, 0)
}

// emit appends a block. A StyledText block too long for one record loses
// its markup and is cut into plain pieces.
func (w *blockWriter) emit(kind, text string, level int) {
	if w.truncated {
		return
	}
	text = strings.Map(func(r rune) rune {
		// Control characters would cost six bytes each once in JSON.
		if r < 0x20 && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text)
	if len(text) > maxBlockBytes {
		if kind != kindCode {
			text = escapeText(plainText(text))
		}
		for len(text) > maxBlockBytes {
			cut := splitPoint(text, maxBlockBytes)
			w.emit(kind, strings.TrimRight(text[:cut], " \n"), level)
			text = strings.TrimLeft(text[cut:], " \n")
		}
	}
	if text == "" {
		return
	}
	w.total += len(text)
	if w.total > maxDocBytes {
		w.truncated = true
		return
	}
	// A caption repeated under an image (figcaption plus legend) is kept
	// once.
	if n := len(w.blocks); n > 0 && kind != kindHeading && w.blocks[n-1].Kind != kindImage && w.blocks[n-1].Text == text {
		return
	}
	w.blocks = append(w.blocks, block{Kind: kind, Depth: w.depth, Text: text, Level: level, Anchors: w.takeAnchors()})
}

// cellBreak ends a line inside a table cell.
func (w *blockWriter) cellBreak() {
	if w.hasText && !strings.HasSuffix(w.inline.String(), "<br>") {
		w.writeMarkup("<br>")
	}
	w.pendingSpace = false
}

func isHeading(a atom.Atom) bool {
	switch a {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		return true
	}
	return false
}

// plainText removes StyledText markup and decodes its entities.
func plainText(styled string) string {
	var b strings.Builder
	inTag := false
	for i := 0; i < len(styled); i++ {
		c := styled[i]
		switch {
		case c == '<':
			inTag = true
			if strings.HasPrefix(styled[i:], "<br>") {
				b.WriteByte('\n')
			}
		case c == '>':
			inTag = false
		case !inTag:
			b.WriteByte(c)
		}
	}
	return html.UnescapeString(b.String())
}

// splitPoint returns where to cut text so that the first part holds at most
// limit bytes, preferring a line break, then a space, then a rune boundary,
// and never inside an entity.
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
	if amp := strings.LastIndexByte(text[:i], '&'); amp >= 0 && amp > i-8 && !strings.Contains(text[amp:i], ";") {
		i = amp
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
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Br:
				b.WriteByte('\n')
			case atom.Script, atom.Style:
				return
			}
			if skipped(n) {
				return
			}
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
		atom.Center, atom.Details, atom.Dialog, atom.Div, atom.Dl,
		atom.Dt, atom.Fieldset, atom.Figure, atom.Footer,
		atom.Header, atom.Hgroup, atom.Html, atom.Li, atom.Main, atom.Nav,
		atom.P, atom.Section, atom.Summary, atom.Tbody, atom.Tfoot,
		atom.Thead, atom.Tr:
		return true
	}
	return false
}
