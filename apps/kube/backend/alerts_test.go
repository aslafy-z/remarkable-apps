package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const (
	managerProxy = "/api/v1/namespaces/monitoring/services/http:vmalertmanager-main:9093/proxy"
	rulesProxy   = "/api/v1/namespaces/monitoring/services/http:vmalert-main:8080/proxy"
)

const servicesJSON = `{"items":[
 {"metadata":{"name":"web","namespace":"media"},"spec":{"ports":[{"name":"http","port":80,"protocol":"TCP"}]}},
 {"metadata":{"name":"vmalertmanager-main","namespace":"monitoring"},"spec":{"ports":[{"name":"http","port":9093,"protocol":"TCP"},{"name":"udp-mesh","port":9094,"protocol":"UDP"}]}},
 {"metadata":{"name":"vmalert-main","namespace":"monitoring"},"spec":{"ports":[{"name":"http","port":8080,"protocol":"TCP"}]}}
]}`

const managerAlertsJSON = `[
 {"fingerprint":"a1","startsAt":"2026-12-01T10:00:00Z","status":{"state":"active","silencedBy":[],"inhibitedBy":[]},
  "labels":{"alertname":"KubeJobFailed","severity":"warning","namespace":"media","job_name":"sync-1","job":"kube-state-metrics","service":"ksm","pod":"ksm-abc"},
  "annotations":{"summary":"Job failed","description":"Job media/sync-1 failed.","runbook_url":"https://runbooks/job"}},
 {"fingerprint":"a2","startsAt":"2026-12-02T09:00:00Z","status":{"state":"active","silencedBy":[],"inhibitedBy":[]},
  "labels":{"alertname":"KubePodCrashLooping","severity":"critical","namespace":"media","pod":"web-1","node":"n1","job":"kube-state-metrics","service":"ksm"},
  "annotations":{"summary":"Pod crash looping"}},
 {"fingerprint":"a3","startsAt":"2026-12-02T08:00:00Z","status":{"state":"suppressed","silencedBy":["s1"],"inhibitedBy":[]},
  "labels":{"alertname":"KubeJobFailed","severity":"warning","namespace":"media","job_name":"sync-2"},"annotations":{}},
 {"fingerprint":"a4","startsAt":"2026-11-25T00:00:00Z","status":{"state":"active","silencedBy":[],"inhibitedBy":[]},
  "labels":{"alertname":"Watchdog"},"annotations":{}},
 {"fingerprint":"a5","startsAt":"2026-12-02T07:00:00Z","status":{"state":"suppressed","silencedBy":[],"inhibitedBy":["x"]},
  "labels":{"alertname":"KubeJobFailed","severity":"warning","namespace":"media","job_name":"sync-3"},"annotations":{}}
]`

const silencesJSON = `[
 {"id":"s1","status":{"state":"active"},"matchers":[{"name":"alertname","value":"KubeJobFailed","isRegex":false,"isEqual":true},{"name":"job_name","value":"sync-.*","isRegex":true,"isEqual":true}],
  "startsAt":"2026-12-02T00:00:00Z","endsAt":"2099-01-01T00:00:00Z","createdBy":"zad","comment":"known"},
 {"id":"s0","status":{"state":"expired"},"matchers":[],"startsAt":"2026-11-01T00:00:00Z","endsAt":"2026-11-02T00:00:00Z","createdBy":"zad","comment":"old"}
]`

const ruleAlertsJSON = `{"data":{"alerts":[
 {"id":"7","state":"pending","labels":{"alertname":"CPUThrottlingHigh","severity":"info","namespace":"media","pod":"plex-0","container":"plex"},"annotations":{"summary":"Throttled"},"activeAt":"2026-12-02T10:00:00Z"},
 {"id":"8","state":"firing","labels":{"alertname":"KubePodCrashLooping","severity":"critical"},"annotations":{},"activeAt":"2026-12-02T09:00:00Z"}
]}}`

func alertFixtures() *fakeAPI {
	api := newFakeAPI()
	api.on("GET /api/v1/services", servicesJSON)
	api.on("GET "+managerProxy+"/api/v2/alerts", managerAlertsJSON)
	api.on("GET "+managerProxy+"/api/v2/silences", silencesJSON)
	api.on("GET "+rulesProxy+"/api/v1/alerts", ruleAlertsJSON)
	return api
}

func TestAlertsAreGroupedBySeverityThenName(t *testing.T) {
	api := alertFixtures()
	ta := newTestApp(t, api)
	ev := one[alertsEvent](ta, request{Op: "alerts", Req: 3, Ctx: "test"})

	if ev.Req != 3 || !ev.Last || ev.Seq != 0 || ev.Time == "" {
		t.Errorf("event = %+v", ev)
	}
	var got []string
	for _, al := range ev.Items {
		got = append(got, al.Severity+" "+al.Name+" "+al.State+" "+al.Where)
	}
	want := []string{
		"critical KubePodCrashLooping firing media/web-1",
		"warning KubeJobFailed firing media/sync-1",
		"warning KubeJobFailed silenced media/sync-2",
		"warning KubeJobFailed inhibited media/sync-3",
		"info CPUThrottlingHigh pending media/plex-0",
		"none Watchdog firing ",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("alerts =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if s := *ev.Summary; s != (alertSummary{Firing: 2, Critical: 1, Pending: 1, Silenced: 2}) {
		t.Errorf("summary = %+v", s)
	}
	if ev.Note != "" || !strings.Contains(ev.Source, "monitoring/vmalertmanager-main") || !strings.Contains(ev.Source, "monitoring/vmalert-main") {
		t.Errorf("note = %q, source = %q", ev.Note, ev.Source)
	}
}

func TestAlertCarriesAnnotationsLabelsAndTargets(t *testing.T) {
	ta := newTestApp(t, alertFixtures())
	ev := one[alertsEvent](ta, request{Op: "alerts", Ctx: "test"})

	job := ev.Items[1]
	if job.Summary != "Job failed" || job.Description != "Job media/sync-1 failed." || job.Runbook != "https://runbooks/job" {
		t.Errorf("annotations = %+v", job)
	}
	if job.Since != "2026-12-01 10:00 UTC" || job.Age == "" {
		t.Errorf("since = %q, age = %q", job.Since, job.Age)
	}
	if job.Labels[0] != "job=kube-state-metrics" || contains(job.Labels, "alertname=KubeJobFailed") {
		t.Errorf("labels = %v", job.Labels)
	}
	// The pod label names kube-state-metrics itself, not the failed job.
	var targets []string
	for _, tg := range job.Targets {
		targets = append(targets, fmt.Sprintf("%s %s/%s", tg.Kind.Resource, tg.NS, tg.Name))
	}
	if want := []string{"jobs media/sync-1", "namespaces /media"}; !reflect.DeepEqual(targets, want) {
		t.Errorf("targets = %v, want %v", targets, want)
	}

	crash := ev.Items[0]
	targets = nil
	for _, tg := range crash.Targets {
		targets = append(targets, tg.Label)
	}
	if want := []string{"Pod web-1", "Node n1", "Namespace media"}; !reflect.DeepEqual(targets, want) {
		t.Errorf("targets = %v, want %v", targets, want)
	}
	if !crash.Targets[1].Kind.valid() || crash.Targets[1].Kind.Namespaced || crash.Targets[1].NS != "" {
		t.Errorf("node target = %+v", crash.Targets[1])
	}

	if s := ev.Items[2]; !reflect.DeepEqual(s.SilencedBy, []string{"s1"}) {
		t.Errorf("silenced by = %v", s.SilencedBy)
	}
}

func TestGroupsWithOnlyMutedAlertsComeLast(t *testing.T) {
	alerts := []alertView{
		{Name: "CephPGImbalance", Severity: "warning", State: "inhibited"},
		{Name: "KubeJobFailed", Severity: "warning", State: "firing"},
		{Name: "AAA", Severity: "warning", State: "silenced"},
		{Name: "Zed", Severity: "warning", State: "pending"},
	}
	sortAlerts(alerts)
	var got []string
	for _, al := range alerts {
		got = append(got, al.Name)
	}
	if want := []string{"KubeJobFailed", "Zed", "AAA", "CephPGImbalance"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestSilencesAreListedWithoutTheExpiredOnes(t *testing.T) {
	ta := newTestApp(t, alertFixtures())
	ev := one[alertsEvent](ta, request{Op: "alerts", Ctx: "test"})
	if len(ev.Silences) != 1 {
		t.Fatalf("silences = %+v", ev.Silences)
	}
	s := ev.Silences[0]
	if s.ID != "s1" || s.State != "active" || s.CreatedBy != "zad" || s.Comment != "known" || s.Ends != "2099-01-01 00:00 UTC" {
		t.Errorf("silence = %+v", s)
	}
	if want := []string{"alertname=KubeJobFailed", "job_name=~sync-.*"}; !reflect.DeepEqual(s.Matchers, want) {
		t.Errorf("matchers = %v", s.Matchers)
	}
}

func TestAlertsOnlyReadFromTheCluster(t *testing.T) {
	api := alertFixtures()
	ta := newTestApp(t, api)
	one[alertsEvent](ta, request{Op: "alerts", Ctx: "test"})
	one[alertsEvent](ta, request{Op: "alerts", Ctx: "test"})
	for _, c := range api.allCalls() {
		if c.Method != "GET" {
			t.Errorf("call %s %s", c.Method, c.Path)
		}
	}
	if n := len(api.callsTo("GET /api/v1/services")); n != 1 {
		t.Errorf("services listed %d times, want 1: the sources are kept", n)
	}
}

func TestAlertsWithoutVmalertSayPendingAreMissing(t *testing.T) {
	api := alertFixtures()
	api.on("GET /api/v1/services", `{"items":[{"metadata":{"name":"alertmanager-operated","namespace":"mon"},"spec":{"ports":[{"name":"web","port":9093}]}},
	 {"metadata":{"name":"alertmanager-main","namespace":"mon"},"spec":{"ports":[{"name":"web","port":9093}]}}]}`)
	main := "/api/v1/namespaces/mon/services/http:alertmanager-main:9093/proxy"
	api.on("GET "+main+"/api/v2/alerts", managerAlertsJSON)
	api.on("GET "+main+"/api/v2/silences", silencesJSON)
	ta := newTestApp(t, api)
	ev := one[alertsEvent](ta, request{Op: "alerts", Ctx: "test"})
	if len(ev.Items) != 5 || !strings.Contains(ev.Note, "pending") {
		t.Errorf("items = %d, note = %q", len(ev.Items), ev.Note)
	}
}

func TestAlertsWithoutAlertmanagerAreAnError(t *testing.T) {
	api := newFakeAPI()
	api.on("GET /api/v1/services", `{"items":[]}`)
	ta := newTestApp(t, api)
	ev := one[errorEvent](ta, request{Op: "alerts", Req: 4, Ctx: "test"})
	if ev.Req != 4 || !strings.Contains(ev.Message, "Alertmanager") {
		t.Errorf("error = %+v", ev)
	}
}

func TestManyAlertsAreSentInSlices(t *testing.T) {
	var b strings.Builder
	b.WriteString("[")
	long := strings.Repeat("x", 3000)
	for i := range 200 {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"fingerprint":"f%d","startsAt":"2026-12-02T00:00:00Z","status":{"state":"active"},"labels":{"alertname":"A%03d","severity":"warning"},"annotations":{"description":%q}}`, i, i, long)
	}
	b.WriteString("]")
	api := alertFixtures()
	api.on("GET "+managerProxy+"/api/v2/alerts", b.String())
	ta := newTestApp(t, api)
	events := ta.do(request{Op: "alerts", Ctx: "test"})
	if len(events) < 2 {
		t.Fatalf("got %d events, want several slices", len(events))
	}
	total := 0
	for i, e := range events {
		ev := e.(alertsEvent)
		data, _ := encodeEvent(ev)
		if len(data) > maxRecordLength {
			t.Errorf("slice %d is %d bytes", i, len(data))
		}
		if ev.Seq != i || ev.Last != (i == len(events)-1) || (ev.Summary != nil) != ev.Last {
			t.Errorf("slice %d: seq %d last %v", i, ev.Seq, ev.Last)
		}
		total += len(ev.Items)
	}
	if total != 201 {
		t.Errorf("got %d alerts, want 201", total)
	}
}

func TestPulseCountsTheAlerts(t *testing.T) {
	api := alertFixtures()
	api.on("GET /api/v1/nodes", tableJSON([]tableColumn{{"Name", 0, "name"}}, []tableRow{{"", "n1", []any{"n1"}}}))
	ta := newTestApp(t, api)
	ev := one[pulseEvent](ta, request{Op: "pulse", Ctx: "test"})
	if ev.Alerts == nil || *ev.Alerts != (alertSummary{Firing: 2, Critical: 1, Pending: 1, Silenced: 2}) {
		t.Errorf("alerts = %+v", ev.Alerts)
	}
}

func TestPulseWithoutAlertmanagerStillAnswers(t *testing.T) {
	api := alertFixtures()
	api.on("GET /api/v1/services", `{"items":[]}`)
	api.on("GET /api/v1/nodes", tableJSON([]tableColumn{{"Name", 0, "name"}}, []tableRow{{"", "n1", []any{"n1"}}}))
	ta := newTestApp(t, api)
	ev := one[pulseEvent](ta, request{Op: "pulse", Ctx: "test"})
	if ev.Alerts == nil || ev.Alerts.Error != "no Alertmanager" {
		t.Errorf("alerts = %+v", ev.Alerts)
	}
}
