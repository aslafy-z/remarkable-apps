package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func page(body string) []byte {
	return []byte("<html><head><title>t</title></head><body>" + body + "</body></html>")
}

// sampleZim has one cluster of each compression, an extended cluster, a
// redirect, metadata and a front article listing.
func sampleZim(t *testing.T, minor uint16, front bool) *zimFile {
	t.Helper()
	big := bytes.Repeat([]byte("x"), 70000)
	z := testZim{
		minor:    minor,
		clusters: []byte{compZstd, compXZ, compNone, compZstd | clusterExtended},
		mainPath: "C/Accueil",
		entries: []testEntry{
			{ns: 'C', path: "Accueil", title: "Accueil", mime: "text/html", data: page("<p>Bienvenue</p>"), cluster: 0},
			{ns: 'C', path: "Paris", mime: "text/html", data: page("<p>Capitale</p>"), cluster: 0},
			{ns: 'C', path: "Parme", mime: "text/html", data: page("<p>Ville</p>"), cluster: 1},
			{ns: 'C', path: "Pont_Neuf", title: "Pont Neuf", mime: "text/html", data: page("<p>Pont</p>"), cluster: 1},
			{ns: 'C', path: "Ville_lumière", title: "Ville lumière", redirect: "Paris"},
			{ns: 'C', path: "État", title: "État", mime: "text/html", data: page("<p>Etat</p>"), cluster: 3},
			{ns: 'C', path: "Grand", mime: "text/html", data: big, cluster: 3},
			{ns: 'C', path: "_assets_/Paris.png", mime: "image/png", data: []byte("PNGDATA"), cluster: 2},
			{ns: 'C', path: "Parc.css", mime: "text/css", data: []byte("p{}"), cluster: 2},
			{ns: 'M', path: "Title", mime: "text/plain", data: []byte("Exemple"), cluster: 2},
			{ns: 'M', path: "Language", mime: "text/plain", data: []byte("fra"), cluster: 2},
			{ns: 'M', path: "Counter", mime: "text/plain", data: []byte("text/html=6;image/png=1"), cluster: 2},
		},
	}
	if front {
		z.front = []string{"Accueil", "Paris", "Parme", "Pont_Neuf", "État", "Grand", "Ville_lumière"}
	}
	zf, err := openZim(writeTestZim(t, z))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { zf.Close() })
	return zf
}

func TestZimContentAllCompressions(t *testing.T) {
	z := sampleZim(t, 1, true)
	for path, want := range map[string]string{
		"Paris": "Capitale", "Parme": "Ville", "État": "Etat",
		"_assets_/Paris.png": "PNGDATA", "Ville_lumière": "Capitale",
	} {
		d, err := z.findPath('C', path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		data, _, err := z.content(d)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s: got %q, want %q inside", path, data, want)
		}
	}
	d, _ := z.findPath('C', "Grand")
	data, mime, err := z.content(d)
	if err != nil || len(data) != 70000 || mime != "text/html" {
		t.Errorf("Grand: %d bytes, %q, %v", len(data), mime, err)
	}
	if _, err := z.findPath('C', "Absent"); err != errNotFound {
		t.Errorf("Absent: %v", err)
	}
	if _, err := z.findPath('C', "Pari"); err != errNotFound {
		t.Errorf("Pari prefix must not match: %v", err)
	}
}

func TestZimMetadataAndMain(t *testing.T) {
	z := sampleZim(t, 1, true)
	if got := z.metadata("Title"); got != "Exemple" {
		t.Errorf("Title %q", got)
	}
	if got := z.metadata("Absent"); got != "" {
		t.Errorf("Absent %q", got)
	}
	d, err := z.mainEntry()
	if err != nil || d.Path != "Accueil" {
		t.Fatalf("main: %+v %v", d, err)
	}
	if n := z.articleCount(); n != 7 {
		t.Errorf("articleCount %d", n)
	}
}

func TestZimTitlePrefix(t *testing.T) {
	for _, front := range []bool{true, false} {
		z := sampleZim(t, 1, front)
		got, err := z.titlePrefix("Par", 10)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, d := range got {
			titles = append(titles, d.title())
		}
		// Without a front listing, the CSS and image entries are filtered
		// by MIME type.
		if strings.Join(titles, ",") != "Paris,Parme" {
			t.Errorf("front=%v: %v", front, titles)
		}
		got, _ = z.titlePrefix("Ville", 10)
		if len(got) != 1 || !got[0].isRedirect() {
			t.Errorf("front=%v: redirect not found: %+v", front, got)
		}
	}
}

func TestZimOldNamespaces(t *testing.T) {
	z := testZim{
		minor:    0,
		clusters: []byte{compNone},
		mainPath: "A/Home",
		entries: []testEntry{
			{ns: 'A', path: "Home", mime: "text/html", data: page("<p>home</p>")},
			{ns: 'A', path: "Lyon", mime: "text/html", data: page("<p>lyon</p>")},
			{ns: 'I', path: "lyon.png", mime: "image/png", data: []byte("img")},
		},
	}
	zf, err := openZim(writeTestZim(t, z))
	if err != nil {
		t.Fatal(err)
	}
	defer zf.Close()
	if zf.contentNamespace() != 'A' {
		t.Fatal("old files keep articles in A")
	}
	got, _ := zf.titlePrefix("Ly", 5)
	if len(got) != 1 || got[0].Path != "Lyon" {
		t.Errorf("%+v", got)
	}
}

func TestZimRejectsGarbage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.zim")
	os.WriteFile(p, bytes.Repeat([]byte{1}, 200), 0o644)
	if _, err := openZim(p); err == nil {
		t.Fatal("garbage accepted")
	}
}

// TestRealZim reads the DevDocs kubectl archive from Kiwix kept in
// testdata, a zstd-compressed ZIM 6.1 file as libzim writes them.
func TestRealZim(t *testing.T) {
	z, err := openZim("testdata/devdocs_en_kubectl.zim")
	if err != nil {
		t.Skipf("no real fixture: %v", err)
	}
	defer z.Close()
	if !z.newNamespaces() {
		t.Fatal("expected the ZIM 6.1 namespace scheme")
	}
	if z.metadata("Title") == "" || z.metadata("Language") != "eng" {
		t.Errorf("metadata: %q %q", z.metadata("Title"), z.metadata("Language"))
	}
	main, err := z.mainEntry()
	if err != nil {
		t.Fatal(err)
	}
	data, mime, err := z.content(main)
	if err != nil || !strings.HasPrefix(mime, "text/html") || len(data) == 0 {
		t.Fatalf("main page: %q %d %v", mime, len(data), err)
	}
	if n := z.articleCount(); n < 1 {
		t.Errorf("articleCount %d", n)
	}
	got, err := z.titlePrefix("Kubectl", 5)
	if err != nil || len(got) == 0 {
		t.Errorf("prefix search: %v %v", got, err)
	}
}
