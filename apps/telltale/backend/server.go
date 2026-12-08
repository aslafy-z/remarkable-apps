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
	"syscall"
	"time"
)

// localHeader must be present on every request of the frontend. A web page
// cannot send it without a CORS preflight, which is never answered.
const localHeader = "X-Telltale-Rm"

// netConfig is how the companion reaches the server: "route" is auto,
// direct or tailscale; "dns" is the tailnet DNS server that knows the lab's
// names (host:port), empty to let tailscaled resolve.
type netConfig struct {
	Server string `json:"server"`
	Route  string `json:"route"`
	DNS    string `json:"dns"`
}

// upstream talks to the TelltaleDNS server. It follows no redirect, so the
// token is only ever sent to the host the user paired with.
var upstream = newUpstream(netConfig{})

func newUpstream(cfg netConfig) *http.Client {
	mode := cfg.Route
	if mode == "" {
		mode = "auto"
	}
	d := &dialer{mode: mode, dns: cfg.DNS, socket: tailscaledSocket, direct: net.Dialer{Timeout: 10 * time.Second}}
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         d.DialContext,
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        4,
			IdleConnTimeout:     60 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type credentials struct {
	Server string `json:"server"`
	Token  string `json:"token"`
	User   string `json:"user,omitempty"`
	Role   string `json:"role,omitempty"`
}

type server struct {
	home string
	port int

	mu       sync.Mutex
	nonce    string
	failures int
}

func newServer(home string, port int) *server {
	s := &server{home: home, port: port}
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
	var ln net.Listener
	var err error
	// An instance that holds the port keeps serving the frontend: it is
	// never asked to exit, since a backend exiting under AppLoad crashes the
	// UI. This one waits for the port instead.
	for attempt := 0; attempt < 20; attempt++ {
		ln, err = net.Listen("tcp", addr)
		if err == nil || !errors.Is(err, syscall.EADDRINUSE) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	log.Printf("listening on %s, home %s", addr, s.home)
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
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Server == "" || c.Token == "" {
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
	return os.Rename(tmp, s.credentialsPath())
}

// config is written by the deploy script: the server offered on the
// pairing page before any pairing happened, and how to reach it.
func loadConfig(home string) netConfig {
	var cfg netConfig
	raw, err := os.ReadFile(filepath.Join(home, "config.json"))
	if err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	return cfg
}

func (s *server) defaultServer() string { return loadConfig(s.home).Server }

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
	state["route"] = lastRoute.get()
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

func (s *server) handleProxy(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCredentials()
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "not_paired", "message": "This tablet is not paired."})
		return
	}
	target := c.Server + r.URL.Path
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	cacheable := r.Method == http.MethodGet
	// unreachable answers from the cache when it can, else with the error.
	unreachable := func(message string) {
		if cacheable && s.serveCached(w, r.URL.RequestURI(), c.Server) {
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": "unreachable", "message": message})
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": "unreachable", "message": err.Error()})
		return
	}
	for _, h := range []string{"Content-Type", "If-Match", "X-Telltale-Reason"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("User-Agent", "telltale-remarkable")
	resp, err := upstream.Do(req)
	if err != nil {
		unreachable("Server unreachable: " + shortError(err))
		return
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	// TelltaleDNS answers unknown routes with problem+json. Anything else
	// came from a proxy in front of it: the name led somewhere else.
	if resp.StatusCode == http.StatusNotFound && !strings.Contains(ct, "json") {
		unreachable(notReached(c.Server))
		return
	}
	if resp.StatusCode >= 500 && resp.StatusCode != http.StatusServiceUnavailable && cacheable {
		unreachable("The server answered " + resp.Status)
		return
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if !cacheable || resp.StatusCode != http.StatusOK {
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCachedBody+1))
	if err != nil {
		unreachable("Server unreachable: " + shortError(err))
		return
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
	if len(body) <= maxCachedBody {
		s.storeCached(r.URL.RequestURI(), c.Server, body)
	}
}

// notReached explains a server name that leads to another web server, as
// a lab name does from outside the home networks and the tailnet.
func notReached(server string) string {
	return server + " is not reachable from here (route " + cmpOr(lastRoute.get(), "none") +
		"). Join the home Wi-Fi, or sign in to Tailscale on the tablet."
}

func cmpOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func shortError(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err.Error()
	}
	return err.Error()
}

// verifyKey asks the server who the token belongs to.
func verifyKey(server, key string) (credentials, error) {
	req, err := http.NewRequest(http.MethodGet, server+"/api/v1/auth/me", nil)
	if err != nil {
		return credentials{}, errors.New("that server address is not a valid URL")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "telltale-remarkable")
	client := *upstream
	client.Timeout = 15 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return credentials{}, fmt.Errorf("the tablet cannot reach %s (%s)", server, shortError(err))
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return credentials{}, errors.New("the server refused this token")
	case resp.StatusCode == http.StatusTooManyRequests:
		return credentials{}, errors.New("too many failed attempts, the server asks to wait before retrying")
	case resp.StatusCode == http.StatusNotFound && !strings.Contains(resp.Header.Get("Content-Type"), "json"):
		return credentials{}, errors.New(notReached(server))
	case resp.StatusCode != http.StatusOK:
		return credentials{}, fmt.Errorf("the server answered %s", resp.Status)
	}
	var me struct {
		Username string `json:"username"`
		Role     string `json:"role"`
		Via      string `json:"via"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&me); err != nil || me.Username == "" {
		return credentials{}, errors.New("that address does not answer like a TelltaleDNS server")
	}
	return credentials{Server: server, Token: key, User: me.Username, Role: me.Role}, nil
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
		return "", errors.New("the server address must look like https://telltale.example.com")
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
			err = errors.New("the token is missing")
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
