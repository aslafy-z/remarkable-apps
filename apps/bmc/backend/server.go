package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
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
const localHeader = "X-Bmc-Rm"

// netConfig is written by the deploy script: the BMC offered on the pairing
// page, and how to reach it ("route" is auto, direct or tailscale).
type netConfig struct {
	BMC   string `json:"bmc"`
	Route string `json:"route"`
	DNS   string `json:"dns"`
}

func loadConfig(home string) netConfig {
	var cfg netConfig
	if raw, err := os.ReadFile(filepath.Join(home, "config.json")); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	return cfg
}

var routeDialer = newDialer(netConfig{})

func newDialer(cfg netConfig) *dialer {
	mode := cfg.Route
	if mode == "" {
		mode = "auto"
	}
	return &dialer{mode: mode, dns: cfg.DNS, socket: tailscaledSocket, direct: net.Dialer{Timeout: 10 * time.Second}}
}

// errCertChanged is returned when the BMC presents another certificate than
// the one seen at pairing.
var errCertChanged = errors.New("the BMC's certificate changed since pairing; pair the tablet again if that is expected")

// newClient talks to the BMC. BMCs ship self-signed certificates, so the
// certificate is pinned instead of verified: pin is the SHA-256 of the leaf
// seen at pairing, empty to accept any (the fingerprint is then recorded by
// the caller). It follows no redirect, so the credentials only go to the
// paired address.
func newClient(pin string) *http.Client {
	return &http.Client{
		Timeout: 45 * time.Second,
		Transport: &http.Transport{
			Proxy:       nil,
			DialContext: routeDialer.DialContext,
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
				VerifyConnection: func(cs tls.ConnectionState) error {
					if pin == "" || len(cs.PeerCertificates) == 0 {
						return nil
					}
					if fingerprint(cs.PeerCertificates[0].Raw) != pin {
						return errCertChanged
					}
					return nil
				},
			},
			MaxIdleConns:        4,
			IdleConnTimeout:     60 * time.Second,
			TLSHandshakeTimeout: 15 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

type credentials struct {
	BMC         string `json:"bmc"`
	User        string `json:"user"`
	Password    string `json:"password"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Model       string `json:"model,omitempty"`
}

type server struct {
	home string
	port int

	mu       sync.Mutex
	nonce    string
	failures int
	// imageKey lets the frontend's Image element, which cannot send
	// headers, fetch the console screenshot.
	imageKey string
	clients  map[string]*http.Client
	console  *consoleSession
	// Outcome of the last console capture, for the frontend's caption.
	screenErr string
}

func newServer(home string, port int) *server {
	s := &server{home: home, port: port, clients: map[string]*http.Client{}, imageKey: randomHex(12)}
	s.rotateNonce()
	return s
}

func randomHex(n int) string {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	return hex.EncodeToString(raw)
}

func (s *server) run() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/state", s.local(s.handleState))
	mux.HandleFunc("/local/unpair", s.local(s.handleUnpair))
	mux.HandleFunc("/local/screen.png", s.handleScreen)
	mux.HandleFunc("/redfish/v1/", s.local(s.handleProxy))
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
	return (&http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}).Serve(ln)
}

func isLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return err == nil && ip != nil && ip.IsLoopback()
}

// local restricts a handler to the frontend running on the same device.
func (s *server) local(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) || r.Header.Get(localHeader) == "" || r.Header.Get("Origin") != "" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (s *server) rotateNonce() {
	s.mu.Lock()
	s.nonce = randomHex(12)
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
	if err != nil || json.Unmarshal(raw, &c) != nil || c.BMC == "" || c.User == "" {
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
	s.mu.Lock()
	s.clients = map[string]*http.Client{}
	s.console = nil
	s.mu.Unlock()
	return os.Rename(tmp, s.credentialsPath())
}

// client returns the HTTP client for the paired BMC. Without a pinned
// fingerprint yet, the first connection pins the certificate it sees.
func (s *server) client(c credentials) *http.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cl, ok := s.clients[c.Fingerprint]; ok {
		return cl
	}
	cl := newClient(c.Fingerprint)
	if c.Fingerprint == "" {
		tr := cl.Transport.(*http.Transport)
		tr.TLSClientConfig.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) > 0 {
				go s.pin(fingerprint(cs.PeerCertificates[0].Raw))
			}
			return nil
		}
	}
	s.clients[c.Fingerprint] = cl
	return cl
}

func (s *server) pin(fp string) {
	c, ok := s.loadCredentials()
	if !ok || c.Fingerprint != "" {
		return
	}
	c.Fingerprint = fp
	if err := s.saveCredentials(c); err == nil {
		log.Printf("pinned the BMC certificate %s…", fp[:16])
	}
}

func (s *server) defaultBMC() string { return loadConfig(s.home).BMC }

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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) handleState(w http.ResponseWriter, _ *http.Request) {
	c, paired := s.loadCredentials()
	state := map[string]any{"paired": paired, "pair_url": "", "bmc": s.defaultBMC(), "image_key": s.imageKey}
	if paired {
		state["bmc"] = c.BMC
		state["user"] = c.User
		state["model"] = c.Model
		state["pinned"] = c.Fingerprint != ""
	}
	state["route"] = lastRoute.get()
	s.mu.Lock()
	state["screen_error"] = s.screenErr
	s.mu.Unlock()
	if info, err := os.Stat(s.screenPath()); err == nil {
		state["screen_at"] = info.ModTime().Unix()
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
	s.clients = map[string]*http.Client{}
	s.console = nil
	s.mu.Unlock()
	s.clearCache()
	s.rotateNonce()
	w.WriteHeader(http.StatusNoContent)
}

func isUnreachable(err error) bool {
	var ne net.Error
	var oe *net.OpError
	return errors.As(err, &ne) || errors.As(err, &oe) || strings.Contains(err.Error(), "tailscaled") ||
		strings.Contains(err.Error(), "timeout") || strings.Contains(err.Error(), "connection refused")
}

func unreachableMessage(bmc string, err error) string {
	if errors.Is(err, errCertChanged) {
		return errCertChanged.Error() + "."
	}
	return "The BMC at " + bmc + " does not answer (" + shortError(err) + ", route " + cmpOr(lastRoute.get(), "none") +
		"). It is reached through the home network or Tailscale with the subnet router up."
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

// verifyCredentials signs in to the BMC's Redfish service, pins its
// certificate and reads the model for the tablet's header.
func verifyCredentials(bmc, user, password string) (credentials, error) {
	var seen string
	cl := newClient("")
	cl.Timeout = 25 * time.Second
	cl.Transport.(*http.Transport).TLSClientConfig.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) > 0 {
			seen = fingerprint(cs.PeerCertificates[0].Raw)
		}
		return nil
	}
	req, err := http.NewRequest(http.MethodGet, bmc+"/redfish/v1/Systems", nil)
	if err != nil {
		return credentials{}, errors.New("that BMC address is not a valid URL")
	}
	req.SetBasicAuth(user, password)
	req.Header.Set("Accept", "application/json")
	resp, err := cl.Do(req)
	if err != nil {
		return credentials{}, fmt.Errorf("the tablet cannot reach %s (%w)", bmc, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return credentials{}, errors.New("the BMC refused this user name or password")
	case resp.StatusCode == http.StatusForbidden:
		return credentials{}, errors.New("this account may not use Redfish on the BMC")
	case resp.StatusCode != http.StatusOK:
		return credentials{}, fmt.Errorf("the BMC answered %s", resp.Status)
	}
	var coll struct {
		Members []struct {
			ID string `json:"@odata.id"`
		} `json:"Members"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&coll) != nil {
		return credentials{}, errors.New("that address does not answer like a Redfish BMC")
	}
	c := credentials{BMC: bmc, User: user, Password: password, Fingerprint: seen}
	if len(coll.Members) > 0 {
		req, _ := http.NewRequest(http.MethodGet, bmc+coll.Members[0].ID, nil)
		req.SetBasicAuth(user, password)
		if resp, err := cl.Do(req); err == nil {
			var sys struct{ Manufacturer, Model string }
			_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&sys)
			resp.Body.Close()
			c.Model = strings.TrimSpace(sys.Manufacturer + " " + sys.Model)
		}
	}
	return c, nil
}

func normalizeBMC(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the BMC address is missing")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("the BMC address must look like https://192.0.2.8")
	}
	return u.Scheme + "://" + u.Host, nil
}

func (s *server) handlePair(w http.ResponseWriter, r *http.Request) {
	given := strings.TrimPrefix(r.URL.Path, "/p/")
	if subtle.ConstantTimeCompare([]byte(given), []byte(s.currentNonce())) != 1 {
		renderPair(w, http.StatusNotFound, pairView{Expired: true})
		return
	}
	view := pairView{BMC: s.defaultBMC(), User: "ADMIN"}
	if c, ok := s.loadCredentials(); ok {
		view.BMC, view.User = c.BMC, c.User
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
		view.BMC = r.PostFormValue("bmc")
		view.User = strings.TrimSpace(r.PostFormValue("user"))
		password := r.PostFormValue("password")
		bmc, err := normalizeBMC(view.BMC)
		if err == nil && (view.User == "" || password == "") {
			err = errors.New("the user name and the password are both needed")
		}
		var creds credentials
		if err == nil {
			creds, err = verifyCredentials(bmc, view.User, password)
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
		log.Printf("paired with %s as %s (%s)", creds.BMC, creds.User, creds.Model)
		renderPair(w, http.StatusOK, pairView{Done: true, BMC: creds.BMC, User: creds.User, Model: creds.Model})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
