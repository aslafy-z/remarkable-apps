package main

import (
	"os"
	"regexp"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// paths groups where the backend keeps its files.
type paths struct {
	// User state: sources, feedback, reads, saved stories, LLM notes.
	Data string
	// Re-creatable data: feeds, pool, edition, articles and images.
	Cache string
	// Anthropic API key, shared with the Croquis app.
	KeyFile string
}

func defaultPaths() paths {
	p := paths{
		Data:    "/home/root/.local/share/veille",
		Cache:   "/home/root/.cache/veille",
		KeyFile: "/home/root/.config/croquis/anthropic-key",
	}
	if v := os.Getenv("VEILLE_DATA"); v != "" {
		p.Data = v
	}
	if v := os.Getenv("VEILLE_CACHE"); v != "" {
		p.Cache = v
	}
	if v, ok := os.LookupEnv("VEILLE_KEY_FILE"); ok {
		p.KeyFile = v
	}
	return p
}

func (p paths) data(name string) string  { return filepath.Join(p.Data, name) }
func (p paths) cache(name string) string { return filepath.Join(p.Cache, name) }
func (p paths) docDir(id string) string  { return filepath.Join(p.Cache, "docs", safeName(id)) }

// safeName keeps a file name to letters, digits and dashes.
func safeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "_"
	}
	return b.String()
}

// sourceConfig is the user's changes to the shipped source list.
type sourceConfig struct {
	Added     []source        `json:"added"`
	Removed   map[string]bool `json:"removed"`
	Tiers     map[string]int  `json:"tiers"`
	Muted     map[string]bool `json:"muted"`
	Dismissed map[string]bool `json:"dismissed"`
}

func (c *sourceConfig) init() {
	if c.Removed == nil {
		c.Removed = map[string]bool{}
	}
	if c.Tiers == nil {
		c.Tiers = map[string]int{}
	}
	if c.Muted == nil {
		c.Muted = map[string]bool{}
	}
	if c.Dismissed == nil {
		c.Dismissed = map[string]bool{}
	}
}

// active merges the shipped list with the user's changes.
func (c *sourceConfig) active(base []source) []source {
	var out []source
	seen := map[string]bool{}
	for _, list := range [][]source{base, c.Added} {
		for _, s := range list {
			if seen[s.Feed] || c.Removed[s.Feed] {
				continue
			}
			seen[s.Feed] = true
			if t := c.Tiers[s.Feed]; t >= 1 && t <= 3 {
				s.Tier = t
			}
			out = append(out, s)
		}
	}
	return out
}

// feedState is what is kept of one feed between refreshes.
type feedState struct {
	Validators feedValidators `json:"validators"`
	Items      []rawItem      `json:"items"`
	FetchedAt  time.Time      `json:"fetchedAt"`
	OKAt       time.Time      `json:"okAt"`
	Error      string         `json:"error,omitempty"`
	ErrorSince time.Time      `json:"errorSince"`
	// The feed answered once: later undated items are new.
	SeenBefore bool `json:"seenBefore,omitempty"`
}

// Items kept per feed, and how old they may be.
const (
	feedItemsKept = 20
	feedItemMaxAge = 7 * 24 * time.Hour
)

// mergeFeedItems replaces a feed's items by a fresh fetch, keeping the
// first-seen time of items without a date.
//
// On the first fetch of a feed (firstFetch), items
// without a date are taken as a backlog: they are kept with an old date so
// that they never reach the edition, and only items that appear later
// count as new. Pre-releases (alpha, beta, rc tags) are dropped.
func mergeFeedItems(old []rawItem, fresh []feedItem, src source, now time.Time, firstFetch bool) []rawItem {
	firstSeen := map[string]time.Time{}
	for _, it := range old {
		firstSeen[it.URL] = it.Published
	}
	var out []rawItem
	for _, fi := range fresh {
		if src.Kind == "release" && preRelease.MatchString(fi.Title) {
			continue
		}
		pub := fi.Published
		undated := pub.IsZero() || pub.After(now.Add(time.Hour))
		if undated {
			if t, ok := firstSeen[fi.URL]; ok {
				pub = t
			} else if firstFetch {
				pub = now.Add(-backlogAge)
			} else {
				pub = now
			}
		}
		if !undated && now.Sub(pub) > feedItemMaxAge {
			continue
		}
		out = append(out, rawItem{Title: fi.Title, URL: fi.URL, Summary: fi.Summary, Published: pub,
			Kind: kindFeed, SourceID: src.Feed, SourceName: src.Name, Section: src.Section, Tier: src.Tier, Lang: src.Lang})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Published.After(out[j].Published) })
	if len(out) > feedItemsKept {
		out = out[:feedItemsKept]
	}
	return out
}

// Age given to undated items found on a feed's first fetch.
const backlogAge = 30 * 24 * time.Hour

// Pre-release tags in the titles of release feeds: v1.38.0-alpha.3,
// 2.0.0rc1, nightly builds.
var preRelease = regexp.MustCompile(`(?i)\d[-.]?(alpha|beta|rc)\b|\d[-.]?(alpha|beta|rc)[.-]?\d|\bpre-?release\b|\bnightly\b`)

// savedStory is a story kept in "À lire".
type savedStory struct {
	Story *story    `json:"story"`
	At    time.Time `json:"at"`
}

// edition is La Une of one day.
type edition struct {
	Date    string    `json:"date"`
	IDs     []string  `json:"ids"`
	BuiltAt time.Time `json:"builtAt"`
}
