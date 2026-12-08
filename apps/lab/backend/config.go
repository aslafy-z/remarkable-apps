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

// Addresses of the lab services. config.json in the home directory may
// override them; the pairing page lets the phone change them too.
var defaultConfig = Config{
	Ntfy:       NtfyConfig{URL: "https://ntfy.home.example"},
	GoAlert:    GoAlertConfig{URL: "https://oncall.home.example"},
	Kener:      KenerConfig{URL: "https://status.home.example"},
	Kube:       KubeConfig{Path: "/home/root/.kube/config"},
	Forecastle: ForecastleConfig{Namespace: "forecastle", Service: "http:forecastle:80"},
}

type NtfyConfig struct {
	URL    string   `json:"url"`
	Token  string   `json:"token,omitempty"`
	User   string   `json:"user,omitempty"`
	Topics []string `json:"topics,omitempty"`
}

type GoAlertConfig struct {
	URL string `json:"url"`
	Key string `json:"key,omitempty"`
}

type KenerConfig struct {
	URL string `json:"url"`
}

type KubeConfig struct {
	Path string `json:"path"`
}

type ForecastleConfig struct {
	Namespace string `json:"namespace"`
	Service   string `json:"service"`
}

type Config struct {
	Ntfy       NtfyConfig       `json:"ntfy"`
	GoAlert    GoAlertConfig    `json:"goalert"`
	Kener      KenerConfig      `json:"kener"`
	Kube       KubeConfig       `json:"kube"`
	Forecastle ForecastleConfig `json:"forecastle"`
}

// store keeps the configuration and the secrets in one file readable by
// root only. Every change is written at once.
type store struct {
	home string
	mu   sync.Mutex
	cfg  Config
}

func openStore(home string) *store {
	s := &store{home: home, cfg: defaultConfig}
	// Defaults first, then the deploy-time overrides, then what was paired.
	for _, name := range []string{"config.json", "credentials.json"} {
		if raw, err := os.ReadFile(filepath.Join(home, name)); err == nil {
			_ = json.Unmarshal(raw, &s.cfg)
		}
	}
	return s
}

func (s *store) get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cfg
	c.Ntfy.Topics = append([]string(nil), s.cfg.Ntfy.Topics...)
	return c
}

func (s *store) update(change func(*Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cfg
	next.Ntfy.Topics = append([]string(nil), s.cfg.Ntfy.Topics...)
	change(&next)
	if err := os.MkdirAll(s.home, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.home, "credentials.json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	s.cfg = next
	return nil
}

// normalizeURL accepts "host", "https://host/" and returns
// "https://host" without a trailing slash.
func normalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the address is missing")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("the address must look like https://service.example.com")
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

// splitTopics reads "a, b c" as [a b c], dropping duplicates and anything
// that is not a valid ntfy topic name.
func splitTopics(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		if !validTopic(t) || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

func validTopic(t string) bool {
	if t == "" || len(t) > 64 {
		return false
	}
	for _, r := range t {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
