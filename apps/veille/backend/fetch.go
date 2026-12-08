package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"

	readability "codeberg.org/readeck/go-readability/v2"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

const (
	userAgent = "Mozilla/5.0 (compatible; veille-rm/0.1; feed reader)"
	// Largest page body read.
	maxPageBytes = 6 << 20
	// Below this much extracted text, the whole page body is used.
	minArticleBytes = 250
)

var errLocalAddress = errors.New("refusing to connect to a local address")

// pageError is a failure that comes from the linked page itself (an HTTP
// error status, a file that is not text, a refused address), as opposed
// to the network. Fetching it again soon would fail the same way.
type pageError struct{ msg string }

func (e *pageError) Error() string { return e.msg }

// isPageError reports whether err is about the page rather than the
// network.
func isPageError(err error) bool {
	var pe *pageError
	return errors.As(err, &pe) || errors.Is(err, errLocalAddress)
}

// newHTTPClient builds the client shared by feed, API and page requests.
// Unless allowLocal is set, connections to loopback, private and link-local
// addresses are refused, so that a link found in a feed cannot reach
// services on the tablet or its network.
//
// An HTTP proxy (http://ip:port) is read from VEILLE_PROXY, or else from
// the file named by proxyFile at each request: it lets the tablet fetch
// through the computer it is plugged into when it has no Wi-Fi. Only that
// proxy's local address is allowed then.
func newHTTPClient(allowLocal bool, proxyFile string) *http.Client {
	proxyOf := func() *url.URL {
		p := os.Getenv("VEILLE_PROXY")
		if p == "" && proxyFile != "" {
			if data, err := os.ReadFile(proxyFile); err == nil {
				p = strings.TrimSpace(string(data))
			}
		}
		if u, err := url.Parse(p); err == nil && u.Host != "" {
			return u
		}
		return nil
	}
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			if allowLocal {
				return nil
			}
			if proxy := proxyOf(); proxy != nil && address == proxy.Host {
				return nil
			}
			addrPort, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			ip := addrPort.Addr().Unmap()
			if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
				ip.IsUnspecified() || ip.IsMulticast() {
				return errLocalAddress
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: 60 * time.Second,
		Transport: &http.Transport{
			Proxy:                 func(*http.Request) (*url.URL, error) { return proxyOf(), nil },
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
			MaxIdleConns:          16,
			MaxIdleConnsPerHost:   4,
			IdleConnTimeout:       60 * time.Second,
			ForceAttemptHTTP2:     true,
		},
	}
}

// page is the readable content of a web page. URL is its address after
// redirections. Blocks of kind "img" refer to Images by position.
type page struct {
	URL    string
	Title  string
	Byline string
	Blocks []block
	Images []imageRef
}

type fetcher struct {
	http *http.Client
}

// fetch downloads a page and extracts its main text.
func (f *fetcher) fetch(ctx context.Context, rawURL string) (*page, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, &pageError{"lien non pris en charge : " + rawURL}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.8,*/*;q=0.5")
	req.Header.Set("Accept-Language", "en")
	resp, err := f.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &pageError{fmt.Sprintf("%s a répondu HTTP %d", u.Host, resp.StatusCode)}
	}

	contentType := resp.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(contentType)
	body := io.LimitReader(resp.Body, maxPageBytes)
	switch {
	case mediaType == "" || mediaType == "text/html" || mediaType == "application/xhtml+xml":
		return extractHTML(body, contentType, resp.Request.URL)
	case strings.HasPrefix(mediaType, "text/"):
		text, err := charset.NewReader(body, contentType)
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(text)
		if err != nil {
			return nil, err
		}
		return &page{URL: resp.Request.URL.String(), Blocks: plainToBlocks(string(raw))}, nil
	default:
		return nil, &pageError{fmt.Sprintf("ce lien mène à un fichier %s, pas à une page de texte", mediaType)}
	}
}

// extractHTML runs the readability algorithm on a page. Pages it cannot
// make sense of fall back to the text of the whole body.
func extractHTML(body io.Reader, contentType string, pageURL *url.URL) (*page, error) {
	utf8Body, err := charset.NewReader(body, contentType)
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(utf8Body)
	if err != nil {
		return nil, err
	}
	pruneUnseen(doc)

	result := &page{URL: pageURL.String()}
	if article, ok := readable(doc, pageURL); ok {
		result.Title = strings.TrimSpace(article.Title())
		result.Byline = strings.TrimSpace(article.Byline())
		result.Blocks, result.Images = articleToBlocks(article.Node, pageURL)
	}
	if textLength(result.Blocks) < minArticleBytes {
		if whole := htmlToBlocks(findBody(doc), 0, true); len(whole) > 0 {
			result.Blocks, result.Images = whole, nil
		}
	}
	if result.Title == "" {
		result.Title = strings.TrimSpace(documentTitle(doc))
	}
	return result, nil
}

// readable wraps the readability parser, which works on a copy of doc.
func readable(doc *html.Node, pageURL *url.URL) (article readability.Article, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	parser := readability.NewParser()
	article, err := parser.ParseDocument(doc, pageURL)
	return article, err == nil && article.Node != nil
}

func findBody(doc *html.Node) *html.Node {
	if found := findElement(doc, atom.Body); found != nil {
		return found
	}
	return doc
}

func documentTitle(doc *html.Node) string {
	if title := findElement(doc, atom.Title); title != nil {
		return strings.Join(strings.Fields(textContent(title)), " ")
	}
	return ""
}

func findElement(n *html.Node, a atom.Atom) *html.Node {
	if n.Type == html.ElementNode && n.DataAtom == a {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findElement(c, a); found != nil {
			return found
		}
	}
	return nil
}

// friendlyError rewords the failures a reader can act on.
func friendlyError(err error) string {
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "La requête a expiré."
	case errors.Is(err, errLocalAddress):
		return "Ce lien mène à une adresse locale."
	case errors.As(err, &dnsErr),
		errors.Is(err, syscall.ENETUNREACH),
		errors.Is(err, syscall.EHOSTUNREACH),
		errors.Is(err, syscall.ENETDOWN):
		return "Pas de réseau. Vérifiez le Wi-Fi."
	}
	message := err.Error()
	if len(message) > 300 {
		message = message[:300] + "…"
	}
	return message
}
