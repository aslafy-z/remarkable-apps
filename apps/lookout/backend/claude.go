package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	claudeModel = "claude-opus-5-5"
	// Claude Opus 5.5 list prices, dollars per million tokens.
	priceInput  = 4.0
	priceOutput = 20.0
)

var (
	errNoKey   = errors.New("no API key")
	errRefused = errors.New("Claude a refusé de répondre")
	errEmpty   = errors.New("réponse vide de Claude")
)

// claudeAccess reads the Anthropic key the tablet apps share, at each call,
// so a new key needs no restart.
type claudeAccess struct {
	keyPath string
}

func (c *claudeAccess) key() (string, error) {
	raw, err := os.ReadFile(c.keyPath)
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

type claudeAnswer struct {
	Text   string
	Input  int64
	Output int64
}

func (a claudeAnswer) cost() string {
	usd := float64(a.Input)*priceInput/1e6 + float64(a.Output)*priceOutput/1e6
	return fmt.Sprintf("%d tokens envoyés, %d reçus, environ %.0f centimes de dollar", a.Input, a.Output, usd*100+0.5)
}

// ask sends one read-only question, with an optional PNG, at low effort.
// Server-side fallbacks re-serve a refused request with another model in the
// same call.
func (c *claudeAccess) ask(ctx context.Context, system, question string, png []byte) (claudeAnswer, error) {
	key, err := c.key()
	if err != nil {
		return claudeAnswer{}, err
	}
	client := anthropic.NewClient(option.WithAPIKey(key), option.WithMaxRetries(1))
	var blocks []anthropic.BetaContentBlockParamUnion
	if png != nil {
		blocks = append(blocks, anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{
			Data:      base64.StdEncoding.EncodeToString(png),
			MediaType: anthropic.BetaBase64ImageSourceMediaTypeImagePNG,
		}))
	}
	blocks = append(blocks, anthropic.NewBetaTextBlock(question))
	resp, err := client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:        claudeModel,
		MaxTokens:    4096,
		System:       []anthropic.BetaTextBlockParam{{Text: system}},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortLow},
		Betas:        []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks:    anthropic.BetaFallbacksParamOfDefault(),
		Messages:     []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(blocks...)},
	})
	if err != nil {
		return claudeAnswer{}, friendlyClaudeError(err)
	}
	if resp.StopReason == anthropic.BetaStopReasonRefusal {
		return claudeAnswer{}, errRefused
	}
	var parts []string
	for _, b := range resp.Content {
		if t, ok := b.AsAny().(anthropic.BetaTextBlock); ok && strings.TrimSpace(t.Text) != "" {
			parts = append(parts, t.Text)
		}
	}
	if len(parts) == 0 {
		return claudeAnswer{}, errEmpty
	}
	return claudeAnswer{Text: strings.Join(parts, "\n"), Input: resp.Usage.InputTokens, Output: resp.Usage.OutputTokens}, nil
}

func friendlyClaudeError(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case 401, 403:
			return errors.New("clé Anthropic refusée")
		case 429:
			return errors.New("Claude est saturé, réessaie dans une minute")
		case 529, 503:
			return errors.New("Claude est surchargé, réessaie plus tard")
		}
		return fmt.Errorf("Claude a répondu %d", apiErr.StatusCode)
	}
	return err
}

// decodeJSONAnswer reads a JSON object from an answer, tolerating a code
// fence or text around it.
func decodeJSONAnswer(text string, v any) error {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return errors.New("Claude n'a pas répondu dans le format attendu")
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), v); err != nil {
		return errors.New("Claude n'a pas répondu dans le format attendu")
	}
	return nil
}
