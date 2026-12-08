package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"golang.org/x/image/draw"
)

const (
	model = "claude-opus-5-5"
	// Longer side sent to the API: enough for a sketch, keeps the upload
	// small on the tablet's Wi-Fi.
	maxSide = 1024
)

const systemPrompt = "Tu reçois un croquis dessiné à main levée sur une tablette e-ink. " +
	"Dis en une ou deux phrases, en français, ce qu'il représente. " +
	"S'il est ambigu, donne ta meilleure hypothèse puis une alternative."

var (
	errRefused = errors.New("refused")
	errEmpty   = errors.New("empty answer")
)

type describer struct {
	client anthropic.Client
	model  string
}

// prepareImage scales the PNG down so its longer side is at most max.
func prepareImage(data []byte, max int) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode png: %w", err)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= max && h <= max {
		return data, nil
	}
	if w >= h {
		h, w = h*max/w, max
	} else {
		w, h = w*max/h, max
	}
	dst := image.NewGray(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (d *describer) describe(ctx context.Context, img []byte) (string, error) {
	resp, err := d.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:        d.model,
		MaxTokens:    1024,
		System:       []anthropic.TextBlockParam{{Text: systemPrompt}},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortLow},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(
				anthropic.NewImageBlockBase64("image/png", base64.StdEncoding.EncodeToString(img)),
				anthropic.NewTextBlock("Que représente ce croquis ?"),
			),
		},
	})
	if err != nil {
		return "", err
	}
	if resp.StopReason == anthropic.StopReasonRefusal {
		return "", errRefused
	}
	var parts []string
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok && strings.TrimSpace(t.Text) != "" {
			parts = append(parts, strings.TrimSpace(t.Text))
		}
	}
	if len(parts) == 0 {
		return "", errEmpty
	}
	return strings.Join(parts, "\n"), nil
}

// friendlyError turns an error into a short French message for the screen.
func friendlyError(err error) string {
	var apiErr *anthropic.Error
	var netErr net.Error
	switch {
	case errors.Is(err, errNoKey):
		return "Pas de clé API. Pose-la dans " + keyPath + " (voir le README)."
	case errors.Is(err, errNoStrokes):
		return "Dessine quelque chose d'abord."
	case errors.Is(err, errRefused):
		return "Claude a refusé de décrire ce dessin."
	case errors.Is(err, errEmpty):
		return "Claude n'a rien répondu. Réessaie."
	case errors.Is(err, context.DeadlineExceeded):
		return "Claude a mis trop de temps à répondre. Réessaie."
	case errors.As(err, &apiErr):
		switch apiErr.StatusCode {
		case 401, 403:
			return "La clé API est refusée. Vérifie " + keyPath + "."
		case 429:
			return "Trop de requêtes ou crédit épuisé. Réessaie plus tard."
		}
		return fmt.Sprintf("Erreur de l'API Claude (%d). Réessaie.", apiErr.StatusCode)
	case errors.As(err, &netErr), strings.Contains(err.Error(), "dial tcp"), strings.Contains(err.Error(), "no such host"):
		return "Pas de réseau : vérifie le Wi-Fi de la tablette."
	}
	return "Erreur : " + err.Error()
}
