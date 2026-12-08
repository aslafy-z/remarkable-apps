package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/dnstype"
)

var probe = labProbe{host: "status.home.example", port: 443}

func statusOf(state, tailnet string) statusFunc {
	return func(context.Context) (*ipnstate.Status, error) {
		st := &ipnstate.Status{BackendState: state}
		if tailnet != "" {
			st.CurrentTailnet = &ipnstate.TailnetStatus{Name: tailnet}
		}
		return st, nil
	}
}

func lookupTo(ip string) lookupFunc {
	return func(context.Context, string) (string, error) { return ip, nil }
}

// labDialer accepts connections to 192.0.2.201:443 when up.
func labDialer(up bool, dialed *[]string) dialFunc {
	return func(ctx context.Context, network, host string, port uint16) (net.Conn, error) {
		addr := net.JoinHostPort(host, strconv.Itoa(int(port)))
		*dialed = append(*dialed, addr)
		if !up || addr != "192.0.2.201:443" {
			return nil, errors.New("connection refused")
		}
		client, server := net.Pipe()
		server.Close()
		return client, nil
	}
}

func TestHomeStatusRunningWithLab(t *testing.T) {
	var dialed []string
	now := time.Unix(1700000000, 0)
	hs := readHomeStatus(context.Background(), statusOf("Running", "example.com"), lookupTo("192.0.2.201"), labDialer(true, &dialed), probe, now)
	if hs.State != "Running" || hs.Tailnet != "example.com" || hs.Time != now.Unix() || hs.LabHost != "status.home.example" {
		t.Fatalf("got %+v", hs)
	}
	if hs.Lab == nil || !*hs.Lab || hs.Error != "" {
		t.Fatalf("lab not reachable: %+v (dialed %v)", hs, dialed)
	}
}

func TestHomeStatusRunningLabDown(t *testing.T) {
	var dialed []string
	hs := readHomeStatus(context.Background(), statusOf("Running", "example.com"), lookupTo("192.0.2.201"), labDialer(false, &dialed), probe, time.Now())
	if hs.Lab == nil || *hs.Lab || hs.Error == "" {
		t.Fatalf("got %+v", hs)
	}
}

func TestHomeStatusRunningLabNameUnknown(t *testing.T) {
	var dialed []string
	fail := func(context.Context, string) (string, error) { return "", errors.New("NXDOMAIN") }
	hs := readHomeStatus(context.Background(), statusOf("Running", ""), fail, labDialer(true, &dialed), probe, time.Now())
	if hs.Lab == nil || *hs.Lab || len(dialed) != 0 {
		t.Fatalf("got %+v, dialed %v", hs, dialed)
	}
}

func TestHomeStatusNotRunningSkipsTheLab(t *testing.T) {
	for _, state := range []string{"Stopped", "NeedsLogin"} {
		var dialed []string
		hs := readHomeStatus(context.Background(), statusOf(state, ""), lookupTo("192.0.2.201"), labDialer(true, &dialed), probe, time.Now())
		if hs.State != state || hs.Lab != nil || len(dialed) != 0 {
			t.Fatalf("%s: got %+v, dialed %v", state, hs, dialed)
		}
	}
}

func TestHomeStatusDaemonDown(t *testing.T) {
	down := func(context.Context) (*ipnstate.Status, error) { return nil, errors.New("connection refused") }
	hs := readHomeStatus(context.Background(), down, nil, nil, probe, time.Now())
	if hs.State != "Down" || hs.Error == "" {
		t.Fatalf("got %+v", hs)
	}
}

func TestTailnetLookupReadsTheFirstA(t *testing.T) {
	name := dnsmessage.MustNewName("status.home.example.")
	msg := dnsmessage.Message{
		Header:    dnsmessage.Header{Response: true},
		Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
		Answers: []dnsmessage.Resource{
			{Header: dnsmessage.ResourceHeader{Name: name, Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET},
				Body: &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName("edge.home.example.")}},
			{Header: dnsmessage.ResourceHeader{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET},
				Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 201}}},
		},
	}
	raw, err := msg.Pack()
	if err != nil {
		t.Fatal(err)
	}
	query := func(_ context.Context, n, typ string) ([]byte, []*dnstype.Resolver, error) {
		if n != "status.home.example" || typ != "A" {
			t.Fatalf("query %s %s", n, typ)
		}
		return raw, nil, nil
	}
	ip, err := tailnetLookup(query)(context.Background(), "status.home.example")
	if err != nil || ip != "192.0.2.201" {
		t.Fatalf("got %q, %v", ip, err)
	}
}

func TestWriteHomeStatus(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "tailscale.json")
	ok := true
	if err := writeHomeStatus(path, homeStatus{Time: 1, State: "Running", Lab: &ok}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"time":1,"state":"Running","lab":true}`+"\n" {
		t.Fatalf("got %q", b)
	}
}
