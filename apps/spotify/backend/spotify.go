package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultAPI = "https://api.spotify.com/v1"

var (
	// errNoDevice: Spotify has no active device to send the command to.
	errNoDevice = errors.New("no active device")
	// errPremium: playback control needs a Premium account.
	errPremium = errors.New("premium required")
)

// apiError is an answer of the Web API with an error status.
type apiError struct {
	Status  int
	Reason  string
	Message string
	// Seconds to wait, from Retry-After, on a 429.
	RetryAfter int
}

func (e *apiError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("Spotify HTTP %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("Spotify HTTP %d", e.Status)
}

// client calls the Spotify Web API with the stored token.
type client struct {
	base string
	http *http.Client
	tok  *tokenStore
	// Longest Retry-After waited for in place before giving up on a 429.
	maxWait time.Duration
}

func newClient(base string, hc *http.Client, tok *tokenStore) *client {
	return &client{base: strings.TrimRight(base, "/"), http: hc, tok: tok, maxWait: 5 * time.Second}
}

func (c *client) get(ctx context.Context, path string, q url.Values, out any) error {
	return c.call(ctx, http.MethodGet, path, q, nil, out)
}

// call sends one request. A 401 refreshes the token and retries once; a
// 429 with a short Retry-After waits and retries once.
func (c *client) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	target := c.base + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	for attempt := 0; ; attempt++ {
		access, err := c.tok.access(ctx)
		if err != nil {
			return err
		}
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, target, rd)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+access)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := c.http.Do(req)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		if err != nil {
			return err
		}
		if res.StatusCode == http.StatusUnauthorized && attempt == 0 {
			c.tok.invalidate()
			continue
		}
		if res.StatusCode == http.StatusTooManyRequests {
			wait, _ := strconv.Atoi(res.Header.Get("Retry-After"))
			if wait <= 0 {
				wait = 1
			}
			if attempt == 0 && time.Duration(wait)*time.Second <= c.maxWait {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(wait) * time.Second):
				}
				continue
			}
			return &apiError{Status: res.StatusCode, RetryAfter: wait, Message: "rate limited"}
		}
		if res.StatusCode >= 400 {
			return decodeError(res.StatusCode, data)
		}
		if out == nil || len(bytes.TrimSpace(data)) == 0 {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("%s %s: %w", method, path, err)
		}
		return nil
	}
}

func decodeError(status int, data []byte) error {
	var e struct {
		Error struct {
			Status  int    `json:"status"`
			Message string `json:"message"`
			Reason  string `json:"reason"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &e)
	ae := &apiError{Status: status, Message: e.Error.Message, Reason: e.Error.Reason}
	msg := strings.ToLower(ae.Message)
	switch {
	case status == http.StatusNotFound && (ae.Reason == "NO_ACTIVE_DEVICE" || strings.Contains(msg, "no active device")):
		return fmt.Errorf("%w: %v", errNoDevice, ae)
	case status == http.StatusForbidden && (ae.Reason == "PREMIUM_REQUIRED" || strings.Contains(msg, "premium")):
		return fmt.Errorf("%w: %v", errPremium, ae)
	}
	return ae
}

// errorCode maps an error to the code and French message the frontend
// shows. An empty code means the request was cancelled and nothing should
// be shown.
func errorCode(err error) (string, string) {
	var ae *apiError
	var ne net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "", ""
	case errors.Is(err, errNotPaired):
		return "unpaired", "Tablette non associée à Spotify"
	case errors.Is(err, errNoDevice):
		return "nodevice", "Rien ne joue : ouvre Spotify sur le téléphone"
	case errors.Is(err, errPremium):
		return "premium", "Spotify Premium est nécessaire pour piloter la lecture"
	case errors.As(err, &ae) && ae.Status == http.StatusTooManyRequests:
		return "ratelimit", fmt.Sprintf("Spotify limite les requêtes, réessaie dans %d s", ae.RetryAfter)
	case errors.As(err, &ae) && ae.Status == http.StatusForbidden:
		return "forbidden", "Spotify refuse : " + orStatus(ae)
	case errors.As(err, &ae) && ae.Status == http.StatusNotFound:
		return "notfound", "Introuvable sur Spotify"
	case errors.As(err, &ae):
		return "api", "Erreur Spotify : " + orStatus(ae)
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne):
		return "network", "Pas de réseau"
	}
	return "other", err.Error()
}

func orStatus(ae *apiError) string {
	if ae.Message != "" {
		return ae.Message
	}
	return "HTTP " + strconv.Itoa(ae.Status)
}

// Objects of the Web API, reduced to the fields the app reads.

type imageObj struct {
	URL   string `json:"url"`
	Width int    `json:"width"`
}

type artistObj struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	URI    string     `json:"uri"`
	Genres []string   `json:"genres"`
	Images []imageObj `json:"images"`
}

type albumObj struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	URI         string      `json:"uri"`
	AlbumType   string      `json:"album_type"`
	ReleaseDate string      `json:"release_date"`
	TotalTracks int         `json:"total_tracks"`
	Images      []imageObj  `json:"images"`
	Artists     []artistObj `json:"artists"`
}

type trackObj struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	URI      string      `json:"uri"`
	Type     string      `json:"type"`
	Duration int         `json:"duration_ms"`
	IsLocal  bool        `json:"is_local"`
	Explicit bool        `json:"explicit"`
	Number   int         `json:"track_number"`
	Artists  []artistObj `json:"artists"`
	Album    *albumObj   `json:"album"`
	// Episodes carry their show instead of artists and album.
	Show *struct {
		Name string `json:"name"`
	} `json:"show"`
	Images []imageObj `json:"images"`
}

type deviceObj struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	IsActive       bool   `json:"is_active"`
	IsRestricted   bool   `json:"is_restricted"`
	Volume         *int   `json:"volume_percent"`
	SupportsVolume bool   `json:"supports_volume"`
}

type playerObj struct {
	Device    *deviceObj `json:"device"`
	Shuffle   bool       `json:"shuffle_state"`
	Repeat    string     `json:"repeat_state"`
	Progress  int        `json:"progress_ms"`
	IsPlaying bool       `json:"is_playing"`
	Item      *trackObj  `json:"item"`
	Context   *struct {
		Type string `json:"type"`
		URI  string `json:"uri"`
	} `json:"context"`
}

type playlistObj struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	URI           string     `json:"uri"`
	Collaborative bool       `json:"collaborative"`
	Images        []imageObj `json:"images"`
	Owner         struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"owner"`
	// Track count: "items" since February 2026, "tracks" before.
	Items  *struct{ Total int } `json:"items"`
	Tracks *struct{ Total int } `json:"tracks"`
}

func (p playlistObj) total() int {
	if p.Items != nil {
		return p.Items.Total
	}
	if p.Tracks != nil {
		return p.Tracks.Total
	}
	return 0
}

type userObj struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type page[T any] struct {
	Items  []T    `json:"items"`
	Total  int    `json:"total"`
	Next   string `json:"next"`
	Offset int    `json:"offset"`
}

func names(as []artistObj) string {
	out := make([]string, 0, len(as))
	for _, a := range as {
		out = append(out, a.Name)
	}
	return strings.Join(out, ", ")
}

// cover picks the smallest image at least 300 px wide, or the largest.
func cover(imgs []imageObj) string {
	best := ""
	bestW := 0
	for _, im := range imgs {
		if im.Width >= 300 && (best == "" || bestW < 300 || im.Width < bestW) {
			best, bestW = im.URL, im.Width
		} else if bestW < 300 && im.Width > bestW {
			best, bestW = im.URL, im.Width
		}
	}
	if best == "" && len(imgs) > 0 {
		return imgs[0].URL
	}
	return best
}

// largest picks the widest image, for full-size covers.
func largest(imgs []imageObj) string {
	best, bestW := "", -1
	for _, im := range imgs {
		if im.Width > bestW {
			best, bestW = im.URL, im.Width
		}
	}
	return best
}

func minutes(ms int) string {
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
