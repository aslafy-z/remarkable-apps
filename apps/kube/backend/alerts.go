package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Bytes of encoded alerts per "alerts" message, well under
	// maxRecordLength once the envelope is added.
	alertChunkBytes = 96 << 10
	maxSilences     = 100
	// Longest annotation sent to the frontend, in bytes.
	maxAnnotationBytes = 4000
)

var (
	namespacesRef = kindRef{Version: "v1", Resource: "namespaces", Kind: "Namespace"}
	nodesRef      = kindRef{Version: "v1", Resource: "nodes", Kind: "Node"}
)

// The labels of an alert that name a Kubernetes object, in the order the
// alert page offers them.
var alertTargets = []struct {
	label string
	kind  kindRef
}{
	{"pod", podsRef},
	{"deployment", kindRef{Group: "apps", Version: "v1", Resource: "deployments", Kind: "Deployment", Namespaced: true}},
	{"statefulset", kindRef{Group: "apps", Version: "v1", Resource: "statefulsets", Kind: "StatefulSet", Namespaced: true}},
	{"daemonset", kindRef{Group: "apps", Version: "v1", Resource: "daemonsets", Kind: "DaemonSet", Namespaced: true}},
	{"job_name", kindRef{Group: "batch", Version: "v1", Resource: "jobs", Kind: "Job", Namespaced: true}},
	{"cronjob", kindRef{Group: "batch", Version: "v1", Resource: "cronjobs", Kind: "CronJob", Namespaced: true}},
	{"persistentvolumeclaim", kindRef{Version: "v1", Resource: "persistentvolumeclaims", Kind: "PersistentVolumeClaim", Namespaced: true}},
	{"node", nodesRef},
	{"namespace", namespacesRef},
}

// targetView is an object an alert is about, opened in the object views.
type targetView struct {
	Label string  `json:"label"`
	Kind  kindRef `json:"kind"`
	NS    string  `json:"ns,omitempty"`
	Name  string  `json:"name"`
}

type alertView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Severity string `json:"severity"`
	// State is firing, pending, silenced or inhibited.
	State       string `json:"state"`
	Since       string `json:"since"`
	Age         string `json:"age"`
	Summary     string `json:"summary,omitempty"`
	Description string `json:"description,omitempty"`
	Runbook     string `json:"runbook,omitempty"`
	// Where is a short place for the list row, such as namespace/pod.
	Where   string       `json:"where,omitempty"`
	Labels  []string     `json:"labels"`
	Targets []targetView `json:"targets,omitempty"`
	// SilencedBy holds the silence IDs that mute a silenced alert.
	SilencedBy []string `json:"silencedBy,omitempty"`

	start time.Time
}

type silenceView struct {
	ID        string   `json:"id"`
	State     string   `json:"state"`
	Matchers  []string `json:"matchers"`
	CreatedBy string   `json:"createdBy"`
	Comment   string   `json:"comment"`
	Starts    string   `json:"starts"`
	Ends      string   `json:"ends"`
	// EndsIn is the time left before an active silence expires.
	EndsIn string `json:"endsIn"`
}

// alertSummary counts the alerts for the home page.
type alertSummary struct {
	// Firing leaves out the silenced and inhibited alerts and the ones
	// without a severity (Watchdog, InfoInhibitor), which always fire.
	Firing   int `json:"firing"`
	Critical int `json:"critical"`
	Pending  int `json:"pending"`
	Silenced int `json:"silenced"`
	// Error says why the alerts are missing, when they are.
	Error string `json:"error,omitempty"`
}

// alertsEvent carries one slice of the alerts. The fields after Items come
// with the last slice only.
type alertsEvent struct {
	Ev       string        `json:"ev"`
	Req      int           `json:"req"`
	Seq      int           `json:"seq"`
	Last     bool          `json:"last"`
	Items    []alertView   `json:"items"`
	Silences []silenceView `json:"silences,omitempty"`
	Summary  *alertSummary `json:"summary,omitempty"`
	// Source names the services that were read.
	Source string `json:"source,omitempty"`
	// Note says why part of the alerts is missing, such as pending alerts
	// when vmalert cannot be reached.
	Note string `json:"note,omitempty"`
	Time string `json:"time,omitempty"`
	// Offline marks alerts read from the copy kept on the tablet because
	// the cluster could not be reached; Time is then when they were
	// fetched.
	Offline bool `json:"offline,omitempty"`
}

// cachedAlerts is an alertSet as the disk cache keeps it.
type cachedAlerts struct {
	Alerts   []alertView   `json:"alerts"`
	Silences []silenceView `json:"silences"`
	Source   string        `json:"source"`
	Note     string        `json:"note"`
}

// alertSources are the API server proxy paths of the alerting services of
// one cluster.
type alertSources struct {
	manager string
	// rules is vmalert, which alone knows the pending alerts. Empty when the
	// cluster has none.
	rules string
}

var errNoAlertmanager = errors.New("no Alertmanager service found in the cluster")

// proxyPath is the API server path that proxies to a service port.
func proxyPath(ns, name string, port int, portName string) string {
	scheme := "http"
	if strings.Contains(portName, "https") {
		scheme = "https"
	}
	return "/api/v1/namespaces/" + url.PathEscape(ns) + "/services/" + scheme + ":" + url.PathEscape(name) + ":" + strconv.Itoa(port) + "/proxy"
}

// findAlertSources looks for Alertmanager (or vmalertmanager) and vmalert
// among the services of the cluster.
func findAlertSources(ctx context.Context, c *cluster) (alertSources, error) {
	data, err := c.get(ctx, "/api/v1/services", nil, acceptJSON)
	if err != nil {
		return alertSources{}, err
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Spec struct {
				Ports []struct {
					Name     string `json:"name"`
					Port     int    `json:"port"`
					Protocol string `json:"protocol"`
				} `json:"ports"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return alertSources{}, fmt.Errorf("decode services: %w", err)
	}
	type candidate struct {
		path string
		rank int
	}
	var managers, rules []candidate
	for _, s := range list.Items {
		name := s.Metadata.Name
		isManager := strings.Contains(name, "alertmanager")
		isRules := !isManager && strings.HasPrefix(name, "vmalert")
		if !isManager && !isRules {
			continue
		}
		for _, p := range s.Spec.Ports {
			if p.Protocol != "" && p.Protocol != "TCP" {
				continue
			}
			ok := p.Port == 9093 || p.Name == "web" || p.Name == "http"
			if isRules {
				ok = p.Port == 8080 || p.Port == 8880 || p.Name == "http"
			}
			if !ok {
				continue
			}
			path := proxyPath(s.Metadata.Namespace, name, p.Port, p.Name)
			// The headless "-operated" services of the operators reach the
			// same pods; the main service is preferred.
			rank := 0
			if strings.HasSuffix(name, "-operated") {
				rank = 1
			}
			if isManager {
				managers = append(managers, candidate{path, rank})
			} else {
				rules = append(rules, candidate{path, rank})
			}
			break
		}
	}
	best := func(cs []candidate) string {
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].rank < cs[j].rank })
		if len(cs) == 0 {
			return ""
		}
		return cs[0].path
	}
	src := alertSources{manager: best(managers), rules: best(rules)}
	if src.manager == "" {
		return alertSources{}, errNoAlertmanager
	}
	return src, nil
}

// alertSources returns the alerting services of a context, found once and
// then kept until reading them fails.
func (a *app) alertSources(ctx context.Context, name string, c *cluster) (alertSources, error) {
	a.mu.Lock()
	src, ok := a.sources[name]
	a.mu.Unlock()
	if ok {
		return src, nil
	}
	src, err := findAlertSources(ctx, c)
	if err != nil {
		return alertSources{}, err
	}
	a.mu.Lock()
	a.sources[name] = src
	a.mu.Unlock()
	return src, nil
}

func (a *app) forgetAlertSources(name string) {
	a.mu.Lock()
	delete(a.sources, name)
	a.mu.Unlock()
}

// alertSet is what the alerting services answered.
type alertSet struct {
	alerts   []alertView
	silences []silenceView
	source   string
	note     string
}

// readAlerts fetches the firing alerts and the silences from Alertmanager
// and the pending alerts from vmalert. Missing silences or pending alerts
// are reported in the note; missing firing alerts fail the whole read.
func (a *app) readAlerts(ctx context.Context, ctxName string, now time.Time) (alertSet, error) {
	c, err := a.kube.cluster(ctxName)
	if err != nil {
		return alertSet{}, err
	}
	src, err := a.alertSources(ctx, ctxName, c)
	if err != nil {
		return alertSet{}, err
	}

	var set alertSet
	var firing, pending []alertView
	var errFiring, errSilences, errPending error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		var data []byte
		data, errFiring = c.get(ctx, src.manager+"/api/v2/alerts", nil, acceptJSON)
		if errFiring == nil {
			firing, errFiring = parseManagerAlerts(data, now)
		}
	}()
	go func() {
		defer wg.Done()
		var data []byte
		data, errSilences = c.get(ctx, src.manager+"/api/v2/silences", nil, acceptJSON)
		if errSilences == nil {
			set.silences, errSilences = parseSilences(data, now)
		}
	}()
	if src.rules != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var data []byte
			data, errPending = c.get(ctx, src.rules+"/api/v1/alerts", nil, acceptJSON)
			if errPending == nil {
				pending, errPending = parseRuleAlerts(data, now)
			}
		}()
	}
	wg.Wait()

	if errFiring != nil {
		a.forgetAlertSources(ctxName)
		return alertSet{}, errFiring
	}
	set.source = serviceOf(src.manager)
	var notes []string
	if src.rules == "" {
		notes = append(notes, "No vmalert service: pending alerts are not shown.")
	} else if errPending != nil {
		_, message := describeError(errPending)
		notes = append(notes, "Pending alerts unavailable: "+message)
	} else {
		set.source += ", " + serviceOf(src.rules)
	}
	if errSilences != nil {
		_, message := describeError(errSilences)
		notes = append(notes, "Silences unavailable: "+message)
	}
	set.note = strings.Join(notes, " ")
	set.alerts = append(firing, pending...)
	sortAlerts(set.alerts)
	return set, nil
}

// serviceOf extracts "namespace/name" from a proxy path.
func serviceOf(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) < 7 {
		return path
	}
	_, rest, _ := strings.Cut(parts[6], ":")
	name, _, _ := strings.Cut(rest, ":")
	return parts[4] + "/" + name
}

func (a *app) alerts(ctx context.Context, r request) error {
	now := time.Now()
	key := "alerts|" + r.Ctx
	fetched := now.Format("15:04:05")
	offline := false
	set, err := a.readAlerts(ctx, r.Ctx, now)
	if err == nil {
		a.cache.save(key, cachedAlerts{Alerts: set.alerts, Silences: set.silences, Source: set.source, Note: set.note}, now)
	} else {
		var cached cachedAlerts
		if !unreachable(err) {
			return err
		}
		at, ok := a.cache.load(key, &cached)
		if !ok {
			return err
		}
		set = alertSet{alerts: cached.Alerts, silences: cached.Silences, source: cached.Source, note: cached.Note}
		fetched, offline = syncLabel(at, now), true
	}
	summary := summarise(set.alerts)
	silences := set.silences[:min(len(set.silences), maxSilences)]

	items := set.alerts
	for seq := 0; ; seq++ {
		n, size := 0, 0
		for n < len(items) {
			data, _ := json.Marshal(items[n])
			if n > 0 && size+len(data) > alertChunkBytes {
				break
			}
			size += len(data) + 1
			n++
		}
		ev := alertsEvent{Ev: "alerts", Req: r.Req, Seq: seq, Items: items[:n], Last: n == len(items)}
		if ev.Items == nil {
			ev.Items = []alertView{}
		}
		if ev.Last {
			ev.Silences = silences
			ev.Summary = &summary
			ev.Source = set.source
			ev.Note = set.note
			ev.Time = fetched
			ev.Offline = offline
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := a.emit(ev); err != nil {
			return err
		}
		if ev.Last {
			return nil
		}
		items = items[n:]
	}
}

// alertSummaryFor counts the alerts of a context for the home page. A
// failure is reported in the summary, it does not fail the page.
func (a *app) alertSummaryFor(ctx context.Context, ctxName string) *alertSummary {
	set, err := a.readAlerts(ctx, ctxName, time.Now())
	return summaryOf(set, err)
}

// summaryOf counts a set of alerts, or says why it could not be read.
func summaryOf(set alertSet, err error) *alertSummary {
	if err != nil {
		_, message := describeError(err)
		if errors.Is(err, errNoAlertmanager) {
			message = "no Alertmanager"
		}
		return &alertSummary{Error: message}
	}
	s := summarise(set.alerts)
	return &s
}

func summarise(alerts []alertView) alertSummary {
	var s alertSummary
	for _, al := range alerts {
		switch {
		case al.State == "pending":
			s.Pending++
		case al.State != "firing":
			s.Silenced++
		case al.Severity == "none":
		default:
			s.Firing++
			if al.Severity == "critical" {
				s.Critical++
			}
		}
	}
	return s
}

// severityRank orders severities from the most urgent.
func severityRank(s string) int {
	switch s {
	case "critical", "page":
		return 0
	case "error", "high":
		return 1
	case "warning", "warn", "medium":
		return 2
	case "info", "low":
		return 3
	case "none":
		return 5
	}
	return 4
}

func stateRank(s string) int {
	switch s {
	case "firing":
		return 0
	case "pending":
		return 1
	case "silenced":
		return 2
	}
	return 3
}

// sortAlerts groups by severity then alert name. Within a severity, the
// groups where every alert is silenced or inhibited come after the others;
// within a group the firing alerts come first, the most recent first.
func sortAlerts(alerts []alertView) {
	live := map[string]bool{}
	for _, al := range alerts {
		if al.State == "firing" || al.State == "pending" {
			live[al.Severity+"\x00"+al.Name] = true
		}
	}
	sort.SliceStable(alerts, func(i, j int) bool {
		a, b := alerts[i], alerts[j]
		if ra, rb := severityRank(a.Severity), severityRank(b.Severity); ra != rb {
			return ra < rb
		}
		if a.Severity != b.Severity {
			return a.Severity < b.Severity
		}
		if la, lb := live[a.Severity+"\x00"+a.Name], live[b.Severity+"\x00"+b.Name]; la != lb {
			return la
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if ra, rb := stateRank(a.State), stateRank(b.State); ra != rb {
			return ra < rb
		}
		if !a.start.Equal(b.start) {
			return a.start.After(b.start)
		}
		return a.Where < b.Where
	})
}

// newAlert fills the fields every source shares.
func newAlert(id, state string, labels, annotations map[string]string, start time.Time, now time.Time) alertView {
	al := alertView{
		ID:          id,
		Name:        labels["alertname"],
		Severity:    labels["severity"],
		State:       state,
		Summary:     clipLong(annotations["summary"]),
		Description: clipLong(strings.TrimSpace(annotations["description"])),
		Runbook:     annotations["runbook_url"],
		start:       start,
	}
	if al.Name == "" {
		al.Name = "(unnamed)"
	}
	if al.Severity == "" {
		al.Severity = "none"
	}
	if al.Description == "" {
		al.Description = clipLong(strings.TrimSpace(annotations["message"]))
	}
	if !start.IsZero() {
		al.Since = start.UTC().Format("2006-01-02 15:04 UTC")
		al.Age = shortAge(now.Sub(start))
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		if k != "alertname" && k != "severity" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	al.Labels = make([]string, 0, len(keys))
	for _, k := range keys {
		al.Labels = append(al.Labels, k+"="+labels[k])
	}
	al.Targets = targetsOf(labels)
	al.Where = whereOf(labels)
	return al
}

func clipLong(s string) string {
	if len(s) <= maxAnnotationBytes {
		return s
	}
	return strings.ToValidUTF8(s[:maxAnnotationBytes], "") + "…"
}

// exporterPod tells whether the pod label names the exporter that was
// scraped rather than the object the alert is about. kube-state-metrics
// alerts about jobs or deployments carry its own pod.
func exporterPod(labels map[string]string) bool {
	service, pod := labels["service"], labels["pod"]
	return strings.Contains(labels["job"], "kube-state-metrics") && service != "" && strings.HasPrefix(pod, service+"-")
}

// targetsOf lists the Kubernetes objects named by the labels of an alert.
func targetsOf(labels map[string]string) []targetView {
	ns := labels["namespace"]
	var out []targetView
	for _, t := range alertTargets {
		name := labels[t.label]
		if name == "" || (t.kind.Namespaced && ns == "") {
			continue
		}
		if t.label == "pod" && exporterPod(labels) {
			continue
		}
		view := targetView{Label: t.kind.Kind + " " + name, Kind: t.kind, Name: name}
		if t.kind.Namespaced {
			view.NS = ns
		}
		out = append(out, view)
	}
	return out
}

// whereOf names the place of an alert in a few words.
func whereOf(labels map[string]string) string {
	for _, t := range alertTargets {
		name := labels[t.label]
		if name == "" || t.label == "namespace" || (t.label == "pod" && exporterPod(labels)) {
			continue
		}
		if t.kind.Namespaced && labels["namespace"] != "" {
			return labels["namespace"] + "/" + name
		}
		return name
	}
	for _, key := range []string{"namespace", "hostname", "instance", "job"} {
		if v := labels[key]; v != "" {
			return v
		}
	}
	return ""
}

// parseManagerAlerts reads the answer of Alertmanager's /api/v2/alerts.
func parseManagerAlerts(data []byte, now time.Time) ([]alertView, error) {
	var raw []struct {
		Fingerprint string            `json:"fingerprint"`
		Labels      map[string]string `json:"labels"`
		Annotations map[string]string `json:"annotations"`
		StartsAt    time.Time         `json:"startsAt"`
		Status      struct {
			State       string   `json:"state"`
			SilencedBy  []string `json:"silencedBy"`
			InhibitedBy []string `json:"inhibitedBy"`
		} `json:"status"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode alerts: %w", err)
	}
	out := make([]alertView, 0, len(raw))
	for _, r := range raw {
		state := "firing"
		switch {
		case len(r.Status.SilencedBy) > 0:
			state = "silenced"
		case len(r.Status.InhibitedBy) > 0, r.Status.State == "suppressed":
			state = "inhibited"
		}
		al := newAlert(r.Fingerprint, state, r.Labels, r.Annotations, r.StartsAt, now)
		al.SilencedBy = r.Status.SilencedBy
		out = append(out, al)
	}
	return out, nil
}

// parseRuleAlerts reads the pending alerts from vmalert's /api/v1/alerts;
// the firing ones come from Alertmanager.
func parseRuleAlerts(data []byte, now time.Time) ([]alertView, error) {
	var raw struct {
		Data struct {
			Alerts []struct {
				ID          string            `json:"id"`
				State       string            `json:"state"`
				Labels      map[string]string `json:"labels"`
				Annotations map[string]string `json:"annotations"`
				ActiveAt    time.Time         `json:"activeAt"`
			} `json:"alerts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode vmalert alerts: %w", err)
	}
	var out []alertView
	for _, r := range raw.Data.Alerts {
		if r.State != "pending" {
			continue
		}
		out = append(out, newAlert("pending-"+r.ID, "pending", r.Labels, r.Annotations, r.ActiveAt, now))
	}
	return out, nil
}

// parseSilences reads Alertmanager's /api/v2/silences, keeping the active
// and future ones, those ending first first.
func parseSilences(data []byte, now time.Time) ([]silenceView, error) {
	var raw []struct {
		ID     string `json:"id"`
		Status struct {
			State string `json:"state"`
		} `json:"status"`
		Matchers []struct {
			Name    string `json:"name"`
			Value   string `json:"value"`
			IsRegex bool   `json:"isRegex"`
			IsEqual *bool  `json:"isEqual"`
		} `json:"matchers"`
		StartsAt  time.Time `json:"startsAt"`
		EndsAt    time.Time `json:"endsAt"`
		CreatedBy string    `json:"createdBy"`
		Comment   string    `json:"comment"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode silences: %w", err)
	}
	sort.SliceStable(raw, func(i, j int) bool { return raw[i].EndsAt.Before(raw[j].EndsAt) })
	out := []silenceView{}
	for _, r := range raw {
		if r.Status.State == "expired" {
			continue
		}
		var matchers []string
		for _, m := range r.Matchers {
			op := "="
			equal := m.IsEqual == nil || *m.IsEqual
			switch {
			case m.IsRegex && equal:
				op = "=~"
			case m.IsRegex:
				op = "!~"
			case !equal:
				op = "!="
			}
			matchers = append(matchers, m.Name+op+m.Value)
		}
		out = append(out, silenceView{
			ID:        r.ID,
			State:     r.Status.State,
			Matchers:  matchers,
			CreatedBy: r.CreatedBy,
			Comment:   clipLong(r.Comment),
			Starts:    r.StartsAt.UTC().Format("2006-01-02 15:04 UTC"),
			Ends:      r.EndsAt.UTC().Format("2006-01-02 15:04 UTC"),
			EndsIn:    shortAge(r.EndsAt.Sub(now)),
		})
	}
	return out, nil
}
