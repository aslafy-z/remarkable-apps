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
	"net/url"
	"strings"
	"sync"
	"time"
)

// localHeader must be present on every request of the frontend. A web page
// cannot send it without a CORS preflight, which is never answered.
const localHeader = "X-Lab-Rm"

type server struct {
	lab  *lab
	port int

	mu       sync.Mutex
	nonce    string
	failures int
}

func newServer(l *lab, port int) *server {
	s := &server{lab: l, port: port}
	s.rotateNonce()
	return s
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/state", s.local(s.handleState))
	mux.HandleFunc("/local/home", s.local(s.handleHome))
	mux.HandleFunc("/local/view", s.local(s.handleView))
	mux.HandleFunc("/local/more", s.local(s.handleMore))
	mux.HandleFunc("/local/action", s.local(s.handleAction))
	mux.HandleFunc("/p/", s.handlePair)
	return mux
}

// run listens and serves until the listener fails.
func (s *server) run() error {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", s.port))
	if err != nil {
		return err
	}
	log.Printf("listening on :%d", s.port)
	httpServer := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
	return httpServer.Serve(ln)
}

// serveForever never returns: when the port is taken (an instance from an
// earlier UI session) or serving fails, it logs once and tries again. The
// process must not exit while AppLoad holds its socket.
func (s *server) serveForever() {
	last := ""
	for {
		err := s.run()
		if msg := fmt.Sprint(err); msg != last {
			log.Printf("serve: %v; retrying every 10 s", err)
			last = msg
		}
		time.Sleep(10 * time.Second)
	}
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

func (s *server) pairURL() string {
	if ip := lanAddress(); ip != "" {
		return fmt.Sprintf("http://%s:%d/p/%s", ip, s.port, s.currentNonce())
	}
	return ""
}

// handleState is polled by the frontend: the pairing address and a
// revision that changes whenever new data arrived (an ntfy message).
func (s *server) handleState(w http.ResponseWriter, _ *http.Request) {
	cfg := s.lab.store.get()
	ns := s.lab.ntfy.snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"pair_url": s.pairURL(),
		"rev":      s.lab.revision(),
		"ntfy":     s.lab.ntfyState(ns),
		"paired": map[string]bool{
			"ntfy":    ns.Configured,
			"goalert": cfg.GoAlert.Key != "",
		},
	})
}

func (s *server) handleHome(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.lab.homePage(r.Context()))
}

func (s *server) handleView(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var d *Drill
	if q.Get("drill") != "" {
		d = &Drill{Kind: q.Get("drill"), ID: q.Get("id")}
	}
	writeJSON(w, http.StatusOK, s.lab.view(r.Context(), q.Get("section"), q.Get("tab"), d))
}

func (s *server) handleMore(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	fields, err := s.lab.more(ctx, Drill{Kind: q.Get("kind"), ID: q.Get("id")})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
		return
	}
	if fields == nil {
		fields = [][2]string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"fields": fields})
}

func (s *server) handleAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var a Action
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&a); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "unreadable action"})
		return
	}
	var msg string
	var err error
	switch a.Do {
	case "ack", "close":
		status := map[string]string{"ack": "StatusAcknowledged", "close": "StatusClosed"}[a.Do]
		var n int
		n, err = s.lab.alertUpdate(r.Context(), a.IDs, status)
		msg = fmt.Sprintf("%s updated", plural(n, "alert", "alerts"))
	case "forget":
		err = s.forget(a.Source)
		msg = "forgotten"
	case "recheck":
		s.lab.reach.forget(a.URL)
		s.lab.invalidate("services")
		msg = "checked again"
	default:
		err = fmt.Errorf("unknown action %q", a.Do)
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
		return
	}
	log.Printf("action %s %v %s: %s", a.Do, a.IDs, a.Source, msg)
	writeJSON(w, http.StatusOK, map[string]string{"message": msg})
}

func (s *server) forget(source string) error {
	switch source {
	case "ntfy":
		err := s.lab.store.update(func(c *Config) { c.Ntfy.Token, c.Ntfy.User = "", "" })
		s.lab.ntfy.configure(s.lab.store.get().Ntfy)
		return err
	case "goalert":
		err := s.lab.store.update(func(c *Config) { c.GoAlert.Key = "" })
		s.lab.invalidate("goalert")
		return err
	}
	return fmt.Errorf("unknown source %q", source)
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

func shortError(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err.Error()
	}
	return err.Error()
}

// ---- phone pairing

func (s *server) handlePair(w http.ResponseWriter, r *http.Request) {
	given := strings.TrimPrefix(r.URL.Path, "/p/")
	nonce := s.currentNonce()
	if subtle.ConstantTimeCompare([]byte(given), []byte(nonce)) != 1 {
		renderPair(w, http.StatusNotFound, pairView{Expired: true})
		return
	}
	view := s.pairState()
	switch r.Method {
	case http.MethodGet:
		renderPair(w, http.StatusOK, view)
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		if err := r.ParseForm(); err != nil {
			view.Error = "The form could not be read."
			renderPair(w, http.StatusBadRequest, view)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		source := r.PostFormValue("source")
		done, err := s.pairSource(ctx, source, r.PostForm)
		view = s.pairState()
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
			view.Focus = source
			renderPair(w, http.StatusUnprocessableEntity, view)
			return
		}
		view.Done = done
		view.Focus = source
		renderPair(w, http.StatusOK, view)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *server) pairState() pairView {
	cfg := s.lab.store.get()
	return pairView{
		NtfyURL:     cfg.Ntfy.URL,
		NtfyUser:    cfg.Ntfy.User,
		NtfyTopics:  strings.Join(cfg.Ntfy.Topics, ", "),
		NtfyPaired:  cfg.Ntfy.Token != "",
		GoAlertURL:  cfg.GoAlert.URL,
		GoAlertDone: cfg.GoAlert.Key != "",
		Query:       goalertQuery,
	}
}

func (s *server) pairSource(ctx context.Context, source string, form url.Values) (string, error) {
	switch source {
	case "ntfy":
		base, err := normalizeURL(form.Get("url"))
		if err != nil {
			return "", err
		}
		token := strings.TrimSpace(form.Get("token"))
		cfg := s.lab.store.get().Ntfy
		if token == "" && base == cfg.URL {
			// Topics changed only: keep the stored token.
			token = cfg.Token
		}
		if token == "" {
			return "", errors.New("the access token is missing")
		}
		user, subscribed, err := ntfyCheck(ctx, s.lab.http, base, token)
		if err != nil {
			return "", err
		}
		topics := splitTopics(form.Get("topics"))
		if len(topics) == 0 {
			topics = subscribed
		}
		if len(topics) == 0 {
			return "", errors.New("no topic given, and the account has no subscription on this server: type the topics to follow")
		}
		if err := ntfyProbeTopics(ctx, s.lab.http, base, token, topics); err != nil {
			return "", err
		}
		err = s.lab.store.update(func(c *Config) {
			c.Ntfy = NtfyConfig{URL: base, Token: token, User: user, Topics: topics}
		})
		if err != nil {
			return "", err
		}
		s.lab.ntfy.configure(s.lab.store.get().Ntfy)
		log.Printf("ntfy paired as %s, topics %v", user, topics)
		return fmt.Sprintf("ntfy: signed in as %s, following %s.", user, strings.Join(topics, ", ")), nil
	case "goalert":
		base, err := normalizeURL(form.Get("url"))
		if err != nil {
			return "", err
		}
		key := strings.TrimSpace(form.Get("key"))
		if key == "" {
			return "", errors.New("the API key is missing")
		}
		n, err := goalertClient{http: s.lab.http, base: base, key: key}.verify(ctx)
		if err != nil {
			return "", err
		}
		if err := s.lab.store.update(func(c *Config) { c.GoAlert = GoAlertConfig{URL: base, Key: key} }); err != nil {
			return "", err
		}
		s.lab.invalidate("goalert")
		log.Printf("goalert paired with %s", base)
		return fmt.Sprintf("GoAlert: key accepted, %s visible.", plural(n, "schedule", "schedules")), nil
	}
	return "", fmt.Errorf("unknown service %q", source)
}
