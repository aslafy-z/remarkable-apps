package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	userAgent = "rm-github/1.0 (reMarkable AppLoad client)"
	// Largest API answer read.
	maxAPIBytes = 16 << 20
)

// apiError is a failed GitHub request, classified for the frontend.
type apiError struct {
	// Code is auth, notfound, ratelimit, network or api.
	Code    string
	Message string
}

func (e *apiError) Error() string { return e.Message }

// describeError turns any error into the code and sentence the frontend
// shows.
func describeError(err error) (string, string) {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.Code, ae.Message
	}
	if errors.Is(err, errForcedOffline) {
		return "network", "Mode hors ligne : réseau coupé dans l'app."
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "network", "GitHub did not answer in time."
	}
	// Plane and hotel Wi-Fi intercept TLS before sign-in.
	var certErr *tls.CertificateVerificationError
	var recordErr tls.RecordHeaderError
	var authErr x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	if errors.As(err, &certErr) || errors.As(err, &recordErr) || errors.As(err, &authErr) || errors.As(err, &hostErr) {
		return "network", "GitHub cannot be reached securely: a Wi-Fi sign-in page?"
	}
	var dnsErr *net.DNSError
	var opErr *net.OpError
	if errors.As(err, &dnsErr) || errors.As(err, &opErr) {
		return "network", "No network. Check the tablet's Wi-Fi."
	}
	return "api", err.Error()
}

// github talks to the REST and GraphQL APIs with the stored token.
type github struct {
	http *http.Client
	// API root, https://api.github.com in production.
	api string
	// While this file exists every request fails at once as if the
	// network were down: the "Réseau: Hors ligne" switch, for plane Wi-Fi
	// that associates but never answers. Checked per request because the
	// backend lives until the next UI restart.
	offlineFile string
	// Web root, https://github.com, for the device flow and the
	// trending pages.
	web string
	// Root of raw.githubusercontent.com, for the explore collections.
	raw   string
	token func() string
}

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: 40 * time.Second}
}

// errForcedOffline is the cause of the failures the offline switch makes.
var errForcedOffline = errors.New("offline mode")

// forcedOffline tells whether the offline switch is on.
func (g *github) forcedOffline() bool {
	if g.offlineFile == "" {
		return false
	}
	_, err := os.Stat(g.offlineFile)
	return err == nil
}

// offlineError is what a request returns while the switch is on: a dial
// failure, so that it is handled as an unreachable GitHub everywhere.
func offlineError() error {
	return &net.OpError{Op: "dial", Net: "tcp", Err: errForcedOffline}
}

// isUnreachable tells an error raised before any byte reached GitHub: the
// name did not resolve or the connection was refused. A timeout is not
// one, the request may have arrived.
func isUnreachable(err error) bool {
	var dnsErr *net.DNSError
	var opErr *net.OpError
	if errors.As(err, &dnsErr) {
		return true
	}
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

// do sends one REST request. body, when not nil, is sent as JSON. out,
// when not nil, receives the decoded answer. accept overrides the media
// type, for the HTML renderings of README files.
func (g *github) do(ctx context.Context, method, path string, body, out any, accept string) (http.Header, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	if g.forcedOffline() {
		return nil, offlineError()
	}
	target := path
	if !strings.HasPrefix(path, "http") {
		target = g.api + path
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	if accept == "" {
		accept = "application/vnd.github+json"
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if t := g.token(); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return resp.Header, statusError(resp, data)
	}
	if out == nil || len(data) == 0 {
		return resp.Header, nil
	}
	if s, ok := out.(*string); ok {
		*s = string(data)
		return resp.Header, nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		// A captive portal answers HTML in place of GitHub.
		return resp.Header, &apiError{Code: "network", Message: "GitHub answered something else: a Wi-Fi sign-in page?"}
	}
	return resp.Header, nil
}

func statusError(resp *http.Response, data []byte) error {
	var payload struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	json.Unmarshal(data, &payload)
	message := payload.Message
	if len(payload.Errors) > 0 && payload.Errors[0].Message != "" {
		message += ": " + payload.Errors[0].Message
	}
	if message == "" {
		message = resp.Status
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return &apiError{Code: "auth", Message: "GitHub refused the sign-in. Sign in again."}
	case resp.StatusCode == http.StatusNotFound:
		return &apiError{Code: "notfound", Message: "Not found, or not visible with this sign-in."}
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "" {
			wait := ""
			if reset, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
				wait = fmt.Sprintf(" Try again in %d min.", max(1, (reset-time.Now().Unix()+59)/60))
			}
			return &apiError{Code: "ratelimit", Message: "GitHub rate limit reached." + wait}
		}
	}
	return &apiError{Code: "api", Message: "GitHub: " + message}
}

// graphql runs one query. GitHub answers 200 with an errors list when a
// part of the query failed; the first error is returned.
func (g *github) graphql(ctx context.Context, query string, vars map[string]any, out any) error {
	return g.runGraphQL(ctx, query, vars, out, false)
}

// graphqlPartial runs a query of independent parts (aliased lookups): the
// parts that failed are left null and only a query with no data fails.
func (g *github) graphqlPartial(ctx context.Context, query string, vars map[string]any, out any) error {
	return g.runGraphQL(ctx, query, vars, out, true)
}

func (g *github) runGraphQL(ctx context.Context, query string, vars map[string]any, out any, partial bool) error {
	var answer struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if _, err := g.do(ctx, http.MethodPost, "/graphql", map[string]any{"query": query, "variables": vars}, &answer, ""); err != nil {
		return err
	}
	hasData := len(answer.Data) > 0 && string(answer.Data) != "null"
	if len(answer.Errors) > 0 && !(partial && hasData) {
		if answer.Errors[0].Type == "NOT_FOUND" {
			return &apiError{Code: "notfound", Message: "Not found, or not visible with this sign-in."}
		}
		return &apiError{Code: "api", Message: "GitHub: " + answer.Errors[0].Message}
	}
	if !hasData {
		return &apiError{Code: "api", Message: "GitHub sent no data."}
	}
	return json.Unmarshal(answer.Data, out)
}

// form posts a form to github.com, as the OAuth endpoints expect.
func (g *github) form(ctx context.Context, path string, values url.Values, out any) error {
	if g.forcedOffline() {
		return offlineError()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.web+path, strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := g.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return statusError(resp, data)
	}
	return json.Unmarshal(data, out)
}

// Largest web page read: the trending page weighs about 600 kB.
const maxPageBytes = 4 << 20

// page fetches a public web page. It never carries the token: the page is
// github.com or raw.githubusercontent.com, read as an anonymous visitor.
func (g *github) page(ctx context.Context, target string) (string, error) {
	if g.forcedOffline() {
		return "", offlineError()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "text/html,text/plain;q=0.9,*/*;q=0.8")
	req.Header.Set("User-Agent", userAgent)
	resp, err := g.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 300 {
		return "", statusError(resp, data)
	}
	return string(data), nil
}

// hasNextPage reads the Link header of a paged REST answer.
func hasNextPage(h http.Header) bool {
	return strings.Contains(h.Get("Link"), `rel="next"`)
}
