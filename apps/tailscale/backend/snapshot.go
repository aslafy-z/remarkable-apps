package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

// statusEvent is everything the frontend draws, rebuilt from tailscaled on
// every request so that the screen never mixes two moments.
type statusEvent struct {
	Ev  string `json:"ev"`
	Req int    `json:"req"`

	// State is tailscaled's BackendState: NoState, NeedsLogin,
	// NeedsMachineAuth, Stopped, Starting or Running.
	State       string `json:"state"`
	WantRunning bool   `json:"wantRunning"`
	LoggedIn    bool   `json:"loggedIn"`
	AuthURL     string `json:"authURL"`
	Version     string `json:"version"`
	Userspace   bool   `json:"userspace"`

	Self    *peer    `json:"self"`
	Tailnet string   `json:"tailnet"`
	Account string   `json:"account"`
	Domain  string   `json:"domain"`
	Health  []string `json:"health"`

	ExitNode     string `json:"exitNode"`
	ExitNodeName string `json:"exitNodeName"`

	Prefs    prefsView `json:"prefs"`
	Peers    []peer    `json:"peers"`
	Profiles []profile `json:"profiles"`
	Time     string    `json:"time"`

	// Offline marks a snapshot served from the cache because tailscaled
	// did not answer; SyncedAt is the unix time it was read from tailscaled.
	Offline  bool  `json:"offline"`
	SyncedAt int64 `json:"syncedAt"`
}

type prefsView struct {
	RouteAll  bool   `json:"routeAll"`
	SSH       bool   `json:"ssh"`
	LANAccess bool   `json:"lanAccess"`
	ShieldsUp bool   `json:"shieldsUp"`
	CorpDNS   bool   `json:"corpDNS"`
	Hostname  string `json:"hostname"`
}

type peer struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	DNS      string   `json:"dns"`
	IPv4     string   `json:"ipv4"`
	IPv6     string   `json:"ipv6"`
	OS       string   `json:"os"`
	Owner    string   `json:"owner"`
	Tags     []string `json:"tags"`
	Online   bool     `json:"online"`
	Seen     string   `json:"seen"`
	Active   bool     `json:"active"`
	Link     string   `json:"link"`
	Rx       string   `json:"rx"`
	Tx       string   `json:"tx"`
	Exit     bool     `json:"exit"`
	ExitOpt  bool     `json:"exitOption"`
	Shared   bool     `json:"shared"`
	Expiry   string   `json:"expiry"`
	Routes   []string `json:"routes"`
	Location string   `json:"location"`
}

type profile struct {
	ID      string `json:"id"`
	Account string `json:"account"`
	Tailnet string `json:"tailnet"`
	Current bool   `json:"current"`
}

// buildStatus turns tailscaled's answers into a statusEvent. now is passed
// in so that relative times are testable.
func buildStatus(st *ipnstate.Status, prefs *ipn.Prefs, current ipn.LoginProfile, all []ipn.LoginProfile, now time.Time) statusEvent {
	ev := statusEvent{
		Ev:        "status",
		State:     st.BackendState,
		AuthURL:   st.AuthURL,
		Version:   strings.SplitN(st.Version, "-", 2)[0],
		Userspace: !st.TUN,
		Health:    st.Health,
		Peers:     []peer{},
		Profiles:  []profile{},
		Time:      now.Format("15:04"),
	}
	if ev.Health == nil {
		ev.Health = []string{}
	}
	if prefs != nil {
		ev.WantRunning = prefs.WantRunning
		ev.LoggedIn = !prefs.LoggedOut && st.BackendState != "NeedsLogin"
		ev.ExitNode = string(prefs.ExitNodeID)
		ev.Prefs = prefsView{
			RouteAll:  prefs.RouteAll,
			SSH:       prefs.RunSSH,
			LANAccess: prefs.ExitNodeAllowLANAccess,
			ShieldsUp: prefs.ShieldsUp,
			CorpDNS:   prefs.CorpDNS,
			Hostname:  prefs.Hostname,
		}
	}
	if st.CurrentTailnet != nil {
		ev.Tailnet = st.CurrentTailnet.Name
		if st.CurrentTailnet.MagicDNSSuffix != "" {
			ev.Domain = st.CurrentTailnet.MagicDNSSuffix
		}
	}
	if st.Self != nil {
		self := toPeer(st.Self, st.User, now)
		ev.Self = &self
		if u, ok := st.User[st.Self.UserID]; ok {
			ev.Account = u.LoginName
		}
	}
	for _, ps := range st.Peer {
		p := toPeer(ps, st.User, now)
		if ps.ExitNode {
			ev.ExitNodeName = p.Name
		}
		ev.Peers = append(ev.Peers, p)
	}
	sort.Slice(ev.Peers, func(i, j int) bool {
		a, b := ev.Peers[i], ev.Peers[j]
		if a.Online != b.Online {
			return a.Online
		}
		return a.Name < b.Name
	})
	for _, lp := range all {
		ev.Profiles = append(ev.Profiles, profile{
			ID:      string(lp.ID),
			Account: lp.UserProfile.LoginName,
			Tailnet: profileTailnet(lp),
			Current: lp.ID == current.ID,
		})
	}
	return ev
}

func profileTailnet(lp ipn.LoginProfile) string {
	if lp.NetworkProfile.DomainName != "" {
		return lp.NetworkProfile.DomainName
	}
	return lp.Name
}

func toPeer(ps *ipnstate.PeerStatus, users map[tailcfg.UserID]tailcfg.UserProfile, now time.Time) peer {
	p := peer{
		ID:      string(ps.ID),
		Name:    shortName(ps),
		DNS:     strings.TrimSuffix(ps.DNSName, "."),
		OS:      ps.OS,
		Online:  ps.Online,
		Active:  ps.Active,
		Exit:    ps.ExitNode,
		ExitOpt: ps.ExitNodeOption,
		Shared:  ps.ShareeNode,
		Rx:      bytesLabel(ps.RxBytes),
		Tx:      bytesLabel(ps.TxBytes),
		Tags:    []string{},
		Routes:  []string{},
	}
	for _, ip := range ps.TailscaleIPs {
		if ip.Is4() && p.IPv4 == "" {
			p.IPv4 = ip.String()
		} else if ip.Is6() && p.IPv6 == "" {
			p.IPv6 = ip.String()
		}
	}
	if u, ok := users[ps.UserID]; ok {
		p.Owner = u.LoginName
	}
	if ps.Tags != nil {
		p.Tags = ps.Tags.AsSlice()
		p.Owner = ""
	}
	if ps.PrimaryRoutes != nil {
		for _, r := range ps.PrimaryRoutes.All() {
			p.Routes = append(p.Routes, r.String())
		}
	}
	switch {
	case ps.CurAddr != "":
		p.Link = "Direct"
	case ps.PeerRelay != "":
		p.Link = "Peer relay"
	case ps.Relay != "":
		p.Link = "Relay " + ps.Relay
	}
	if ps.Online {
		p.Seen = "Online"
	} else if !ps.LastSeen.IsZero() {
		p.Seen = ago(now.Sub(ps.LastSeen))
	} else {
		p.Seen = "Offline"
	}
	if ps.KeyExpiry != nil {
		d := ps.KeyExpiry.Sub(now)
		if d < 0 {
			p.Expiry = "Key expired"
		} else if d < 30*24*time.Hour {
			p.Expiry = "Key expires in " + duration(d)
		}
	}
	if ps.Expired {
		p.Expiry = "Key expired"
	}
	if ps.Location != nil {
		p.Location = strings.TrimSpace(ps.Location.City + ", " + ps.Location.Country)
		p.Location = strings.Trim(p.Location, ", ")
	}
	return p
}

// shortName is the first label of the MagicDNS name, which is what the
// admin console shows, or the OS hostname when there is none.
func shortName(ps *ipnstate.PeerStatus) string {
	if ps.DNSName != "" {
		return strings.SplitN(ps.DNSName, ".", 2)[0]
	}
	return ps.HostName
}

func ago(d time.Duration) string {
	if d < time.Minute {
		return "Seen just now"
	}
	return "Seen " + duration(d) + " ago"
}

func duration(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	default:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	}
}

func bytesLabel(n int64) string {
	switch {
	case n <= 0:
		return "0 B"
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.0f kB", float64(n)/(1<<10))
	case n < 1<<30:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	default:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
}
