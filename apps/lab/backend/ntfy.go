package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type ntfyAttachment struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

type ntfyMessage struct {
	ID         string          `json:"id"`
	Time       int64           `json:"time"`
	Event      string          `json:"event"`
	Topic      string          `json:"topic"`
	Title      string          `json:"title"`
	Message    string          `json:"message"`
	Priority   int             `json:"priority"`
	Tags       []string        `json:"tags"`
	Click      string          `json:"click"`
	Attachment *ntfyAttachment `json:"attachment"`
}

func (m ntfyMessage) priority() int {
	if m.Priority == 0 {
		return 3
	}
	return m.Priority
}

// ntfyFeed holds the messages of the paired topics: the last 24 hours when
// it starts (the server keeps no more), then every message the live stream
// delivers. One stream covers every topic.
type ntfyFeed struct {
	client *http.Client

	mu       sync.Mutex
	cfg      NtfyConfig
	msgs     map[string]ntfyMessage
	live     bool
	lastErr  string
	lastSeen time.Time
	rev      int
	cancel   context.CancelFunc
	// lastLive is the last time the stream was known to be up.
	lastLive time.Time
	// file keeps the messages across restarts (empty: not kept).
	file      string
	saveTimer *time.Timer
	// Called after every change, to bump the revision the frontend polls.
	changed func()
}

const ntfyKeep = 500

// ntfySaveDelay groups the disk writes of a burst of messages.
var ntfySaveDelay = 2 * time.Second

func newNtfyFeed(client *http.Client, changed func()) *ntfyFeed {
	return &ntfyFeed{client: client, msgs: map[string]ntfyMessage{}, changed: changed}
}

// configure (re)starts the stream for a configuration. Nothing runs while
// there is no token or no topic.
func (f *ntfyFeed) configure(cfg NtfyConfig) {
	f.mu.Lock()
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
	same := f.cfg.URL == cfg.URL && strings.Join(f.cfg.Topics, ",") == strings.Join(cfg.Topics, ",")
	f.cfg = cfg
	if !same {
		f.msgs = map[string]ntfyMessage{}
		f.lastLive = time.Time{}
	}
	if len(f.msgs) == 0 {
		f.loadLocked()
	}
	f.live = false
	f.lastErr = ""
	if cfg.Token == "" || len(cfg.Topics) == 0 {
		f.mu.Unlock()
		f.notify()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	f.mu.Unlock()
	safeGo("ntfy", func() { f.run(ctx, cfg) })
}

func (f *ntfyFeed) stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
}

func (f *ntfyFeed) notify() {
	f.mu.Lock()
	f.rev++
	f.mu.Unlock()
	if f.changed != nil {
		f.changed()
	}
}

func (f *ntfyFeed) setState(live bool, err error) {
	f.mu.Lock()
	f.live = live
	if live {
		f.lastLive = time.Now()
		f.scheduleSaveLocked()
	}
	if err != nil {
		f.lastErr = shortError(err)
	} else {
		f.lastErr = ""
	}
	f.mu.Unlock()
	f.notify()
}

func (f *ntfyFeed) add(m ntfyMessage) {
	if m.Event != "" && m.Event != "message" {
		return
	}
	f.mu.Lock()
	f.msgs[m.ID] = m
	if len(f.msgs) > ntfyKeep {
		all := f.sortedLocked()
		for _, old := range all[ntfyKeep:] {
			delete(f.msgs, old.ID)
		}
	}
	f.lastSeen = time.Now()
	if f.live {
		f.lastLive = f.lastSeen
	}
	f.scheduleSaveLocked()
	f.mu.Unlock()
	f.notify()
}

type ntfyDisk struct {
	URL      string        `json:"url"`
	Topics   []string      `json:"topics"`
	LastLive time.Time     `json:"last_live"`
	Messages []ntfyMessage `json:"messages"`
}

// loadLocked restores the messages kept for the same server and topics.
func (f *ntfyFeed) loadLocked() {
	if f.file == "" {
		return
	}
	raw, err := os.ReadFile(f.file)
	if err != nil {
		return
	}
	var d ntfyDisk
	if json.Unmarshal(raw, &d) != nil || d.URL != f.cfg.URL || strings.Join(d.Topics, ",") != strings.Join(f.cfg.Topics, ",") {
		return
	}
	for _, m := range d.Messages {
		f.msgs[m.ID] = m
	}
	f.lastLive = d.LastLive
}

// scheduleSaveLocked writes the messages two seconds after the last change,
// so a burst of messages costs one write.
func (f *ntfyFeed) scheduleSaveLocked() {
	if f.file == "" {
		return
	}
	if f.saveTimer != nil {
		f.saveTimer.Stop()
	}
	f.saveTimer = time.AfterFunc(ntfySaveDelay, func() { safeGo("ntfy save", f.save) })
}

func (f *ntfyFeed) save() {
	f.mu.Lock()
	d := ntfyDisk{URL: f.cfg.URL, Topics: f.cfg.Topics, LastLive: f.lastLive, Messages: f.sortedLocked()}
	f.mu.Unlock()
	raw, err := json.Marshal(d)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(f.file), 0o700) != nil {
		return
	}
	tmp := f.file + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, f.file)
	}
}

func (f *ntfyFeed) sortedLocked() []ntfyMessage {
	out := make([]ntfyMessage, 0, len(f.msgs))
	for _, m := range f.msgs {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Time != out[j].Time {
			return out[i].Time > out[j].Time
		}
		return out[i].ID > out[j].ID
	})
	return out
}

type ntfySnapshot struct {
	Configured bool
	Live       bool
	Err        string
	Topics     []string
	User       string
	LastLive   time.Time
	Messages   []ntfyMessage
}

func (f *ntfyFeed) snapshot() ntfySnapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return ntfySnapshot{
		Configured: f.cfg.Token != "" && len(f.cfg.Topics) > 0,
		Live:       f.live,
		Err:        f.lastErr,
		Topics:     append([]string(nil), f.cfg.Topics...),
		User:       f.cfg.User,
		LastLive:   f.lastLive,
		Messages:   f.sortedLocked(),
	}
}

func (f *ntfyFeed) run(ctx context.Context, cfg NtfyConfig) {
	since := "24h"
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		err := f.stream(ctx, cfg, since)
		if ctx.Err() != nil {
			return
		}
		f.setState(false, err)
		if err != nil {
			log.Printf("ntfy stream: %v", err)
		}
		// Resume from the newest message held, so nothing is missed or
		// repeated across a reconnection.
		f.mu.Lock()
		if all := f.sortedLocked(); len(all) > 0 {
			since = all[0].ID
		}
		f.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < time.Minute {
			backoff *= 2
		}
	}
}

// stream reads one long-lived JSON stream until it breaks. The server first
// replays what was published since `since`, then pushes new messages and a
// keepalive every 45 s.
func (f *ntfyFeed) stream(ctx context.Context, cfg NtfyConfig, since string) error {
	u := fmt.Sprintf("%s/%s/json?since=%s", cfg.URL, strings.Join(cfg.Topics, ","), since)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("User-Agent", userAgent)
	// The stream has no overall timeout; a silent connection is dropped by
	// the read deadline below instead.
	client := *f.client
	client.Timeout = 0
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ntfyError(resp)
	}
	lines := make(chan []byte)
	errs := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := append([]byte(nil), sc.Bytes()...)
			select {
			case lines <- line:
			case <-ctx.Done():
				return
			}
		}
		if err := sc.Err(); err != nil {
			errs <- err
		} else {
			errs <- io.EOF
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-errs:
			if errors.Is(err, io.EOF) {
				return errors.New("the server closed the stream")
			}
			return err
		case <-time.After(2 * time.Minute):
			return errors.New("no keepalive for 2 minutes")
		case line := <-lines:
			var m ntfyMessage
			if json.Unmarshal(line, &m) != nil {
				continue
			}
			switch m.Event {
			case "open":
				f.setState(true, nil)
			case "message":
				f.add(m)
			}
		}
	}
}

func ntfyError(resp *http.Response) error {
	var body struct {
		Code  int    `json:"code"`
		Error string `json:"error"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	_ = json.Unmarshal(raw, &body)
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return errors.New("ntfy refused the token")
	case http.StatusForbidden:
		return errors.New("this token may not read one of the topics")
	}
	if body.Error != "" {
		return fmt.Errorf("ntfy answered %d: %s", resp.StatusCode, body.Error)
	}
	return fmt.Errorf("ntfy answered %s", resp.Status)
}

type ntfyAccount struct {
	Username      string `json:"username"`
	Role          string `json:"role"`
	Subscriptions []struct {
		BaseURL string `json:"base_url"`
		Topic   string `json:"topic"`
	} `json:"subscriptions"`
}

// ntfyCheck tells who the token belongs to and which topics that account
// subscribed to in the web app, for the topics of this server.
func ntfyCheck(ctx context.Context, client *http.Client, base, token string) (string, []string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/account", nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("the tablet cannot reach %s (%s)", base, shortError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, ntfyError(resp)
	}
	var acc ntfyAccount
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&acc); err != nil || acc.Username == "" {
		return "", nil, errors.New("that address does not answer like an ntfy server")
	}
	if acc.Role == "anonymous" || acc.Username == "*" {
		return "", nil, errors.New("ntfy did not recognise the token")
	}
	var topics []string
	for _, s := range acc.Subscriptions {
		if strings.TrimRight(s.BaseURL, "/") == base && validTopic(s.Topic) {
			topics = append(topics, s.Topic)
		}
	}
	return acc.Username, topics, nil
}

// ntfyProbeTopics polls each topic once so that a topic the token may not
// read is reported on the phone instead of breaking the stream later.
func ntfyProbeTopics(ctx context.Context, client *http.Client, base, token string, topics []string) error {
	for _, t := range topics {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+t+"/json?poll=1&since=1m", nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", userAgent)
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("the tablet cannot reach %s (%s)", base, shortError(err))
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden {
			return fmt.Errorf("the token may not read the topic %q", t)
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("ntfy answered %s for the topic %q", resp.Status, t)
		}
	}
	return nil
}
