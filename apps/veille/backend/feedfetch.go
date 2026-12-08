package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// Largest feed body read. Some full-content feeds weigh several MB.
const maxFeedBytes = 8 << 20

// feedValidators are the HTTP cache validators of the last fetch of a feed.
type feedValidators struct {
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
}

// fetchFeed downloads and parses a feed. With validators, a 304 answer
// returns notModified and no feed.
func fetchFeed(ctx context.Context, client *http.Client, feedURL string, v feedValidators) (f *parsedFeed, next feedValidators, notModified bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, v, false, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/feed+json, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.5")
	if v.ETag != "" {
		req.Header.Set("If-None-Match", v.ETag)
	}
	if v.LastModified != "" {
		req.Header.Set("If-Modified-Since", v.LastModified)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, v, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, v, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, v, false, &pageError{fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes))
	if err != nil {
		return nil, v, false, err
	}
	f, err = parseFeed(data, resp.Request.URL)
	if err != nil {
		return nil, v, false, err
	}
	next = feedValidators{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified")}
	return f, next, false, nil
}

// Paths tried, in order, when a page does not announce its feed.
var commonFeedPaths = []string{"/feed", "/rss.xml", "/atom.xml", "/index.xml", "/feed.xml", "/rss", "/feed/", "/blog/rss.xml", "/blog/feed.xml", "/blog/index.xml", "/posts/index.xml"}

// discoverFeed finds the feed of a site: the alternate links of its page
// first, then the usual paths. It returns the feed address and its parsed
// content.
func discoverFeed(ctx context.Context, client *http.Client, siteURL string) (string, *parsedFeed, error) {
	page, err := url.Parse(siteURL)
	if err != nil {
		return "", nil, err
	}
	var candidates []string
	if links, err := alternateLinks(ctx, client, page); err == nil {
		candidates = append(candidates, links...)
	}
	// Substack and Medium have fixed feed addresses.
	switch {
	case strings.HasSuffix(page.Hostname(), ".substack.com"):
		candidates = append(candidates, "https://"+page.Hostname()+"/feed")
	case page.Hostname() == "medium.com" && strings.HasPrefix(page.Path, "/@"):
		user := strings.SplitN(strings.TrimPrefix(page.Path, "/"), "/", 2)[0]
		candidates = append(candidates, "https://medium.com/feed/"+user)
	}
	root := &url.URL{Scheme: page.Scheme, Host: page.Host}
	for _, p := range commonFeedPaths {
		candidates = append(candidates, root.ResolveReference(&url.URL{Path: p}).String())
	}
	seen := map[string]bool{}
	var lastErr error = errors.New("no feed found")
	for _, c := range candidates {
		if seen[c] {
			continue
		}
		seen[c] = true
		f, _, _, err := fetchFeed(ctx, client, c, feedValidators{})
		if err == nil && len(f.Items) > 0 {
			return c, f, nil
		}
		if err != nil {
			lastErr = err
		}
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
	}
	return "", nil, lastErr
}

// alternateLinks reads the <link rel="alternate"> feed addresses of a page.
func alternateLinks(ctx context.Context, client *http.Client, page *url.URL) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &pageError{fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	body, err := charset.NewReader(io.LimitReader(resp.Body, 2<<20), resp.Header.Get("Content-Type"))
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(body)
	if err != nil {
		return nil, err
	}
	var links []string
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.DataAtom == atom.Link {
			rel := strings.ToLower(attribute(n, "rel"))
			typ := strings.ToLower(attribute(n, "type"))
			if strings.Contains(rel, "alternate") && (strings.Contains(typ, "rss") || strings.Contains(typ, "atom") || strings.Contains(typ, "feed+json")) {
				if href := resolve(resp.Request.URL, attribute(n, "href")); href != "" {
					// Comment feeds are not the blog.
					if !strings.Contains(strings.ToLower(href), "comments") {
						links = append(links, href)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return links, nil
}
