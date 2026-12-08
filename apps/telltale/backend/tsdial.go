package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The lab serves TelltaleDNS on its home networks and on the tailnet only.
// The tablet's tailscaled runs in userspace-networking mode, so no route to
// the tailnet exists in the kernel: connections go through tailscaled's
// LocalAPI "dial" endpoint, the mechanism behind `tailscale nc`.

// tailscaledSocket is the LocalAPI socket of the tablet's tailscaled.
var tailscaledSocket = envOr("TELLTALE_RM_TAILSCALED", "/run/tailscale/tailscaled.sock")

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// route records how the last connection to the server was made, for the
// pairing page, the probe and the status line of the app.
type route struct {
	mu   sync.Mutex
	last string
}

func (r *route) set(v string) {
	r.mu.Lock()
	r.last = v
	r.mu.Unlock()
}

func (r *route) get() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last
}

var lastRoute route

// lastTailnetError is why the last tailnet attempt failed, for the probe.
var lastTailnetError route

// dialer connects to the server. In "auto" mode it tries the tailnet first,
// with names resolved by the lab's tailnet DNS server, and falls back to a
// direct connection when tailscaled is absent, stopped or cannot reach the
// address.
type dialer struct {
	mode   string // auto, direct, tailscale
	dns    string // comma-separated host:port DNS servers reached through tailscaled, tried in order; empty to let tailscaled resolve
	socket string
	direct net.Dialer

	// In auto mode a failed tailnet attempt is not retried for a while, so
	// that a stopped Tailscale does not slow every connection down.
	mu         sync.Mutex
	tailnetOff time.Time
}

const tailnetBackoff = 60 * time.Second

func (d *dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if d.mode == "direct" {
		c, err := d.direct.DialContext(ctx, network, addr)
		if err == nil {
			lastRoute.set("direct")
		}
		return c, err
	}
	var err error
	if d.mode == "tailscale" || d.tailnetWorth() {
		var c net.Conn
		c, err = d.viaTailnet(ctx, network, addr)
		if err == nil {
			return c, nil
		}
		if d.mode == "tailscale" {
			return nil, err
		}
		lastTailnetError.set(err.Error())
		d.mu.Lock()
		d.tailnetOff = time.Now()
		d.mu.Unlock()
	} else {
		err = errors.New("tailnet skipped after a recent failure")
	}
	c, derr := d.direct.DialContext(ctx, network, addr)
	if derr != nil {
		return nil, fmt.Errorf("%w (tailnet: %v)", derr, err)
	}
	lastRoute.set("direct")
	return c, nil
}

func (d *dialer) tailnetWorth() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.tailnetOff.IsZero() || time.Since(d.tailnetOff) > tailnetBackoff
}

// viaTailnet resolves the host with the tailnet DNS server, then asks
// tailscaled to connect. tailscaled answers "dial it yourself" for an
// address outside the tailnet; that is treated as a failure so that the
// caller's direct path (with the system resolver) decides.
func (d *dialer) viaTailnet(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(d.socket); err != nil {
		return nil, errors.New("tailscaled is not running")
	}
	// A logged-out or disconnected tailscaled lets tailnet dials hang.
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	target := host
	if net.ParseIP(host) == nil && d.dns != "" {
		ip, err := d.resolve(ctx, host)
		if err != nil {
			return nil, err
		}
		target = ip
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return nil, err
	}
	c, err := tsDial(ctx, d.socket, network, target, uint16(n))
	if err != nil {
		return nil, err
	}
	lastRoute.set("tailnet")
	return c, nil
}

// resolve looks the name up on each DNS server of d.dns in turn, over TCP
// through tailscaled. The lab has two: the tailnet one (lab tailnet) and the
// home LAN one (reached through a subnet router on the personal tailnet);
// only one of them answers, depending on which tailnet the tablet is on.
func (d *dialer) resolve(ctx context.Context, host string) (string, error) {
	var errs []string
	for _, server := range strings.Split(d.dns, ",") {
		server = strings.TrimSpace(server)
		if server == "" {
			continue
		}
		ip, err := d.resolveWith(ctx, server, host)
		if err == nil {
			return ip, nil
		}
		errs = append(errs, server+": "+err.Error())
	}
	return "", fmt.Errorf("lab DNS: %s", strings.Join(errs, "; "))
}

func (d *dialer) resolveWith(ctx context.Context, server, host string) (string, error) {
	h, p, err := net.SplitHostPort(server)
	if err != nil {
		return "", err
	}
	n, err := strconv.ParseUint(p, 10, 16)
	if err != nil {
		return "", err
	}
	// The lab's DNS services listen on UDP only; tailscaled relays a UDP
	// "connection" over the dial stream, one datagram per write.
	if ip, err := udpLookup(ctx, d.socket, h, uint16(n), host); err == nil {
		return ip, nil
	}
	r := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			c, err := tsDial(ctx, d.socket, "tcp", h, uint16(n))
			if err != nil {
				return nil, err
			}
			// A stream, not a PacketConn: the resolver then frames
			// messages for TCP.
			return streamConn{c}, nil
		},
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := r.LookupIP(ctx, "ip4", host)
	if err != nil {
		return "", err
	}
	if len(ips) == 0 {
		return "", errors.New("no address")
	}
	return ips[0].String(), nil
}

type streamConn struct{ net.Conn }

// udpLookup sends one A query to server over a UDP dial through tailscaled
// and returns the first IPv4 address of the answer.
func udpLookup(ctx context.Context, socket, server string, port uint16, host string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c, err := tsDial(ctx, socket, "udp", server, port)
	if err != nil {
		return "", err
	}
	defer c.Close()
	deadline, _ := ctx.Deadline()
	_ = c.SetDeadline(deadline)
	query, err := dnsQuery(host)
	if err != nil {
		return "", err
	}
	if _, err := c.Write(query); err != nil {
		return "", err
	}
	buf := make([]byte, 1500)
	nr, err := c.Read(buf)
	if err != nil {
		return "", err
	}
	return firstA(buf[:nr], query[0:2])
}

func dnsQuery(host string) ([]byte, error) {
	q := []byte{0x7e, 0x11, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if label == "" || len(label) > 63 {
			return nil, fmt.Errorf("bad name %q", host)
		}
		q = append(q, byte(len(label)))
		q = append(q, label...)
	}
	return append(q, 0, 0, 1, 0, 1), nil
}

// skipName returns the offset just past the (possibly compressed) name at i.
func skipName(m []byte, i int) (int, error) {
	for i < len(m) {
		l := int(m[i])
		switch {
		case l == 0:
			return i + 1, nil
		case l&0xc0 == 0xc0:
			return i + 2, nil
		default:
			i += l + 1
		}
	}
	return 0, errors.New("truncated name")
}

// firstA returns the first A record of a DNS answer with the given ID.
func firstA(m []byte, id []byte) (string, error) {
	if len(m) < 12 || m[0] != id[0] || m[1] != id[1] {
		return "", errors.New("not our answer")
	}
	if rcode := m[3] & 0x0f; rcode != 0 {
		return "", fmt.Errorf("rcode %d", rcode)
	}
	qd, an := int(m[4])<<8|int(m[5]), int(m[6])<<8|int(m[7])
	i := 12
	var err error
	for ; qd > 0; qd-- {
		if i, err = skipName(m, i); err != nil {
			return "", err
		}
		i += 4
	}
	for ; an > 0; an-- {
		if i, err = skipName(m, i); err != nil {
			return "", err
		}
		if i+10 > len(m) {
			return "", errors.New("truncated answer")
		}
		typ, rdlen := int(m[i])<<8|int(m[i+1]), int(m[i+8])<<8|int(m[i+9])
		i += 10
		if i+rdlen > len(m) {
			return "", errors.New("truncated answer")
		}
		if typ == 1 && rdlen == 4 {
			return net.IP(m[i : i+4]).String(), nil
		}
		i += rdlen
	}
	return "", errors.New("no address")
}

// tsDial asks tailscaled to open a connection on the tailnet. The protocol is
// an HTTP/1.1 upgrade to "ts-dial" on the LocalAPI socket; after "101
// Switching Protocols" the socket carries the connection's bytes.
func tsDial(ctx context.Context, socket, network, host string, port uint16) (net.Conn, error) {
	var nd net.Dialer
	conn, err := nd.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, fmt.Errorf("tailscaled: %v", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	}
	req := "POST /localapi/v0/dial HTTP/1.1\r\n" +
		"Host: local-tailscaled.sock\r\n" +
		"Connection: upgrade\r\n" +
		"Upgrade: ts-dial\r\n" +
		"Dial-Host: " + host + "\r\n" +
		"Dial-Port: " + strconv.Itoa(int(port)) + "\r\n" +
		"Dial-Network: " + network + "\r\n" +
		"Content-Length: 0\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		conn.Close()
		return nil, fmt.Errorf("tailscaled: %v", err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("tailscaled: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		conn.Close()
		if resp.Header.Get("Dial-Self") == "true" {
			return nil, fmt.Errorf("%s is not on the tailnet", host)
		}
		return nil, fmt.Errorf("tailscaled: %s %s", resp.Status, strings.TrimSpace(string(body)))
	}
	_ = conn.SetDeadline(time.Time{})
	return &bufferedConn{Conn: conn, r: br}, nil
}

// bufferedConn reads first what the HTTP reader already buffered.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }
