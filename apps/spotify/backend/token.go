package main

import (
	"context"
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
	"syscall"
	"time"
)

// clientID is the Client ID of your own Spotify app (Development Mode). It
// is public, PKCE needs no client secret. It is set at build time
// (-ldflags -X main.clientID=...) from SPOTIFY_CLIENT_ID or the git-ignored
// client-id file, see scripts/build.sh and the pair task.
var clientID = ""

const (
	redirectURI = "http://127.0.0.1:8399/callback"
	authURL     = "https://accounts.spotify.com/authorize"
)

// tokenURL is a variable so that tests can point it at a fake server.
var tokenURL = "https://accounts.spotify.com/api/token"

var scopes = []string{
	"user-read-playback-state",
	"user-modify-playback-state",
	"user-read-currently-playing",
	"user-read-recently-played",
	"user-top-read",
	"user-follow-read",
	"user-library-read",
	"user-library-modify",
	"playlist-read-private",
	"playlist-read-collaborative",
}

// token is the file saved on the tablet. Spotify may rotate the refresh
// token on every refresh, so the file is rewritten each time.
type token struct {
	Access    string    `json:"access_token"`
	Refresh   string    `json:"refresh_token"`
	ExpiresAt time.Time `json:"expires_at"`
	Scope     string    `json:"scope"`
}

type tokenResponse struct {
	Access    string `json:"access_token"`
	Refresh   string `json:"refresh_token"`
	ExpiresIn int    `json:"expires_in"`
	Scope     string `json:"scope"`
	Error     string `json:"error"`
	ErrorDesc string `json:"error_description"`
}

// errNotPaired means no token file: the user has to run `mise run pair`.
var errNotPaired = errors.New("not paired")

// tokenStore keeps the token in memory and in path, refreshing it shortly
// before it expires. Two backends (the app and its variant) share the file:
// a refresh holds an flock on path+".lock" and reads the file again first,
// so only one of them spends the rotating refresh token.
type tokenStore struct {
	path string
	http *http.Client
	mu   sync.Mutex
	tok  *token
	// Access token refused with a 401, not to be taken back from the file.
	stale string
}

func newTokenStore(path string, hc *http.Client) *tokenStore {
	return &tokenStore{path: path, http: hc}
}

func (s *tokenStore) load() error {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return errNotPaired
	}
	if err != nil {
		return err
	}
	var t token
	if err := json.Unmarshal(b, &t); err != nil {
		return fmt.Errorf("%s: %w", s.path, err)
	}
	if t.Refresh == "" {
		return errNotPaired
	}
	s.tok = &t
	return nil
}

// access returns a valid access token, refreshing it when it expires in
// less than a minute.
func (s *tokenStore) access(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tok == nil {
		if err := s.load(); err != nil {
			return "", err
		}
	}
	if s.fresh() {
		return s.tok.Access, nil
	}
	unlock, err := lockFile(s.path + ".lock")
	if err != nil {
		return "", err
	}
	defer unlock()
	// The other backend may have refreshed while this one waited.
	if err := s.load(); err != nil {
		return "", err
	}
	if s.fresh() {
		return s.tok.Access, nil
	}
	used := s.tok.Refresh
	r, err := s.refresh(ctx, used)
	if errors.Is(err, errNotPaired) {
		// A backend without the lock may have rotated the token: try
		// once more with what the file holds now.
		if lerr := s.load(); lerr == nil && s.tok.Refresh != used {
			if s.fresh() {
				return s.tok.Access, nil
			}
			used = s.tok.Refresh
			r, err = s.refresh(ctx, used)
		}
	}
	if err != nil {
		return "", err
	}
	t := fromResponse(r, used)
	if err := writeToken(s.path, t); err != nil {
		return "", err
	}
	s.tok = t
	s.stale = ""
	return t.Access, nil
}

func (s *tokenStore) fresh() bool {
	return s.tok.Access != "" && s.tok.Access != s.stale && time.Until(s.tok.ExpiresAt) > time.Minute
}

func (s *tokenStore) refresh(ctx context.Context, refresh string) (*tokenResponse, error) {
	return postToken(ctx, s.http, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refresh},
		"client_id":     {clientID},
	})
}

// lockFile takes an exclusive flock, released by the returned function.
func lockFile(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}

// invalidate forces a refresh on the next call, after a 401.
func (s *tokenStore) invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tok != nil {
		s.stale = s.tok.Access
		s.tok.ExpiresAt = time.Time{}
	}
}

func fromResponse(r *tokenResponse, oldRefresh string) *token {
	t := &token{
		Access:    r.Access,
		Refresh:   r.Refresh,
		ExpiresAt: time.Now().Add(time.Duration(r.ExpiresIn) * time.Second).UTC(),
		Scope:     r.Scope,
	}
	if t.Refresh == "" {
		t.Refresh = oldRefresh
	}
	return t
}

func postToken(ctx context.Context, hc *http.Client, form url.Values) (*tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var r tokenResponse
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("token endpoint: HTTP %d", res.StatusCode)
	}
	if res.StatusCode != http.StatusOK || r.Access == "" {
		if r.Error == "invalid_grant" {
			return nil, fmt.Errorf("%w: %s", errNotPaired, r.ErrorDesc)
		}
		return nil, fmt.Errorf("token endpoint: HTTP %d %s %s", res.StatusCode, r.Error, r.ErrorDesc)
	}
	return &r, nil
}

func writeToken(path string, t *token) error {
	b, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
