package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const eventsPerPage = 9

type eventView struct {
	Time    string `json:"time"`
	Shape   string `json:"shape"`
	Reason  string `json:"reason"`
	Object  string `json:"object"`
	Message string `json:"message"`
	Count   int64  `json:"count"`
	Span    string `json:"span"`
	NS      string `json:"ns"`
	Source  string `json:"source"`
	Talos   bool   `json:"talos"`
	// Object the row opens, if known.
	Kind string `json:"kind"`
	Name string `json:"name"`
	at   time.Time
}

type eventsEvent struct {
	Ev        string        `json:"ev"`
	Req       int           `json:"req"`
	Items     []eventView   `json:"items"`
	Page      int           `json:"page"`
	Pages     int           `json:"pages"`
	Total     int           `json:"total"`
	Newer     int           `json:"newer"`
	Latest    string        `json:"latest"`
	Sources   []integration `json:"sources"`
	Warnings  bool          `json:"warnings"`
	Fold      bool          `json:"fold"`
	NS        string        `json:"ns"`
	Retention string        `json:"retention"`
	At        string        `json:"at"`
}

// readEvents lists the Kubernetes events and the vmalert alerts as rows,
// newest first. A node's events are shown as Talos machine rows.
func (a *app) readEvents(ctx context.Context, c *cluster, s *snapshot, ns string, warnings, fold bool) ([]eventView, []integration, time.Time) {
	ek := kindInfo{Version: "v1", Resource: "events", Namespaced: true}
	items, err := c.list(ctx, ek.path(ns, ""), nil, acceptJSON)
	k8s := integration{Name: "Kubernetes", Status: "ok"}
	if err != nil {
		k8s.Status, k8s.Note = "erreur", describeError(err)
	}
	var out []eventView
	oldest := time.Time{}
	type key struct{ reason, kind, name, ns string }
	folded := map[key]int{}
	for _, e := range items {
		t := eventTime(e)
		if c := timeOf(e, "metadata", "creationTimestamp"); !c.IsZero() && (oldest.IsZero() || c.Before(oldest)) {
			oldest = c
		}
		warn := text(e, "type") == "Warning"
		if warnings && !warn {
			continue
		}
		kind := text(e, "involvedObject", "kind")
		n := text(e, "involvedObject", "name")
		v := eventView{Time: clock(t), Reason: text(e, "reason"), Message: firstLine(text(e, "message")), Count: eventCount(e),
			NS: text(e, "involvedObject", "namespace"), Source: "Kubernetes", Name: n, at: t}
		v.Shape = shapeHealthy
		if warn {
			v.Shape = shapeDegraded
			if v.Reason == "BackOff" || v.Reason == "Failed" || strings.Contains(v.Reason, "Fail") {
				v.Shape = shapeFailing
			}
		}
		if k, ok := kindByAPIKind(kind); ok {
			v.Kind = k.Key
			v.Talos = k.Key == "node"
			v.Object = strings.ToLower(kind) + "/" + n
			if v.Talos {
				v.Object = n
			}
		} else {
			v.Object = strings.ToLower(kind) + "/" + n
		}
		if first := timeOf(e, "firstTimestamp"); !first.IsZero() && v.Count > 1 {
			v.Span = "en " + ago(t.Sub(first))
		}
		if fold {
			fk := key{v.Reason, kind, n, v.NS}
			if i, ok := folded[fk]; ok {
				out[i].Count += v.Count
				if v.at.After(out[i].at) {
					out[i].at, out[i].Time = v.at, v.Time
				}
				continue
			}
			folded[fk] = len(out)
		}
		out = append(out, v)
	}
	alerts, st := readAlerts(ctx, c, s)
	for _, al := range alerts {
		if al.State != "firing" || (ns != "" && al.Labels["namespace"] != ns) {
			continue
		}
		v := eventView{Time: clock(al.Since), Shape: al.shape(), Reason: al.Name, Message: al.detail(), Count: 1,
			NS: al.Labels["namespace"], Source: "vmalert", at: al.Since}
		if t := al.target(s); t != nil {
			v.Kind, v.Name, v.NS, v.Talos = t.Kind.Key, t.Name, t.NS, t.Kind.Key == "node"
			v.Object = t.Name
			if !v.Talos {
				v.Object = t.Kind.Key + "/" + t.Name
			}
		}
		v.Span = "firing depuis " + ago(a.now().Sub(al.Since))
		out = append(out, v)
	}
	sortByTimeDesc(out, func(v eventView) time.Time { return v.at })
	return out, []integration{k8s, st}, oldest
}

func (a *app) events(ctx context.Context, r request) (any, error) {
	c, err := a.kube.cluster()
	if err != nil {
		return nil, err
	}
	s, err := a.index.get(ctx, false)
	if err != nil {
		return nil, err
	}
	rows, sources, oldest := a.readEvents(ctx, c, s, r.NS, r.Warnings, r.Fold)
	ev := eventsEvent{Ev: "events", Req: r.Req, Sources: sources, Warnings: r.Warnings, Fold: r.Fold, NS: r.NS,
		Total: len(rows), At: clock(a.now()), Items: []eventView{}}
	if !oldest.IsZero() {
		ev.Retention = fmt.Sprintf("environ %s gardées", ago(a.now().Sub(oldest)))
	}
	if len(rows) > 0 {
		ev.Latest = rows[0].at.Format(time.RFC3339Nano)
	}
	if after, err := time.Parse(time.RFC3339Nano, r.Query); err == nil {
		for _, v := range rows {
			if v.at.After(after) {
				ev.Newer++
			}
		}
	}
	ev.Pages = (len(rows) + eventsPerPage - 1) / eventsPerPage
	if ev.Pages == 0 {
		ev.Pages = 1
	}
	ev.Page = r.Page
	if ev.Page < 0 || ev.Page >= ev.Pages {
		ev.Page = 0
	}
	start := ev.Page * eventsPerPage
	end := start + eventsPerPage
	if end > len(rows) {
		end = len(rows)
	}
	if start < end {
		ev.Items = rows[start:end]
	}
	return ev, nil
}
