package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu     sync.Mutex
	events []map[string]any
}

func (r *recorder) emit(v any) error {
	raw, _ := json.Marshal(v)
	var m map[string]any
	json.Unmarshal(raw, &m)
	r.mu.Lock()
	r.events = append(r.events, m)
	r.mu.Unlock()
	return nil
}

// waitFor returns the first event of that kind, polling for 5 s.
func (r *recorder) waitFor(t *testing.T, ev string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		for _, e := range r.events {
			if e["ev"] == ev {
				r.mu.Unlock()
				return e
			}
		}
		r.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no %q event; got %v", ev, r.kinds())
	return nil
}

func (r *recorder) kinds() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var k []string
	for _, e := range r.events {
		k = append(k, e["ev"].(string))
	}
	return k
}

func (r *recorder) reset() {
	r.mu.Lock()
	r.events = nil
	r.mu.Unlock()
}

// keys returns the keys added minus the keys removed so far.
func (r *recorder) keys() map[string]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	shown := map[string]bool{}
	for _, e := range r.events {
		switch e["ev"] {
		case "reset":
			shown = map[string]bool{}
		case "add":
			for _, it := range e["items"].([]any) {
				shown[it.(map[string]any)["key"].(string)] = true
			}
		case "rm":
			for _, k := range e["keys"].([]any) {
				delete(shown, k.(string))
			}
		}
	}
	return shown
}

// fakeClaude serves the Messages streaming API, sending the answer in
// small chunks; gate, when set, blocks after the first chunk.
type fakeClaude struct {
	answer string
	gate   chan struct{}
	mu     sync.Mutex
	bodies []map[string]any
}

func (f *fakeClaude) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodHead {
		return
	}
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	json.Unmarshal(raw, &body)
	f.mu.Lock()
	f.bodies = append(f.bodies, body)
	f.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	fl := w.(http.Flusher)
	send := func(typ, data string) {
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ, data)
		fl.Flush()
	}
	send("message_start", `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":2000,"output_tokens":1}}}`)
	send("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
	for i := 0; i < len(f.answer); i += 20 {
		chunk, _ := json.Marshal(f.answer[i:min(i+20, len(f.answer))])
		send("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":`+string(chunk)+`}}`)
		if i == 0 && f.gate != nil {
			select {
			case <-f.gate:
			case <-r.Context().Done():
				return
			}
		}
	}
	send("content_block_stop", `{"type":"content_block_stop","index":0}`)
	send("message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":400}}`)
	send("message_stop", `{"type":"message_stop"}`)
}

func testApp(t *testing.T, fc *fakeClaude, imgHandler http.Handler) (*app, *recorder) {
	t.Helper()
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	os.WriteFile(key, []byte("test-key\n"), 0o600)
	ce := newClaudeEngine(key)
	if fc != nil {
		srv := httptest.NewServer(fc)
		t.Cleanup(srv.Close)
		ce.baseURL = srv.URL
	}
	ie := newImageEngine(filepath.Join(dir, "absent-key"))
	if imgHandler != nil {
		srv := httptest.NewServer(imgHandler)
		t.Cleanup(srv.Close)
		ie = newImageEngine(key)
		ie.url = srv.URL
	}
	st := newStore(filepath.Join(dir, "data"), filepath.Join(dir, "exports"))
	st.minFreeFS = 0
	a := newApp(st, newBudget(filepath.Join(dir, "budget.json"), 1, 1), ce, ie)
	rec := &recorder{}
	a.emit = rec.emit
	recorders[a] = rec
	return a, rec
}

func op(a *app, v map[string]any) {
	raw, _ := json.Marshal(v)
	a.handle(raw)
}

// stroke plays a pen stroke: the frontend draws it itself, then sends it.
func stroke(a *app, at int64, pts []float64) {
	if rec, ok := recorders[a]; ok {
		rec.emit(map[string]any{"ev": "add", "items": []any{map[string]any{"key": fmt.Sprintf("s%d", at)}}})
	}
	op(a, map[string]any{"op": "stroke", "pts": pts, "t": times(len(pts)/2, 10), "at": at})
}

var recorders = map[*app]*recorder{}

func TestSuggestStreamsAndRevises(t *testing.T) {
	fc := &fakeClaude{answer: "<svg viewBox=\"0 0 602 936\"><desc>keep -; maison</desc>\n<line x1=\"10\" y1=\"10\" x2=\"50\" y2=\"10\"/>\n<path d=\"M0 0 L5 5\" class=\"h\"/>\n</svg>"}
	a, rec := testApp(t, fc, nil)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 1, "engine": "a"})
	done := rec.waitFor(t, "done")
	if done["elements"].(float64) != 2 || done["cancelled"] != false {
		t.Fatalf("done = %v", done)
	}
	keys := rec.keys()
	if !keys["s1000"] || !keys["p1"] || !keys["p2"] || len(keys) != 3 {
		t.Fatalf("keys = %v", keys)
	}
	// The request asked for Haiku, no thinking, low effort, with the image.
	body := fc.bodies[0]
	if body["model"] != "claude-haiku-5-5" || body["thinking"].(map[string]any)["type"] != "disabled" ||
		body["output_config"].(map[string]any)["effort"] != "low" {
		t.Fatalf("request = %v", body)
	}
	// Coordinates come back in canvas pixels.
	a.mu.Lock()
	el := a.ss.Pending.Elements[0]
	if el.Polys[0][0] != 20 || el.Polys[0][2] != 100 || a.ss.Pending.Subject != "maison" {
		t.Fatalf("element = %+v", el)
	}
	a.mu.Unlock()

	// A second answer keeps p1 only and adds one element.
	fc.answer = "<svg><desc>keep a1; maison</desc>\n<circle cx=\"100\" cy=\"100\" r=\"10\"/>\n</svg>"
	rec.reset()
	stroke(a, 5000, line(100, 200, 300, 200, 10))
	op(a, map[string]any{"op": "suggest", "id": 2, "engine": "a"})
	rec.waitFor(t, "done")
	if rm := rec.waitFor(t, "rm"); len(rm["keys"].([]any)) != 1 || rm["keys"].([]any)[0] != "p2" {
		t.Fatalf("rm = %v", rm)
	}
	text := fc.bodies[1]["messages"].([]any)[0].(map[string]any)["content"].([]any)[1].(map[string]any)["text"].(string)
	if !strings.Contains(text, `<line id="a1"`) || !strings.Contains(text, "s2 new") || strings.Contains(text, "s1 new") {
		t.Fatalf("prompt:\n%s", text)
	}
	if v := a.budget.view(); v.CountA != 2 || v.SpentA < 0.00079 {
		t.Fatalf("budget = %+v", v)
	}
}

func TestPenDownCancelsKeepsPartial(t *testing.T) {
	fc := &fakeClaude{answer: "<desc>keep -; x</desc><line x1=\"1\" y1=\"1\" x2=\"9\" y2=\"9\"/>\n<line x1=\"2\" y1=\"2\" x2=\"8\" y2=\"8\"/>", gate: make(chan struct{})}
	a, rec := testApp(t, fc, nil)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 7, "engine": "a"})
	rec.waitFor(t, "req")
	time.Sleep(100 * time.Millisecond)
	op(a, map[string]any{"op": "cancel"})
	if c := rec.waitFor(t, "cancelled"); c["id"].(float64) != 7 {
		t.Fatalf("%v", c)
	}
	close(fc.gate)
	time.Sleep(200 * time.Millisecond)
	for _, k := range rec.kinds() {
		if k == "error" {
			t.Fatalf("cancel reported as error: %v", rec.kinds())
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		t.Fatal("request still marked running")
	}
}

func TestAcceptRejectUndoRedo(t *testing.T) {
	fc := &fakeClaude{answer: "<desc>keep -; x</desc><line x1=\"1\" y1=\"1\" x2=\"9\" y2=\"9\"/>"}
	a, rec := testApp(t, fc, nil)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 1, "engine": "a"})
	rec.waitFor(t, "done")
	op(a, map[string]any{"op": "accept"})
	if k := rec.keys(); !k["g1"] || k["p1"] {
		t.Fatalf("after accept %v", k)
	}
	op(a, map[string]any{"op": "undo"})
	if k := rec.keys(); k["g1"] || !k["p1"] {
		t.Fatalf("after undo %v", k)
	}
	op(a, map[string]any{"op": "reject"})
	if k := rec.keys(); k["p1"] || !k["s1000"] {
		t.Fatalf("after reject %v", k)
	}
	a.mu.Lock()
	rej := a.ss.Rejected
	a.mu.Unlock()
	if rej != "x" {
		t.Fatalf("rejected = %q", rej)
	}
	op(a, map[string]any{"op": "clear"})
	if k := rec.keys(); len(k) != 0 {
		t.Fatalf("after clear %v", k)
	}
	op(a, map[string]any{"op": "undo"})
	op(a, map[string]any{"op": "undo"})
	op(a, map[string]any{"op": "redo"})
	if k := rec.keys(); !k["s1000"] || k["p1"] {
		t.Fatalf("after undo undo redo %v", k)
	}
}

func TestSessionsSaveLoad(t *testing.T) {
	a, rec := testApp(t, nil, nil)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	first := a.ss.ID
	op(a, map[string]any{"op": "flush"})
	if _, err := os.Stat(a.store.dir(first)); err == nil {
		t.Fatal("empty session written")
	}
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "flush"})
	if _, err := os.Stat(a.store.file(first, "thumb.png")); err != nil {
		t.Fatal("no thumbnail")
	}
	time.Sleep(2 * time.Millisecond)
	op(a, map[string]any{"op": "new"})
	if k := rec.keys(); len(k) != 0 {
		t.Fatalf("new session shows %v", k)
	}
	stroke(a, 2000, line(100, 300, 300, 300, 10))
	op(a, map[string]any{"op": "sessions"})
	op(a, map[string]any{"op": "load", "session": first})
	if k := rec.keys(); !k["s1000"] || k["s2000"] {
		t.Fatalf("loaded %v", k)
	}
	rec.reset()
	op(a, map[string]any{"op": "sessions"})
	list := rec.waitFor(t, "sessions")["items"].([]any)
	if len(list) != 2 {
		t.Fatalf("sessions = %v", list)
	}
	op(a, map[string]any{"op": "export", "pending": true})
	path := rec.waitFor(t, "exported")["path"].(string)
	if info, err := os.Stat(path); err != nil || info.Size() < 100 {
		t.Fatalf("export %s: %v", path, err)
	}
	// A fresh frontend gets everything again after a reset.
	rec.reset()
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	if k := rec.keys(); !k["s1000"] {
		t.Fatalf("reopen %v", k)
	}
}

func TestStorageBudgetRefusesSave(t *testing.T) {
	a, rec := testApp(t, nil, nil)
	a.store.maxBytes = 10
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "flush"})
	if n := rec.waitFor(t, "notice"); !strings.Contains(n["message"].(string), "Stockage plein") {
		t.Fatalf("%v", n)
	}
}

func TestBudgetRefuses(t *testing.T) {
	a, rec := testApp(t, &fakeClaude{answer: "<desc>keep -; x</desc>"}, nil)
	a.budget.limitA = 0.001
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 1, "engine": "a"})
	if e := rec.waitFor(t, "error"); e["code"] != "budget" {
		t.Fatalf("%v", e)
	}
}

func TestNoKey(t *testing.T) {
	a, rec := testApp(t, nil, nil)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 1, "engine": "b"})
	if e := rec.waitFor(t, "error"); e["code"] != "nokey" {
		t.Fatalf("%v", e)
	}
	st := rec.waitFor(t, "state")
	if st["engineA"] != true || st["engineB"] != false {
		t.Fatalf("state = %v", st)
	}
}

func TestImageEngine(t *testing.T) {
	// The fake model returns the reference with an extra black square.
	var got map[string]any
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &got)
		img := image.NewGray(image.Rect(0, 0, 832, 1248))
		for i := range img.Pix {
			img.Pix[i] = 250
		}
		for y := 600; y < 700; y++ {
			for x := 400; x < 420; x++ {
				img.SetGray(x, y, color.Gray{0})
			}
		}
		var buf bytes.Buffer
		png.Encode(&buf, img)
		json.NewEncoder(w).Encode(map[string]any{
			"data":  []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(buf.Bytes()), "media_type": "image/png"}},
			"usage": map[string]any{"cost": 0.035},
		})
	})
	a, rec := testApp(t, nil, h)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 3, "engine": "b"})
	done := rec.waitFor(t, "done")
	if done["cost"].(float64) != 0.035 {
		t.Fatalf("%v", done)
	}
	if got["model"] != imageModel || got["aspect_ratio"] != "2:3" || len(got["input_references"].([]any)) != 1 {
		t.Fatalf("request = %v", got)
	}
	a.mu.Lock()
	p := a.ss.Pending
	path := a.store.file(a.ss.ID, p.Image)
	a.mu.Unlock()
	f, _ := os.Open(path)
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	// Square at about (410,650)*1.5 on the canvas is ink, the page is clear.
	if _, _, _, al := img.At(615, 975).RGBA(); al < 0x8000 {
		t.Fatalf("square alpha %x", al)
	}
	if _, _, _, al := img.At(900, 300).RGBA(); al != 0 {
		t.Fatalf("paper alpha %x", al)
	}
	if k := rec.keys(); !k["P:"+p.Image] {
		t.Fatalf("keys %v", k)
	}
	op(a, map[string]any{"op": "accept"})
	accepted := func() []string {
		var g []string
		for k := range rec.keys() {
			if strings.HasPrefix(k, "G:") {
				g = append(g, k)
			}
		}
		return g
	}
	if g := accepted(); len(g) != 1 || rec.keys()["P:"+p.Image] {
		t.Fatalf("keys after accept %v", rec.keys())
	}
	// A second accepted image is merged into the same single layer.
	rec.reset()
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	op(a, map[string]any{"op": "suggest", "id": 4, "engine": "b"})
	rec.waitFor(t, "done")
	op(a, map[string]any{"op": "accept"})
	if g := accepted(); len(g) != 1 {
		t.Fatalf("accepted layers %v", g)
	}
	// Undo brings back the previous single layer and the pending image.
	op(a, map[string]any{"op": "undo"})
	if g := accepted(); len(g) != 1 {
		t.Fatalf("after undo %v", g)
	}
}

func TestImageLayerTransparentBackground(t *testing.T) {
	ss := &Session{Width: 120, Height: 180}
	gen := image.NewNRGBA(image.Rect(0, 0, 80, 120)) // fully transparent
	for y := 50; y < 60; y++ {
		for x := 30; x < 40; x++ {
			gen.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 255})
		}
	}
	full, _ := imageLayer(ss, gen)
	img, err := png.Decode(bytes.NewReader(full))
	if err != nil {
		t.Fatal(err)
	}
	ink := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, al := img.At(x, y).RGBA(); al > 0x8000 {
				ink++
			}
		}
	}
	if ink == 0 || ink > int(maxInkShare*float64(120*180))+1 {
		t.Fatalf("%d ink pixels", ink)
	}
}

func TestImageLayerCapsInk(t *testing.T) {
	ss := &Session{Width: 120, Height: 180}
	gen := image.NewGray(image.Rect(0, 0, 80, 120)) // all black
	full, _ := imageLayer(ss, gen)
	img, _ := png.Decode(bytes.NewReader(full))
	ink := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, al := img.At(x, y).RGBA(); al > 0 {
				ink++
			}
		}
	}
	if ink > int(maxInkShare*float64(120*180))+1 {
		t.Fatalf("%d ink pixels on a black answer", ink)
	}
}

func TestCutStreamIsCharged(t *testing.T) {
	fc := &fakeClaude{answer: strings.Repeat("<line x1=\"1\" y1=\"1\" x2=\"9\" y2=\"9\"/>\n", 3), gate: make(chan struct{})}
	a, rec := testApp(t, fc, nil)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 1, "engine": "s"})
	rec.waitFor(t, "req")
	time.Sleep(100 * time.Millisecond)
	op(a, map[string]any{"op": "cancel"})
	close(fc.gate)
	deadline := time.Now().Add(5 * time.Second)
	for a.budget.view().CountA == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	// Sonnet: the input (counted or estimated) plus at least the thinking
	// allowance, never zero output.
	if v := a.budget.view(); v.SpentA < usageCost(sonnetModel, 500, cutThinkingTokens) {
		t.Fatalf("cut stream charged $%f", v.SpentA)
	}
}

func TestOffPageElementClamped(t *testing.T) {
	fc := &fakeClaude{answer: "<desc>keep -; x</desc><line x1=\"-500\" y1=\"10\" x2=\"50000\" y2=\"10\"/><line x1=\"1e300\" y1=\"0\" x2=\"1\" y2=\"1\"/>"}
	a, rec := testApp(t, fc, nil)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 1, "engine": "a"})
	if d := rec.waitFor(t, "done"); d["elements"].(float64) != 1 {
		t.Fatalf("%v", d)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.ss.Pending.Elements[0].Polys[0]
	if p[0] != 0 || p[2] != 1204 {
		t.Fatalf("not clamped: %v", p)
	}
}

func TestFailedSaveKeepsSession(t *testing.T) {
	a, rec := testApp(t, nil, nil)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	id := a.ss.ID
	a.store.maxBytes = 10
	op(a, map[string]any{"op": "new"})
	rec.waitFor(t, "notice")
	if a.ss.ID != id || len(a.ss.Strokes) != 1 {
		t.Fatal("switched away from an unsaved session")
	}
}

func TestLargeSessionChunked(t *testing.T) {
	a, rec := testApp(t, nil, nil)
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	for i := 0; i < 400; i++ {
		stroke(a, int64(1000+i), line(10, float64(i), 1100, float64(i)+500, 200))
	}
	rec.reset()
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	rec.mu.Lock()
	for _, e := range rec.events {
		raw, _ := json.Marshal(e)
		if len(raw) > 170000 {
			t.Fatalf("event of %d bytes", len(raw))
		}
	}
	rec.mu.Unlock()
	if n := len(rec.keys()); n != 400 {
		t.Fatalf("%d keys", n)
	}
}

var (
	promptsMu    sync.Mutex
	imagePrompts []string
)

// fakeImage answers the Images API with a plain picture after delay, or
// with an error status.
func fakeImage(delay time.Duration, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req imageRequest
		json.Unmarshal(raw, &req)
		promptsMu.Lock()
		imagePrompts = append(imagePrompts, req.Prompt)
		promptsMu.Unlock()
		time.Sleep(delay)
		if status != 0 {
			w.WriteHeader(status)
			w.Write([]byte(`{"error":{"message":"boom"}}`))
			return
		}
		img := image.NewGray(image.Rect(0, 0, 832, 1248))
		for i := range img.Pix {
			img.Pix[i] = 255
		}
		for y := 600; y < 700; y++ {
			img.SetGray(410, y, color.Gray{0})
		}
		var buf bytes.Buffer
		png.Encode(&buf, img)
		json.NewEncoder(w).Encode(map[string]any{
			"data":  []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(buf.Bytes())}},
			"usage": map[string]any{"cost": 0.0339},
		})
	})
}

func TestHybridLinesThenImage(t *testing.T) {
	fc := &fakeClaude{answer: "<desc>keep -; maison</desc>\n<line x1=\"10\" y1=\"10\" x2=\"50\" y2=\"10\"/>\n"}
	a, rec := testApp(t, fc, fakeImage(300*time.Millisecond, 0))
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 1, "engine": "b"})
	// The lines show before the image arrives.
	deadline := time.Now().Add(5 * time.Second)
	for !rec.keys()["p1"] && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !rec.keys()["p1"] {
		t.Fatalf("no line before the image: %v", rec.keys())
	}
	d := rec.waitFor(t, "done")
	if d["elements"].(float64) != 1 || d["cost"].(float64) != 0.0339 {
		t.Fatalf("done = %v", d)
	}
	keys := rec.keys()
	image := ""
	for k := range keys {
		if strings.HasPrefix(k, "P:") {
			image = k
		}
	}
	if image == "" || keys["p1"] {
		t.Fatalf("image did not replace the lines: %v", keys)
	}
	a.mu.Lock()
	subject := a.ss.Pending.Subject
	a.mu.Unlock()
	if subject != "maison" {
		t.Fatalf("subject %q", subject)
	}
	if v := a.budget.view(); v.CountA != 1 || v.CountB != 1 {
		t.Fatalf("budget %+v", v)
	}
	if !strings.Contains(imagePrompts[len(imagePrompts)-1], "The sketch shows: maison.") {
		t.Fatalf("image prompt %q", imagePrompts[len(imagePrompts)-1])
	}
}

func TestHybridImageFailureKeepsLines(t *testing.T) {
	fc := &fakeClaude{answer: "<desc>keep -; maison</desc>\n<line x1=\"10\" y1=\"10\" x2=\"50\" y2=\"10\"/>\n"}
	a, rec := testApp(t, fc, fakeImage(50*time.Millisecond, 500))
	op(a, map[string]any{"op": "open", "width": 1204, "height": 1872})
	stroke(a, 1000, line(100, 100, 300, 100, 10))
	op(a, map[string]any{"op": "suggest", "id": 1, "engine": "b"})
	d := rec.waitFor(t, "done")
	if d["elements"].(float64) != 1 {
		t.Fatalf("done = %v", d)
	}
	if n := rec.waitFor(t, "notice"); !strings.Contains(n["message"].(string), "lignes gardées") {
		t.Fatalf("notice = %v", n)
	}
	if !rec.keys()["p1"] {
		t.Fatalf("lines lost: %v", rec.keys())
	}
}

func TestBudgetKeepsOtherWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	app := newBudget(path, 1, 1)
	app.add(engineSonnet, 0.01)
	cli := newBudget(path, 1, 1)
	cli.add(engineImage, 0.03)
	app.add(engineSonnet, 0.01)
	if v := newBudget(path, 1, 1).view(); v.SpentB != 0.03 || v.CountA != 2 {
		t.Fatalf("%+v", v)
	}
}
