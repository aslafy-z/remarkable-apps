package main

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	logTailLines = 600
	logPageLines = 40
	logLineChars = 400
	logCacheTTL  = 60 * time.Second
)

type logLine struct {
	T     string `json:"t"`
	Text  string `json:"text"`
	Level string `json:"level"`
}

type logKey struct {
	ns, pod, container string
	previous           bool
}

type logCache struct {
	mu    sync.Mutex
	key   logKey
	at    time.Time
	lines []logLine
}

type logsEvent struct {
	Ev         string    `json:"ev"`
	Req        int       `json:"req"`
	NS         string    `json:"ns"`
	Pod        string    `json:"pod"`
	Container  string    `json:"container"`
	Containers []string  `json:"containers"`
	Previous   bool      `json:"previous"`
	Page       int       `json:"page"`
	Pages      int       `json:"pages"`
	Total      int       `json:"total"`
	Errors     int       `json:"errors"`
	Warnings   int       `json:"warnings"`
	Lines      []logLine `json:"lines"`
	Note       string    `json:"note"`
	At         string    `json:"at"`
}

func levelOf(s string) string {
	l := strings.ToLower(s)
	switch {
	case strings.Contains(l, "error") || strings.Contains(l, "fatal") || strings.Contains(l, "panic") ||
		strings.Contains(l, "traceback") || strings.Contains(l, "level=err"):
		return "error"
	case strings.Contains(l, "warn"):
		return "warn"
	}
	return ""
}

// parseLog splits a log read with timestamps=true.
func parseLog(raw string) []logLine {
	var out []logLine
	for _, line := range strings.Split(strings.TrimRight(raw, "\n"), "\n") {
		if line == "" {
			continue
		}
		ts, rest, ok := strings.Cut(line, " ")
		t, err := time.Parse(time.RFC3339Nano, ts)
		l := logLine{Text: line}
		if ok && err == nil {
			l.T = t.In(paris).Format("15:04:05")
			l.Text = rest
		}
		l.Text = strings.ReplaceAll(l.Text, "\t", "    ")
		if len(l.Text) > logLineChars {
			l.Text = l.Text[:logLineChars] + "…"
		}
		l.Level = levelOf(l.Text)
		out = append(out, l)
	}
	return out
}

func (a *app) fetchLog(ctx context.Context, c *cluster, k logKey) ([]logLine, error) {
	q := url.Values{}
	q.Set("tailLines", strconv.Itoa(logTailLines))
	q.Set("timestamps", "true")
	if k.container != "" {
		q.Set("container", k.container)
	}
	if k.previous {
		q.Set("previous", "true")
	}
	data, err := c.do(ctx, "GET", "/api/v1/namespaces/"+k.ns+"/pods/"+k.pod+"/log", q, "*/*", "", nil)
	if err != nil {
		return nil, err
	}
	return parseLog(string(data)), nil
}

func (a *app) readLogs(ctx context.Context, r request) (any, error) {
	c, err := a.kube.cluster()
	if err != nil {
		return nil, err
	}
	pk, _ := kindByKey("pod")
	pod, err := c.getObject(ctx, pk.path(r.NS, r.Name), nil)
	if err != nil {
		return nil, err
	}
	ev := logsEvent{Ev: "logs", Req: r.Req, NS: r.NS, Pod: r.Name, Container: r.Container, Previous: r.Previous,
		Lines: []logLine{}, At: clock(a.now())}
	for _, ctr := range objects(pod, "spec", "containers") {
		ev.Containers = append(ev.Containers, text(ctr, "name"))
	}
	if ev.Container == "" && len(ev.Containers) > 0 {
		ev.Container = ev.Containers[0]
	}
	k := logKey{ns: r.NS, pod: r.Name, container: ev.Container, previous: r.Previous}

	a.logs.mu.Lock()
	cached := a.logs.key == k && a.now().Sub(a.logs.at) < logCacheTTL && !r.Refresh
	lines := a.logs.lines
	a.logs.mu.Unlock()
	if !cached {
		lines, err = a.fetchLog(ctx, c, k)
		if err != nil {
			if r.Previous && isBadRequest(err) {
				ev.Note = "Pas d'exécution précédente pour ce conteneur."
				return ev, nil
			}
			return nil, err
		}
		a.logs.mu.Lock()
		a.logs.key, a.logs.at, a.logs.lines = k, a.now(), lines
		a.logs.mu.Unlock()
	}

	ev.Total = len(lines)
	ev.Pages = (len(lines) + logPageLines - 1) / logPageLines
	if ev.Pages == 0 {
		ev.Pages = 1
	}
	ev.Page = r.Page
	if ev.Page < 0 || ev.Page >= ev.Pages {
		ev.Page = ev.Pages - 1
	}
	// Pages are counted from the end, so that the last page is always full
	// and a follow reload lands on the newest lines.
	end := len(lines) - (ev.Pages-1-ev.Page)*logPageLines
	start := end - logPageLines
	if start < 0 {
		start = 0
	}
	for _, l := range lines {
		switch l.Level {
		case "error":
			ev.Errors++
		case "warn":
			ev.Warnings++
		}
	}
	if end > start {
		ev.Lines = lines[start:end]
	}
	if ev.Page == ev.Pages-1 {
		ev.Note = runNote(pod, ev.Container, r.Previous)
	}
	return ev, nil
}

func isBadRequest(err error) bool {
	if a, ok := err.(*apiError); ok {
		return a.code == 400
	}
	return false
}

// runNote describes how the run shown ended, or that it still runs.
func runNote(pod object, container string, previous bool) string {
	for _, cs := range objects(pod, "status", "containerStatuses") {
		if text(cs, "name") != container {
			continue
		}
		restarts := number(cs, "restartCount")
		if previous {
			code := text(cs, "lastState", "terminated", "exitCode")
			at := timeOf(cs, "lastState", "terminated", "finishedAt")
			if code == "" {
				return ""
			}
			return fmt.Sprintf("Fin de l'exécution précédente. Le conteneur est sorti en %s à %s et a redémarré %d fois depuis.",
				code, at.In(paris).Format("15:04:05"), restarts)
		}
		if w := text(cs, "state", "waiting", "reason"); w != "" {
			return "Le conteneur attend : " + w + ". L'exécution précédente montre souvent la cause."
		}
		if hasField(cs, "state", "running") {
			return "Exécution en cours depuis " + clock(timeOf(cs, "state", "running", "startedAt")) + "."
		}
	}
	return ""
}

// tailOf returns the last n lines of a container log, for Explain.
func (a *app) tailOf(ctx context.Context, c *cluster, ns, pod, container string, previous bool, n int) []logLine {
	lines, err := a.fetchLog(ctx, c, logKey{ns: ns, pod: pod, container: container, previous: previous})
	if err != nil {
		return nil
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
