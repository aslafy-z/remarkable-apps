package main

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Card is one block of the home page: a headline figure, a caption and a
// few lines, each with a status word. A tap opens Section/Tab.
type Card struct {
	Section string `json:"section"`
	Tab     string `json:"tab"`
	Label   string `json:"label"`
	Value   string `json:"value"`
	Caption string `json:"caption"`
	Alarm   bool   `json:"alarm"`
	// Badge is the count shown beside the section in the rail.
	Badge  int         `json:"badge"`
	Lines  [][2]string `json:"lines"`
	Synced string      `json:"synced,omitempty"`
}

const cardLines = 4

// Home is the home page: the blocks and the incident briefing, with for
// each incident where a tap goes here (null when the Kube app opens it).
type Home struct {
	Cards   []Card       `json:"cards"`
	Brief   BriefView    `json:"brief"`
	Targets []*LabTarget `json:"targets"`
}

// LabTarget is a row a briefing incident opens: the list and the title of
// the row to open in it.
type LabTarget struct {
	Section string `json:"section"`
	Tab     string `json:"tab"`
	Focus   string `json:"focus"`
}

// homePage builds the blocks, then the briefing from the problems they
// read. When no source could be reached live, the last briefing is shown
// as it was.
func (l *lab) homePage(ctx context.Context) Home {
	h := Home{Cards: l.home(ctx)}
	live := false
	for _, src := range []string{"goalert", "kener", "argocd"} {
		if f, ok := l.freshness(src); ok && !f.Offline {
			live = true
		}
	}
	if live {
		h.Brief = l.brief.update(l.signals(ctx))
	} else {
		h.Brief = l.brief.latest("Hors ligne : dernier briefing connu.")
	}
	h.Targets = make([]*LabTarget, len(h.Brief.Incidents))
	for i, inc := range h.Brief.Incidents {
		h.Targets[i] = labTarget(inc.Open)
	}
	return h
}

// signals lists what needs a look in the sources the briefing covers.
// Each read hits the short memory cache filled by the blocks.
func (l *lab) signals(ctx context.Context) []Signal {
	var out []Signal
	if o, err := l.gaOverview(ctx, "open"); err == nil {
		for _, a := range o.Alerts {
			if a.Status == "StatusClosed" {
				continue
			}
			rank := 1
			if a.Status == "StatusAcknowledged" {
				rank = 4
			}
			// The summary is free text: only the alert name before its
			// first colon and the id are sent.
			out = append(out, Signal{
				Source: "goalert", Kind: "Alert", Name: alertName(a), Reason: "open",
				Diag: l.alertDiag(a), Since: parseTime(a.CreatedAt), Rank: rank,
				App: "lab", Ref: "goalert|" + strconv.Itoa(a.AlertID),
			})
		}
	}
	if st, err := l.kenerStatus(ctx); err == nil {
		for _, m := range st.Monitors {
			if m.Status == "UP" {
				continue
			}
			out = append(out, Signal{
				Source: "kener", Kind: "Monitor", Name: m.Name, Reason: "problem",
				Diag: l.kenerDiag(m), Rank: 3, App: "lab", Ref: "kener|" + m.Tag,
			})
		}
	}
	if apps, err := l.argoApps(ctx); err == nil {
		for _, a := range apps {
			if !a.problem() {
				continue
			}
			// One reason for every problem: auto-sync flips an app between
			// Progressing and OutOfSync, which must not change the set.
			chip := argoChip(a)
			out = append(out, Signal{
				Source: "argocd", Kind: "Application", NS: a.Metadata.Namespace, Name: a.Metadata.Name,
				Reason: "problem", Diag: l.argoDiag(a), Rank: 2 + argoRank(chip),
				App: "lab", Ref: "argocd|" + a.Metadata.Namespace + "/" + a.Metadata.Name,
			})
		}
	}
	return out
}

var alertNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{1,60}$`)

// alertName is the rule name a GoAlert summary starts with
// ("CephOSDDown: osd.3 is down"), else the service, then the id.
func alertName(a gaAlert) string {
	name, _, _ := strings.Cut(a.Summary, ":")
	name = strings.TrimSpace(name)
	if !alertNameRe.MatchString(name) {
		name = ""
		if a.Service != nil {
			name = a.Service.Name
		}
	}
	return strings.TrimSpace(name + " #" + strconv.Itoa(a.AlertID))
}

// labTarget turns a briefing target into a row of this app, or nil when
// the Kube app opens it.
func labTarget(t *Target) *LabTarget {
	if t == nil {
		return nil
	}
	kind, _, _ := strings.Cut(t.Ref, "|")
	switch kind {
	case "goalert":
		_, id, _ := strings.Cut(t.Ref, "|")
		return &LabTarget{Section: "alerts", Tab: "open", Focus: "#" + id}
	case "kener":
		return &LabTarget{Section: "status", Tab: "monitors", Focus: t.Name}
	case "argocd":
		return &LabTarget{Section: "argocd", Tab: "all", Focus: t.Name}
	}
	return nil
}

// home fetches every source at once; a slow or failing one only affects
// its own card.
func (l *lab) home(ctx context.Context) []Card {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cards := make([]Card, 6)
	var wg sync.WaitGroup
	run := func(i int, fn func() Card) {
		wg.Add(1)
		safeGo("home", func() {
			defer wg.Done()
			cards[i] = fn()
		})
	}
	run(0, func() Card { return l.alertsCard(ctx) })
	run(1, func() Card { return l.onCallCard(ctx) })
	run(2, func() Card { return l.statusCard(ctx) })
	run(3, func() Card { return l.argoCard(ctx) })
	run(4, func() Card { return l.ntfyCard() })
	run(5, func() Card { return l.servicesCard(ctx) })
	wg.Wait()
	for i := range cards {
		cards[i].Synced = l.syncLabel(sectionSource[cards[i].Section])
		if cards[i].Lines == nil {
			cards[i].Lines = [][2]string{}
		}
	}
	return cards
}

func failed(c Card, section string, err error) Card {
	c.Value = "–"
	c.Caption = describe(section, err)
	return c
}

func (l *lab) alertsCard(ctx context.Context) Card {
	c := Card{Section: "alerts", Tab: "open", Label: "Alerts"}
	o, err := l.gaOverview(ctx, "open")
	if err != nil {
		return failed(c, "alerts", err)
	}
	unacked := 0
	for _, a := range o.Alerts {
		if a.Status == "StatusUnacknowledged" {
			unacked++
		}
	}
	c.Value = fmt.Sprint(len(o.Alerts))
	c.Caption = fmt.Sprintf("open, %d unacked", unacked)
	c.Badge = unacked
	c.Alarm = unacked > 0
	for _, a := range o.Alerts {
		if len(c.Lines) == cardLines {
			break
		}
		c.Lines = append(c.Lines, [2]string{a.Summary, alertChip(a.Status)})
	}
	if len(o.Alerts) == 0 {
		c.Caption = "nothing open"
	}
	return c
}

func (l *lab) onCallCard(ctx context.Context) Card {
	c := Card{Section: "alerts", Tab: "oncall", Label: "On call"}
	o, err := l.gaOverview(ctx, "open")
	if err != nil {
		return failed(c, "alerts", err)
	}
	c.Value = "nobody"
	for i, s := range o.Schedules {
		who, until := l.onCallNow(s)
		name := strings.Join(who, ", ")
		if i == 0 {
			if name != "" {
				c.Value = name
			}
			c.Caption = s.Name
			if !until.IsZero() {
				c.Caption += ", until " + l.stamp(until)
			}
			continue
		}
		if len(c.Lines) < cardLines {
			if name == "" {
				name = "nobody"
			}
			c.Lines = append(c.Lines, [2]string{s.Name + ": " + name, ""})
		}
	}
	if len(o.Schedules) == 0 {
		c.Caption = "no schedule"
	}
	return c
}

func (l *lab) statusCard(ctx context.Context) Card {
	c := Card{Section: "status", Tab: "monitors", Label: "Status page"}
	st, err := l.kenerStatus(ctx)
	if err != nil {
		return failed(c, "status", err)
	}
	down := 0
	for _, m := range st.Monitors {
		if m.Status != "UP" {
			down++
			if len(c.Lines) < cardLines {
				c.Lines = append(c.Lines, [2]string{m.Name, kenerChip(m.Status)})
			}
		}
	}
	open := 0
	for _, e := range st.Events {
		if e.Type == "incident" && e.End == nil {
			open++
		}
	}
	c.Value = fmt.Sprintf("%d/%d", len(st.Monitors)-down, len(st.Monitors))
	c.Caption = join(st.Summary, fmt.Sprintf("%d open incidents", open))
	c.Badge = down
	c.Alarm = down > 0
	return c
}

func (l *lab) argoCard(ctx context.Context) Card {
	c := Card{Section: "argocd", Tab: "problems", Label: "ArgoCD"}
	apps, err := l.argoApps(ctx)
	if err != nil {
		return failed(c, "argocd", err)
	}
	var bad []argoApp
	for _, a := range apps {
		if a.problem() {
			bad = append(bad, a)
		}
	}
	sort.SliceStable(bad, func(i, j int) bool { return argoRank(argoChip(bad[i])) < argoRank(argoChip(bad[j])) })
	c.Value = fmt.Sprint(len(bad))
	c.Caption = fmt.Sprintf("of %d apps need a look", len(apps))
	c.Badge = len(bad)
	c.Alarm = len(bad) > 0
	for _, a := range bad {
		if len(c.Lines) == cardLines {
			break
		}
		c.Lines = append(c.Lines, [2]string{a.Metadata.Name, argoChip(a)})
	}
	return c
}

func (l *lab) ntfyCard() Card {
	c := Card{Section: "ntfy", Tab: "all", Label: "Notifications"}
	s := l.ntfy.snapshot()
	if !s.Configured {
		return failed(c, "ntfy", errNotPaired)
	}
	urgent := 0
	for _, m := range s.Messages {
		if m.priority() >= 4 {
			urgent++
		}
	}
	c.Value = fmt.Sprint(len(s.Messages))
	c.Caption = join(fmt.Sprintf("in 24 h, %d urgent", urgent), l.ntfyState(s))
	c.Badge = urgent
	c.Alarm = urgent > 0
	for _, m := range s.Messages {
		if len(c.Lines) == cardLines {
			break
		}
		title := m.Title
		if title == "" {
			title = firstLine(m.Message)
		}
		c.Lines = append(c.Lines, [2]string{title, l.ago(time.Unix(m.Time, 0))})
	}
	return c
}

func (l *lab) servicesCard(ctx context.Context) Card {
	c := Card{Section: "services", Tab: "all", Label: "Services"}
	list, err := l.services(ctx)
	if err != nil {
		return failed(c, "services", err)
	}
	up := 0
	for _, e := range list {
		if e.Reach.OK {
			up++
		} else if len(c.Lines) < cardLines {
			c.Lines = append(c.Lines, [2]string{e.App.Name, e.Reach.Label})
		}
	}
	c.Value = fmt.Sprintf("%d/%d", up, len(list))
	c.Caption = "answer from the tablet"
	return c
}
