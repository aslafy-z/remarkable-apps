package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestPathOrderWithoutTitleList(t *testing.T) {
	z := testZim{
		minor:       1,
		clusters:    []byte{compNone},
		noTitleList: true,
		entries: []testEntry{
			{ns: 'C', path: "Lyon", mime: "text/html", data: page("lyon")},
			{ns: 'C', path: "Lyon_(homonymie)", title: "Lyon (homonymie)", mime: "text/html", data: page("h")},
			{ns: 'C', path: "Paris", mime: "text/html", data: page("paris")},
		},
	}
	zf, err := openZim(writeTestZim(t, z))
	if err != nil {
		t.Fatal(err)
	}
	defer zf.Close()
	if !zf.pathOrder() {
		t.Fatal("expected path order")
	}
	got, err := zf.titlePrefix("Lyon (", 5)
	if err != nil || len(got) != 1 || got[0].Path != "Lyon_(homonymie)" {
		t.Errorf("%+v %v", got, err)
	}
	if pos, err := zf.titlePosition("P"); err != nil || pos != 2 {
		t.Errorf("position %d %v", pos, err)
	}
}

func TestLinkTargetDirentHasNoContentFields(t *testing.T) {
	buf := []byte{0xfe, 0xff, 0, 'C', 0, 0, 0, 0}
	buf = append(buf, "Chemin\x00Titre\x00"...)
	d, ok, err := parseDirent(buf)
	if err != nil || !ok || d.Path != "Chemin" || d.Title != "Titre" {
		t.Errorf("%+v %v %v", d, ok, err)
	}
}

// pngHeader returns a PNG whose header declares w by h pixels.
func pngHeader(w, h uint32) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 0
	binary.Write(&b, binary.BigEndian, uint32(13))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return b.Bytes()
}

func TestForgedImageSizeIsRefused(t *testing.T) {
	if _, err := renderImage(pngHeader(65535, 65535), 500, 500); err == nil {
		t.Errorf("got %v", err)
	}
}

func TestSlicesStayUnderTheRecordCap(t *testing.T) {
	var blocks []block
	for range 6000 {
		blocks = append(blocks, block{Kind: kindListItem, Depth: 1, Text: "• ab", Anchors: "x"})
	}
	blocks = append(blocks, block{Kind: kindCode, Text: strings.Repeat("\"\\", maxBlockBytes/2)})
	a := &app{}
	a.emit = func(v any) error {
		body, _ := encodeEvent(v)
		if len(body) > maxRecordLength {
			t.Errorf("record of %d bytes", len(body))
		}
		return nil
	}
	if err := a.sendDoc(t.Context(), 1, blocks, docEvent{}); err != nil {
		t.Fatal(err)
	}
}

func TestNestedLinksAreFlattened(t *testing.T) {
	doc, _ := html.Parse(strings.NewReader(`<p><a href="A">un <table><tr><td><a href="B">deux</a></td></tr></table></a></p>`))
	blocks, _ := articleToBlocks(doc, linkResolver{newScheme: true, ns: 'C', path: "X"}, "")
	for _, b := range blocks {
		if strings.Count(b.Text, "<a ") > strings.Count(b.Text, "</a>") || strings.Contains(b.Text, `"><a `) {
			t.Errorf("malformed: %q", b.Text)
		}
	}
}
