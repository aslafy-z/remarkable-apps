package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	llmModel = "claude-haiku-5-5"
	// Stories per request.
	llmBatch = 10
	// Hard daily budget, in tokens. At Haiku 5.5 prices ($0.10 and $0.50
	// per million) this is at most 0.045 USD a day.
	llmDailyInput  = 250_000
	llmDailyOutput = 40_000
	// Output tokens reserved per request.
	llmMaxTokens = 2500
	// Shortest text a note is written from.
	minNoteText = 80
	// Cached notes older than this are dropped.
	llmCacheDays = 14
)

// note is what the LLM writes for one story.
type note struct {
	Why   string    `json:"why"`
	Brief []string  `json:"brief,omitempty"`
	At    time.Time `json:"at"`
}

// llmState is kept on disk: notes by canonical URL and today's usage.
type llmState struct {
	Notes  map[string]note `json:"notes"`
	Day    string          `json:"day"`
	Input  int             `json:"input"`
	Output int             `json:"output"`
	Calls  int             `json:"calls"`
	// Last failure, shown in État.
	LastError string `json:"lastError,omitempty"`
}

// summarizer writes the "pourquoi ça compte" line and a three-line
// summary for the stories of La Une, in batches, within the daily budget.
// It works without a key: enabled() is false and the rows keep the feed
// excerpt.
type summarizer struct {
	keyFile string
	http    *http.Client
	path    string
	// call sends one prompt; tests replace it.
	call func(ctx context.Context, key, system, prompt string) (text string, in, out int, err error)

	mu    sync.Mutex
	state llmState
}

func newSummarizer(keyFile, statePath string, client *http.Client) *summarizer {
	s := &summarizer{keyFile: keyFile, http: client, path: statePath}
	s.call = s.callAPI
	s.state.Notes = map[string]note{}
	if data, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(data, &s.state)
		if s.state.Notes == nil {
			s.state.Notes = map[string]note{}
		}
	}
	return s
}

func (s *summarizer) key() string {
	if s == nil || s.keyFile == "" {
		return ""
	}
	data, err := os.ReadFile(s.keyFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (s *summarizer) enabled() bool { return s.key() != "" }

// noteFor returns the cached note of a story.
func (s *summarizer) noteFor(st *story) (note, bool) {
	if s == nil {
		return note{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.state.Notes[canonicalURL(st.URL)]
	return n, ok
}

// usage returns today's token use.
func (s *summarizer) usage(now time.Time) (in, out, calls int, lastErr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Day != now.Format("2006-01-02") {
		return 0, 0, 0, s.state.LastError
	}
	return s.state.Input, s.state.Output, s.state.Calls, s.state.LastError
}

const llmSystem = `Tu écris pour un ingénieur DevOps/SRE francophone (Kubernetes, homelab, Linux, sécurité, Go/Rust, IA, électronique, sciences) qui lit sa veille technique sur une liseuse.
Pour chaque article, tu reçois son titre, sa source, sa rubrique et un extrait. Réponds uniquement par un tableau JSON, un objet par article, dans le même ordre :
[{"id": "...", "why": "...", "brief": ["...", "...", "..."]}]
- "why" : pourquoi ça compte pour lui, en français, 60 caractères au plus, une seule phrase sans point final, concrète (conséquence, ce qui change, ce qu'il faut faire). Pas de reformulation du titre, pas de superlatifs, pas de « cet article ».
- "brief" : trois lignes de 110 caractères au plus, en français : le fait principal, le détail technique qui compte, la limite ou la réserve.
- N'invente rien qui ne soit pas dans le titre ou l'extrait. Si l'extrait est trop pauvre, dis-le dans la troisième ligne.`

// summarize fills the notes of the given stories that have none, within
// the daily budget. It returns the number of notes written.
//
// excerpt gives the text sent for a story; nil uses the feed summary.
// Stories whose text is shorter than minNoteText wait (a later call with
// the stored article text writes them).
func (s *summarizer) summarize(ctx context.Context, stories []*story, now time.Time, excerpt func(*story) string) (int, error) {
	key := s.key()
	if key == "" {
		return 0, nil
	}
	var todo []*story
	s.mu.Lock()
	day := now.Format("2006-01-02")
	if s.state.Day != day {
		s.state.Day, s.state.Input, s.state.Output, s.state.Calls = day, 0, 0, 0
	}
	for _, st := range stories {
		if _, ok := s.state.Notes[canonicalURL(st.URL)]; ok {
			continue
		}
		text := st.Summary
		if excerpt != nil {
			text = excerpt(st)
		}
		if len(text) < minNoteText {
			continue
		}
		c := *st
		c.Summary = text
		todo = append(todo, &c)
	}
	s.mu.Unlock()
	written := 0
	for start := 0; start < len(todo); start += llmBatch {
		batch := todo[start:min(start+llmBatch, len(todo))]
		prompt := llmPrompt(batch)
		estimate := len(llmSystem)/3 + len(prompt)/3
		s.mu.Lock()
		over := s.state.Input+estimate > llmDailyInput || s.state.Output+llmMaxTokens > llmDailyOutput
		s.mu.Unlock()
		if over {
			return written, errBudget
		}
		text, in, out, err := s.call(ctx, key, llmSystem, prompt)
		s.mu.Lock()
		s.state.Input += in
		s.state.Output += out
		s.state.Calls++
		if err != nil {
			s.state.LastError = oneLine(err.Error())
			s.saveLocked()
			s.mu.Unlock()
			return written, err
		}
		notes := parseNotes(text, batch, now)
		for u, n := range notes {
			s.state.Notes[u] = n
			written++
		}
		s.state.LastError = ""
		s.pruneLocked(now)
		s.saveLocked()
		s.mu.Unlock()
	}
	return written, nil
}

var errBudget = errors.New("budget du jour épuisé")

func llmPrompt(batch []*story) string {
	var b strings.Builder
	for i, st := range batch {
		fmt.Fprintf(&b, "id: %d\ntitre: %s\nsource: %s\nrubrique: %s\nextrait: %s\n\n",
			i, st.Title, sourceLabel(st), sectionName(st.Section), truncateRunes(st.Summary, 600))
	}
	return b.String()
}

// parseNotes reads the JSON array of the answer, tolerating text around
// it, and maps each note to the canonical URL of its story.
func parseNotes(text string, batch []*story, now time.Time) map[string]note {
	out := map[string]note{}
	i, j := strings.Index(text, "["), strings.LastIndex(text, "]")
	if i < 0 || j <= i {
		return out
	}
	var items []struct {
		ID    json.RawMessage `json:"id"`
		Why   string          `json:"why"`
		Brief []string        `json:"brief"`
	}
	if err := json.Unmarshal([]byte(text[i:j+1]), &items); err != nil {
		return out
	}
	for k, it := range items {
		idx := k
		var n int
		if err := json.Unmarshal(it.ID, &n); err == nil {
			idx = n
		} else {
			var s string
			if json.Unmarshal(it.ID, &s) == nil {
				if v, err := parseIntStrict(strings.TrimSpace(s)); err == nil {
					idx = v
				}
			}
		}
		if idx < 0 || idx >= len(batch) || strings.TrimSpace(it.Why) == "" {
			continue
		}
		brief := it.Brief
		if len(brief) > 3 {
			brief = brief[:3]
		}
		for b := range brief {
			brief[b] = truncateRunes(strings.TrimSpace(brief[b]), 140)
		}
		out[canonicalURL(batch[idx].URL)] = note{Why: truncateRunes(strings.TrimSpace(it.Why), 90), Brief: brief, At: now}
	}
	return out
}

func (s *summarizer) pruneLocked(now time.Time) {
	for k, n := range s.state.Notes {
		if now.Sub(n.At) > llmCacheDays*24*time.Hour {
			delete(s.state.Notes, k)
		}
	}
}

func (s *summarizer) saveLocked() {
	if s.path == "" {
		return
	}
	_ = writeJSONFile(s.path, s.state)
}

// callAPI sends one request to the Messages API with the official SDK,
// through the backend's HTTP client (same proxy and address rules).
func (s *summarizer) callAPI(ctx context.Context, key, system, prompt string) (string, int, int, error) {
	client := anthropic.NewClient(option.WithAPIKey(key), option.WithHTTPClient(s.http), option.WithMaxRetries(1))
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	resp, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     llmModel,
		MaxTokens: llmMaxTokens,
		Thinking:  anthropic.ThinkingConfigParamUnion{OfDisabled: &anthropic.ThinkingConfigDisabledParam{}},
		System:    []anthropic.TextBlockParam{{Text: system}},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(prompt))},
	})
	if err != nil {
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			return "", 0, 0, fmt.Errorf("API Claude : HTTP %d", apiErr.StatusCode)
		}
		return "", 0, 0, err
	}
	in, out := int(resp.Usage.InputTokens), int(resp.Usage.OutputTokens)
	if resp.StopReason == "refusal" {
		return "", in, out, errors.New("requête refusée par le modèle")
	}
	var b strings.Builder
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String(), in, out, nil
}
