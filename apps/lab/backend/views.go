package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The frontend draws what these types describe and nothing else: a list of
// one-line rows in four columns, each row with an optional detail sheet,
// and the sheet's actions.

type Cols struct {
	Heads [4]string `json:"heads"`
	W     [4]int    `json:"w"`
}

type Drill struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
}

type Action struct {
	Label   string `json:"label"`
	Do      string `json:"do"`
	IDs     []int  `json:"ids,omitempty"`
	Source  string `json:"source,omitempty"`
	URL     string `json:"url,omitempty"`
	Drill   *Drill `json:"drill,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
}

type Sheet struct {
	Title   string      `json:"title"`
	Chip    string      `json:"chip,omitempty"`
	Text    string      `json:"text,omitempty"`
	Fields  [][2]string `json:"fields,omitempty"`
	Actions []Action    `json:"actions,omitempty"`
	// QR holds a URL to open on the phone.
	QR string `json:"qr,omitempty"`
	// More names extra fields fetched when the sheet opens.
	More *Drill `json:"more,omitempty"`
}

type Row struct {
	Title string `json:"title"`
	Sub   string `json:"sub,omitempty"`
	// Diag says why the row needs a look; the list shows it in place of
	// Sub.
	Diag   string `json:"diag,omitempty"`
	Chip   string `json:"chip,omitempty"`
	Right  string `json:"right,omitempty"`
	Detail *Sheet `json:"detail,omitempty"`
}

type View struct {
	Rows  []Row  `json:"rows"`
	Cols  Cols   `json:"cols"`
	Note  string `json:"note,omitempty"`
	Error string `json:"error,omitempty"`
	// Synced says how fresh the data is ("synchro 06:40", "hors ligne · 06:40").
	Synced string `json:"synced,omitempty"`
	// Open asks the frontend to open the sheet of this row at once.
	Open int `json:"open"`
}

func join(parts ...string) string {
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "  ·  ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

func (l *lab) ago(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := l.now().Sub(t)
	future := d < 0
	if future {
		d = -d
	}
	var s string
	switch {
	case d < 90*time.Second && !future:
		return "just now"
	case d < time.Hour:
		s = fmt.Sprintf("%d min", int(d.Minutes()+0.5))
	case d < 48*time.Hour:
		s = fmt.Sprintf("%d h", int(d.Hours()))
	default:
		s = fmt.Sprintf("%d d", int(d.Hours()/24))
	}
	if future {
		return "in " + s
	}
	return s + " ago"
}

func (l *lab) stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	t = t.In(l.loc)
	now := l.now().In(l.loc)
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	if t.Year() == now.Year() {
		return t.Format("Mon 2 Jan 15:04")
	}
	return t.Format("2 Jan 2006 15:04")
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func shortRev(r string) string {
	if len(r) > 10 {
		return r[:10]
	}
	return r
}

// view builds one list. A drill is a list opened from a row: an alert's
// log, a schedule's shifts, an application's resources.
func (l *lab) view(ctx context.Context, section, tab string, drill *Drill) View {
	var v View
	var err error
	v.Open = -1
	if drill != nil && drill.Kind != "" {
		v, err = l.drillView(ctx, *drill)
		v.Open = -1
	} else {
		switch section {
		case "alerts":
			v, err = l.alertsView(ctx, tab)
		case "ntfy":
			v = l.ntfyView(tab)
		case "status":
			v, err = l.statusView(ctx, tab)
		case "argocd":
			v, err = l.argoView(ctx, tab)
		case "services":
			v, err = l.servicesView(ctx, tab)
		case "setup":
			v = l.setupView(ctx)
		default:
			err = fmt.Errorf("unknown section %q", section)
		}
	}
	if err != nil {
		v.Error = describe(section, err)
	}
	if section != "setup" || drill != nil {
		v.Open = -1
	}
	v.Synced = l.syncLabel(sectionSource[section])
	if v.Rows == nil {
		v.Rows = []Row{}
	}
	return v
}

// sectionSource names the source behind each section.
var sectionSource = map[string]string{
	"alerts": "goalert", "ntfy": "ntfy", "status": "kener", "argocd": "argocd", "services": "services",
}

func describe(section string, err error) string {
	switch {
	case errors.Is(err, errNotPaired):
		return "Not paired yet: open Setup and scan the code with the phone."
	case errors.Is(err, errNoKubeconfig):
		return "No kubeconfig on the tablet. Push one with the Kube app (mise run kubeconfig)."
	}
	return err.Error()
}

// ---- GoAlert

func alertChip(status string) string {
	switch status {
	case "StatusUnacknowledged":
		return "unacked"
	case "StatusAcknowledged":
		return "acked"
	case "StatusClosed":
		return "closed"
	}
	return strings.TrimPrefix(status, "Status")
}

func (l *lab) alertRow(a gaAlert) Row {
	svc := ""
	if a.Service != nil {
		svc = a.Service.Name
	}
	created := parseTime(a.CreatedAt)
	sheet := &Sheet{
		Title: a.Summary,
		Chip:  alertChip(a.Status),
		Text:  strings.TrimSpace(a.Details),
		Fields: [][2]string{
			{"Alert", "#" + strconv.Itoa(a.AlertID)},
			{"Service", svc},
			{"Created", l.stamp(created) + "  (" + l.ago(created) + ")"},
		},
		More: &Drill{Kind: "alert", ID: strconv.Itoa(a.AlertID)},
		QR:   l.store.get().GoAlert.URL + "/alerts/" + strconv.Itoa(a.AlertID),
	}
	if a.State != nil {
		sheet.Fields = append(sheet.Fields,
			[2]string{"Escalation", fmt.Sprintf("step %d, repeat %d", a.State.StepNumber, a.State.RepeatCount)},
			[2]string{"Last escalated", l.stamp(parseTime(a.State.LastEscalation))})
	}
	ids := []int{a.AlertID}
	if a.Status == "StatusUnacknowledged" {
		sheet.Actions = append(sheet.Actions, Action{Label: "Acknowledge", Do: "ack", IDs: ids})
	}
	if a.Status != "StatusClosed" {
		sheet.Actions = append(sheet.Actions, Action{Label: "Close", Do: "close", IDs: ids, Confirm: true})
	}
	sheet.Actions = append(sheet.Actions, Action{Label: "Log", Do: "drill", Drill: &Drill{Kind: "alert-log", ID: strconv.Itoa(a.AlertID), Title: "Alert #" + strconv.Itoa(a.AlertID)}})
	diag := l.alertDiag(a)
	if diag != "" {
		sheet.Fields = append([][2]string{{"Cause", diag}}, sheet.Fields...)
	}
	return Row{
		Title:  a.Summary,
		Sub:    join(svc, "#"+strconv.Itoa(a.AlertID)),
		Diag:   diag,
		Chip:   alertChip(a.Status),
		Right:  l.ago(created),
		Detail: sheet,
	}
}

// onCallNow returns who is on call at the moment and until when.
func (l *lab) onCallNow(s gaSchedule) ([]string, time.Time) {
	now := l.now()
	var who []string
	var until time.Time
	for _, sh := range s.Shifts {
		st, en := parseTime(sh.Start), parseTime(sh.End)
		if !st.After(now) && (en.IsZero() || en.After(now)) {
			who = append(who, sh.name())
			if until.IsZero() || (!en.IsZero() && en.Before(until)) {
				until = en
			}
		}
	}
	return who, until
}

func (l *lab) alertsView(ctx context.Context, tab string) (View, error) {
	v := View{Cols: Cols{Heads: [4]string{"Alert", "Service · id", "Status", "Age"}, W: [4]int{50, 25, 12, 13}}}
	o, err := l.gaOverview(ctx, tab)
	if err != nil {
		return v, err
	}
	if tab == "oncall" {
		v.Cols = Cols{Heads: [4]string{"Schedule", "On call now", "", "Until"}, W: [4]int{36, 44, 0, 20}}
		for _, s := range o.Schedules {
			who, until := l.onCallNow(s)
			now := strings.Join(who, ", ")
			chip := ""
			if now == "" {
				now = "nobody"
				chip = "nobody"
			}
			var fields [][2]string
			fields = append(fields, [2]string{"Time zone", s.TimeZone})
			for _, sh := range upcoming(s.Shifts, l.now(), 6) {
				fields = append(fields, [2]string{l.stamp(parseTime(sh.Start)), sh.name() + " until " + l.stamp(parseTime(sh.End))})
			}
			untilText := ""
			if !until.IsZero() {
				untilText = l.stamp(until)
			}
			v.Rows = append(v.Rows, Row{
				Title: s.Name,
				Sub:   now,
				Chip:  chip,
				Right: untilText,
				Detail: &Sheet{
					Title:   s.Name,
					Chip:    chip,
					Text:    "On call now: " + now,
					Fields:  fields,
					QR:      l.store.get().GoAlert.URL + "/schedules/" + s.ID,
					Actions: []Action{{Label: "Shifts", Do: "drill", Drill: &Drill{Kind: "shifts", ID: s.ID, Title: s.Name}}},
				},
			})
		}
		v.Note = plural(len(o.Schedules), "schedule", "schedules")
		return v, nil
	}
	unacked := 0
	for _, a := range o.Alerts {
		if tab == "unacked" && a.Status != "StatusUnacknowledged" {
			continue
		}
		if a.Status == "StatusUnacknowledged" {
			unacked++
		}
		v.Rows = append(v.Rows, l.alertRow(a))
	}
	if tab != "closed" {
		v.Note = fmt.Sprintf("%d unacked", unacked)
	}
	return v, nil
}

// upcoming lists the shifts that have not ended, soonest first.
func upcoming(shifts []gaShift, now time.Time, n int) []gaShift {
	var out []gaShift
	for _, sh := range shifts {
		if en := parseTime(sh.End); en.IsZero() || en.After(now) {
			out = append(out, sh)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ---- ntfy

func prioChip(p int) string {
	switch p {
	case 5:
		return "urgent"
	case 4:
		return "high"
	case 1, 2:
		return "low"
	}
	return ""
}

func (l *lab) ntfyRow(m ntfyMessage) Row {
	t := time.Unix(m.Time, 0)
	title := m.Title
	body := strings.TrimSpace(m.Message)
	if title == "" {
		title = firstLine(body)
	}
	fields := [][2]string{
		{"Topic", m.Topic},
		{"Received", l.stamp(t) + "  (" + l.ago(t) + ")"},
		{"Priority", strconv.Itoa(m.priority())},
		{"Tags", strings.Join(m.Tags, ", ")},
	}
	qr := m.Click
	if m.Attachment != nil {
		fields = append(fields, [2]string{"Attachment", m.Attachment.Name})
		if qr == "" {
			qr = m.Attachment.URL
		}
	}
	if m.Click != "" {
		fields = append(fields, [2]string{"Link", m.Click})
	}
	if !validHTTP(qr) {
		qr = ""
	}
	return Row{
		Title: title,
		Sub:   join(m.Topic, firstLine(strings.TrimPrefix(body, title))),
		Chip:  prioChip(m.priority()),
		Right: l.ago(t),
		Detail: &Sheet{
			Title:  title,
			Chip:   prioChip(m.priority()),
			Text:   body,
			Fields: fields,
			QR:     qr,
		},
	}
}

func (l *lab) ntfyState(s ntfySnapshot) string {
	switch {
	case !s.Configured:
		return ""
	case s.Live:
		return "live"
	case s.Err != "":
		return "offline: " + s.Err
	}
	return "connecting"
}

func (l *lab) ntfyView(tab string) View {
	v := View{Cols: Cols{Heads: [4]string{"Message", "Topic · text", "Priority", "Age"}, W: [4]int{42, 38, 9, 11}}}
	s := l.ntfy.snapshot()
	if !s.Configured {
		v.Error = describe("ntfy", errNotPaired)
		return v
	}
	v.Note = l.ntfyState(s)
	if tab == "topics" {
		v.Cols = Cols{Heads: [4]string{"Topic", "Latest", "", "Messages"}, W: [4]int{28, 56, 0, 16}}
		counts := map[string]int{}
		latest := map[string]ntfyMessage{}
		for _, m := range s.Messages {
			counts[m.Topic]++
			if _, ok := latest[m.Topic]; !ok {
				latest[m.Topic] = m
			}
		}
		for _, t := range s.Topics {
			sub := "nothing in the last 24 h"
			if m, ok := latest[t]; ok {
				sub = l.ago(time.Unix(m.Time, 0)) + ": " + firstLine(m.Title+" "+m.Message)
			}
			v.Rows = append(v.Rows, Row{
				Title: t,
				Sub:   sub,
				Right: strconv.Itoa(counts[t]),
				Detail: &Sheet{
					Title:   t,
					Text:    sub,
					Fields:  [][2]string{{"Messages held", strconv.Itoa(counts[t])}, {"Server", l.store.get().Ntfy.URL}},
					QR:      l.store.get().Ntfy.URL + "/" + t,
					Actions: []Action{{Label: "Messages", Do: "drill", Drill: &Drill{Kind: "topic", ID: t, Title: "Topic " + t}}},
				},
			})
		}
		return v
	}
	for _, m := range s.Messages {
		if tab == "urgent" && m.priority() < 4 {
			continue
		}
		v.Rows = append(v.Rows, l.ntfyRow(m))
	}
	return v
}

// ---- Kener

func kenerChip(status string) string { return strings.ToLower(strings.ReplaceAll(status, "_", " ")) }

func (l *lab) statusView(ctx context.Context, tab string) (View, error) {
	v := View{Cols: Cols{Heads: [4]string{"Monitor", "Type · description", "Status", "Uptime 7 d"}, W: [4]int{38, 34, 14, 14}}}
	st, err := l.kenerStatus(ctx)
	if err != nil {
		return v, err
	}
	base := l.store.get().Kener.URL
	v.Note = st.Summary
	switch tab {
	case "incidents", "maintenance":
		v.Cols = Cols{Heads: [4]string{"Event", "Id · started", "State", "Age"}, W: [4]int{50, 21, 18, 11}}
		kind := "incident"
		if tab == "maintenance" {
			kind = "maintenance"
		}
		ongoing := 0
		for _, e := range st.Events {
			if e.Type != kind {
				continue
			}
			if e.End == nil {
				ongoing++
			}
			if len(v.Rows) >= 300 {
				continue
			}
			start := time.Unix(e.Start, 0)
			path := "incidents"
			if kind == "maintenance" {
				path = "maintenances"
			}
			fields := [][2]string{{"Event", "#" + e.id()}, {"Started", l.stamp(start)}}
			if e.End != nil {
				fields = append(fields, [2]string{"Ended", l.stamp(time.Unix(*e.End, 0))})
			}
			v.Rows = append(v.Rows, Row{
				Title: e.Title,
				Sub:   join("#"+e.id(), l.stamp(start)),
				Chip:  kenerChip(e.Status),
				Right: l.ago(start),
				Detail: &Sheet{
					Title:  e.Title,
					Chip:   kenerChip(e.Status),
					Fields: fields,
					QR:     base + e.URL,
					More:   &Drill{Kind: path, ID: e.id()},
				},
			})
		}
		v.Note = join(st.Summary, fmt.Sprintf("%d open", ongoing))
		if len(v.Rows) == 300 {
			v.Note = join(v.Note, "newest 300 shown")
		}
		return v, nil
	}
	for _, m := range st.Monitors {
		fields := [][2]string{{"Tag", m.Tag}, {"Type", monitorType(m.MonitorType)}, {"Average latency", m.AvgLatency}}
		days := m.Days
		if len(days) > 7 {
			days = days[len(days)-7:]
		}
		for i := len(days) - 1; i >= 0; i-- {
			d := days[i]
			fields = append(fields, [2]string{time.Unix(d.TS, 0).In(l.loc).Format("Mon 2 Jan"),
				fmt.Sprintf("up %d · degraded %d · down %d · maint. %d", d.Up, d.Degraded, d.Down, d.Maintenance)})
		}
		diag := l.kenerDiag(m)
		if diag != "" {
			fields = append([][2]string{{"Cause", diag}}, fields...)
		}
		v.Rows = append(v.Rows, Row{
			Title: m.Name,
			Sub:   join(monitorType(m.MonitorType), m.Description),
			Diag:  diag,
			Chip:  kenerChip(m.Status),
			Right: m.Uptime + " %",
			Detail: &Sheet{
				Title:  m.Name,
				Chip:   kenerChip(m.Status),
				Text:   m.Description,
				Fields: fields,
				QR:     base + "/monitors/" + url.PathEscape(m.Tag),
			},
		})
	}
	return v, nil
}

func monitorType(t string) string {
	if t == "NONE" {
		return "group"
	}
	return strings.ToLower(t)
}

// ---- ArgoCD

func argoChip(a argoApp) string {
	s := a.Status
	switch {
	case s.OperationState != nil && (s.OperationState.Phase == "Failed" || s.OperationState.Phase == "Error"):
		return "sync failed"
	case a.conditionError() == "ComparisonError":
		return "compare error"
	case a.conditionError() != "":
		return "error"
	case s.Health.Status != "" && s.Health.Status != "Healthy":
		return strings.ToLower(s.Health.Status)
	case s.Sync.Status != "Synced":
		return strings.ToLower(s.Sync.Status)
	}
	return "ok"
}

func (l *lab) argoURL(a argoApp) string {
	return fmt.Sprintf("https://argocd.home.example/applications/%s/%s", a.Metadata.Namespace, a.Metadata.Name)
}

func (l *lab) argoRow(a argoApp) Row {
	src := a.source()
	s := a.Status
	fields := [][2]string{
		{"Project", a.Spec.Project},
		{"Sync", join(s.Sync.Status, shortRev(s.Sync.Revision))},
		{"Health", join(s.Health.Status, s.Health.Message)},
		{"Repository", strings.TrimPrefix(src.RepoURL, "https://")},
		{"Path", firstNonEmpty(src.Path, src.Chart)},
		{"Target", src.TargetRevision},
		{"Destination", join(a.Spec.Destination.Name, a.Spec.Destination.Namespace)},
		{"Reconciled", l.stamp(parseTime(s.ReconciledAt))},
	}
	if p := a.Spec.SyncPolicy; p != nil && p.Automated != nil {
		fields = append(fields, [2]string{"Auto sync", fmt.Sprintf("prune %v, self-heal %v", p.Automated.Prune, p.Automated.SelfHeal)})
	}
	text := ""
	if op := s.OperationState; op != nil {
		fields = append(fields, [2]string{"Last operation", join(op.Phase, l.stamp(parseTime(op.FinishedAt)))})
		if op.Phase != "Succeeded" {
			text = op.Message
		}
	}
	for _, c := range s.Conditions {
		fields = append(fields, [2]string{c.Type, c.Message})
	}
	bad := 0
	for _, r := range a.Status.Resources {
		if resourceProblem(r) {
			bad++
		}
	}
	diag := l.argoDiag(a)
	if diag != "" {
		fields = append([][2]string{{"Cause", diag}}, fields...)
	}
	label := fmt.Sprintf("Resources (%d)", len(a.Status.Resources))
	if bad > 0 {
		label = fmt.Sprintf("Resources (%d off)", bad)
	}
	return Row{
		Title: a.Metadata.Name,
		Sub:   join(a.Spec.Destination.Namespace, shortRev(s.Sync.Revision), s.Health.Message),
		Diag:  diag,
		Chip:  argoChip(a),
		Right: l.ago(parseTime(s.ReconciledAt)),
		Detail: &Sheet{
			Title:   a.Metadata.Name,
			Chip:    argoChip(a),
			Text:    text,
			Fields:  fields,
			QR:      l.argoURL(a),
			Actions: []Action{{Label: label, Do: "drill", Drill: &Drill{Kind: "resources", ID: a.Metadata.Namespace + "/" + a.Metadata.Name, Title: a.Metadata.Name}}},
		},
	}
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func resourceProblem(r argoResource) bool {
	return r.Status != "" && r.Status != "Synced" || r.Health != nil && r.Health.Status != "" && r.Health.Status != "Healthy"
}

func (l *lab) argoView(ctx context.Context, tab string) (View, error) {
	v := View{Cols: Cols{Heads: [4]string{"Application", "Namespace · revision · message", "State", "Reconciled"}, W: [4]int{30, 44, 13, 13}}}
	apps, err := l.argoApps(ctx)
	if err != nil {
		return v, err
	}
	bad := 0
	for _, a := range apps {
		if a.problem() {
			bad++
		} else if tab == "problems" {
			continue
		}
		v.Rows = append(v.Rows, l.argoRow(a))
	}
	if tab == "problems" {
		// Failed and degraded first, then out of sync.
		sort.SliceStable(v.Rows, func(i, j int) bool { return argoRank(v.Rows[i].Chip) < argoRank(v.Rows[j].Chip) })
	}
	v.Note = fmt.Sprintf("%d of %d need a look", bad, len(apps))
	return v, nil
}

func argoRank(chip string) int {
	switch chip {
	case "sync failed", "degraded", "missing", "compare error", "error":
		return 0
	case "progressing", "suspended", "unknown":
		return 1
	case "outofsync":
		return 2
	}
	return 3
}

// ---- services

func (l *lab) servicesView(ctx context.Context, tab string) (View, error) {
	v := View{Cols: Cols{Heads: [4]string{"Service", "Group · description", "From here", "Networks"}, W: [4]int{24, 50, 13, 13}}}
	list, err := l.services(ctx)
	if err != nil {
		return v, err
	}
	up := 0
	for _, e := range list {
		a := e.App
		if e.Reach.OK {
			up++
			if tab == "unreachable" {
				continue
			}
		}
		desc := a.Properties["Description"]
		nets := a.Properties["Networks"]
		label := e.Reach.Label
		if label == "" {
			label = "unknown"
		}
		v.Rows = append(v.Rows, Row{
			Title: a.Name,
			Sub:   join(a.Group, desc),
			Chip:  label,
			Right: shortNetworks(nets),
			Detail: &Sheet{
				Title: a.Name,
				Chip:  label,
				Text:  desc,
				Fields: [][2]string{
					{"Address", a.URL},
					{"Group", a.Group},
					{"Networks", nets},
					{"From the tablet", e.Reach.Detail},
					{"Checked", l.ago(e.Reach.At)},
				},
				QR:      a.URL,
				Actions: []Action{{Label: "Check again", Do: "recheck", URL: a.URL}},
			},
		})
	}
	v.Note = fmt.Sprintf("%d of %d answer from here", up, len(list))
	return v, nil
}

// shortNetworks turns "local / vpn / public" into "lan+vpn+web".
func shortNetworks(nets string) string {
	r := strings.NewReplacer(" / ", "+", "local", "lan", "public", "web")
	return r.Replace(nets)
}

// ---- setup

func (l *lab) setupView(ctx context.Context) View {
	v := View{Cols: Cols{Heads: [4]string{"Source", "Address · account", "State", ""}, W: [4]int{24, 60, 16, 0}}}
	cfg := l.store.get()
	v.Rows = append(v.Rows, Row{
		Title: "Pair with the phone",
		Sub:   "scan the code, then paste the tokens on the phone",
		Detail: &Sheet{
			Title: "Pair with the phone",
			Text:  "Scan with a phone on the same Wi-Fi as the tablet. Nothing is typed here: tokens are created on the phone, from your own sessions.",
			Fields: [][2]string{
				{"1", "Scan the code with the phone."},
				{"2", "ntfy: create an access token in the account page, paste it. Topics default to the account's subscriptions."},
				{"3", "GoAlert: Admin, API Keys, create a key with the query the page shows, paste the token."},
				{"4", "This list updates by itself once a service is saved."},
				{"Status page", "public, nothing to do"},
				{"ArgoCD, services", "read with the Kube app's kubeconfig"},
			},
			QR: "pair",
		},
	})
	ns := l.ntfy.snapshot()
	nState := "not paired"
	if ns.Configured {
		nState = "paired"
		if ns.Err != "" {
			nState = "error"
		}
	}
	nFields := [][2]string{{"Server", cfg.Ntfy.URL}, {"Account", cfg.Ntfy.User}, {"Topics", strings.Join(cfg.Ntfy.Topics, ", ")}, {"Stream", l.ntfyState(ns)}}
	nActions := []Action{}
	if cfg.Ntfy.Token != "" {
		nActions = append(nActions, Action{Label: "Forget token", Do: "forget", Source: "ntfy", Confirm: true})
	}
	v.Rows = append(v.Rows, Row{
		Title: "ntfy", Sub: join(cfg.Ntfy.URL, cfg.Ntfy.User, strings.Join(cfg.Ntfy.Topics, ", ")), Chip: nState,
		Detail: &Sheet{Title: "ntfy", Chip: nState, Text: ns.Err, Fields: nFields, Actions: nActions},
	})

	gState := "not paired"
	gText := ""
	if cfg.GoAlert.Key != "" {
		gState = "paired"
		if _, err := l.gaOverview(ctx, "open"); err != nil {
			gState, gText = "error", err.Error()
		}
	}
	gActions := []Action{}
	if cfg.GoAlert.Key != "" {
		gActions = append(gActions, Action{Label: "Forget key", Do: "forget", Source: "goalert", Confirm: true})
	}
	v.Rows = append(v.Rows, Row{
		Title: "GoAlert", Sub: cfg.GoAlert.URL, Chip: gState,
		Detail: &Sheet{Title: "GoAlert", Chip: gState, Text: gText, Fields: [][2]string{{"Server", cfg.GoAlert.URL}, {"Key", map[bool]string{true: "stored on the tablet", false: "none"}[cfg.GoAlert.Key != ""]}}, Actions: gActions},
	})

	kState, kText := "public", ""
	if _, err := l.kenerStatus(ctx); err != nil {
		kState, kText = "error", err.Error()
	}
	v.Rows = append(v.Rows, Row{
		Title: "Kener", Sub: join(cfg.Kener.URL, "public status page, no key"), Chip: kState,
		Detail: &Sheet{Title: "Kener", Chip: kState, Text: kText, Fields: [][2]string{{"Server", cfg.Kener.URL}}},
	})

	cState, cText, server := "ok", "", ""
	if k, err := l.kube(); err != nil {
		cState, cText = "error", describe("", err)
		if errors.Is(err, errNoKubeconfig) {
			cState = "missing"
		}
	} else {
		server = k.server
		if _, err := l.argoApps(ctx); err != nil {
			cState, cText = "error", err.Error()
		}
	}
	v.Rows = append(v.Rows, Row{
		Title: "Kubernetes", Sub: join(server, "ArgoCD and Forecastle, read only"), Chip: cState,
		Detail: &Sheet{Title: "Kubernetes", Chip: cState, Text: cText, Fields: [][2]string{
			{"Kubeconfig", cfg.Kube.Path}, {"API server", server},
			{"Forecastle", cfg.Forecastle.Namespace + "/" + cfg.Forecastle.Service}}},
	})
	v.Open = 0
	return v
}

// ---- drills

func (l *lab) drillView(ctx context.Context, d Drill) (View, error) {
	switch d.Kind {
	case "alert-log":
		v := View{Cols: Cols{Heads: [4]string{"Event", "", "", "When"}, W: [4]int{78, 0, 0, 22}}}
		id, _ := strconv.Atoi(d.ID)
		a, err := l.goalert().alert(ctx, id)
		if err != nil {
			return v, err
		}
		if a.RecentEvents != nil {
			for _, e := range a.RecentEvents.Nodes {
				t := parseTime(e.Timestamp)
				v.Rows = append(v.Rows, Row{Title: e.Message, Right: l.stamp(t),
					Detail: &Sheet{Title: e.Message, Fields: [][2]string{{"When", l.stamp(t) + "  (" + l.ago(t) + ")"}}}})
			}
		}
		return v, nil
	case "shifts":
		v := View{Cols: Cols{Heads: [4]string{"Who", "From · to", "", ""}, W: [4]int{30, 70, 0, 0}}}
		o, err := l.gaOverview(ctx, "open")
		if err != nil {
			return v, err
		}
		for _, s := range o.Schedules {
			if s.ID != d.ID {
				continue
			}
			for _, sh := range upcoming(s.Shifts, l.now(), 200) {
				st, en := parseTime(sh.Start), parseTime(sh.End)
				chip := ""
				if !st.After(l.now()) {
					chip = "now"
				}
				v.Rows = append(v.Rows, Row{Title: sh.name(), Sub: l.stamp(st) + "  to  " + l.stamp(en), Chip: chip})
			}
		}
		v.Note = "next 7 days"
		return v, nil
	case "topic":
		v := View{Cols: Cols{Heads: [4]string{"Message", "Text", "Priority", "Age"}, W: [4]int{42, 38, 9, 11}}}
		s := l.ntfy.snapshot()
		for _, m := range s.Messages {
			if m.Topic == d.ID {
				v.Rows = append(v.Rows, l.ntfyRow(m))
			}
		}
		v.Note = l.ntfyState(s)
		return v, nil
	case "resources":
		v := View{Cols: Cols{Heads: [4]string{"Resource", "Kind · namespace · message", "Sync", "Health"}, W: [4]int{32, 46, 11, 11}}}
		apps, err := l.argoApps(ctx)
		if err != nil {
			return v, err
		}
		for _, a := range apps {
			if a.Metadata.Namespace+"/"+a.Metadata.Name != d.ID {
				continue
			}
			res := append([]argoResource(nil), a.Status.Resources...)
			sort.SliceStable(res, func(i, j int) bool { return resourceProblem(res[i]) && !resourceProblem(res[j]) })
			bad := 0
			for _, r := range res {
				health, msg := "", ""
				if r.Health != nil {
					health, msg = r.Health.Status, r.Health.Message
				}
				if resourceProblem(r) {
					bad++
				}
				chip := strings.ToLower(r.Status)
				if chip == "synced" {
					chip = ""
				}
				v.Rows = append(v.Rows, Row{
					Title: r.Name,
					Sub:   join(r.Kind, r.Namespace, msg),
					Chip:  chip,
					Right: strings.ToLower(health),
					Detail: &Sheet{Title: r.Kind + " " + r.Name, Chip: chip, Text: msg, Fields: [][2]string{
						{"Kind", join(r.Group, r.Kind)}, {"Namespace", r.Namespace}, {"Sync", r.Status}, {"Health", health}}},
				})
			}
			v.Note = fmt.Sprintf("%d of %d off", bad, len(res))
		}
		return v, nil
	}
	return View{}, fmt.Errorf("unknown list %q", d.Kind)
}

// more returns the fields fetched when a sheet opens.
func (l *lab) more(ctx context.Context, d Drill) ([][2]string, error) {
	switch d.Kind {
	case "alert":
		id, _ := strconv.Atoi(d.ID)
		a, err := l.goalert().alert(ctx, id)
		if err != nil {
			return nil, err
		}
		var out [][2]string
		for _, m := range a.Meta {
			out = append(out, [2]string{m.Key, m.Value})
		}
		if a.RecentEvents != nil {
			for i, e := range a.RecentEvents.Nodes {
				if i == 4 {
					break
				}
				out = append(out, [2]string{l.stamp(parseTime(e.Timestamp)), e.Message})
			}
		}
		return out, nil
	case "incidents", "maintenances":
		inc, err := l.kener().incident(ctx, d.Kind, d.ID)
		if err != nil {
			return nil, err
		}
		out := [][2]string{{"State", join(inc.State, inc.Status)}}
		if inc.End > 0 {
			out = append(out, [2]string{"Ends", l.stamp(time.Unix(inc.End, 0))})
		}
		for _, m := range inc.Monitors {
			out = append(out, [2]string{"Affects", join(m[0], strings.ToLower(m[1]))})
		}
		for _, c := range inc.Comments {
			when := c[0]
			if t := parseTime(when); !t.IsZero() {
				when = l.stamp(t)
			} else if n, err := strconv.ParseInt(when, 10, 64); err == nil {
				when = l.stamp(time.Unix(n, 0))
			}
			out = append(out, [2]string{when, join(strings.ToLower(c[1]), c[2])})
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown detail %q", d.Kind)
}
