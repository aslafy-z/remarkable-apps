package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// calendarConf is one subscribed calendar. URL is a secret iCal address:
// whoever has it reads the calendar, so the file holding it is private.
type calendarConf struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Name   string `json:"name"`
	Hidden bool   `json:"hidden,omitempty"`
}

// cacheMeta is what the last download left, next to the cached .ics file.
type cacheMeta struct {
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"lastModified,omitempty"`
	Synced       time.Time `json:"synced"`
	Error        string    `json:"error,omitempty"`
	ErrorAt      time.Time `json:"errorAt"`
}

// calendar is a subscribed calendar with its parsed events.
type calendar struct {
	conf  calendarConf
	meta  cacheMeta
	name  string
	ix    *index
	count int
}

// store keeps the subscriptions in <home>/calendars.json and one cached
// copy of each feed in <home>/cache, so the agenda shows offline.
type store struct {
	home   string
	local  *time.Location
	client *http.Client

	mu   sync.Mutex
	cals []*calendar
}

const maxFeedSize = 32 << 20

func newStore(home string, local *time.Location) *store {
	return &store{
		home:   home,
		local:  local,
		client: &http.Client{Timeout: 45 * time.Second},
	}
}

func (s *store) confPath() string          { return filepath.Join(s.home, "calendars.json") }
func (s *store) feedPath(id string) string { return filepath.Join(s.home, "cache", id+".ics") }
func (s *store) metaPath(id string) string { return filepath.Join(s.home, "cache", id+".json") }
func (s *store) calendars() []*calendar {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*calendar(nil), s.cals...)
}

func writePrivate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// load reads the subscriptions and parses every cached feed.
func (s *store) load() error {
	data, err := os.ReadFile(s.confPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var confs []calendarConf
	if err := json.Unmarshal(data, &confs); err != nil {
		return fmt.Errorf("%s: %w", s.confPath(), err)
	}
	var cals []*calendar
	for _, c := range confs {
		cal := &calendar{conf: c, name: c.Name}
		if m, err := os.ReadFile(s.metaPath(c.ID)); err == nil {
			_ = json.Unmarshal(m, &cal.meta)
		}
		if raw, err := os.ReadFile(s.feedPath(c.ID)); err == nil {
			s.setFeed(cal, raw)
		}
		cals = append(cals, cal)
	}
	s.mu.Lock()
	s.cals = cals
	s.mu.Unlock()
	return nil
}

func (s *store) setFeed(cal *calendar, raw []byte) {
	f, err := parseFeed(raw, s.local)
	if err != nil {
		return
	}
	cal.ix = newIndex(f)
	cal.count = len(f.Events)
	if cal.conf.Name == "" && f.Name != "" {
		cal.name = f.Name
	}
}

func (s *store) saveConf() error {
	s.mu.Lock()
	confs := make([]calendarConf, 0, len(s.cals))
	for _, c := range s.cals {
		confs = append(confs, c.conf)
	}
	s.mu.Unlock()
	data, err := json.MarshalIndent(confs, "", "  ")
	if err != nil {
		return err
	}
	return writePrivate(s.confPath(), append(data, '\n'))
}

func (s *store) saveMeta(cal *calendar) {
	data, _ := json.Marshal(cal.meta)
	_ = writePrivate(s.metaPath(cal.conf.ID), data)
}

// normalizeURL accepts what Google Calendar shows (https), webcal links
// and stray spaces.
func normalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(raw), "webcal://") {
		raw = "https://" + raw[len("webcal://"):]
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("pas une adresse d'agenda : %q", shorten(raw, 60))
	}
	return u.String(), nil
}

// shorten keeps the start of a secret address, enough to recognise it.
func shorten(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

type fetched struct {
	body         []byte
	etag         string
	lastModified string
	notModified  bool
}

func (s *store) fetch(ctx context.Context, rawURL string, meta *cacheMeta) (fetched, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fetched{}, err
	}
	req.Header.Set("User-Agent", "remarkable-agenda/1")
	req.Header.Set("Accept", "text/calendar, */*")
	if meta != nil {
		if meta.ETag != "" {
			req.Header.Set("If-None-Match", meta.ETag)
		}
		if meta.LastModified != "" {
			req.Header.Set("If-Modified-Since", meta.LastModified)
		}
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fetched{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return fetched{notModified: true}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return fetched{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedSize+1))
	if err != nil {
		return fetched{}, err
	}
	if len(body) > maxFeedSize {
		return fetched{}, errors.New("agenda de plus de 32 Mo")
	}
	return fetched{body: body, etag: resp.Header.Get("ETag"), lastModified: resp.Header.Get("Last-Modified")}, nil
}

// syncOne downloads one feed. On failure the cached copy stays in use.
func (s *store) syncOne(ctx context.Context, cal *calendar) {
	meta := cal.meta
	got, err := s.fetch(ctx, cal.conf.URL, &meta)
	now := time.Now()
	if err == nil && !got.notModified {
		if _, perr := parseFeed(got.body, s.local); perr != nil {
			err = perr
		} else if werr := writePrivate(s.feedPath(cal.conf.ID), got.body); werr != nil {
			err = werr
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		cal.meta.Error = describe(err)
		cal.meta.ErrorAt = now
	} else {
		if !got.notModified {
			cal.meta.ETag, cal.meta.LastModified = got.etag, got.lastModified
			s.setFeed(cal, got.body)
		}
		cal.meta.Synced = now
		cal.meta.Error = ""
	}
	s.saveMeta(cal)
}

// syncAll downloads every feed, four at a time.
func (s *store) syncAll(ctx context.Context) {
	cals := s.calendars()
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, cal := range cals {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			s.syncOne(ctx, cal)
		}()
	}
	wg.Wait()
}

// candidate is a feed checked from the pairing page, not yet subscribed.
type candidate struct {
	url  string
	name string
	body fetched
}

// check downloads and parses an address before it is subscribed.
func (s *store) check(ctx context.Context, raw string) (candidate, error) {
	u, err := normalizeURL(raw)
	if err != nil {
		return candidate{}, err
	}
	got, err := s.fetch(ctx, u, nil)
	if err != nil {
		return candidate{}, fmt.Errorf("%s: %s", shorten(u, 60), describe(err))
	}
	f, err := parseFeed(got.body, s.local)
	if err != nil {
		return candidate{}, fmt.Errorf("%s: %s", shorten(u, 60), describe(err))
	}
	return candidate{url: u, name: f.Name, body: got}, nil
}

func newID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// add subscribes checked feeds. An address already subscribed is refreshed
// instead of added twice. It returns the names added.
func (s *store) add(cands []candidate) ([]string, error) {
	var names []string
	now := time.Now()
	s.mu.Lock()
	for _, c := range cands {
		var cal *calendar
		for _, existing := range s.cals {
			if existing.conf.URL == c.url {
				cal = existing
			}
		}
		if cal == nil {
			cal = &calendar{conf: calendarConf{ID: newID(), URL: c.url}}
			s.cals = append(s.cals, cal)
		}
		name := c.name
		if name == "" {
			name = fmt.Sprintf("Agenda %d", len(s.cals))
		}
		cal.name = name
		cal.conf.Name = name
		if err := writePrivate(s.feedPath(cal.conf.ID), c.body.body); err != nil {
			s.mu.Unlock()
			return nil, err
		}
		s.setFeed(cal, c.body.body)
		cal.meta = cacheMeta{ETag: c.body.etag, LastModified: c.body.lastModified, Synced: now}
		s.saveMeta(cal)
		names = append(names, name)
	}
	s.mu.Unlock()
	return names, s.saveConf()
}

func (s *store) find(id string) *calendar {
	for _, c := range s.cals {
		if c.conf.ID == id {
			return c
		}
	}
	return nil
}

func (s *store) setHidden(id string, hidden bool) error {
	s.mu.Lock()
	cal := s.find(id)
	if cal != nil {
		cal.conf.Hidden = hidden
	}
	s.mu.Unlock()
	if cal == nil {
		return errors.New("unknown calendar")
	}
	return s.saveConf()
}

func (s *store) remove(id string) error {
	s.mu.Lock()
	kept := s.cals[:0:0]
	for _, c := range s.cals {
		if c.conf.ID != id {
			kept = append(kept, c)
		}
	}
	s.cals = kept
	s.mu.Unlock()
	_ = os.Remove(s.feedPath(id))
	_ = os.Remove(s.metaPath(id))
	return s.saveConf()
}

// describe turns network errors into a short sentence for the screen.
func describe(err error) string {
	if err == nil {
		return ""
	}
	var dnsErr interface{ Timeout() bool }
	msg := err.Error()
	switch {
	case errors.Is(err, errNotCalendar):
		return "ce n'est pas une adresse iCal (la page n'a pas renvoyé d'agenda)"
	case strings.Contains(msg, "no such host"), strings.Contains(msg, "network is unreachable"),
		strings.Contains(msg, "server misbehaving"), strings.Contains(msg, "connection refused"):
		return "pas de réseau"
	case errors.As(err, &dnsErr) && dnsErr.Timeout():
		return "délai dépassé"
	case strings.Contains(msg, "HTTP 404"):
		return "adresse introuvable (HTTP 404) : elle a peut-être été réinitialisée dans Google Agenda"
	}
	if i := strings.LastIndex(msg, ": "); i >= 0 && strings.HasPrefix(msg, "Get ") {
		return msg[i+2:]
	}
	return msg
}
