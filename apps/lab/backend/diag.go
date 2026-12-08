package main

// Diagnostic lines: one short sentence, in French, on why a row needs a
// look, computed from the data the companion already reads (and its disk
// cache when offline). No AI. Each rule tries one cause; the first that
// matches wins, and a row no rule explains shows its raw status.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ---- ArgoCD

// argoRes and argoState are the parts of an ArgoCD Application the rule
// reads. The Kube app has the same rule (remarkable-kube/backend/diag.go).
type argoRes struct {
	Kind, Namespace, Name, Status, Health, Message string
}

type argoState struct {
	Sync, Health, HealthMsg string
	OpPhase, OpMessage      string
	OpAt                    time.Time
	Conds                   [][2]string
	Resources               []argoRes
}

func joinColon(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " : " + b
}

func qualifiedName(ns, name string) string {
	if ns == "" {
		return name
	}
	return ns + "/" + name
}

var argoResourceRef = regexp.MustCompile(`(?:[a-z0-9.-]+/)?([A-Z][A-Za-z]+):([^,\s]+)`)

// tidyArgo shortens an ArgoCD message: the innermost gRPC description,
// and "Caused by apps/Deployment:ns/name" as "Deployment ns/name".
func tidyArgo(msg string) string {
	msg = firstLine(msg)
	if i := strings.LastIndex(msg, "desc = "); i >= 0 {
		msg = msg[i+len("desc = "):]
	}
	msg = strings.TrimPrefix(msg, "Caused by ")
	return argoResourceRef.ReplaceAllString(msg, "$1 $2")
}

// argoLine explains an ArgoCD Application that needs a look: a failed
// sync, an error condition, the failing resource of a degraded app, or the
// count and kinds of the drifted resources of an app out of sync.
func argoLine(s argoState, clock func(time.Time) string) string {
	if s.OpPhase == "Failed" || s.OpPhase == "Error" {
		line := "Sync échoué"
		if !s.OpAt.IsZero() {
			line += " à " + clock(s.OpAt)
		}
		return joinColon(line, tidyArgo(s.OpMessage))
	}
	for _, c := range s.Conds {
		if strings.HasSuffix(c[0], "Error") {
			return joinColon(c[0], tidyArgo(c[1]))
		}
	}
	if s.Health != "" && s.Health != "Healthy" {
		for _, r := range s.Resources {
			if r.Health != "" && r.Health != "Healthy" && r.Health == s.Health {
				return joinColon(s.Health+" : "+r.Kind+" "+qualifiedName(r.Namespace, r.Name), firstLine(r.Message))
			}
		}
		for _, r := range s.Resources {
			if r.Health != "" && r.Health != "Healthy" {
				return joinColon(s.Health+" : "+r.Kind+" "+qualifiedName(r.Namespace, r.Name)+" "+r.Health, firstLine(r.Message))
			}
		}
		if s.Health != "Progressing" || s.HealthMsg != "" {
			return joinColon(s.Health, tidyArgo(s.HealthMsg))
		}
	}
	if s.Sync != "" && s.Sync != "Synced" {
		kinds := map[string]int{}
		n := 0
		for _, r := range s.Resources {
			if r.Status != "" && r.Status != "Synced" {
				kinds[r.Kind]++
				n++
			}
		}
		if n == 0 {
			return s.Sync
		}
		var names []string
		for k := range kinds {
			names = append(names, k)
		}
		sort.Slice(names, func(i, j int) bool {
			if kinds[names[i]] != kinds[names[j]] {
				return kinds[names[i]] > kinds[names[j]]
			}
			return names[i] < names[j]
		})
		var parts []string
		for _, k := range names {
			parts = append(parts, fmt.Sprintf("%d %s", kinds[k], k))
		}
		noun := "ressources"
		if n == 1 {
			noun = "ressource"
		}
		return fmt.Sprintf("%s : %d %s (%s)", s.Sync, n, noun, strings.Join(parts, ", "))
	}
	if s.Health != "" && s.Health != "Healthy" {
		return s.Health
	}
	return ""
}

func (l *lab) argoDiag(a argoApp) string {
	if !a.problem() {
		return ""
	}
	s := argoState{
		Sync:      a.Status.Sync.Status,
		Health:    a.Status.Health.Status,
		HealthMsg: a.Status.Health.Message,
	}
	if op := a.Status.OperationState; op != nil {
		s.OpPhase, s.OpMessage, s.OpAt = op.Phase, op.Message, parseTime(op.FinishedAt)
	}
	for _, c := range a.Status.Conditions {
		s.Conds = append(s.Conds, [2]string{c.Type, c.Message})
	}
	for _, r := range a.Status.Resources {
		res := argoRes{Kind: r.Kind, Namespace: r.Namespace, Name: r.Name, Status: r.Status}
		if r.Health != nil {
			res.Health, res.Message = r.Health.Status, r.Health.Message
		}
		s.Resources = append(s.Resources, res)
	}
	line := argoLine(s, func(t time.Time) string { return frenchDate(t.In(l.loc), l.now()) })
	if line == "" {
		line = argoChip(a)
	}
	return redact(line, briefLineRunes)
}

// ---- GoAlert

// duration writes a length of time as "2 h 10 min", "3 j 4 h", "12 min".
func duration(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return "1 min"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		h := int(d.Hours())
		if m := int(d.Minutes()) - 60*h; m > 0 && h < 10 {
			return fmt.Sprintf("%d h %d min", h, m)
		}
		return fmt.Sprintf("%d h", h)
	}
	days := int(d.Hours() / 24)
	return fmt.Sprintf("%d j %d h", days, int(d.Hours())-24*days)
}

// alertDiag says how long an alert has been open and how far it escalated.
func (l *lab) alertDiag(a gaAlert) string {
	if a.Status == "StatusClosed" {
		return ""
	}
	created := parseTime(a.CreatedAt)
	line := "Non acquittée"
	if a.Status == "StatusAcknowledged" {
		line = "Acquittée"
	}
	if !created.IsZero() {
		line += ", ouverte depuis " + duration(l.now().Sub(created))
	}
	if st := a.State; st != nil {
		if st.StepNumber >= 0 {
			line += fmt.Sprintf(", étape %d d'escalade", st.StepNumber+1)
		}
		if st.RepeatCount > 0 {
			line += fmt.Sprintf(" (%de passage)", st.RepeatCount+1)
		}
		if last := parseTime(st.LastEscalation); !last.IsZero() {
			line += ", dernière escalade " + frenchDate(last.In(l.loc), l.now())
		}
	}
	return redact(line, briefLineRunes)
}

// ---- Kener

// kenerDiag says since when a monitor is down or degraded, from its bars
// (minutes up, down and degraded per 24 h window; the last one ends now).
func (l *lab) kenerDiag(m kenerMonitor) string {
	status := strings.ToUpper(m.Status)
	if status == "UP" || status == "" {
		return ""
	}
	word := map[string]string{"DOWN": "En panne", "DEGRADED": "Dégradé", "MAINTENANCE": "En maintenance"}[status]
	if word == "" {
		return redact(kenerChip(m.Status), briefLineRunes)
	}
	if status == "MAINTENANCE" {
		return word
	}
	days := m.Days
	bad := 0
	for i := len(days) - 1; i >= 0; i-- {
		d := days[i]
		if d.Up > 0 || d.Down+d.Degraded == 0 {
			break
		}
		bad++
	}
	switch {
	case bad == len(days) && bad > 1:
		return fmt.Sprintf("%s depuis plus de %d jours, aucune minute en service", word, bad)
	case bad > 1:
		start := time.Unix(days[len(days)-bad].TS, 0)
		return fmt.Sprintf("%s depuis le %s, aucune minute en service", word, frenchDay(start.In(l.loc)))
	case len(days) > 0:
		today := days[len(days)-1]
		var parts []string
		if today.Down > 0 {
			parts = append(parts, minutes(today.Down)+" en panne")
		}
		if today.Degraded > 0 {
			parts = append(parts, minutes(today.Degraded)+" dégradé")
		}
		if len(parts) > 0 {
			return word + ", sur les dernières 24 h " + strings.Join(parts, " et ")
		}
	}
	return word
}

func minutes(n int) string {
	if n >= 120 {
		return fmt.Sprintf("%d h", n/60)
	}
	return fmt.Sprintf("%d min", n)
}

func frenchDay(t time.Time) string {
	return fmt.Sprintf("%d %s", t.Day(), frenchMonths[t.Month()-1])
}
