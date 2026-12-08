package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// localHeader must be present on every JSON request of the frontend. A web
// page cannot send it without a CORS preflight, which is never answered.
const localHeader = "X-Photos-Rm"

type credentials struct {
	Server string `json:"server"`
	APIKey string `json:"api_key"`
	User   string `json:"user,omitempty"`
	Email  string `json:"email,omitempty"`
}

type server struct {
	home  string
	port  int
	cache *diskCache
	sleep sleepScreen

	mu       sync.Mutex
	nonce    string
	failures int

	imm *immich
	// Pinned collections, kept whole for use without a network.
	pins     *pinStore
	activity activity
	// When Immich last failed to answer: for a while after, pinned
	// collections are served from the tablet without asking it again.
	offlineAt    time.Time
	prefetchOnce sync.Once
	// Failures per photo across syncs, owned by the prefetch worker.
	photoFailures map[string]int
	// Decoded sources of recently viewed photos, for zoom and pan.
	sources *sourceCache
	// Limits concurrent downloads from Immich and concurrent image work,
	// which is CPU bound on the two cores of the tablet.
	fetchSlots chan struct{}
	cpuSlots   chan struct{}
}

func newServer(home, cacheDir, pinsDir string, port int) *server {
	s := &server{
		home:       home,
		port:       port,
		cache:      newDiskCache(cacheDir, 400<<20),
		pins:       newPinStore(pinsDir, pinCap()),
		sleep:      defaultSleepScreen(home),
		sources:    newSourceCache(3),
		fetchSlots: make(chan struct{}, 4),
		cpuSlots:   make(chan struct{}, 2),
	}
	s.rotateNonce()
	if c, ok := s.loadCredentials(); ok {
		s.imm = s.newClient(c)
	}
	return s
}

// simulateFlag is a file whose presence makes every call to Immich fail as
// if the network were down, to try the offline mode without cutting the
// tablet's Wi-Fi. A flag older than an hour is ignored, so that one left
// behind does not look like a lasting outage.
func (s *server) simulateFlag() string { return filepath.Join(s.home, "simulate-offline") }

func (s *server) simulatingOffline() bool {
	info, err := os.Stat(s.simulateFlag())
	return err == nil && time.Since(info.ModTime()) < time.Hour
}

func (s *server) newClient(c credentials) *immich {
	imm := newImmich(c)
	imm.offline = s.simulatingOffline
	return imm
}

// markOffline records that Immich did not answer; recentlyOffline is true
// for offlineWindow after.
func (s *server) markOffline() {
	s.mu.Lock()
	s.offlineAt = time.Now()
	s.mu.Unlock()
}

// onlineAgain forgets a failure once Immich answered.
func (s *server) onlineAgain() {
	s.mu.Lock()
	s.offlineAt = time.Time{}
	s.mu.Unlock()
}

const offlineWindow = 30 * time.Second

func (s *server) recentlyOffline() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.offlineAt.IsZero() && time.Since(s.offlineAt) < offlineWindow
}

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/state", s.local(s.handleState))
	mux.HandleFunc("/local/unpair", s.local(s.handleUnpair))
	mux.HandleFunc("/local/months", s.local(s.paired(s.offline(s.handleMonths))))
	mux.HandleFunc("/local/bucket", s.local(s.paired(s.offline(s.handleBucket))))
	mux.HandleFunc("/local/albums", s.local(s.paired(s.offline(s.handleAlbums))))
	mux.HandleFunc("/local/people", s.local(s.paired(s.offline(s.handlePeople))))
	mux.HandleFunc("/local/search", s.local(s.paired(s.offline(s.handleSearch))))
	mux.HandleFunc("/local/info", s.local(s.paired(s.offline(s.handleInfo))))
	mux.HandleFunc("/local/sleep", s.local(s.handleSleep))
	mux.HandleFunc("/local/pins", s.local(s.paired(s.handlePins)))
	// Images are loaded by QML Image elements, which cannot add a header:
	// they are only restricted to the loopback interface.
	mux.HandleFunc("/img/", s.loopback(s.paired(s.handleImage)))
	mux.HandleFunc("/p/", s.handlePair)
	return mux
}

// run serves forever. It never returns and never exits the process: when
// a backend goes away, AppLoad 0.4.2 writes to its dead socket and the UI
// crashes. A port still held (by an instance left from an earlier UI
// session) is retried until it frees.
func (s *server) run() {
	addr := fmt.Sprintf(":%d", s.port)
	go s.cache.trim()
	logged := false
	for {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			if !logged {
				log.Printf("listen %s: %v; retrying", addr, err)
				logged = true
			}
			time.Sleep(2 * time.Second)
			continue
		}
		log.Printf("listening on %s, home %s", addr, s.home)
		logged = false
		// The port is the lock: only the companion that holds it syncs the
		// pinned collections, from the index as it is on disk now.
		s.prefetchOnce.Do(func() {
			s.pins.reload()
			go s.prefetchLoop()
		})
		httpServer := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
		log.Printf("serve: %v", httpServer.Serve(ln))
		time.Sleep(2 * time.Second)
	}
}

func isLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return err == nil && ip != nil && ip.IsLoopback()
}

func (s *server) loopback(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) || r.Header.Get("Origin") != "" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

// local restricts a handler to the frontend running on the same device.
func (s *server) local(next http.HandlerFunc) http.HandlerFunc {
	return s.loopback(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(localHeader) == "" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	})
}

func (s *server) client() *immich {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.imm
}

func (s *server) paired(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.client() == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "not_paired", "message": "Cette tablette n'est pas appairée."})
			return
		}
		// The prefetch of pinned collections waits while the user waits.
		if r.URL.Path != "/local/pins" {
			s.activity.begin()
			defer s.activity.end()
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
	if old, ok := s.loadCredentials(); ok && (old.Server != c.Server || old.User != c.User) {
		s.forgetLibrary()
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
	s.mu.Lock()
	s.imm = s.newClient(c)
	s.mu.Unlock()
	return nil
}

// forgetLibrary deletes everything kept from an account: the stored
// answers, the pinned collections and the rendered images.
func (s *server) forgetLibrary() {
	_ = os.RemoveAll(s.offlineDir())
	s.pins.clear()
	_ = s.cache.clear()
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
// The USB network of the tablet and the Tailscale interface are skipped.
func lanAddress() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	best := ""
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 ||
			strings.HasPrefix(iface.Name, "usb") || strings.HasPrefix(iface.Name, "docker") ||
			strings.HasPrefix(iface.Name, "br-") || strings.HasPrefix(iface.Name, "veth") ||
			strings.HasPrefix(iface.Name, "tailscale") {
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
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	var ue *upstreamError
	if errors.As(err, &ue) {
		writeJSON(w, http.StatusBadGateway, map[string]any{"code": ue.code, "status": ue.status, "message": ue.message})
		return
	}
	writeJSON(w, http.StatusBadGateway, map[string]string{"code": "unreachable", "message": "Immich injoignable : " + shortError(err)})
}

func (s *server) handleState(w http.ResponseWriter, _ *http.Request) {
	c, paired := s.loadCredentials()
	state := map[string]any{
		"paired":    paired,
		"pair_url":  "",
		"server":    s.defaultServer(),
		"sleep":     s.sleep.status(),
		"simulated": s.simulatingOffline(),
	}
	if paired {
		state["server"] = c.Server
		state["user"] = c.User
		state["email"] = c.Email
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
	s.mu.Lock()
	s.imm = nil
	s.mu.Unlock()
	// The stored library belongs to the account just removed.
	s.forgetLibrary()
	s.rotateNonce()
	w.WriteHeader(http.StatusNoContent)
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
		log.Printf("paired with %s as %s", creds.Server, creds.User)
		renderPair(w, http.StatusOK, pairView{Done: true, Server: creds.Server, User: creds.User})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
