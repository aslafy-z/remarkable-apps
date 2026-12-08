package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// modelID is the small model that writes every scene.
const modelID = "claude-haiku-5-5"

// maxTokens caps one answer. A scene is about 2 000 to 4 000 tokens.
const maxTokens = 6000

// Request is one call to the model.
type Request struct {
	User string
	// Optional PNG shown to the model before the text.
	Image []byte
}

// Usage is what a call consumed.
type Usage struct {
	In, Out, CacheRead, CacheWrite int
}

// Tokens counted against the daily budget.
func (u Usage) Tokens() int { return u.In + u.Out + u.CacheRead + u.CacheWrite }

// CostMicro in millionths of a dollar at Claude Haiku 5.5 prices:
// 0.10 USD per million input tokens, 0.50 per million output tokens,
// cache reads at a tenth of input and cache writes at 1.25 times input.
func (u Usage) CostMicro() int {
	return (u.In*100 + u.Out*500 + u.CacheRead*10 + u.CacheWrite*125) / 1000
}

// Model streams the text of one answer to onText.
type Model interface {
	Stream(ctx context.Context, req Request, onText func(string)) (Usage, error)
}

// keyPath holds the Anthropic key, shared with the Croquis app.
const keyPath = "/home/root/.config/croquis/anthropic-key"

// proxyPath optionally holds an HTTP proxy URL (http://host:port) used to
// reach the API, for tests over the USB link while the tablet has no Wi-Fi.
const proxyPath = "/home/root/.config/monde/proxy"

var errNoKey = errors.New("no API key")

func readKey() (string, error) {
	path := keyPath
	if p := os.Getenv("MONDE_KEY_FILE"); p != "" {
		path = p
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errNoKey
		}
		return "", err
	}
	k := strings.TrimSpace(string(raw))
	if k == "" {
		return "", errNoKey
	}
	return k, nil
}

func httpClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	if raw, err := os.ReadFile(proxyPath); err == nil {
		if u, err := url.Parse(strings.TrimSpace(string(raw))); err == nil && u.Host != "" {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	tr.ResponseHeaderTimeout = 30 * time.Second
	return &http.Client{Transport: tr}
}

// effort is low by default; MONDE_EFFORT overrides it for comparisons.
func effort() anthropic.OutputConfigEffort {
	if v := os.Getenv("MONDE_EFFORT"); v != "" {
		return anthropic.OutputConfigEffort(v)
	}
	return anthropic.OutputConfigEffortLow
}

// Claude is the Model backed by the Anthropic API.
type Claude struct{}

func (Claude) Stream(ctx context.Context, req Request, onText func(string)) (Usage, error) {
	key, err := readKey()
	if err != nil {
		return Usage{}, err
	}
	client := anthropic.NewClient(
		option.WithAPIKey(key),
		option.WithHTTPClient(httpClient()),
		option.WithMaxRetries(1),
	)
	var content []anthropic.ContentBlockParamUnion
	if len(req.Image) > 0 {
		content = append(content, anthropic.NewImageBlockBase64("image/png", base64.StdEncoding.EncodeToString(req.Image)))
	}
	content = append(content, anthropic.NewTextBlock(req.User))
	stream := client.Messages.NewStreaming(ctx, anthropic.MessageNewParams{
		Model:     modelID,
		MaxTokens: maxTokens,
		System: []anthropic.TextBlockParam{{
			Text:         systemPrompt,
			CacheControl: anthropic.NewCacheControlEphemeralParam(),
		}},
		// Speed matters more than depth here: no thinking, low effort.
		Thinking:     anthropic.ThinkingConfigParamUnion{OfDisabled: &anthropic.ThinkingConfigDisabledParam{}},
		OutputConfig: anthropic.OutputConfigParam{Effort: effort()},
		Messages:     []anthropic.MessageParam{anthropic.NewUserMessage(content...)},
	})
	defer stream.Close()
	msg := anthropic.Message{}
	for stream.Next() {
		ev := stream.Current()
		_ = msg.Accumulate(ev)
		if d, ok := ev.AsAny().(anthropic.ContentBlockDeltaEvent); ok {
			if t, ok := d.Delta.AsAny().(anthropic.TextDelta); ok {
				onText(t.Text)
			}
		}
	}
	u := Usage{
		In:         int(msg.Usage.InputTokens),
		Out:        int(msg.Usage.OutputTokens),
		CacheRead:  int(msg.Usage.CacheReadInputTokens),
		CacheWrite: int(msg.Usage.CacheCreationInputTokens),
	}
	if err := stream.Err(); err != nil {
		return u, err
	}
	if msg.StopReason == anthropic.StopReasonRefusal {
		return u, errRefused
	}
	return u, nil
}

var (
	errRefused  = errors.New("refused")
	errNoScene  = errors.New("no drawing in the answer")
	errStalled  = errors.New("stalled")
	errNotFound = errors.New("not found")
)

// headSplitter separates the one-line JSON head from the SVG that follows,
// as text arrives in pieces.
type headSplitter struct {
	buf    strings.Builder
	done   bool
	depth  int
	inStr  bool
	escape bool
	start  bool
	OnHead func(raw string)
	OnBody func(text string)
}

func (h *headSplitter) Write(text string) {
	if h.done {
		h.OnBody(text)
		return
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if !h.start {
			if c == '{' {
				h.start = true
			} else if c == '<' {
				// No head at all: everything is body.
				h.done = true
				h.OnHead("")
				h.OnBody(text[i:])
				return
			} else {
				continue
			}
		}
		if !h.inStr && (c == '\n' || c == '<') {
			// The head is one line: an unclosed head ends here and the
			// rest is the drawing.
			h.done = true
			h.OnHead("")
			h.OnBody(text[i:])
			return
		}
		h.buf.WriteByte(c)
		switch {
		case h.escape:
			h.escape = false
		case h.inStr && c == '\\':
			h.escape = true
		case c == '"':
			h.inStr = !h.inStr
		case !h.inStr && c == '{':
			h.depth++
		case !h.inStr && c == '}':
			h.depth--
			if h.depth == 0 {
				h.done = true
				h.OnHead(h.buf.String())
				if i+1 < len(text) {
					h.OnBody(text[i+1:])
				}
				return
			}
		}
	}
}

// Head is the union of the head fields of every kind of answer.
type Head struct {
	Name       string            `json:"nom"`
	Title      string            `json:"titre"`
	Text       string            `json:"texte"`
	Exits      map[string]string `json:"sorties"`
	Lore       string            `json:"lore"`
	Added      string            `json:"ajout"`
	Understood *bool             `json:"compris"`
}

// Draft is a scene being generated.
type Draft struct {
	Head    Head
	HasHead bool
	Prims   []Prim
	Groups  []Group
	Title   string
	Source  string
	Stats   Stats
}

// Sink receives a generation's progress. Calls come from one goroutine.
type Sink struct {
	OnHead  func(Head)
	OnPrims func(from int, prims []Prim)
}

// stallTimeout ends a generation when no text arrived for that long.
var stallTimeout = 20 * time.Second

// flushEvery batches drawing items for the frontend: each batch is one
// partial refresh of the e-ink screen.
const flushEvery = 400 * time.Millisecond

// generate runs one request and parses the answer while it streams.
func generate(ctx context.Context, m Model, req Request, sink Sink) (*Draft, Usage, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	d := &Draft{}
	start := time.Now()
	var mu sync.Mutex
	var pending []Prim
	sent := 0
	flush := func() {
		mu.Lock()
		batch := pending
		pending = nil
		from := sent
		sent += len(batch)
		mu.Unlock()
		if len(batch) > 0 && sink.OnPrims != nil {
			sink.OnPrims(from, batch)
		}
	}

	pr, pw := io.Pipe()
	parser := &SceneParser{
		OnPrim: func(p Prim) {
			mu.Lock()
			if d.Stats.FirstLineMs == 0 {
				d.Stats.FirstLineMs = int(time.Since(start).Milliseconds())
			}
			d.Prims = append(d.Prims, p)
			pending = append(pending, p)
			mu.Unlock()
		},
	}
	parsed := make(chan struct{})
	go func() {
		_ = parser.Parse(pr)
		_, _ = io.Copy(io.Discard, pr)
		close(parsed)
	}()

	var source strings.Builder
	split := &headSplitter{
		OnHead: func(raw string) {
			if raw == "" {
				return
			}
			var h Head
			if json.Unmarshal([]byte(raw), &h) == nil {
				d.Head, d.HasHead = h, true
				if sink.OnHead != nil {
					sink.OnHead(h)
				}
			}
		},
		OnBody: func(t string) { _, _ = io.WriteString(pw, t) },
	}

	// The stall watchdog and the batch ticker run beside the stream.
	lastText := make(chan struct{}, 1)
	stop := make(chan struct{})
	tickerDone := make(chan struct{})
	go func() {
		defer close(tickerDone)
		tick := time.NewTicker(flushEvery)
		defer tick.Stop()
		timer := time.NewTimer(stallTimeout)
		defer timer.Stop()
		for {
			select {
			case <-stop:
				return
			case <-lastText:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(stallTimeout)
			case <-timer.C:
				cancel(errStalled)
				return
			case <-tick.C:
				flush()
			}
		}
	}()

	usage, err := m.Stream(ctx, req, func(t string) {
		if d.Stats.FirstByteMs == 0 {
			d.Stats.FirstByteMs = int(time.Since(start).Milliseconds())
		}
		select {
		case lastText <- struct{}{}:
		default:
		}
		source.WriteString(t)
		split.Write(t)
	})
	_ = pw.Close()
	<-parsed
	close(stop)
	// The last batch goes out after any flush the ticker had started.
	<-tickerDone
	flush()
	if cause := context.Cause(ctx); errors.Is(cause, errStalled) {
		err = errStalled
	}
	d.Source = source.String()
	d.Title = parser.Title
	d.Groups = parser.Groups()
	d.Stats.TotalMs = int(time.Since(start).Milliseconds())
	d.Stats.InTokens = usage.In + usage.CacheRead + usage.CacheWrite
	d.Stats.OutTokens = usage.Out
	d.Stats.CostMicro = usage.CostMicro()
	d.Stats.Model = modelID
	d.Stats.At = time.Now()
	if err != nil {
		return d, usage, err
	}
	return d, usage, nil
}
