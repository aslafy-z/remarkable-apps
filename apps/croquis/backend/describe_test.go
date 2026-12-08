package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	img.Set(w/2, h/2, color.Gray{0})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sizeOf(t *testing.T, data []byte) (int, int) {
	t.Helper()
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width, cfg.Height
}

func TestPrepareImageDownscales(t *testing.T) {
	out, err := prepareImage(pngOf(t, 2000, 1500), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := sizeOf(t, out); w != 1024 || h != 768 {
		t.Fatalf("size = %dx%d, want 1024x768", w, h)
	}
}

func TestPrepareImageKeepsSmall(t *testing.T) {
	out, err := prepareImage(pngOf(t, 800, 600), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := sizeOf(t, out); w != 800 || h != 600 {
		t.Fatalf("size = %dx%d, want 800x600", w, h)
	}
}

func TestPrepareImageRejectsGarbage(t *testing.T) {
	if _, err := prepareImage([]byte("not a png"), 1024); err == nil {
		t.Fatal("want an error")
	}
}

// fakeAPI answers /v1/messages with body and records the request.
func fakeAPI(t *testing.T, status int, body string, got *map[string]any) *describer {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if got != nil {
			json.Unmarshal(raw, got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	c := anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0))
	return &describer{client: c, model: model}
}

const okBody = `{"id":"m","type":"message","role":"assistant","model":"claude-opus-5-5",
"content":[{"type":"text","text":"Un chat vu de face."}],
"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`

func TestDescribeSendsImageAndReturnsText(t *testing.T) {
	var req map[string]any
	d := fakeAPI(t, 200, okBody, &req)
	text, err := d.describe(context.Background(), pngOf(t, 100, 100))
	if err != nil {
		t.Fatal(err)
	}
	if text != "Un chat vu de face." {
		t.Fatalf("text = %q", text)
	}
	if req["model"] != "claude-opus-5-5" {
		t.Fatalf("model = %v", req["model"])
	}
	oc, _ := req["output_config"].(map[string]any)
	if oc["effort"] != "low" {
		t.Fatalf("output_config = %v", req["output_config"])
	}
	msgs := req["messages"].([]any)
	content := msgs[0].(map[string]any)["content"].([]any)
	img := content[0].(map[string]any)
	src := img["source"].(map[string]any)
	if img["type"] != "image" || src["media_type"] != "image/png" || src["data"] == "" {
		t.Fatalf("first block = %v", img)
	}
}

func TestDescribeRefusal(t *testing.T) {
	d := fakeAPI(t, 200, `{"id":"m","type":"message","role":"assistant","model":"claude-opus-5-5",
"content":[],"stop_reason":"refusal","usage":{"input_tokens":1,"output_tokens":0}}`, nil)
	if _, err := d.describe(context.Background(), pngOf(t, 10, 10)); !errors.Is(err, errRefused) {
		t.Fatalf("err = %v, want errRefused", err)
	}
}

func TestDescribeEmpty(t *testing.T) {
	d := fakeAPI(t, 200, `{"id":"m","type":"message","role":"assistant","model":"claude-opus-5-5",
"content":[],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":0}}`, nil)
	if _, err := d.describe(context.Background(), pngOf(t, 10, 10)); !errors.Is(err, errEmpty) {
		t.Fatalf("err = %v, want errEmpty", err)
	}
}

func TestFriendlyError(t *testing.T) {
	d := fakeAPI(t, 401, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, nil)
	_, authErr := d.describe(context.Background(), pngOf(t, 10, 10))
	if authErr == nil {
		t.Fatal("want an auth error")
	}
	cases := []struct {
		err  error
		want string
	}{
		{errNoKey, keyPath},
		{errRefused, "refusé"},
		{errEmpty, "rien répondu"},
		{authErr, "clé"},
		{context.DeadlineExceeded, "trop de temps"},
		{errors.New("dial tcp: lookup api.anthropic.com: no such host"), "réseau"},
	}
	for _, c := range cases {
		if got := friendlyError(c.err); !strings.Contains(got, c.want) {
			t.Errorf("friendlyError(%v) = %q, want it to contain %q", c.err, got, c.want)
		}
	}
}
