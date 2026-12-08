package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Catalog is an OPDS server the tablet can browse. The credentials are the
// server's OPDS-only login (HTTP Basic), handed over from the phone.
type Catalog struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
}

// Preset is a catalog offered on the pairing page, with where its OPDS
// login is created.
type Preset struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Help      string `json:"help"`
	HelpURL   string `json:"help_url"`
	UserLabel string `json:"user_label"`
	PassLabel string `json:"pass_label"`
}

// defaultPresets is the homelab's book server. The deploy script may
// replace them with config.json.
var defaultPresets = []Preset{
	{
		ID:        "streamline",
		Name:      "Streamline",
		URL:       "https://streamline.home.example/extensions/opds",
		Help:      "Sign in to Streamline, open your account page, Players & readers, OPDS, and create a token. The user name is your account's email address.",
		HelpURL:   "https://streamline.home.example/account",
		UserLabel: "Email address",
		PassLabel: "OPDS token",
	},
}

type store struct {
	home string
	mu   sync.Mutex
}

func (s *store) path(name string) string { return filepath.Join(s.home, name) }

func (s *store) presets() []Preset {
	var cfg struct {
		Presets []Preset `json:"presets"`
	}
	raw, err := os.ReadFile(s.path("config.json"))
	if err == nil && json.Unmarshal(raw, &cfg) == nil && len(cfg.Presets) > 0 {
		return cfg.Presets
	}
	return defaultPresets
}

func (s *store) catalogs() []Catalog {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readCatalogs()
}

func (s *store) readCatalogs() []Catalog {
	var list []Catalog
	raw, err := os.ReadFile(s.path("catalogs.json"))
	if err != nil || json.Unmarshal(raw, &list) != nil {
		return nil
	}
	return list
}

func (s *store) catalog(id string) (Catalog, bool) {
	for _, c := range s.catalogs() {
		if c.ID == id {
			return c, true
		}
	}
	return Catalog{}, false
}

// put adds or replaces a catalog, keyed by id.
func (s *store) put(c Catalog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.readCatalogs()
	replaced := false
	for i := range list {
		if list[i].ID == c.ID {
			list[i] = c
			replaced = true
		}
	}
	if !replaced {
		list = append(list, c)
	}
	return s.write(list)
}

func (s *store) remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var kept []Catalog
	for _, c := range s.readCatalogs() {
		if c.ID != id {
			kept = append(kept, c)
		}
	}
	return s.write(kept)
}

func (s *store) write(list []Catalog) error {
	if err := os.MkdirAll(s.home, 0o700); err != nil {
		return err
	}
	if list == nil {
		list = []Catalog{}
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path("catalogs.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path("catalogs.json"))
}

// catalogID derives a stable id from the catalog's host and path.
func catalogID(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	id := strings.ToLower(u.Host + u.Path)
	id = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, id)
	return strings.Trim(id, "-")
}

func normalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the catalog address is missing")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("the catalog address must look like https://books.example.org/opds")
	}
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

// sameOrigin reports whether target may receive the catalog's credentials.
func sameOrigin(catalogURL, target string) bool {
	a, err1 := url.Parse(catalogURL)
	b, err2 := url.Parse(target)
	return err1 == nil && err2 == nil && a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host)
}
