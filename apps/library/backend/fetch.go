package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// client talks to the catalogs. Redirects stay on the catalog's origin so
// that the Basic credentials never leave it.
var client = &http.Client{
	Timeout: 90 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
			req.Header.Del("Authorization")
		}
		return nil
	},
}

const userAgent = "remarkable-library/1 (OPDS client)"

// statusError is an HTTP answer the user can act on.
type statusError struct {
	code int
	msg  string
}

func (e *statusError) Error() string { return e.msg }

func open(ctx context.Context, c Catalog, target string, accept string) (*http.Response, error) {
	if !sameOrigin(c.URL, target) {
		return nil, fmt.Errorf("refusing to send the %s login to another server", c.Name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	if c.User != "" || c.Password != "" {
		req.SetBasicAuth(c.User, c.Password)
	}
	req.Header.Set("User-Agent", userAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s is unreachable (%s)", c.Name, shortError(err))
	}
	if resp.StatusCode >= 300 {
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return nil, &statusError{resp.StatusCode, c.Name + " refused the tablet's OPDS login. Pair it again from the phone."}
		case http.StatusForbidden:
			return nil, &statusError{resp.StatusCode, c.Name + " does not allow this account to use OPDS."}
		case http.StatusNotFound:
			return nil, &statusError{resp.StatusCode, c.Name + " has nothing at that address."}
		}
		return nil, &statusError{resp.StatusCode, fmt.Sprintf("%s answered %s.", c.Name, resp.Status)}
	}
	return resp, nil
}

const feedAccept = "application/atom+xml;profile=opds-catalog, application/opds+json;q=0.9, application/atom+xml;q=0.8, application/json;q=0.5, */*;q=0.1"

func fetchFeed(ctx context.Context, c Catalog, target string) (*Feed, error) {
	if target == "" {
		target = c.URL
	}
	resp, err := open(ctx, c, target, feedAccept)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("%s stopped answering (%s)", c.Name, shortError(err))
	}
	f, err := parseFeed(body, resp.Header.Get("Content-Type"), resp.Request.URL)
	if err != nil {
		return nil, err
	}
	if f.Search == "" && f.openHref != "" {
		if t, err := searchTemplate(ctx, c, f.openHref); err == nil {
			f.Search = t
		}
	}
	return f, nil
}

var (
	templatesMu sync.Mutex
	templates   = map[string]string{}
)

// searchTemplate reads an OpenSearch description once per address.
func searchTemplate(ctx context.Context, c Catalog, href string) (string, error) {
	templatesMu.Lock()
	t, ok := templates[href]
	templatesMu.Unlock()
	if ok {
		return t, nil
	}
	resp, err := open(ctx, c, href, "application/opensearchdescription+xml, */*;q=0.5")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	t, err = parseOpenSearch(body, resp.Request.URL)
	if err != nil {
		return "", err
	}
	templatesMu.Lock()
	templates[href] = t
	templatesMu.Unlock()
	return t, nil
}

// searchURL finds the search of a feed (the root when from is empty) and
// fills it with the query.
func searchURL(ctx context.Context, c Catalog, from, query string) (string, error) {
	f, err := fetchFeed(ctx, c, from)
	if err != nil {
		return "", err
	}
	if f.Search == "" && from != "" {
		if f, err = fetchFeed(ctx, c, ""); err != nil {
			return "", err
		}
	}
	if f.Search == "" {
		return "", fmt.Errorf("%s does not offer a search", c.Name)
	}
	return fillTemplate(f.Search, query), nil
}

func shortError(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "no such host"), strings.Contains(msg, "server misbehaving"):
		return "no network or unknown address"
	case strings.Contains(msg, "deadline exceeded"), strings.Contains(msg, "Timeout"):
		return "timed out"
	case strings.Contains(msg, "connection refused"):
		return "connection refused"
	}
	return msg
}
