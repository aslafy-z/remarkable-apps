package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// localHeader must be present on every request of the frontend. A web page
// cannot send it without a CORS preflight, which is never answered.
const localHeader = "X-Library-Rm"

type server struct {
	store *store
	jobs  *jobs
	port  int
	// How long to wait before trying a taken port again.
	retry time.Duration

	mu       sync.Mutex
	nonce    string
	failures int
}

func newServer(home string, port int) *server {
	st := &store{home: home}
	s := &server{store: st, port: port, jobs: newJobs(st, inboxDir()), retry: 10 * time.Second}
	s.rotateNonce()
	pruneDir(coverDir, 60*24*time.Hour)
	pruneDir(filepath.Join(home, "cache"), 60*24*time.Hour)
	return s
}

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/state", s.local(s.handleState))
	mux.HandleFunc("/local/books", s.local(s.handleBooks))
	mux.HandleFunc("/local/feed", s.local(s.handleFeed))
	mux.HandleFunc("/local/search", s.local(s.handleSearch))
	mux.HandleFunc("/local/cover", s.local(s.handleCover))
	mux.HandleFunc("/local/download", s.local(s.handleDownload))
	mux.HandleFunc("/local/jobs", s.local(s.handleJobs))
	mux.HandleFunc("/local/jobs/finish", s.local(s.handleFinish))
	mux.HandleFunc("/local/forget", s.local(s.handleForget))
	mux.HandleFunc("/local/log", s.local(s.handleLog))
	mux.HandleFunc("/p/", s.handlePair)
	return mux
}

// run serves the local API and the pairing page. When the port is taken
// (an instance left by an earlier UI session) it keeps retrying instead of
// making the other process exit: a backend that dies crashes xochitl.
func (s *server) run() error {
	addr := fmt.Sprintf(":%d", s.port)
	var ln net.Listener
	for attempt := 0; ; attempt++ {
		var err error
		ln, err = net.Listen("tcp", addr)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			return err
		}
		if attempt == 0 {
			log.Printf("port %d is taken; retrying every 10 s", s.port)
		}
		time.Sleep(s.retry)
	}
	log.Printf("listening on %s, home %s", addr, s.store.home)
	httpServer := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusUnauthorized {
		status = http.StatusUnauthorized
	}
	writeJSON(w, status, map[string]string{"message": err.Error()})
}

type catalogView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	User   string `json:"user"`
	Paired bool   `json:"paired"`
}

func (s *server) handleState(w http.ResponseWriter, _ *http.Request) {
	var cats []catalogView
	paired := map[string]bool{}
	for _, c := range s.store.catalogs() {
		paired[c.ID] = true
		cats = append(cats, catalogView{ID: c.ID, Name: c.Name, URL: c.URL, User: c.User, Paired: true})
	}
	// Presets not paired yet are listed too, so the rail shows what the
	// phone can add.
	for _, p := range s.store.presets() {
		id := catalogID(p.URL)
		if !paired[id] {
			cats = append(cats, catalogView{ID: id, Name: p.Name, URL: p.URL})
		}
	}
	state := map[string]any{
		"catalogs": cats,
		"pair_url": "",
		"web":      webInterfaceUp(s.jobs.web),
		"pending":  s.store.pending(),
		"inbox":    s.jobs.inbox,
	}
	if ip := lanAddress(); ip != "" {
		state["pair_url"] = fmt.Sprintf("http://%s:%d/p/%s", ip, s.port, s.currentNonce())
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *server) catalogParam(w http.ResponseWriter, r *http.Request) (Catalog, bool) {
	c, ok := s.store.catalog(r.URL.Query().Get("cat"))
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "not_paired", "message": "This catalog is not paired yet. Scan the code with the phone."})
	}
	return c, ok
}

func (s *server) markHave(c Catalog, f *Feed) {
	h := s.store.history()
	for i := range f.Entries {
		if f.Entries[i].Kind == "book" {
			_, f.Entries[i].Have = h[historyKey(c.ID, f.Entries[i].ID)]
		}
	}
}

func (s *server) handleFeed(w http.ResponseWriter, r *http.Request) {
	c, ok := s.catalogParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	target := r.URL.Query().Get("url")
	f, err := s.store.cached(ctx, c, "feed:"+target, func(ctx context.Context) (*Feed, error) {
		return fetchFeed(ctx, c, target)
	})
	if err != nil {
		writeError(w, err)
		return
	}
	s.markHave(c, f)
	writeJSON(w, http.StatusOK, f)
}

func (s *server) handleSearch(w http.ResponseWriter, r *http.Request) {
	c, ok := s.catalogParam(w, r)
	if !ok {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "Nothing to search for."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	from := r.URL.Query().Get("from")
	f, err := s.store.cached(ctx, c, "search:"+from+"\x00"+q, func(ctx context.Context) (*Feed, error) {
		target, err := searchURL(ctx, c, from, q)
		if err != nil {
			return nil, err
		}
		return fetchFeed(ctx, c, target)
	})
	if err != nil {
		writeError(w, err)
		return
	}
	s.markHave(c, f)
	writeJSON(w, http.StatusOK, f)
}

func (s *server) handleCover(w http.ResponseWriter, r *http.Request) {
	c, ok := s.catalogParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	width, _ := strconv.Atoi(q.Get("w"))
	height, _ := strconv.Atoi(q.Get("h"))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	path, err := cover(ctx, c, q.Get("url"), width, height)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}

func (s *server) handleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req downloadRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "unreadable request"})
		return
	}
	job, err := s.jobs.start(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *server) handleJobs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"jobs": s.jobs.snapshot()})
}

func (s *server) handleFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID      string `json:"id"`
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "unreadable request"})
		return
	}
	if err := s.jobs.finish(req.ID, req.OK, req.Message); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"message": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleForget(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := s.store.remove(r.URL.Query().Get("cat")); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": err.Error()})
		return
	}
	s.rotateNonce()
	w.WriteHeader(http.StatusNoContent)
}

// handleLog writes a line from the frontend to the UI's journal, where the
// deploy checks look.
func (s *server) handleLog(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Line string `json:"line"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err == nil {
		log.Printf("ui: %s", req.Line)
	}
	w.WriteHeader(http.StatusNoContent)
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

// ---- pairing page, the only route other devices can reach

func (s *server) handlePair(w http.ResponseWriter, r *http.Request) {
	given := strings.TrimPrefix(r.URL.Path, "/p/")
	if subtle.ConstantTimeCompare([]byte(given), []byte(s.currentNonce())) != 1 {
		renderPair(w, http.StatusNotFound, pairView{Expired: true})
		return
	}
	view := pairView{Presets: s.store.presets(), Paired: s.store.catalogs()}
	switch r.Method {
	case http.MethodGet:
		view.Pick = r.URL.Query().Get("c")
		renderPair(w, http.StatusOK, view)
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := r.ParseForm(); err != nil {
			view.Error = "The form could not be read."
			renderPair(w, http.StatusBadRequest, view)
			return
		}
		view.Pick = r.PostFormValue("preset")
		view.URL = r.PostFormValue("url")
		view.User = strings.TrimSpace(r.PostFormValue("user"))
		c, err := s.verify(r.Context(), view.Pick, view.URL, view.User, r.PostFormValue("password"))
		if err == nil {
			err = s.store.put(c)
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
			view.Error = strings.ToUpper(msg[:1]) + msg[1:]
			if !strings.HasSuffix(view.Error, ".") {
				view.Error += "."
			}
			renderPair(w, http.StatusUnprocessableEntity, view)
			return
		}
		log.Printf("paired %s (%s) as %s", c.Name, c.URL, c.User)
		renderPair(w, http.StatusOK, pairView{Done: true, Name: c.Name, User: c.User, Nonce: given,
			Presets: s.store.presets(), Paired: s.store.catalogs()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// verify reads the catalog's root with the given login.
func (s *server) verify(ctx context.Context, preset, rawURL, user, password string) (Catalog, error) {
	name := ""
	for _, p := range s.store.presets() {
		if p.ID == preset {
			name = p.Name
			if strings.TrimSpace(rawURL) == "" {
				rawURL = p.URL
			}
		}
	}
	u, err := normalizeURL(rawURL)
	if err != nil {
		return Catalog{}, err
	}
	c := Catalog{ID: catalogID(u), Name: name, URL: u, User: user, Password: password}
	if c.Name == "" {
		c.Name = hostName(u)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	f, err := fetchFeed(ctx, c, "")
	if err != nil {
		return Catalog{}, err
	}
	if name == "" && f.Title != "" {
		c.Name = f.Title
	}
	return c, nil
}

func hostName(raw string) string {
	h := raw
	if i := strings.Index(h, "://"); i >= 0 {
		h = h[i+3:]
	}
	h, _, _ = strings.Cut(h, "/")
	return h
}
