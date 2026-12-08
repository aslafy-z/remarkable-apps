package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// Kener (status page) is read through the endpoints its public page uses,
// so no key is needed: the SvelteKit page data (`__data.json`, in the
// "devalue" encoding) and `/dashboard-apis/*`.

type kenerClient struct {
	http *http.Client
	base string
}

type kenerMonitor struct {
	Tag         string `json:"tag"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"currentStatus"`
	Uptime      string `json:"uptime"`
	MonitorType string `json:"monitorType"`
	AvgLatency  string `json:"avgLatency"`
	Days        []struct {
		TS          int64 `json:"ts"`
		Up          int   `json:"countOfUp"`
		Down        int   `json:"countOfDown"`
		Degraded    int   `json:"countOfDegraded"`
		Maintenance int   `json:"countOfMaintenance"`
	} `json:"uptimeData"`
}

type kenerEvent struct {
	URL    string `json:"eventURL"`
	Title  string `json:"eventTitle"`
	Type   string `json:"eventType"`
	Start  int64  `json:"eventStartDateTime"`
	End    *int64 `json:"eventEndDateTime"`
	Status string `json:"eventStatus"`
}

func (e kenerEvent) id() string {
	i := strings.LastIndex(e.URL, "/")
	return e.URL[i+1:]
}

type kenerStatus struct {
	Summary  string
	Monitors []kenerMonitor
	Events   []kenerEvent
}

func (c kenerClient) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("status page unreachable: %s", shortError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status page answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out)
}

// pageData fetches a page's server data and decodes its last node, which is
// the page itself (the earlier ones are layouts).
func (c kenerClient) pageData(ctx context.Context, path string) (map[string]any, error) {
	var doc struct {
		Type  string `json:"type"`
		Nodes []*struct {
			Type string `json:"type"`
			Data []any  `json:"data"`
		} `json:"nodes"`
	}
	if err := c.getJSON(ctx, strings.TrimRight(path, "/")+"/__data.json", &doc); err != nil {
		return nil, err
	}
	for i := len(doc.Nodes) - 1; i >= 0; i-- {
		n := doc.Nodes[i]
		if n == nil || n.Type != "data" || len(n.Data) == 0 {
			continue
		}
		if m, ok := devalue(n.Data).(map[string]any); ok {
			return m, nil
		}
	}
	return nil, errors.New("the status page sent no page data")
}

func (c kenerClient) status(ctx context.Context) (kenerStatus, error) {
	var st kenerStatus
	page, err := c.pageData(ctx, "")
	if err != nil {
		return st, err
	}
	if ps, ok := page["pageStatus"].(map[string]any); ok {
		st.Summary, _ = ps["statusSummary"].(string)
	}
	var tags []string
	if list, ok := page["monitorTags"].([]any); ok {
		for _, t := range list {
			if s, ok := t.(string); ok && s != "" {
				tags = append(tags, s)
			}
		}
	}
	if len(tags) > 0 {
		var bars struct {
			Data map[string]kenerMonitor `json:"data"`
		}
		q := url.Values{"tags": {strings.Join(tags, ",")}, "days": {"7"}}
		if err := c.getJSON(ctx, "/dashboard-apis/monitor-bars?"+q.Encode(), &bars); err != nil {
			return st, err
		}
		for _, t := range tags {
			if m, ok := bars.Data[t]; ok {
				m.Tag = t
				st.Monitors = append(st.Monitors, m)
			}
		}
	}
	var notes struct {
		Notifications []kenerEvent `json:"notifications"`
	}
	q := url.Values{"tags": {strings.Join(tags, ",")}}
	if err := c.getJSON(ctx, "/dashboard-apis/notifications?"+q.Encode(), &notes); err != nil {
		return st, err
	}
	st.Events = notes.Notifications
	sort.SliceStable(st.Events, func(i, j int) bool { return st.Events[i].Start > st.Events[j].Start })
	return st, nil
}

type kenerIncident struct {
	ID       string
	Title    string
	Status   string
	State    string
	Kind     string
	Start    int64
	End      int64
	Monitors [][2]string
	Comments [][3]string
}

// incident reads the page of one incident or maintenance: its state, the
// monitors it affects and its updates.
func (c kenerClient) incident(ctx context.Context, kind, id string) (kenerIncident, error) {
	inc := kenerIncident{ID: id}
	if kind != "maintenances" {
		kind = "incidents"
	}
	page, err := c.pageData(ctx, "/"+kind+"/"+url.PathEscape(id))
	if err != nil {
		return inc, err
	}
	head, _ := page["incident"].(map[string]any)
	if head == nil {
		head, _ = page["maintenance"].(map[string]any)
	}
	if head == nil {
		return inc, errors.New("the status page has no such event")
	}
	inc.Title = str(head["title"])
	inc.Status = str(head["status"])
	inc.State = str(head["state"])
	inc.Kind = str(head["incident_type"])
	inc.Start = num(head["start_date_time"])
	inc.End = num(head["end_date_time"])
	if list, ok := page["affectedMonitors"].([]any); ok {
		for _, m := range list {
			if mm, ok := m.(map[string]any); ok {
				name := str(mm["monitor_name"])
				if name == "" {
					name = str(mm["monitor_tag"])
				}
				inc.Monitors = append(inc.Monitors, [2]string{name, str(mm["monitor_impact"])})
			}
		}
	}
	if list, ok := page["comments"].([]any); ok {
		for _, m := range list {
			mm, ok := m.(map[string]any)
			if !ok {
				continue
			}
			text := firstStr(mm, "comment", "text", "message", "content")
			when := firstStr(mm, "commented_at", "created_at", "timestamp")
			if when == "" {
				if n := num(mm["commented_at"]); n > 0 {
					when = fmt.Sprint(n)
				}
			}
			inc.Comments = append(inc.Comments, [3]string{when, str(mm["state"]), text})
		}
	}
	return inc, nil
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprint(int64(t))
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

func num(v any) int64 {
	if f, ok := v.(float64); ok {
		return int64(f)
	}
	return 0
}

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// devalue rebuilds a value encoded by the "devalue" library that SvelteKit
// uses for page data: a flat array where objects and arrays refer to their
// members by index, the root being index 0. Dates become their ISO string;
// other special types become nil.
func devalue(flat []any) any {
	done := make([]any, len(flat))
	seen := make([]bool, len(flat))
	var hydrate func(i int) any
	hydrate = func(i int) any {
		if i < 0 || i >= len(flat) {
			return nil
		}
		if seen[i] {
			return done[i]
		}
		seen[i] = true
		switch v := flat[i].(type) {
		case []any:
			if len(v) > 0 {
				if kind, ok := v[0].(string); ok {
					switch kind {
					case "Date":
						if len(v) > 1 {
							done[i] = v[1]
						}
						return done[i]
					default:
						return nil
					}
				}
			}
			out := make([]any, len(v))
			done[i] = out
			for k, ref := range v {
				if f, ok := ref.(float64); ok {
					out[k] = hydrate(int(f))
				}
			}
			return out
		case map[string]any:
			out := make(map[string]any, len(v))
			done[i] = out
			for k, ref := range v {
				if f, ok := ref.(float64); ok {
					out[k] = hydrate(int(f))
				}
			}
			return out
		default:
			done[i] = v
			return v
		}
	}
	if len(flat) == 0 {
		return nil
	}
	return hydrate(0)
}
