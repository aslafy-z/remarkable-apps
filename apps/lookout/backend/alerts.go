package main

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Integrations behind the API server's service proxy can hang (a vmstorage
// or Loki pod that does not start): each gets this long, then the screen
// says "lent" and goes on without it.
const integrationTimeout = 3 * time.Second

type alert struct {
	Name     string
	State    string
	Severity string
	Since    time.Time
	Summary  string
	Labels   map[string]string
}

// integration is the state of an optional data source.
type integration struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok, lent, absent, erreur
	Note   string `json:"note"`
}

// findService returns the namespace, name and first port of the first
// service whose name starts with prefix.
func findService(s *snapshot, prefix string) (ns, n, port string, ok bool) {
	for _, svc := range s.byKind["service"] {
		if strings.HasPrefix(svc.Name, prefix) {
			for _, p := range objects(svc.Obj, "spec", "ports") {
				return svc.NS, svc.Name, text(p, "port"), true
			}
		}
	}
	return "", "", "", false
}

// readAlerts lists the firing and pending alerts of vmalert.
func readAlerts(ctx context.Context, c *cluster, s *snapshot) ([]alert, integration) {
	st := integration{Name: "vmalert"}
	ns, n, port, ok := findService(s, "vmalert")
	if !ok {
		st.Status, st.Note = "absent", "pas de service vmalert"
		return nil, st
	}
	actx, cancel := context.WithTimeout(ctx, integrationTimeout)
	defer cancel()
	path := "/api/v1/namespaces/" + ns + "/services/http:" + n + ":" + port + "/proxy/api/v1/alerts"
	data, err := c.get(actx, path, nil)
	if err != nil {
		if errors.Is(actx.Err(), context.DeadlineExceeded) {
			st.Status, st.Note = "lent", "vmalert n'a pas répondu en 3 s"
		} else {
			st.Status, st.Note = "erreur", describeError(err)
		}
		return nil, st
	}
	var body struct {
		Data struct {
			Alerts []struct {
				Name        string            `json:"name"`
				State       string            `json:"state"`
				ActiveAt    time.Time         `json:"activeAt"`
				Labels      map[string]string `json:"labels"`
				Annotations map[string]string `json:"annotations"`
			} `json:"alerts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		st.Status, st.Note = "erreur", "réponse de vmalert illisible"
		return nil, st
	}
	st.Status = "ok"
	var out []alert
	for _, x := range body.Data.Alerts {
		summary := x.Annotations["summary"]
		if summary == "" {
			summary = x.Annotations["description"]
		}
		out = append(out, alert{Name: x.Name, State: x.State, Severity: x.Labels["severity"], Since: x.ActiveAt,
			Summary: firstLine(summary), Labels: x.Labels})
	}
	return out, st
}

// counted reports alerts that page-worthy counts include: firing, with a
// severity other than none or info.
func (al alert) counted() bool {
	return al.State == "firing" && al.Severity != "" && al.Severity != "none" && al.Severity != "info"
}

// target is the object an alert is about, when its labels name one.
func (al alert) target(s *snapshot) *entry {
	l := al.Labels
	ns := l["namespace"]
	for _, try := range []struct{ kind, n string }{
		{"pod", l["pod"]}, {"deployment", l["deployment"]}, {"statefulset", l["statefulset"]},
		{"daemonset", l["daemonset"]}, {"job", l["job_name"]}, {"pvc", l["persistentvolumeclaim"]},
	} {
		if try.n == "" {
			continue
		}
		// kube-state-metrics alerts carry the exporter in "pod"; skip it.
		if try.kind == "pod" && strings.HasPrefix(try.n, "kube-state-metrics") {
			continue
		}
		if e := s.find(try.kind, ns, try.n); e != nil {
			return e
		}
	}
	if n := l["node"]; n != "" {
		return s.find("node", "", n)
	}
	if inst := l["instance"]; inst != "" {
		host, _, _ := strings.Cut(inst, ":")
		if e := s.find("node", "", host); e != nil {
			return e
		}
	}
	return nil
}

func (al alert) shape() string {
	if al.Severity == "critical" {
		return shapeFailing
	}
	if al.State == "pending" {
		return shapeWaiting
	}
	return shapeDegraded
}

func (al alert) detail() string {
	parts := []string{}
	if al.State == "pending" {
		parts = append(parts, "en attente")
	} else {
		parts = append(parts, "firing")
	}
	if al.Severity != "" {
		parts = append(parts, al.Severity)
	}
	if v := al.Labels["value"]; v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			parts = append(parts, strconv.FormatFloat(f, 'f', 1, 64))
		}
	}
	if al.Summary != "" {
		parts = append(parts, al.Summary)
	}
	return strings.Join(parts, " · ")
}
