package main

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// testApp serves a library holding the sample archive over a socket pair,
// as AppLoad would, and returns the AppLoad end.
func testApp(t *testing.T) (*app, int) {
	t.Helper()
	dir := t.TempDir()
	src := sampleZimPath(t)
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	zimDir := filepath.Join(dir, "zim")
	os.MkdirAll(zimDir, 0o755)
	os.WriteFile(filepath.Join(zimDir, "exemple.zim"), data, 0o644)
	a := newApp(zimDir, filepath.Join(dir, "cache"), filepath.Join(dir, "state"), filepath.Join(dir, "img"))
	c, peer := socketPair(t)
	a.emit = func(v any) error {
		body, err := encodeEvent(v)
		if err != nil {
			return err
		}
		return c.send(msgApp, body)
	}
	go receive(c, func(typ int32, body []byte) {
		switch typ {
		case msgNewCoordinator:
			a.emit(readyEvent{Ev: "ready"})
		case msgApp:
			a.handle(body)
		}
	})
	return a, peer
}

func sampleZimPath(t *testing.T) string {
	t.Helper()
	z := sampleZim(t, 1, true)
	return z.f.Name()
}

// readEvent reads one message as AppLoad does: a header record, then the
// body record.
func readEvent(t *testing.T, fd int) map[string]any {
	t.Helper()
	syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &syscall.Timeval{Sec: 5})
	header := make([]byte, headerSize)
	n, err := syscall.Read(fd, header)
	if err != nil || n != headerSize {
		t.Fatalf("header: %d %v", n, err)
	}
	if typ := int32(binary.LittleEndian.Uint32(header)); typ != msgApp {
		t.Fatalf("type %d", typ)
	}
	length := int(binary.LittleEndian.Uint32(header[4:]))
	if length > 180224 {
		t.Fatalf("record of %d bytes exceeds the socket cap", length)
	}
	body := make([]byte, length)
	if n, err = syscall.Read(fd, body); err != nil || n != length {
		t.Fatalf("body: %d %v", n, err)
	}
	var ev map[string]any
	if err := json.Unmarshal(body, &ev); err != nil {
		t.Fatal(err)
	}
	return ev
}

// waitEvent reads events until one named ev arrives.
func waitEvent(t *testing.T, fd int, ev string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got := readEvent(t, fd)
		if got["ev"] == ev {
			return got
		}
	}
	t.Fatalf("no %q event", ev)
	return nil
}

func ask(t *testing.T, fd int, body string) {
	t.Helper()
	sendLikeAppLoad(t, fd, msgApp, body)
}

func TestProtocolEndToEnd(t *testing.T) {
	_, peer := testApp(t)

	sendLikeAppLoad(t, peer, msgNewCoordinator, "1")
	waitEvent(t, peer, "ready")

	ask(t, peer, `{"op":"library","req":1}`)
	lib := waitEvent(t, peer, "library")
	books := lib["books"].([]any)
	if len(books) != 1 {
		t.Fatalf("books: %v", books)
	}
	b := books[0].(map[string]any)
	if b["id"] != "exemple" || b["title"] != "Exemple" || b["lang"] != "fra" || b["articles"].(float64) != 7 {
		t.Errorf("book: %v", b)
	}

	ask(t, peer, `{"op":"search","req":2,"q":"etat","zim":""}`)
	res := waitEvent(t, peer, "results")
	items := res["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["title"] != "État" {
		t.Errorf("results: %v", items)
	}

	ask(t, peer, `{"op":"search","req":3,"q":"ville l"}`)
	res = waitEvent(t, peer, "results")
	items = res["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["to"] != "Paris" {
		t.Errorf("redirect result: %v", items)
	}

	ask(t, peer, `{"op":"article","req":4,"zim":"exemple","path":"","imgw":1000,"imgh":1400}`)
	doc := waitEvent(t, peer, "doc")
	if doc["req"].(float64) != 4 || doc["title"] != "Accueil" || doc["path"] != "C/Accueil" || doc["last"] != true {
		t.Errorf("main page: %v", doc)
	}

	ask(t, peer, `{"op":"article","req":5,"zim":"exemple","path":"C/Ville_lumière"}`)
	doc = waitEvent(t, peer, "doc")
	if doc["path"] != "C/Paris" {
		t.Errorf("redirect not followed: %v", doc["path"])
	}

	ask(t, peer, `{"op":"article","req":6,"zim":"exemple","link":"C%2FParme#Histoire"}`)
	doc = waitEvent(t, peer, "doc")
	if doc["path"] != "C/Parme" || doc["frag"] != "Histoire" {
		t.Errorf("link: %v %v", doc["path"], doc["frag"])
	}

	ask(t, peer, `{"op":"bookmark","zim":"exemple","path":"C/Parme","title":"Parme","source":"Exemple","on":true}`)
	if ev := waitEvent(t, peer, "bookmark"); ev["on"] != true {
		t.Errorf("bookmark: %v", ev)
	}
	ask(t, peer, `{"op":"bookmarks","req":7}`)
	list := waitEvent(t, peer, "list")
	if items := list["items"].([]any); len(items) != 1 || items[0].(map[string]any)["path"] != "C/Parme" {
		t.Errorf("bookmarks: %v", list)
	}
	ask(t, peer, `{"op":"history","req":8}`)
	list = waitEvent(t, peer, "list")
	if items := list["items"].([]any); len(items) != 3 || items[0].(map[string]any)["path"] != "C/Parme" {
		t.Errorf("history: %v", list)
	}

	ask(t, peer, `{"op":"browse","req":9,"zim":"exemple","letter":"P","limit":2}`)
	br := waitEvent(t, peer, "browse")
	entries := br["items"].([]any)
	if len(entries) != 2 || entries[0].(map[string]any)["title"] != "Paris" || br["total"].(float64) != 7 {
		t.Errorf("browse: %v", br)
	}

	ask(t, peer, `{"op":"article","req":10,"zim":"exemple","path":"C/Absent"}`)
	if ev := waitEvent(t, peer, "error"); ev["req"].(float64) != 10 || !strings.Contains(ev["message"].(string), "introuvable") {
		t.Errorf("error: %v", ev)
	}
}

// TestLongArticleSlices checks that a long article arrives in slices that
// each fit in one socket record, in order, the last one flagged.
func TestLongArticleSlices(t *testing.T) {
	var body strings.Builder
	for i := range 3000 {
		body.WriteString("<p>Paragraphe numéro " + itoa(i) + " avec du texte pour remplir la ligne.</p>")
	}
	z := testZim{minor: 1, clusters: []byte{compZstd}, mainPath: "C/Long",
		entries: []testEntry{{ns: 'C', path: "Long", mime: "text/html", data: page(body.String())}}}
	path := writeTestZim(t, z)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "zim"), 0o755)
	data, _ := os.ReadFile(path)
	os.WriteFile(filepath.Join(dir, "zim", "long.zim"), data, 0o644)

	a := newApp(filepath.Join(dir, "zim"), filepath.Join(dir, "cache"), filepath.Join(dir, "state"), filepath.Join(dir, "img"))
	var events []docEvent
	a.emit = func(v any) error {
		if ev, ok := v.(docEvent); ok {
			body, _ := encodeEvent(ev)
			if len(body) > maxRecordLength {
				t.Errorf("slice %d is %d bytes", ev.Seq, len(body))
			}
			events = append(events, ev)
		}
		return nil
	}
	a.lib.scan()
	if err := a.run(t.Context(), request{Op: "article", Req: 1, Book: "long"}); err != nil {
		t.Fatal(err)
	}
	total := 0
	for i, ev := range events {
		if ev.Seq != i || ev.Last != (i == len(events)-1) {
			t.Errorf("slice %d: seq %d last %v", i, ev.Seq, ev.Last)
		}
		total += len(ev.Blocks)
	}
	if len(events) < 3 || total != 3000 {
		t.Errorf("%d slices, %d blocks", len(events), total)
	}
	if len(events[0].Blocks) > 200 {
		t.Errorf("first slice too large for a quick first page: %d blocks", len(events[0].Blocks))
	}
}
