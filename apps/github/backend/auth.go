package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Scopes asked for at sign-in: private repositories and their issues and
// pull requests (repo), the inbox (notifications), and the organisations
// whose repositories are listed (read:org).
const oauthScopes = "repo notifications read:org"

// builtinClientID is the OAuth App used for the device flow, set at build
// time (-ldflags -X main.builtinClientID=...). The clientID file of the
// configuration directory overrides it.
var builtinClientID = ""

// credentials is what the token file holds.
type credentials struct {
	Token string `json:"token"`
	Login string `json:"login"`
	Scope string `json:"scope,omitempty"`
}

// authEvent tells the frontend whether it is signed in. State is none,
// pending (a device code is waiting to be entered on the phone) or ok.
type authEvent struct {
	Ev    string `json:"ev"`
	State string `json:"state"`
	Login string `json:"login,omitempty"`
	// Device flow: the code to type and the page to type it on.
	Code      string `json:"code,omitempty"`
	URI       string `json:"uri,omitempty"`
	ExpiresIn int    `json:"expiresIn,omitempty"`
	// Why the previous attempt ended, or why signing in is impossible.
	Message string `json:"message,omitempty"`
	// No OAuth App client ID is configured: signing in cannot start.
	NoClient bool `json:"noClient,omitempty"`
}

// store keeps the credentials in the configuration directory, readable by
// root only.
type store struct {
	dir string

	mu    sync.Mutex
	creds *credentials
}

func (s *store) path() string { return filepath.Join(s.dir, "token.json") }

func (s *store) load() *credentials {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.creds != nil {
		return s.creds
	}
	data, err := os.ReadFile(s.path())
	if err != nil {
		return nil
	}
	var c credentials
	if json.Unmarshal(data, &c) != nil || c.Token == "" {
		return nil
	}
	s.creds = &c
	return s.creds
}

func (s *store) token() string {
	if c := s.load(); c != nil {
		return c.Token
	}
	return ""
}

func (s *store) save(c credentials) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	tmp := s.path() + ".new"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path()); err != nil {
		return err
	}
	s.creds = &c
	return nil
}

func (s *store) clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.creds = nil
	err := os.Remove(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// clientID returns the OAuth App client ID, empty when none is set.
func (s *store) clientID() string {
	if data, err := os.ReadFile(filepath.Join(s.dir, "clientID")); err == nil {
		if id := strings.TrimSpace(string(data)); id != "" {
			return id
		}
	}
	return builtinClientID
}

// deviceLogin runs the OAuth device flow: it asks GitHub for a code,
// reports it, then polls until the user has entered it on another device,
// refused, or let it expire. It returns the event that ends the attempt.
func (a *app) deviceLogin(ctx context.Context) authEvent {
	clientID := a.store.clientID()
	if clientID == "" {
		return authEvent{Ev: "auth", State: "none", NoClient: true,
			Message: "No OAuth App is configured. Run \"mise run client-id\" on the computer."}
	}
	var code struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
		Error           string `json:"error"`
		ErrorDesc       string `json:"error_description"`
	}
	err := a.gh.form(ctx, "/login/device/code", url.Values{"client_id": {clientID}, "scope": {oauthScopes}}, &code)
	if err == nil && code.Error != "" {
		if code.Error == "device_flow_disabled" {
			return authEvent{Ev: "auth", State: "none", Message: "Device flow is off for this OAuth App. Enable it in the app's settings on github.com."}
		}
		return authEvent{Ev: "auth", State: "none", Message: "GitHub: " + firstNonEmpty(code.ErrorDesc, code.Error)}
	}
	if err != nil {
		_, message := describeError(err)
		return authEvent{Ev: "auth", State: "none", Message: message}
	}
	a.emit(authEvent{Ev: "auth", State: "pending", Code: code.UserCode, URI: code.VerificationURI, ExpiresIn: code.ExpiresIn})

	interval := time.Duration(max(code.Interval, 1)) * time.Second
	deadline := time.Now().Add(time.Duration(code.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return authEvent{Ev: "auth", State: "none"}
		case <-time.After(interval):
		}
		var answer struct {
			AccessToken string `json:"access_token"`
			Scope       string `json:"scope"`
			Error       string `json:"error"`
			Interval    int    `json:"interval"`
		}
		err := a.gh.form(ctx, "/login/oauth/access_token", url.Values{
			"client_id":   {clientID},
			"device_code": {code.DeviceCode},
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		}, &answer)
		if err != nil {
			if ctx.Err() != nil {
				return authEvent{Ev: "auth", State: "none"}
			}
			// A lost connection does not end the attempt: the code stays
			// valid until it expires.
			continue
		}
		switch answer.Error {
		case "":
		case "authorization_pending":
			continue
		case "slow_down":
			interval = time.Duration(max(answer.Interval, int(interval/time.Second)+5)) * time.Second
			continue
		case "access_denied":
			return authEvent{Ev: "auth", State: "none", Message: "Sign-in was refused on GitHub."}
		case "expired_token":
			return authEvent{Ev: "auth", State: "none", Message: "The code expired. Start again."}
		default:
			return authEvent{Ev: "auth", State: "none", Message: "GitHub: " + answer.Error}
		}
		creds := credentials{Token: answer.AccessToken, Scope: answer.Scope}
		if err := a.store.save(creds); err != nil {
			return authEvent{Ev: "auth", State: "none", Message: "Cannot store the token: " + err.Error()}
		}
		var user struct {
			Login string `json:"login"`
		}
		if _, err := a.gh.do(ctx, "GET", "/user", nil, &user, ""); err == nil {
			creds.Login = user.Login
			a.store.save(creds)
		}
		return authEvent{Ev: "auth", State: "ok", Login: creds.Login}
	}
	return authEvent{Ev: "auth", State: "none", Message: "The code expired. Start again."}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
