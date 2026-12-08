package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type recorder struct {
	mu     sync.Mutex
	events []map[string]any
	got    chan struct{}
}

func newRecorder() *recorder { return &recorder{got: make(chan struct{}, 16)} }

func (r *recorder) emit(v any) error {
	raw, _ := json.Marshal(v)
	var m map[string]any
	json.Unmarshal(raw, &m)
	r.mu.Lock()
	r.events = append(r.events, m)
	r.mu.Unlock()
	r.got <- struct{}{}
	return nil
}

func (r *recorder) wait(t *testing.T) map[string]any {
	t.Helper()
	select {
	case <-r.got:
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.events[len(r.events)-1]
}

// describeReq is a describe request, with one horizontal stroke or none.
func describeReq(withStroke bool) []byte {
	var strokes [][]float64
	if withStroke {
		strokes = [][]float64{{10, 25, 40, 25}}
	}
	raw, _ := json.Marshal(map[string]any{"op": "describe", "width": 50, "height": 50, "lineWidth": 5, "strokes": strokes})
	return raw
}

func TestHandleDescribe(t *testing.T) {
	rec := newRecorder()
	a := &app{emit: rec.emit, describe: func(ctx context.Context, img []byte) (string, error) {
		return "Un chat.", nil
	}}
	a.handle(describeReq(true))
	ev := rec.wait(t)
	if ev["ev"] != "described" || ev["text"] != "Un chat." {
		t.Fatalf("event = %v", ev)
	}
	if _, ok := ev["ms"].(float64); !ok {
		t.Fatalf("missing ms: %v", ev)
	}
}

func TestHandleDescribeNoKey(t *testing.T) {
	t.Setenv("CROQUIS_KEY_FILE", filepath.Join(t.TempDir(), "absent"))
	rec := newRecorder()
	a := &app{emit: rec.emit}
	a.describe = a.describeWithClaude
	a.handle(describeReq(true))
	ev := rec.wait(t)
	if ev["ev"] != "error" || !strings.Contains(ev["message"].(string), keyPath) {
		t.Fatalf("event = %v", ev)
	}
}

func TestHandleDescribeNoStrokes(t *testing.T) {
	rec := newRecorder()
	a := &app{emit: rec.emit, describe: func(ctx context.Context, img []byte) (string, error) { return "x", nil }}
	a.handle(describeReq(false))
	if ev := rec.wait(t); ev["ev"] != "error" {
		t.Fatalf("event = %v", ev)
	}
}

func TestHandleDescribeBusy(t *testing.T) {
	rec := newRecorder()
	release := make(chan struct{})
	var calls atomic.Int32
	a := &app{emit: rec.emit, describe: func(ctx context.Context, img []byte) (string, error) {
		calls.Add(1)
		<-release
		return "ok", nil
	}}
	a.handle(describeReq(true))
	time.Sleep(50 * time.Millisecond)
	a.handle(describeReq(true))
	close(release)
	rec.wait(t)
	time.Sleep(50 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Fatalf("describe called %d times, want 1", n)
	}
}

func TestCancelCurrent(t *testing.T) {
	rec := newRecorder()
	a := &app{emit: rec.emit, describe: func(ctx context.Context, img []byte) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}
	a.handle(describeReq(true))
	time.Sleep(50 * time.Millisecond)
	a.cancelCurrent()
	if ev := rec.wait(t); ev["ev"] != "error" {
		t.Fatalf("event = %v", ev)
	}
}

func TestHandleDescribePanicBecomesError(t *testing.T) {
	rec := newRecorder()
	a := &app{emit: rec.emit, describe: func(ctx context.Context, img []byte) (string, error) {
		panic("boom")
	}}
	a.handle(describeReq(true))
	if ev := rec.wait(t); ev["ev"] != "error" {
		t.Fatalf("event = %v", ev)
	}
	// The app accepts a new request afterwards.
	a.describe = func(ctx context.Context, img []byte) (string, error) { return "ok", nil }
	a.handle(describeReq(true))
	if ev := rec.wait(t); ev["ev"] != "described" {
		t.Fatalf("event = %v", ev)
	}
}
