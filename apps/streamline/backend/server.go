package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// localHeader must be present on every request of the frontend. A web page
// cannot send it without a CORS preflight, which is never answered.
const localHeader = "X-Streamline-Rm"

// upstream talks to the Streamline server. It follows no redirect, so the
// API key is only ever sent to the host the user paired with.
// A short dial timeout lets a read fall back to its cached copy quickly when
// the network is gone.
var upstream = &http.Client{
	Timeout:   60 * time.Second,
	Transport: upstreamTransport(),
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func upstreamTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	t.TLSHandshakeTimeout = 10 * time.Second
	return t
}

type credentials struct {
	Server string `json:"server"`
	APIKey string `json:"api_key"`
	User   string `json:"user,omitempty"`
	Role   string `json:"role,omitempty"`
}

type server struct {
	home string
	port int
	// cacheRoot holds the last good answers of read requests, one
	// directory per port.
	cacheRoot string
	now       func() time.Time

	mu       sync.Mutex
	nonce    string
	failures int
}

func newServer(home string, port int) *server {
	cacheRoot := os.Getenv("STREAMLINE_RM_CACHE")
	if cacheRoot == "" {
		cacheRoot = filepath.Join(home, "cache")
	}
	s := &server{home: home, port: port, cacheRoot: cacheRoot, now: time.Now}
	s.rotateNonce()
	return s
}

func (s *server) run() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/state", s.local(s.handleState))
	mux.HandleFunc("/local/unpair", s.local(s.handleUnpair))
	mux.HandleFunc("/api/v1/", s.local(s.handleProxy))
	mux.HandleFunc("/p/", s.handlePair)

	addr := fmt.Sprintf(":%d", s.port)
	// A port held by another process is retried until it frees up: the
	// companion never exits by itself, because AppLoad crashes xochitl when
	// a backend exits.
	var ln net.Listener
	for {
		var err error
		ln, err = net.Listen("tcp", addr)
		if err == nil {
			break
		}
		log.Printf("listen %s: %v; retrying in %s", addr, err, listenRetry)
		time.Sleep(listenRetry)
	}
	log.Printf("listening on %s, home %s, cache %s", addr, s.home, s.cacheDir())
	httpServer := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return httpServer.Serve(ln)
}

// local restricts a handler to the frontend running on the same device.
func (s *server) local(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() ||
			r.Header.Get(localHeader) == "" || r.Header.Get("Origin") != "" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (s *server) rotateNonce() {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	s.mu.Lock()
	s.nonce = hex.EncodeToString(raw)
	s.failures = 0
	s.mu.Unlock()
}

func (s *server) currentNonce() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nonce
}

func (s *server) credentialsPath() string { return filepath.Join(s.home, "credentials.json") }

func (s *server) loadCredentials() (credentials, bool) {
	var c credentials
	raw, err := os.ReadFile(s.credentialsPath())
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Server == "" || c.APIKey == "" {
		return credentials{}, false
	}
	return c, true
}

func (s *server) saveCredentials(c credentials) error {
	if err := os.MkdirAll(s.home, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	tmp := s.credentialsPath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.credentialsPath()); err != nil {
		return err
	}
	s.clearCache()
	return nil
}

// defaultServer is the server URL offered on the pairing page before any
// pairing happened. The deploy script writes it.
func (s *server) defaultServer() string {
	var cfg struct {
		Server string `json:"server"`
	}
	raw, err := os.ReadFile(filepath.Join(s.home, "config.json"))
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		return ""
	}
	return cfg.Server
}

// lanAddress returns the IPv4 address a phone on the same network can reach.
// The USB network of the tablet is skipped.
func lanAddress() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	best := ""
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 ||
			strings.HasPrefix(iface.Name, "usb") || strings.HasPrefix(iface.Name, "docker") ||
			strings.HasPrefix(iface.Name, "br-") || strings.HasPrefix(iface.Name, "veth") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			if strings.HasPrefix(iface.Name, "wl") {
				return ipnet.IP.String()
			}
			if best == "" {
				best = ipnet.IP.String()
			}
		}
	}
	return best
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) handleState(w http.ResponseWriter, _ *http.Request) {
	c, paired := s.loadCredentials()
	state := map[string]any{"paired": paired, "pair_url": "", "server": s.defaultServer()}
	if paired {
		state["server"] = c.Server
		state["user"] = c.User
		state["role"] = c.Role
	}
	if ip := lanAddress(); ip != "" {
		state["pair_url"] = fmt.Sprintf("http://%s:%d/p/%s", ip, s.port, s.currentNonce())
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *server) handleUnpair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := os.Remove(s.credentialsPath()); err != nil && !os.IsNotExist(err) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": err.Error()})
		return
	}
	s.clearCache()
	s.rotateNonce()
	w.WriteHeader(http.StatusNoContent)
}

// handleProxy relays a call of the frontend to the server with the API key.
// The last good answer of each GET is kept on disk; when the server cannot
// be reached, a GET is answered from that copy, marked offline. Other
// methods are never cached and fail offline.
func (s *server) handleProxy(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCredentials()
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "not_paired", "message": "This tablet is not paired."})
		return
	}
	pathQuery := r.URL.Path
	if r.URL.RawQuery != "" {
		pathQuery += "?" + r.URL.RawQuery
	}
	read := r.Method == http.MethodGet
	cacheFile := s.cacheFile(c.Server, pathQuery)
	req, err := http.NewRequestWithContext(r.Context(), r.Method, c.Server+pathQuery, r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": "unreachable", "message": err.Error()})
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-API-Key", c.APIKey)
	req.Header.Set("User-Agent", "streamline-remarkable")
	resp, err := upstream.Do(req)
	if read && (err != nil || unavailable(resp.StatusCode)) {
		if cached, ok := s.loadCached(cacheFile); ok {
			if resp != nil {
				resp.Body.Close()
			}
			writeStamped(w, cached.ContentType, cached.Body, true, cached.SyncedAt)
			return
		}
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": "unreachable", "message": "Server unreachable: " + shortError(err)})
		return
	}
	defer resp.Body.Close()
	if read && resp.StatusCode == http.StatusOK {
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxCachedBody+1))
		if err == nil && len(body) <= maxCachedBody && json.Valid(body) {
			now := s.now().Unix()
			answer := cachedAnswer{SyncedAt: now, ContentType: resp.Header.Get("Content-Type"), Body: body}
			if err := s.storeCached(cacheFile, answer); err != nil {
				log.Printf("cache: %v", err)
			}
			writeStamped(w, answer.ContentType, body, false, now)
			return
		}
		if err != nil {
			if cached, ok := s.loadCached(cacheFile); ok {
				writeStamped(w, cached.ContentType, cached.Body, true, cached.SyncedAt)
				return
			}
			writeJSON(w, http.StatusBadGateway, map[string]string{"code": "unreachable", "message": "Server unreachable: " + shortError(err)})
			return
		}
		relayHeader(w, resp)
		_, _ = w.Write(body)
		_, _ = io.Copy(w, resp.Body)
		return
	}
	relayHeader(w, resp)
	_, _ = io.Copy(w, resp.Body)
}

// unavailable tells the answers of a proxy in front of a server that is
// down, which count as a network failure.
func unavailable(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

func relayHeader(w http.ResponseWriter, resp *http.Response) {
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(resp.StatusCode)
}

func shortError(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err.Error()
	}
	return err.Error()
}

// verifyKey asks the server who the key belongs to.
func verifyKey(server, key string) (credentials, error) {
	req, err := http.NewRequest(http.MethodGet, server+"/api/v1/auth/me", nil)
	if err != nil {
		return credentials{}, errors.New("that server address is not a valid URL")
	}
	req.Header.Set("X-API-Key", key)
	req.Header.Set("User-Agent", "streamline-remarkable")
	client := *upstream
	client.Timeout = 15 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return credentials{}, fmt.Errorf("the tablet cannot reach %s (%s)", server, shortError(err))
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return credentials{}, errors.New("the server refused this key")
	case resp.StatusCode == http.StatusTooManyRequests:
		return credentials{}, errors.New("too many failed attempts, the server asks to wait before retrying")
	case resp.StatusCode != http.StatusOK:
		return credentials{}, fmt.Errorf("the server answered %s", resp.Status)
	}
	var me struct {
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&me); err != nil || me.Email == "" {
		return credentials{}, errors.New("that address does not answer like a Streamline server")
	}
	user := me.DisplayName
	if user == "" {
		user = me.Email
	}
	return credentials{Server: server, APIKey: key, User: user, Role: me.Role}, nil
}

func normalizeServer(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the server address is missing")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("the server address must look like https://streamline.example.com")
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

func (s *server) handlePair(w http.ResponseWriter, r *http.Request) {
	given := strings.TrimPrefix(r.URL.Path, "/p/")
	nonce := s.currentNonce()
	if subtle.ConstantTimeCompare([]byte(given), []byte(nonce)) != 1 {
		renderPair(w, http.StatusNotFound, pairView{Expired: true})
		return
	}
	view := pairView{Server: s.defaultServer()}
	if c, ok := s.loadCredentials(); ok {
		view.Server = c.Server
	}
	switch r.Method {
	case http.MethodGet:
		renderPair(w, http.StatusOK, view)
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := r.ParseForm(); err != nil {
			view.Error = "The form could not be read."
			renderPair(w, http.StatusBadRequest, view)
			return
		}
		view.Server = r.PostFormValue("server")
		key := strings.TrimSpace(r.PostFormValue("key"))
		serverURL, err := normalizeServer(view.Server)
		if err == nil && key == "" {
			err = errors.New("the API key is missing")
		}
		var creds credentials
		if err == nil {
			creds, err = verifyKey(serverURL, key)
		}
		if err == nil {
			err = s.saveCredentials(creds)
		}
		if err != nil {
			s.mu.Lock()
			s.failures++
			exhausted := s.failures >= 10
			s.mu.Unlock()
			if exhausted {
				s.rotateNonce()
			}
			msg := err.Error()
			view.Error = strings.ToUpper(msg[:1]) + msg[1:] + "."
			renderPair(w, http.StatusUnprocessableEntity, view)
			return
		}
		s.rotateNonce()
		log.Printf("paired with %s as %s (%s)", creds.Server, creds.User, creds.Role)
		renderPair(w, http.StatusOK, pairView{Done: true, Server: creds.Server, User: creds.User, Role: creds.Role})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
