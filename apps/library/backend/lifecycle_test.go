package main

import (
	"encoding/binary"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestOfflineFeedComesFromTheCache(t *testing.T) {
	h := newHarness(t)
	h.pair("bookorbit", "tablet", "secret-pass")
	bo := catalogID(h.opds.URL + "/api/v1/opds")
	var live Feed
	h.local("GET", "/local/feed?cat="+bo, nil, &live)
	if live.Offline || live.Synced == 0 || len(live.Entries) != 2 {
		t.Fatalf("live %+v", live)
	}
	h.opds.Close()
	var cached Feed
	if code := h.local("GET", "/local/feed?cat="+bo, nil, &cached); code != http.StatusOK {
		t.Fatalf("offline status %d", code)
	}
	if !cached.Offline || cached.Synced != live.Synced || len(cached.Entries) != 2 || cached.Problem == "" {
		t.Fatalf("cached %+v", cached)
	}
	// A page never read has nothing to fall back on.
	var missing map[string]string
	code := h.local("GET", "/local/feed?cat="+bo+"&url="+url.QueryEscape(h.opds.URL+"/api/v1/opds/catalog"), nil, &missing)
	if code == http.StatusOK || !strings.Contains(missing["message"], "unreachable") {
		t.Fatalf("missing page: %d %v", code, missing)
	}
}

func TestRefusedLoginIsNotHiddenByTheCache(t *testing.T) {
	h := newHarness(t)
	h.pair("bookorbit", "tablet", "secret-pass")
	bo := catalogID(h.opds.URL + "/api/v1/opds")
	h.local("GET", "/local/feed?cat="+bo, nil, nil)
	c, _ := h.srv.store.catalog(bo)
	c.Password = "revoked"
	h.srv.store.put(c)
	if code := h.local("GET", "/local/feed?cat="+bo, nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("status %d", code)
	}
}

func appLoadPair(t *testing.T) (*conn, *conn) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	return &conn{fd: fds[0]}, &conn{fd: fds[1]}
}

// sendAsAppLoad writes header and body as two records, the body even when
// empty, like AppLoad's management.cpp.
func sendAsAppLoad(t *testing.T, c *conn, typ int32, body string) {
	t.Helper()
	header := make([]byte, 8)
	binary.LittleEndian.PutUint32(header[0:4], uint32(typ))
	binary.LittleEndian.PutUint32(header[4:8], uint32(len(body)))
	if err := c.writeRecord(header); err != nil {
		t.Fatal(err)
	}
	if err := c.writeRecord([]byte(body)); err != nil {
		t.Fatal(err)
	}
}

// The companion never exits on its own: terminate, any message or the end
// of the socket leave it running.
func TestBackendNeverExitsOnItsOwn(t *testing.T) {
	c, peer := appLoadPair(t)
	defer c.close()
	done := make(chan struct{})
	go func() { drain(c); close(done) }()
	sendAsAppLoad(t, peer, msgNewCoordinator, "1")
	sendAsAppLoad(t, peer, msgTerminate, "")
	sendAsAppLoad(t, peer, msgLostCoordinator, "0")
	select {
	case <-done:
		t.Fatal("drain returned while the socket is open")
	case <-time.After(200 * time.Millisecond):
	}
	peer.close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("drain did not return at the end of the socket")
	}
}
