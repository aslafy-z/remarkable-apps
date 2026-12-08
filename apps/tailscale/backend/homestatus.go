package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/dnstype"
)

// The home screen of the tablet (appload-home in remarkable-appload-sidebar)
// shows a Tailscale indicator. QML cannot reach the LocalAPI socket, so a
// systemd timer runs `entry cli home <file>` once a minute and the home
// screen reads the JSON file it writes. Nothing stays running in between.

// homeStatus is the content of the file read by TailscaleBadge.qml.
type homeStatus struct {
	Time    int64  `json:"time"`  // Unix seconds, lets the reader spot a stale file
	State   string `json:"state"` // BackendState, or "Down" when tailscaled does not answer
	Tailnet string `json:"tailnet,omitempty"`
	// Lab is set only while Running: true when LabHost answered through the
	// tailnet.
	Lab     *bool  `json:"lab,omitempty"`
	LabHost string `json:"labHost,omitempty"`
	Error   string `json:"error,omitempty"`
}

// labProbe names one lab service reached the way the tablet's apps reach it:
// the name is resolved by tailscaled with the tailnet's DNS settings (split
// DNS sends home.example to the lab resolver), then a TCP connection is opened
// through tailscaled (userspace networking, so no kernel route exists).
type labProbe struct {
	host string // a *.home.example service
	port uint16
}

var defaultLabProbe = labProbe{host: envDefault("HOME_LAB_HOST", "status.home.example"), port: 443}

func envDefault(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

type statusFunc func(ctx context.Context) (*ipnstate.Status, error)
type dialFunc func(ctx context.Context, network, host string, port uint16) (net.Conn, error)

// lookupFunc returns the first IPv4 address of a name.
type lookupFunc func(ctx context.Context, name string) (string, error)

// tailnetLookup resolves through tailscaled's own resolver (LocalAPI
// dns-query), which applies the tailnet's split DNS routes.
func tailnetLookup(query func(ctx context.Context, name, queryType string) ([]byte, []*dnstype.Resolver, error)) lookupFunc {
	return func(ctx context.Context, name string) (string, error) {
		raw, _, err := query(ctx, name, "A")
		if err != nil {
			return "", err
		}
		var p dnsmessage.Parser
		if _, err := p.Start(raw); err != nil {
			return "", err
		}
		if err := p.SkipAllQuestions(); err != nil {
			return "", err
		}
		for {
			h, err := p.AnswerHeader()
			if err != nil {
				return "", errors.New("no address for " + name)
			}
			if h.Type != dnsmessage.TypeA {
				if err := p.SkipAnswer(); err != nil {
					return "", err
				}
				continue
			}
			a, err := p.AResource()
			if err != nil {
				return "", err
			}
			return net.IP(a.A[:]).String(), nil
		}
	}
}

func readHomeStatus(ctx context.Context, status statusFunc, lookup lookupFunc, dial dialFunc, probe labProbe, now time.Time) homeStatus {
	hs := homeStatus{Time: now.Unix()}
	sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	st, err := status(sctx)
	cancel()
	if err != nil {
		hs.State = "Down"
		hs.Error = describe(err)
		return hs
	}
	hs.State = st.BackendState
	if st.CurrentTailnet != nil {
		hs.Tailnet = st.CurrentTailnet.Name
	}
	if hs.State != "Running" {
		return hs
	}
	hs.LabHost = probe.host
	ok := true
	if err := probe.run(ctx, lookup, dial); err != nil {
		ok = false
		hs.Error = err.Error()
	}
	hs.Lab = &ok
	return hs
}

func (p labProbe) run(ctx context.Context, lookup lookupFunc, dial dialFunc) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ip, err := lookup(ctx, p.host)
	if err != nil {
		return errors.New("tailnet DNS: " + err.Error())
	}
	c, err := dial(ctx, "tcp", ip, p.port)
	if err != nil {
		return err
	}
	return c.Close()
}

// writeHomeStatus replaces the file in one rename, so a reader never sees
// half of it.
func writeHomeStatus(path string, hs homeStatus) error {
	body, err := json.Marshal(hs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(body, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
