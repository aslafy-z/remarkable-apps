package main

import (
	"context"
	"encoding/base64"
	"errors"
	"log"
	"math"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	engineSVG    = "a" // Haiku: cheap and fast, reads sketches loosely
	engineSonnet = "s" // Sonnet: about 20 times the cost, reads them well
	engineImage  = "b"

	claudeModel     = "claude-haiku-5-5"
	sonnetModel     = "claude-sonnet-5-5"
	claudeMaxTokens = 2500
	// Thinking tokens charged for a cut stream with adaptive thinking, whose
	// real count never arrived.
	cutThinkingTokens = 400
	// Scale of the page image sent with the strokes: the model space.
	claudeImageScale = modelScale
)

// ESQUISSE_DEBUG=1 logs every answer in full.
var debugAnswers = os.Getenv("ESQUISSE_DEBUG") != ""

var (
	errRefused = errors.New("refused")
	errNoKey   = errors.New("no API key")
)

// svgEvents receives what the SVG engine streams, in order, from the
// request's goroutine.
type svgEvents struct {
	keep    func(k *keepList)
	element func(e element)
}

// claudeEngine streams SVG line art from Claude. The HTTP client is kept
// between requests so the TLS connection to the API is reused.
type claudeEngine struct {
	keyPath string
	baseURL string // tests only

	mu     sync.Mutex
	key    string
	client anthropic.Client
	http   *http.Client
}

func newClaudeEngine(keyPath string) *claudeEngine {
	return &claudeEngine{
		keyPath: keyPath,
		http: &http.Client{Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     5 * time.Minute,
			TLSHandshakeTimeout: 15 * time.Second,
			ForceAttemptHTTP2:   true,
		}},
	}
}

func (c *claudeEngine) configured() bool {
	_, err := readKey(c.keyPath)
	return err == nil
}

// clientFor reads the key at each request, so a new key needs no restart,
// and keeps the client (and its connections) while the key is unchanged.
func (c *claudeEngine) clientFor() (anthropic.Client, error) {
	key, err := readKey(c.keyPath)
	if err != nil {
		return anthropic.Client{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if key != c.key {
		c.key = key
		opts := []option.RequestOption{option.WithAPIKey(key), option.WithMaxRetries(1), option.WithHTTPClient(c.http)}
		if c.baseURL != "" {
			opts = append(opts, option.WithBaseURL(c.baseURL))
		}
		c.client = anthropic.NewClient(opts...)
	}
	return c.client, nil
}

// warm opens a connection to the API ahead of the request, while the user
// is still drawing. Any answer, even 404, leaves a reusable connection.
func (c *claudeEngine) warm() {
	if !c.configured() {
		return
	}
	go safe("warm", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://api.anthropic.com/", nil)
		if err != nil {
			return
		}
		if resp, err := c.http.Do(req); err == nil {
			resp.Body.Close()
		}
	})
}

// Prices in US dollars per million input and output tokens (prompts under
// 100k tokens for Haiku). An unknown model is priced like Opus.
var claudePrices = map[string][2]float64{
	"claude-haiku-5-5":  {0.10, 0.50},
	"claude-sonnet-5-5": {2, 10},
	"claude-opus-5-5":   {4, 20},
}

// usageCost converts token counts to US dollars.
func usageCost(model string, in, out int64) float64 {
	p, ok := claudePrices[model]
	if !ok {
		p = claudePrices["claude-opus-5-5"]
	}
	return (float64(in)*p[0] + float64(out)*p[1]) / 1e6
}

// run streams one proposal. It returns the cost in US dollars, estimated
// from the request size when the stream was cut before the usage arrived.
func (c *claudeEngine) run(ctx context.Context, model string, pagePNG []byte, text string, ev svgEvents) (float64, error) {
	client, err := c.clientFor()
	if err != nil {
		return 0, err
	}
	params := anthropic.MessageNewParams{
		Model:        envOr("ESQUISSE_MODEL", model),
		MaxTokens:    claudeMaxTokens,
		System:       []anthropic.TextBlockParam{{Text: systemPrompt}},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(envOr("ESQUISSE_EFFORT", "low"))},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(
				anthropic.NewImageBlockBase64("image/png", base64.StdEncoding.EncodeToString(pagePNG)),
				anthropic.NewTextBlock(text),
			),
		},
	}
	// Haiku answers in about half the time without thinking, with no clear
	// loss on test sketches. Sonnet 5.5 cannot disable it (400); at low
	// effort it adds little latency.
	if model == claudeModel && os.Getenv("ESQUISSE_THINKING") == "" {
		params.Thinking = anthropic.ThinkingConfigParamUnion{OfDisabled: &anthropic.ThinkingConfigDisabledParam{}}
	}
	stream := client.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	var msg anthropic.Message
	var parser svgStream
	for stream.Next() {
		event := stream.Current()
		msg.Accumulate(event)
		if d, ok := event.AsAny().(anthropic.ContentBlockDeltaEvent); ok {
			if t, ok := d.Delta.AsAny().(anthropic.TextDelta); ok {
				keep, els := parser.feed(t.Text)
				if keep != nil {
					ev.keep(keep)
				}
				for _, e := range els {
					ev.element(e)
				}
			}
		}
	}
	if debugAnswers {
		log.Printf("answer:\n%s", parser.buf.String())
	}
	in, out := msg.Usage.InputTokens, msg.Usage.OutputTokens
	if in == 0 {
		// Cut before message_start: roughly what was sent.
		in = int64(len(systemPrompt)+len(text))/4 + int64(math.Ceil(float64(len(pagePNG))/400))
	}
	if stream.Err() != nil {
		// Cut before message_delta: the output count is only the start
		// value. Count the text received (about 3 characters per token of
		// SVG) plus, with adaptive thinking, a thinking allowance.
		est := int64(parser.buf.Len()/3) + 1
		if params.Thinking.OfDisabled == nil {
			est += cutThinkingTokens
		}
		out = max(out, est)
	}
	cost := usageCost(string(params.Model), in, out)
	if err := stream.Err(); err != nil {
		return cost, err
	}
	if msg.StopReason == anthropic.StopReasonRefusal {
		return cost, errRefused
	}
	if parser.keep == nil {
		// Neither a description nor an element: an empty answer keeps all.
		ev.keep(&keepList{All: true})
	}
	return cost, nil
}
