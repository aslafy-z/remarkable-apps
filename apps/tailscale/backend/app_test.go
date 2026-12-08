package main

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/views"
)

var testNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

// fakeDaemon plays tailscaled: it keeps prefs, records edits and lets a
// test push bus notifications.
type fakeDaemon struct {
	mu       sync.Mutex
	st       *ipnstate.Status
	prefs    ipn.Prefs
	edits    []*ipn.MaskedPrefs
	logins   int
	logouts  int
	switched string
	bus      chan ipn.Notify
}

func newFake() *fakeDaemon {
	return &fakeDaemon{
		st:    sampleStatus(),
		prefs: ipn.Prefs{WantRunning: true, CorpDNS: true, ExitNodeID: "nExit"},
		bus:   make(chan ipn.Notify, 8),
	}
}

func (f *fakeDaemon) Status(context.Context) (*ipnstate.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.st, nil
}

func (f *fakeDaemon) GetPrefs(context.Context) (*ipn.Prefs, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.prefs
	return &p, nil
}

func (f *fakeDaemon) EditPrefs(_ context.Context, mp *ipn.MaskedPrefs) (*ipn.Prefs, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.edits = append(f.edits, mp)
	f.prefs.ApplyEdits(mp)
	p := f.prefs
	return &p, nil
}

func (f *fakeDaemon) StartLoginInteractive(context.Context) error {
	f.mu.Lock()
	f.logins++
	f.mu.Unlock()
	url := "https://login.tailscale.com/a/abc123"
	f.bus <- ipn.Notify{BrowseToURL: &url}
	return nil
}

func (f *fakeDaemon) Logout(context.Context) error {
	f.logouts++
	return nil
}

func (f *fakeDaemon) ProfileStatus(context.Context) (ipn.LoginProfile, []ipn.LoginProfile, error) {
	a := ipn.LoginProfile{ID: "p1", NetworkProfile: ipn.NetworkProfile{DomainName: "home.ts.net"}, UserProfile: tailcfg.UserProfile{LoginName: "me@example.com"}}
	b := ipn.LoginProfile{ID: "p2", Name: "lab", UserProfile: tailcfg.UserProfile{LoginName: "lab@example.com"}}
	return a, []ipn.LoginProfile{a, b}, nil
}

func (f *fakeDaemon) SwitchProfile(_ context.Context, id ipn.ProfileID) error {
	f.switched = string(id)
	return nil
}

func (f *fakeDaemon) SuggestExitNode(context.Context) (apitype.ExitNodeSuggestionResponse, error) {
	return apitype.ExitNodeSuggestionResponse{ID: "nExit", Name: "paris"}, nil
}

func (f *fakeDaemon) Watch(ctx context.Context, _ ipn.NotifyWatchOpt, fn func(ipn.Notify) bool) error {
	state := ipn.NeedsLogin
	if !fn(ipn.Notify{State: &state}) {
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case n := <-f.bus:
			if !fn(n) {
				return nil
			}
		}
	}
}

func sampleStatus() *ipnstate.Status {
	peerA := key.NewNode().Public()
	peerB := key.NewNode().Public()
	tags := views.SliceOf([]string{"tag:k8s"})
	routes := views.SliceOf([]netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")})
	return &ipnstate.Status{
		Version:        "1.104.5-t788384763-gd9218e278",
		BackendState:   "Running",
		CurrentTailnet: &ipnstate.TailnetStatus{Name: "me@example.com", MagicDNSSuffix: "tail1.ts.net"},
		Self: &ipnstate.PeerStatus{
			ID: "nSelf", DNSName: "remarkable.tail1.ts.net.", OS: "linux", UserID: 1, Online: true,
			TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.1"), netip.MustParseAddr("fd7a::1")},
		},
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{
			peerA: {ID: "nExit", DNSName: "gateway.tail1.ts.net.", OS: "linux", UserID: 1, Online: true, ExitNode: true, ExitNodeOption: true,
				CurAddr: "1.2.3.4:41641", RxBytes: 3 << 20, PrimaryRoutes: &routes,
				TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.2")}},
			peerB: {ID: "nOld", HostName: "Old-PC", OS: "windows", UserID: 2, Relay: "par", Tags: &tags,
				LastSeen: testNow.Add(-3 * time.Hour)},
		},
		User: map[tailcfg.UserID]tailcfg.UserProfile{1: {LoginName: "me@example.com"}, 2: {LoginName: "other@example.com"}},
		TUN:  false,
	}
}

// collect records events by decoding them as the frontend would.
type collector struct {
	mu  sync.Mutex
	evs []map[string]any
	got chan struct{}
}

func newCollector() *collector { return &collector{got: make(chan struct{}, 64)} }

func (c *collector) emit(v any) error {
	b, err := encodeEvent(v)
	if err != nil {
		return err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	c.mu.Lock()
	c.evs = append(c.evs, m)
	c.mu.Unlock()
	c.got <- struct{}{}
	return nil
}

func (c *collector) wait(t *testing.T, match func(map[string]any) bool) map[string]any {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		c.mu.Lock()
		for _, e := range c.evs {
			if match(e) {
				c.mu.Unlock()
				return e
			}
		}
		c.mu.Unlock()
		select {
		case <-c.got:
		case <-deadline:
			t.Fatalf("no matching event in %v", c.evs)
		}
	}
}

func newTestApp() (*app, *fakeDaemon, *collector) {
	f := newFake()
	a := newApp(f)
	a.now = func() time.Time { return testNow }
	c := newCollector()
	a.emit = c.emit
	return a, f, c
}

func TestBuildStatus(t *testing.T) {
	f := newFake()
	cur, all, _ := f.ProfileStatus(context.Background())
	ev := buildStatus(f.st, &f.prefs, cur, all, testNow)

	if ev.Version != "1.104.5" || !ev.Userspace || ev.State != "Running" || !ev.LoggedIn {
		t.Fatalf("header: %+v", ev)
	}
	if ev.Self == nil || ev.Self.Name != "remarkable" || ev.Self.IPv4 != "100.64.0.1" || ev.Self.IPv6 != "fd7a::1" {
		t.Fatalf("self: %+v", ev.Self)
	}
	if ev.Account != "me@example.com" || ev.Domain != "tail1.ts.net" {
		t.Fatalf("account %q domain %q", ev.Account, ev.Domain)
	}
	if ev.ExitNode != "nExit" || ev.ExitNodeName != "gateway" {
		t.Fatalf("exit node %q %q", ev.ExitNode, ev.ExitNodeName)
	}
	if len(ev.Peers) != 2 {
		t.Fatalf("peers: %+v", ev.Peers)
	}
	a, b := ev.Peers[0], ev.Peers[1]
	if a.Name != "gateway" || a.Link != "Direct" || a.Seen != "Online" || a.Rx != "3.0 MB" || len(a.Routes) != 1 || a.Owner != "me@example.com" {
		t.Fatalf("online peer: %+v", a)
	}
	if b.Name != "Old-PC" || b.Seen != "Seen 3 h ago" || b.Link != "Relay par" || b.Owner != "" || b.Tags[0] != "tag:k8s" {
		t.Fatalf("offline peer: %+v", b)
	}
	if len(ev.Profiles) != 2 || !ev.Profiles[0].Current || ev.Profiles[0].Tailnet != "home.ts.net" || ev.Profiles[1].Tailnet != "lab" {
		t.Fatalf("profiles: %+v", ev.Profiles)
	}
}

func TestLoggedOutStatus(t *testing.T) {
	st := &ipnstate.Status{BackendState: "NeedsLogin", Version: "1.104.5"}
	ev := buildStatus(st, &ipn.Prefs{LoggedOut: true}, ipn.LoginProfile{}, nil, testNow)
	if ev.LoggedIn || ev.Self != nil || ev.Peers == nil || ev.Profiles == nil || ev.Health == nil {
		t.Fatalf("logged out: %+v", ev)
	}
	b, _ := encodeEvent(ev)
	if want := `"peers":[]`; !strings.Contains(string(b), want) {
		t.Fatalf("empty lists must encode as [] for QML: %s", b)
	}
}

func TestUpDownAndPrefs(t *testing.T) {
	a, f, c := newTestApp()
	ctx := context.Background()
	if err := a.run(ctx, request{Op: "down", Req: 1}); err != nil {
		t.Fatal(err)
	}
	if f.prefs.WantRunning {
		t.Fatal("down left WantRunning on")
	}
	ev := c.wait(t, func(e map[string]any) bool { return e["ev"] == "status" && e["req"] == float64(1) })
	if ev["wantRunning"] != false {
		t.Fatalf("status after down: %v", ev)
	}
	for _, key := range []string{"routeAll", "ssh", "lanAccess", "shieldsUp", "corpDNS"} {
		if err := a.run(ctx, request{Op: "pref", Key: key, Value: true}); err != nil {
			t.Fatal(key, err)
		}
	}
	if !f.prefs.RouteAll || !f.prefs.RunSSH || !f.prefs.ExitNodeAllowLANAccess || !f.prefs.ShieldsUp {
		t.Fatalf("prefs: %+v", f.prefs)
	}
	// Each toggle changes one preference only.
	last := f.edits[len(f.edits)-1]
	if !last.CorpDNSSet || last.RouteAllSet || last.WantRunningSet {
		t.Fatalf("edit touched more than one pref: %+v", last)
	}
	if err := a.run(ctx, request{Op: "pref", Key: "hostname"}); err == nil {
		t.Fatal("unknown pref accepted")
	}
}

func TestExitNodeAndProfile(t *testing.T) {
	a, f, c := newTestApp()
	ctx := context.Background()
	if err := a.run(ctx, request{Op: "exitnode", ID: ""}); err != nil {
		t.Fatal(err)
	}
	if f.prefs.ExitNodeID != "" {
		t.Fatalf("exit node not cleared: %q", f.prefs.ExitNodeID)
	}
	if err := a.run(ctx, request{Op: "suggest", Req: 7}); err != nil {
		t.Fatal(err)
	}
	c.wait(t, func(e map[string]any) bool { return e["ev"] == "done" && e["message"] == "nExit" })
	if err := a.run(ctx, request{Op: "profile", ID: "p2"}); err != nil {
		t.Fatal(err)
	}
	if f.switched != "p2" {
		t.Fatalf("switched to %q", f.switched)
	}
}

func TestLoginFlow(t *testing.T) {
	a, f, c := newTestApp()
	f.prefs.WantRunning = false
	a.handle([]byte(`{"op":"login","req":3}`))

	ev := c.wait(t, func(e map[string]any) bool { return e["ev"] == "login" && e["state"] == "url" })
	if ev["url"] != "https://login.tailscale.com/a/abc123" || ev["req"] != float64(3) {
		t.Fatalf("login url event: %v", ev)
	}
	if !f.prefs.WantRunning || f.logins != 1 {
		t.Fatalf("login did not start tailscaled: %+v logins=%d", f.prefs, f.logins)
	}
	approval := ipn.NeedsMachineAuth
	f.bus <- ipn.Notify{State: &approval}
	c.wait(t, func(e map[string]any) bool { return e["ev"] == "login" && e["state"] == "approval" })
	running := ipn.Running
	f.bus <- ipn.Notify{State: &running}
	c.wait(t, func(e map[string]any) bool { return e["ev"] == "login" && e["state"] == "done" })
	c.wait(t, func(e map[string]any) bool { return e["ev"] == "status" && e["req"] == float64(3) })
}

func TestLoginCancelledSilently(t *testing.T) {
	a, _, c := newTestApp()
	a.handle([]byte(`{"op":"login","req":4}`))
	c.wait(t, func(e map[string]any) bool { return e["ev"] == "login" && e["state"] == "url" })
	a.cancelAll()
	time.Sleep(100 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.evs {
		if e["ev"] == "error" {
			t.Fatalf("cancelled login reported an error: %v", e)
		}
	}
}

func TestWatchPushesStatus(t *testing.T) {
	a, _, c := newTestApp()
	a.startWatch()
	defer a.cancelAll()
	// The fake sends an initial State notification.
	c.wait(t, func(e map[string]any) bool { return e["ev"] == "status" })
}
