package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sync/atomic"
)

// fakeTailscaled serves the LocalAPI dial endpoint on a Unix socket. Hosts
// in "tailnet" are connected to the given TCP address; others get the
// "dial it yourself" answer. A DNS query to 100.64.1.53:53 is answered with
// an A record for every name.
type fakeTailscaled struct {
	socket  string
	tailnet map[string]string
	dials   atomic.Int32
}

func startFakeTailscaled(t *testing.T, tailnet map[string]string) *fakeTailscaled {
	t.Helper()
	f := &fakeTailscaled{socket: filepath.Join(t.TempDir(), "ts.sock"), tailnet: tailnet}
	ln, err := net.Listen("unix", f.socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

func (f *fakeTailscaled) serve(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	req, err := http.ReadRequest(br)
	if err != nil || req.URL.Path != "/localapi/v0/dial" || req.Header.Get("Upgrade") != "ts-dial" {
		_, _ = io.WriteString(c, "HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\n\r\n")
		return
	}
	f.dials.Add(1)
	addr := net.JoinHostPort(req.Header.Get("Dial-Host"), req.Header.Get("Dial-Port"))
	if addr == "100.64.1.53:53" {
		_, _ = io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nConnection: upgrade\r\nUpgrade: ts-dial\r\n\r\n")
		answerDNS(br, c)
		return
	}
	target, ok := f.tailnet[addr]
	if !ok {
		_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\nDial-Self: true\r\nDial-Addr: "+addr+"\r\nContent-Length: 0\r\n\r\n")
		return
	}
	up, err := net.Dial("tcp", target)
	if err != nil {
		_, _ = io.WriteString(c, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")
		return
	}
	defer up.Close()
	_, _ = io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nConnection: upgrade\r\nUpgrade: ts-dial\r\n\r\n")
	go func() { _, _ = io.Copy(up, br) }()
	_, _ = io.Copy(c, up)
}

// answerDNS reads TCP-framed DNS queries and answers each with 100.64.1.80
// for an A question, and an empty answer otherwise.
func answerDNS(r io.Reader, w io.Writer) {
	for {
		var n uint16
		if binary.Read(r, binary.BigEndian, &n) != nil {
			return
		}
		q := make([]byte, n)
		if _, err := io.ReadFull(r, q); err != nil {
			return
		}
		// Question ends after the name, then type and class.
		end := 12
		for end < len(q) && q[end] != 0 {
			end += int(q[end]) + 1
		}
		end += 5
		qtype := binary.BigEndian.Uint16(q[end-4 : end-2])
		resp := append([]byte{}, q[:end]...)
		resp[2] = 0x81
		resp[3] = 0x80
		if qtype == 1 {
			resp[7] = 1
			resp = append(resp, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 100, 64, 1, 80)
		} else {
			resp[7] = 0
		}
		resp[8], resp[9], resp[10], resp[11] = 0, 0, 0, 0
		_ = binary.Write(w, binary.BigEndian, uint16(len(resp)))
		_, _ = w.Write(resp)
	}
}

func get(t *testing.T, client *http.Client, url string) string {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func TestTailnetDialResolvesWithTheLabDNS(t *testing.T) {
	srv := startHTTP(t, "lab")
	ts := startFakeTailscaled(t, map[string]string{"100.64.1.80:" + srv.port: srv.addr})
	d := &dialer{mode: "auto", dns: "192.0.2.202:53, 100.64.1.53:53", socket: ts.socket, direct: net.Dialer{Timeout: time.Second}}
	client := &http.Client{Transport: &http.Transport{DialContext: d.DialContext}, Timeout: 5 * time.Second}
	if got := get(t, client, "http://telltale.lab.invalid:"+srv.port+"/"); got != "lab" {
		t.Fatalf("got %q", got)
	}
	if lastRoute.get() != "tailnet" {
		t.Fatalf("route %q", lastRoute.get())
	}
}

func TestAutoFallsBackToDirect(t *testing.T) {
	srv := startHTTP(t, "home")
	// tailscaled knows nothing: every address is "dial it yourself".
	ts := startFakeTailscaled(t, nil)
	d := &dialer{mode: "auto", socket: ts.socket, direct: net.Dialer{Timeout: time.Second}}
	client := &http.Client{Transport: &http.Transport{DialContext: d.DialContext}, Timeout: 5 * time.Second}
	if got := get(t, client, "http://"+srv.addr+"/"); got != "home" {
		t.Fatalf("got %q", got)
	}
	if lastRoute.get() != "direct" {
		t.Fatalf("route %q", lastRoute.get())
	}
	// No tailscaled at all.
	d.socket = filepath.Join(t.TempDir(), "missing.sock")
	if got := get(t, client, "http://"+srv.addr+"/x"); got != "home" {
		t.Fatalf("got %q", got)
	}
}

func TestTailscaleModeDoesNotFallBack(t *testing.T) {
	srv := startHTTP(t, "home")
	ts := startFakeTailscaled(t, nil)
	d := &dialer{mode: "tailscale", socket: ts.socket, direct: net.Dialer{Timeout: time.Second}}
	_, err := d.DialContext(context.Background(), "tcp", srv.addr)
	if err == nil || !strings.Contains(err.Error(), "not on the tailnet") {
		t.Fatalf("err %v", err)
	}
}

type httpSrv struct{ addr, port string }

func startHTTP(t *testing.T, body string) httpSrv {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })}
	go func() { _ = s.Serve(ln) }()
	t.Cleanup(func() { s.Close() })
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return httpSrv{addr: ln.Addr().String(), port: port}
}

func TestFirstAFollowsCNAMEs(t *testing.T) {
	q, err := dnsQuery("telltale.home.example")
	if err != nil {
		t.Fatal(err)
	}
	m := append([]byte{}, q...)
	m[2], m[3], m[7] = 0x81, 0x80, 2
	// CNAME to a compressed name, then the A record.
	m = append(m, 0xc0, 0x0c, 0, 5, 0, 1, 0, 0, 0, 60, 0, 2, 0xc0, 0x0c)
	m = append(m, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 192, 0, 2, 201)
	ip, err := firstA(m, q[0:2])
	if err != nil || ip != "192.0.2.201" {
		t.Fatalf("got %q, %v", ip, err)
	}
	m[3] = 0x83
	if _, err := firstA(m, q[0:2]); err == nil {
		t.Fatal("NXDOMAIN accepted")
	}
}
