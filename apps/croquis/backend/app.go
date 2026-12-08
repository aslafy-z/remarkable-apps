package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const requestTimeout = 60 * time.Second

var errNoStrokes = errors.New("no strokes")

// request asks for a description of the strokes drawn on a canvas of
// Width x Height pixels.
type request struct {
	Op        string      `json:"op"`
	Width     int         `json:"width"`
	Height    int         `json:"height"`
	LineWidth float64     `json:"lineWidth"`
	Strokes   [][]float64 `json:"strokes"`
}

type readyEvent struct {
	Ev string `json:"ev"`
}

type describedEvent struct {
	Ev   string `json:"ev"`
	Text string `json:"text"`
	Ms   int64  `json:"ms"`
}

type errorEvent struct {
	Ev      string `json:"ev"`
	Message string `json:"message"`
}

// app runs one description at a time; requests that arrive meanwhile are
// dropped, since the frontend disables Décrire while it waits.
type app struct {
	emit     func(v any) error
	describe func(ctx context.Context, img []byte) (string, error)

	mu     sync.Mutex
	cancel context.CancelFunc
}

func (a *app) handle(body []byte) {
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		log.Printf("bad request: %v", err)
		return
	}
	if req.Op != "describe" {
		log.Printf("unknown op %q", req.Op)
		return
	}
	a.mu.Lock()
	if a.cancel != nil {
		a.mu.Unlock()
		log.Printf("describe already running, request dropped")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	a.cancel = cancel
	a.mu.Unlock()

	go func() {
		defer func() {
			a.mu.Lock()
			a.cancel = nil
			a.mu.Unlock()
			cancel()
		}()
		start := time.Now()
		text, err := a.runSafe(ctx, req)
		var ev any
		if err != nil {
			log.Printf("describe: %v", err)
			ev = errorEvent{Ev: "error", Message: friendlyError(err)}
		} else {
			ev = describedEvent{Ev: "described", Text: text, Ms: time.Since(start).Milliseconds()}
		}
		if err := a.emit(ev); err != nil {
			log.Printf("send: %v", err)
		}
	}()
}

// describePNG scales the drawing down and asks for its description.
func (a *app) describePNG(ctx context.Context, raw []byte) (string, error) {
	img, err := prepareImage(raw, maxSide)
	if err != nil {
		return "", err
	}
	return a.describe(ctx, img)
}

// runSafe turns a panic into an error: a backend that exits makes
// AppLoad crash the whole tablet UI.
func (a *app) runSafe(ctx context.Context, req request) (text string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	if len(req.Strokes) == 0 {
		return "", errNoStrokes
	}
	png, err := renderStrokes(req.Width, req.Height, req.Strokes, req.LineWidth)
	if err != nil {
		return "", err
	}
	return a.describePNG(ctx, png)
}

// cancelCurrent stops the running description, if any.
func (a *app) cancelCurrent() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}

// describeWithClaude reads the key at each call and asks Claude.
func (a *app) describeWithClaude(ctx context.Context, img []byte) (string, error) {
	key, err := readKey(keyFile())
	if err != nil {
		return "", err
	}
	d := &describer{
		client: anthropic.NewClient(option.WithAPIKey(key), option.WithMaxRetries(1)),
		model:  model,
	}
	return d.describe(ctx, img)
}
