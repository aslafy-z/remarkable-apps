package main

import (
	"crypto/tls"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// harness runs the fake BMC over TLS and a companion on loopback, with
// tailscaled absent so every connection is direct.
type harness struct {
	t    *testing.T
	fake *fakeBMC
	bmc  *httptest.Server
	srv  *server
	base string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	routeDialer = newDialer(netConfig{Route: "direct"})
	f := newFakeBMC()
	bmc := httptest.NewUnstartedServer(f)
	cert, err := selfSigned()
	if err != nil {
		t.Fatal(err)
	}
	bmc.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	bmc.StartTLS()
	t.Cleanup(bmc.Close)

	srv := newServer(t.TempDir(), 0)
	mux := http.NewServeMux()
	mux.HandleFunc("/local/state", srv.local(srv.handleState))
	mux.HandleFunc("/local/unpair", srv.local(srv.handleUnpair))
	mux.HandleFunc("/local/screen.png", srv.handleScreen)
	mux.HandleFunc("/redfish/v1/", srv.local(srv.handleProxy))
	mux.HandleFunc("/p/", srv.handlePair)
	front := httptest.NewServer(mux)
	t.Cleanup(front.Close)
	return &harness{t: t, fake: f, bmc: bmc, srv: srv, base: front.URL}
}

func (h *harness) do(method, path, body string) (int, map[string]any) {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.base+path, strings.NewReader(body))
	req.Header.Set(localHeader, "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (h *harness) pair(password string) int {
	h.t.Helper()
	nonce := h.srv.currentNonce()
	resp, err := http.PostForm(h.base+"/p/"+nonce, url.Values{"bmc": {h.bmc.URL}, "user": {fakeUser}, "password": {password}})
	if err != nil {
		h.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestPairingChecksTheCredentialsAndPinsTheCertificate(t *testing.T) {
	h := newHarness(t)
	if code, _ := h.do("GET", "/redfish/v1/Systems/1", ""); code != http.StatusUnauthorized {
		t.Fatalf("unpaired proxy answered %d", code)
	}
	if code := h.pair("wrong"); code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong password answered %d", code)
	}
	if code := h.pair(fakePass); code != http.StatusOK {
		t.Fatalf("pairing answered %d", code)
	}
	c, ok := h.srv.loadCredentials()
	if !ok || c.Fingerprint == "" || c.Model != "Supermicro SYS-5019D-FN8TP" {
		t.Fatalf("credentials %+v", c)
	}
	if info, _ := os.Stat(h.srv.credentialsPath()); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode())
	}
	_, state := h.do("GET", "/local/state", "")
	if state["paired"] != true || state["pinned"] != true {
		t.Fatalf("state %v", state)
	}
	// Another certificate on the same address is refused.
	c.Fingerprint = strings.Repeat("0", 64)
	if err := h.srv.saveCredentials(c); err != nil {
		t.Fatal(err)
	}
	code, body := h.do("GET", "/redfish/v1/Systems/1", "")
	if code != http.StatusBadGateway || !strings.Contains(body["message"].(string), "certificate changed") {
		t.Fatalf("pinned mismatch: %d %v", code, body)
	}
}

func TestUnverifiedCredentialsPinOnFirstUse(t *testing.T) {
	h := newHarness(t)
	if err := h.srv.saveCredentials(credentials{BMC: h.bmc.URL, User: fakeUser, Password: fakePass}); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.do("GET", "/redfish/v1/Systems/1", ""); code != http.StatusOK {
		t.Fatalf("answered %d", code)
	}
	for i := 0; i < 50; i++ {
		if c, _ := h.srv.loadCredentials(); c.Fingerprint != "" {
			return
		}
		h.do("GET", "/redfish/v1/", "")
	}
	t.Fatal("certificate never pinned")
}

func TestExpandAndFollow(t *testing.T) {
	h := newHarness(t)
	h.pair(fakePass)
	_, mem := h.do("GET", "/redfish/v1/Systems/1/Memory?rm_expand=1", "")
	members := mem["Members"].([]any)
	if len(members) != 4 || members[3].(map[string]any)["DeviceLocator"] != "DIMMD1" {
		t.Fatalf("memory %v", mem)
	}
	_, st := h.do("GET", "/redfish/v1/Systems/1/Storage?rm_expand=1&rm_follow=Drives", "")
	drives := st["Members"].([]any)[0].(map[string]any)["Drives"].([]any)
	if len(drives) != 3 || drives[2].(map[string]any)["FailurePredicted"] != true {
		t.Fatalf("drives %v", drives)
	}
}

func TestActionsReachTheBMC(t *testing.T) {
	h := newHarness(t)
	h.pair(fakePass)
	if code, body := h.do("POST", "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", `{"ResetType":"GracefulShutdown"}`); code != http.StatusOK {
		t.Fatalf("reset: %d %v", code, body)
	}
	if h.fake.power != "Off" {
		t.Fatalf("power %s", h.fake.power)
	}
	// PATCH gets the ETag the BMC requires.
	if code, body := h.do("PATCH", "/redfish/v1/Systems/1", `{"Boot":{"BootSourceOverrideEnabled":"Once","BootSourceOverrideTarget":"Pxe"}}`); code != http.StatusOK {
		t.Fatalf("boot: %d %v", code, body)
	}
	if h.fake.boot["BootSourceOverrideTarget"] != "Pxe" {
		t.Fatalf("boot %v", h.fake.boot)
	}
	code, body := h.do("POST", "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", `{"ResetType":"Bogus"}`)
	if code != http.StatusBadRequest || !strings.Contains(body["message"].(string), "not allowed") {
		t.Fatalf("bad reset: %d %v", code, body)
	}
}

func TestOfflineServesTheCache(t *testing.T) {
	h := newHarness(t)
	h.pair(fakePass)
	h.do("GET", "/redfish/v1/Chassis/1/Thermal", "")
	h.bmc.Close()
	req, _ := http.NewRequest("GET", h.base+"/redfish/v1/Chassis/1/Thermal", nil)
	req.Header.Set(localHeader, "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get(cachedHeader) == "" {
		t.Fatalf("offline: %d %v", resp.StatusCode, resp.Header)
	}
	if code, _ := h.do("GET", "/redfish/v1/Chassis/1/Power", ""); code != http.StatusBadGateway {
		t.Fatalf("uncached offline answered %d", code)
	}
}

func TestConsoleScreenshot(t *testing.T) {
	h := newHarness(t)
	h.pair(fakePass)
	resp, err := http.Get(h.base + "/local/screen.png?k=wrong")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong key answered %d", resp.StatusCode)
	}
	resp, err = http.Get(h.base + "/local/screen.png?k=" + h.srv.imageKey)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("screen: %d %s %s", resp.StatusCode, resp.Header.Get("X-Bmc-Error"), b)
	}
	img, err := png.Decode(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 1120 || img.Bounds().Dy() != 840 {
		t.Fatalf("size %v", img.Bounds())
	}
	if _, err := os.Stat(filepath.Join(h.srv.home, "screen.png")); err != nil {
		t.Fatal("capture not kept for offline use")
	}
}

func TestLocalEndpointsRefuseOthers(t *testing.T) {
	h := newHarness(t)
	req, _ := http.NewRequest("GET", h.base+"/local/state", nil)
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("no header answered %d", resp.StatusCode)
	}
	req.Header.Set(localHeader, "1")
	req.Header.Set("Origin", "http://evil.example")
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin answered %d", resp.StatusCode)
	}
}
