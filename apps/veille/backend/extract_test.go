package main

import (
	"bytes"
	"image"
	"image/png"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFragmentToBlocks(t *testing.T) {
	tests := []struct {
		name string
		html string
		want []block
	}{
		{
			name: "hacker news comment",
			html: `First   line<p>Second <i>para</i>graph with a <a href="https://x.test">link</a>.<p><pre><code>  if x {
	y()
  }
</code></pre>`,
			want: []block{
				{Kind: kindParagraph, Text: "First line"},
				{Kind: kindParagraph, Text: "Second paragraph with a link."},
				{Kind: kindCode, Text: "  if x {\n    y()\n  }"},
			},
		},
		{
			name: "line breaks survive, source newlines do not",
			html: "<p>one\ntwo<br>three <br> four</p>",
			want: []block{{Kind: kindParagraph, Text: "one two\nthree\nfour"}},
		},
		{
			name: "headings and nested lists",
			html: `<h2>Title</h2><ul><li>a</li><li>b<ol><li>b1</li><li>b2</li></ol></li></ul>`,
			want: []block{
				{Kind: kindHeading, Text: "Title"},
				{Kind: kindListItem, Text: "• a"},
				{Kind: kindListItem, Text: "• b"},
				{Kind: kindListItem, Depth: 1, Text: "1. b1"},
				{Kind: kindListItem, Depth: 1, Text: "2. b2"},
			},
		},
		{
			name: "quotes are indented",
			html: `<p>before</p><blockquote><p>quoted</p></blockquote><p>after</p>`,
			want: []block{
				{Kind: kindParagraph, Text: "before"},
				{Kind: kindParagraph, Depth: 1, Text: "quoted"},
				{Kind: kindParagraph, Text: "after"},
			},
		},
		{
			name: "scripts, styles and images are dropped",
			html: `<p>text<script>alert(1)</script><style>p{}</style><img alt="x" src="y"></p>`,
			want: []block{{Kind: kindParagraph, Text: "text"}},
		},
		{
			name: "table rows become lines",
			html: `<table><tr><th>a</th><th>b</th></tr><tr><td>1</td><td>2</td></tr></table>`,
			want: []block{
				{Kind: kindRow, Text: "a | b"},
				{Kind: kindRow, Text: "1 | 2"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fragmentToBlocks(tt.html, 0); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %#v\nwant %#v", got, tt.want)
			}
		})
	}
}

func TestLongBlocksAreSplit(t *testing.T) {
	text := strings.Repeat("héllo wörld ", 3000)
	blocks := fragmentToBlocks("<p>"+text+"</p>", 0)
	if len(blocks) < 2 {
		t.Fatalf("got %d blocks, want several", len(blocks))
	}
	var joined []string
	for _, b := range blocks {
		if len(b.Text) > maxBlockBytes {
			t.Errorf("block of %d bytes exceeds the limit", len(b.Text))
		}
		if !utf8.ValidString(b.Text) {
			t.Error("block is not valid UTF-8")
		}
		joined = append(joined, b.Text)
	}
	if got := strings.Join(joined, " "); got != strings.TrimSpace(text) {
		t.Error("splitting lost or altered text")
	}
}

func TestDocumentIsTruncated(t *testing.T) {
	html := strings.Repeat("<p>"+strings.Repeat("word ", 1000)+"</p>", 200)
	blocks := fragmentToBlocks(html, 0)
	if got := textLength(blocks); got > maxDocBytes {
		t.Errorf("document holds %d bytes, over the %d budget", got, maxDocBytes)
	}
}

func TestExtractHTML(t *testing.T) {
	paragraph := strings.Repeat("This sentence is part of the article body and carries meaning. ", 8)
	page := `<!doctype html><html><head><title>Site title</title></head><body>
<nav><a href="/">Home</a> <a href="/about">About</a></nav>
<article><h1>The headline</h1>
<p>` + paragraph + `</p><p>` + paragraph + `</p><p>` + paragraph + `</p>
</article>
<footer>Copyright notice</footer></body></html>`
	u, _ := url.Parse("https://example.test/post")

	got, err := extractHTML(strings.NewReader(page), "text/html; charset=utf-8", u)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, b := range got.Blocks {
		text += b.Text + "\n"
	}
	if !strings.Contains(text, "part of the article body") {
		t.Errorf("article text is missing:\n%s", text)
	}
	if strings.Contains(text, "Copyright notice") || strings.Contains(text, "About") {
		t.Errorf("page furniture leaked into the text:\n%s", text)
	}
	if got.Title == "" {
		t.Error("title is empty")
	}
}

func TestExtractHTMLFallsBackToBody(t *testing.T) {
	page := `<html><head><title>Tiny</title></head><body><nav>menu</nav><div>Just a short note.</div></body></html>`
	u, _ := url.Parse("https://example.test/")
	got, err := extractHTML(strings.NewReader(page), "text/html", u)
	if err != nil {
		t.Fatal(err)
	}
	want := []block{{Kind: kindParagraph, Text: "Just a short note."}}
	if !reflect.DeepEqual(got.Blocks, want) {
		t.Errorf("got %#v, want %#v", got.Blocks, want)
	}
	if got.Title != "Tiny" {
		t.Errorf("title: got %q", got.Title)
	}
}

func TestExtractHTMLDecodesCharset(t *testing.T) {
	// "café" in ISO-8859-1.
	page := "<html><body><p>caf\xe9</p></body></html>"
	u, _ := url.Parse("https://example.test/")
	got, err := extractHTML(strings.NewReader(page), "text/html; charset=iso-8859-1", u)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Blocks) != 1 || got.Blocks[0].Text != "café" {
		t.Errorf("got %#v", got.Blocks)
	}
}

func TestPlainToBlocks(t *testing.T) {
	got := plainToBlocks("line one\r\nline two\r\n\r\nsecond block\n")
	want := []block{
		{Kind: kindCode, Text: "line one\nline two"},
		{Kind: kindCode, Text: "second block"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestRenderImageFitsBoxOnWhite(t *testing.T) {
	// A transparent 1000x500 image must come out white, at the box size.
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1000, 500))); err != nil {
		t.Fatal(err)
	}
	got, err := renderImage(buf.Bytes(), 300, 300)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds().Dx() != 300 || got.Bounds().Dy() != 150 {
		t.Fatalf("size: %v", got.Bounds())
	}
	for _, v := range got.Pix {
		if v != 0xff {
			t.Fatalf("pixel %#x, want white", v)
		}
	}
}

func TestSrcsetCandidate(t *testing.T) {
	tests := map[string]string{
		"a.jpg 400w, b.jpg 1200w, c.jpg 2400w": "b.jpg",
		"a.jpg 400w, b.jpg 800w":               "b.jpg",
		"a.jpg 1x, b.jpg 2x":                   "a.jpg",
		"":                                     "",
	}
	for srcset, want := range tests {
		if got := srcsetCandidate(srcset); got != want {
			t.Errorf("srcsetCandidate(%q) = %q, want %q", srcset, got, want)
		}
	}
}

func TestFitImage(t *testing.T) {
	tests := []struct{ w, h, wantW, wantH int }{
		{2000, 1000, 1264, 632}, // limited by the width
		{1000, 4000, 400, 1600}, // limited by the height
		{300, 200, 600, 400},    // limited by the zoom
	}
	for _, tt := range tests {
		if w, h := fitImage(tt.w, tt.h, 1264, 1600); w != tt.wantW || h != tt.wantH {
			t.Errorf("fitImage(%d, %d) = %d, %d, want %d, %d", tt.w, tt.h, w, h, tt.wantW, tt.wantH)
		}
	}
}

func TestStackedSpansBecomeLines(t *testing.T) {
	got := fragmentToBlocks(`<div><span>Type: 1</span><span>Code: <b>0</b></span><span>Id: 7</span></div><div><span>one</span> two</div>`, 0)
	want := []block{
		{Kind: kindParagraph, Text: "Type: 1\nCode: 0\nId: 7"},
		{Kind: kindParagraph, Text: "one two"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestExtractHTMLLeavesOutWhatABrowserHides(t *testing.T) {
	page := `<html><body><p>Shown.</p>
<details><summary>Frame 1</summary><div><span>secret a</span><span>secret b</span></div></details>
<details open><summary>Open one</summary><p>Visible detail.</p></details>
<div class="mt-2 hidden">By class.</div><div hidden>By attribute.</div>
<div style="display: none">By style.</div><span aria-hidden="true">By aria.</span>
<p class="not-hidden">Kept.</p></body></html>`
	u, _ := url.Parse("https://example.test/")
	got, err := extractHTML(strings.NewReader(page), "text/html", u)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, b := range got.Blocks {
		lines = append(lines, b.Text)
	}
	want := []string{"Shown.", "Frame 1 […]", "Open one", "Visible detail.", "Kept."}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("got  %q\nwant %q", lines, want)
	}
}
