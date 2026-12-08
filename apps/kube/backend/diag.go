package main

// Diagnostic lines: one short sentence, in French, on why an unhealthy
// object is unhealthy, computed from the object, the warning events about
// it and, for a container that crashed, the last line of its log. No AI.
// Each rule tries one cause; the first that matches wins, and an object no
// rule explains shows its raw reason.

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// diagInput is what the rules read.
type diagInput struct {
	resource string
	obj      object
	// events are the warning events about the object, newest first.
	events []object
	// logLine is the last line logged by the container that failed, when
	// it was read.
	logLine string
	// status is the Status column kubectl prints, the fallback.
	status string
	now    time.Time
	loc    *time.Location
}

type diagRule struct {
	name string
	fn   func(in diagInput) (string, bool)
}

// diagRules lists the rules per resource, in the order they are tried.
var diagRules = map[string][]diagRule{
	"pods": {
		{"terminating", podTerminating},
		{"evicted", podEvicted},
		{"unschedulable", podUnschedulable},
		{"container", podContainer},
		{"volume", podVolume},
		{"not-ready", podNotReady},
	},
	"nodes": {
		{"not-ready", nodeNotReady},
		{"pressure", nodePressure},
		{"cordoned", nodeCordoned},
	},
	"persistentvolumeclaims": {
		{"unbound", pvcUnbound},
	},
	"deployments":  {{"workload", workloadDiag}},
	"statefulsets": {{"workload", workloadDiag}},
	"daemonsets":   {{"workload", workloadDiag}},
	"replicasets":  {{"workload", workloadDiag}},
	"jobs":         {{"job", jobDiag}},
	"applications": {{"argocd", argoObjectDiag}},
}

// diagKinds are the resources lists fetch whole objects for.
func diagKind(k kindRef) bool {
	if k.Resource == "applications" {
		return k.Group == "argoproj.io"
	}
	_, ok := diagRules[k.Resource]
	return ok && (k.Group == "" || k.Group == "apps" || k.Group == "batch")
}

// diagnose returns the diagnostic line of an unhealthy object: the first
// rule that explains it, else its raw reason.
func diagnose(in diagInput) string {
	if line, ok := diagnoseRules(in); ok {
		return line
	}
	return redact(fallbackDiag(in), briefLineRunes)
}

// diagnoseRules returns the line of the first rule that explains the
// object; ok is false when none does.
func diagnoseRules(in diagInput) (string, bool) {
	if in.loc == nil {
		in.loc = time.Local
	}
	for _, r := range diagRules[in.resource] {
		if line, ok := r.fn(in); ok && line != "" {
			return redact(line, briefLineRunes), true
		}
	}
	return "", false
}

func fallbackDiag(in diagInput) string {
	reason, message := text(in.obj, "status", "reason"), text(in.obj, "status", "message")
	if reason == "" {
		reason = in.status
	}
	if reason == "" && len(in.events) > 0 {
		reason, message = text(in.events[0], "reason"), text(in.events[0], "message")
	}
	return joinColon(reason, firstLine(message))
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

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// ago writes how long ago t was: "12 min", "3 h", "2 j".
func ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 2*time.Minute:
		return "1 min"
	case d < 2*time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d j", int(d.Hours()/24))
}

func parseStamp(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func clockOf(t time.Time, in diagInput) string {
	return frenchDate(t.In(in.loc), in.now)
}

// eventWith returns the newest event whose reason is one of reasons.
func eventWith(in diagInput, reasons ...string) (object, bool) {
	for _, e := range in.events {
		if contains(reasons, text(e, "reason")) {
			return e, true
		}
	}
	return nil, false
}

// times writes an event count as " (14124×)" when it repeats.
func times(e object) string {
	if n := eventCount(e); n > 1 {
		return fmt.Sprintf(" (%d×)", n)
	}
	return ""
}

// ---- pods

func podTerminating(in diagInput) (string, bool) {
	at := parseStamp(text(in.obj, "metadata", "deletionTimestamp"))
	if at.IsZero() || in.now.Sub(at) < 2*time.Minute {
		return "", false
	}
	line := "Suppression bloquée depuis " + ago(at, in.now)
	var fins []string
	for _, f := range asList(field(in.obj, "metadata", "finalizers")) {
		if s, ok := f.(string); ok {
			fins = append(fins, s)
		}
	}
	if len(fins) > 0 {
		line += ", finalizers : " + strings.Join(fins, ", ")
	} else if node := text(in.obj, "spec", "nodeName"); node != "" {
		line += ", le nœud " + node + " ne confirme pas l'arrêt"
	}
	return line, true
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func podEvicted(in diagInput) (string, bool) {
	if text(in.obj, "status", "reason") != "Evicted" {
		return "", false
	}
	msg := text(in.obj, "status", "message")
	line := "Évincé"
	if node := text(in.obj, "spec", "nodeName"); node != "" {
		line += " de " + node
	}
	switch {
	case strings.Contains(msg, "low on resource: memory"):
		line += " : mémoire basse sur le nœud"
	case strings.Contains(msg, "low on resource: ephemeral-storage"):
		line += " : disque éphémère plein sur le nœud"
	case strings.Contains(msg, "low on resource"):
		line += " : ressource basse sur le nœud"
	case msg != "":
		line += " : " + firstLine(msg)
	}
	return line, true
}

var (
	schedulingTotal = regexp.MustCompile(`^(\d+/\d+) nodes are available`)
	schedulingPart  = regexp.MustCompile(`(\d+) (.+)`)
	taintName       = regexp.MustCompile(`taint \{([^:}]+)`)
)

// schedulingWords translates the fragments of a FailedScheduling message.
var schedulingWords = []struct{ match, say string }{
	{"untolerated taint", "taint non tolérée"},
	{"node affinity/selector", "affinité ou sélecteur de nœud"},
	{"Insufficient cpu", "CPU insuffisant"},
	{"Insufficient memory", "mémoire insuffisante"},
	{"Insufficient ephemeral-storage", "disque éphémère insuffisant"},
	{"Insufficient ", "ressource insuffisante"},
	{"volume node affinity conflict", "conflit d'affinité de volume"},
	{"were unschedulable", "cordonné"},
	{"free ports", "ports occupés"},
	{"Too many pods", "trop de pods"},
	{"pod anti-affinity", "anti-affinité"},
	{"pod affinity", "affinité de pod"},
	{"topology spread", "contrainte de répartition"},
	{"unbound immediate PersistentVolumeClaims", "PVC non lié"},
	{"not ready", "nœud pas prêt"},
	{"unreachable", "nœud injoignable"},
}

// summariseScheduling turns "0/6 nodes are available: 1 node(s) had
// untolerated taint {node.kubernetes.io/unreachable: }, 5 node(s) didn't
// match Pod's node affinity/selector. preemption: ..." into "0/6 nœuds :
// 1 taint non tolérée (node.kubernetes.io/unreachable), 5 affinité ou
// sélecteur de nœud".
func summariseScheduling(msg string) string {
	if strings.Contains(msg, "unbound immediate PersistentVolumeClaims") {
		return "PVC non lié"
	}
	m := schedulingTotal.FindStringSubmatch(msg)
	if m == nil {
		return firstLine(msg)
	}
	body := msg[len(m[0]):]
	body = strings.TrimPrefix(body, ":")
	if i := strings.Index(body, ". "); i >= 0 {
		body = body[:i]
	}
	body = strings.TrimSuffix(strings.TrimSpace(body), ".")
	var parts []string
	for _, frag := range splitFragments(body) {
		pm := schedulingPart.FindStringSubmatch(strings.TrimSpace(frag))
		if pm == nil {
			continue
		}
		say := ""
		for _, w := range schedulingWords {
			if strings.Contains(pm[2], w.match) {
				say = w.say
				break
			}
		}
		if say == "" {
			say = strings.TrimPrefix(pm[2], "node(s) ")
		}
		if t := taintName.FindStringSubmatch(pm[2]); t != nil {
			say += " (" + t[1] + ")"
		}
		parts = append(parts, pm[1]+" "+say)
	}
	out := m[1] + " nœuds"
	if len(parts) > 0 {
		out += " : " + strings.Join(parts, ", ")
	}
	return out
}

// splitFragments splits on the commas outside braces.
func splitFragments(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range s {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

func podUnschedulable(in diagInput) (string, bool) {
	for _, c := range objects(in.obj, "status", "conditions") {
		if text(c, "type") == "PodScheduled" && text(c, "status") == "False" {
			msg := text(c, "message")
			if e, ok := eventWith(in, "FailedScheduling"); ok && msg == "" {
				msg = text(e, "message")
			}
			line := "Pending"
			if since := parseStamp(text(c, "lastTransitionTime")); !since.IsZero() {
				line += " depuis " + ago(since, in.now)
			}
			if msg != "" {
				line += " : " + summariseScheduling(msg)
			}
			return line, true
		}
	}
	return "", false
}

type containerStatus struct {
	init   bool
	name   string
	status object
}

// failingContainers lists the init containers, then the containers, that
// are not running and ready.
func failingContainers(pod object) []containerStatus {
	var out []containerStatus
	for _, group := range []struct {
		init bool
		path string
	}{{true, "initContainerStatuses"}, {false, "containerStatuses"}} {
		for _, cs := range objects(pod, "status", group.path) {
			out = append(out, containerStatus{init: group.init, name: text(cs, "name"), status: cs})
		}
	}
	return out
}

func memoryLimit(pod object, name string) string {
	for _, path := range []string{"containers", "initContainers"} {
		for _, c := range objects(pod, "spec", path) {
			if text(c, "name") == name {
				if l := text(c, "resources", "limits", "memory"); l != "" {
					return "limite " + l
				}
				return "sans limite mémoire"
			}
		}
	}
	return ""
}

// imagePullCause classifies the message of a failed pull.
func imagePullCause(msg string) string {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "manifest unknown"), strings.Contains(m, "not found"), strings.Contains(m, "no such manifest"):
		return "tag absent"
	case strings.Contains(m, "unauthorized"), strings.Contains(m, "denied"), strings.Contains(m, "authentication required"), strings.Contains(m, "403"):
		return "accès refusé par le registre"
	case strings.Contains(m, "toomanyrequests"), strings.Contains(m, "rate limit"):
		return "limite de débit du registre"
	case strings.Contains(m, "no such host"), strings.Contains(m, "i/o timeout"), strings.Contains(m, "connection refused"), strings.Contains(m, "dial tcp"):
		return "registre injoignable"
	case strings.Contains(m, "invalid reference format"):
		return "nom d'image invalide"
	}
	return ""
}

func podContainer(in diagInput) (string, bool) {
	for _, c := range failingContainers(in.obj) {
		st := c.status
		prefix := ""
		if c.init {
			prefix = "Init " + c.name + " : "
		}
		waiting := text(st, "state", "waiting", "reason")
		waitMsg := text(st, "state", "waiting", "message")
		last := field(st, "lastState", "terminated")
		lastReason := text(st, "lastState", "terminated", "reason")
		restarts := text(st, "restartCount")
		term := text(st, "state", "terminated", "reason")
		exit := text(st, "state", "terminated", "exitCode")

		if lastReason == "OOMKilled" || term == "OOMKilled" {
			line := prefix + "OOMKilled"
			if n, _ := strconv.Atoi(restarts); n > 0 {
				line += fmt.Sprintf(" %d×", n)
			}
			when := parseStamp(text(st, "lastState", "terminated", "finishedAt"))
			if term == "OOMKilled" {
				when = parseStamp(text(st, "state", "terminated", "finishedAt"))
			}
			if !when.IsZero() {
				line += ", dernier à " + clockOf(when, in)
			}
			if limit := memoryLimit(in.obj, c.name); limit != "" {
				line += ", " + limit
			}
			return line, true
		}
		switch waiting {
		case "CrashLoopBackOff":
			line := prefix + "CrashLoopBackOff"
			if last != nil {
				line += ", exit " + text(st, "lastState", "terminated", "exitCode")
				if lastReason != "" && lastReason != "Error" {
					line += " (" + lastReason + ")"
				}
			}
			if restarts != "" && restarts != "0" {
				line += ", " + restarts + " redémarrages"
			}
			if in.logLine != "" {
				line += ", dernière ligne de log : " + in.logLine
			}
			return line, true
		case "ImagePullBackOff", "ErrImagePull", "InvalidImageName", "ErrImageNeverPull":
			msg := waitMsg
			if e, ok := eventWith(in, "Failed"); ok && strings.Contains(text(e, "message"), "pull") {
				msg = text(e, "message")
			}
			line := prefix + waiting
			if cause := imagePullCause(msg); cause != "" {
				line += " : " + cause
			} else if msg != "" && !strings.HasPrefix(msg, "Back-off pulling") {
				line += " : " + firstLine(msg)
			}
			if image := text(st, "image"); image != "" {
				line += " (" + image + ")"
			}
			return line, true
		case "CreateContainerConfigError", "CreateContainerError", "RunContainerError":
			return prefix + waiting + " : " + translateMissing(firstLine(waitMsg)), true
		case "", "ContainerCreating", "PodInitializing":
		default:
			return prefix + joinColon(waiting, firstLine(waitMsg)), true
		}
		if term != "" && exit != "0" && exit != "" {
			line := prefix + "Terminé en erreur, exit " + exit
			if term != "Error" {
				line += " (" + term + ")"
			}
			if at := parseStamp(text(st, "state", "terminated", "finishedAt")); !at.IsZero() {
				line += " à " + clockOf(at, in)
			}
			if in.logLine != "" {
				line += ", dernière ligne de log : " + in.logLine
			}
			return line, true
		}
	}
	return "", false
}

var missingRef = regexp.MustCompile(`(secret|configmap) "([^"]+)" not found`)

func translateMissing(msg string) string {
	if m := missingRef.FindStringSubmatch(msg); m != nil {
		return m[1] + " " + m[2] + " absent"
	}
	return msg
}

var (
	attachShort = regexp.MustCompile(`desc = (.+)$`)
	volumeName  = regexp.MustCompile(`volume "([^"]+)"`)
)

func podVolume(in diagInput) (string, bool) {
	e, ok := eventWith(in, "FailedAttachVolume", "FailedMount", "FailedMapVolume")
	if !ok {
		return "", false
	}
	msg := text(e, "message")
	what := "Volume non monté"
	if text(e, "reason") == "FailedAttachVolume" {
		what = "Volume non attaché"
	}
	if v := volumeName.FindStringSubmatch(msg); v != nil {
		what += " (" + v[1] + ")"
	}
	cause := ""
	switch {
	case missingRef.MatchString(msg):
		cause = translateMissing(missingRef.FindString(msg))
	case attachShort.MatchString(msg):
		cause = strings.TrimSpace(attachShort.FindStringSubmatch(msg)[1])
	default:
		if i := strings.LastIndex(msg, ": "); i >= 0 {
			cause = msg[i+2:]
		} else {
			cause = msg
		}
	}
	return what + " : " + firstLine(cause) + times(e), true
}

var (
	probeFailed = regexp.MustCompile(`^(Readiness|Liveness|Startup) probe failed: (.*)$`)
	probeStatus = regexp.MustCompile(`statuscode: (\d+)`)
)

func podNotReady(in diagInput) (string, bool) {
	ready := false
	for _, c := range objects(in.obj, "status", "conditions") {
		if text(c, "type") == "Ready" {
			ready = text(c, "status") == "True"
		}
	}
	if ready || text(in.obj, "status", "phase") == "Succeeded" {
		return "", false
	}
	e, ok := eventWith(in, "Unhealthy")
	if !ok {
		return "", false
	}
	msg := firstLine(text(e, "message"))
	if m := probeFailed.FindStringSubmatch(msg); m != nil {
		probe := strings.ToLower(m[1])
		detail := m[2]
		switch c := probeStatus.FindStringSubmatch(detail); {
		case c != nil:
			detail = "HTTP " + c[1]
		case strings.Contains(detail, "deadline exceeded"), strings.Contains(detail, "Timeout exceeded"), strings.Contains(detail, "i/o timeout"):
			detail = "délai dépassé"
		case strings.Contains(detail, "connection refused"):
			detail = "connexion refusée"
		case strings.HasPrefix(detail, "Get ") || strings.HasPrefix(detail, "HTTP "):
			detail = firstLine(detail)
		default:
			// An exec probe prints what its command printed: not shown.
			detail = "commande en échec"
		}
		return "Pas prêt : sonde " + probe + " en échec, " + detail + times(e), true
	}
	return "Pas prêt : " + msg + times(e), true
}

// ---- nodes

var nodeMessages = map[string]string{
	"Kubelet stopped posting node status.": "le kubelet ne donne plus de nouvelles",
	"Kubelet never posted node status.":    "le kubelet n'a jamais répondu",
}

func nodeNotReady(in diagInput) (string, bool) {
	for _, c := range objects(in.obj, "status", "conditions") {
		if text(c, "type") != "Ready" || text(c, "status") == "True" {
			continue
		}
		line := "NotReady"
		if text(c, "status") == "Unknown" {
			line = "NotReady (injoignable)"
		}
		if since := parseStamp(text(c, "lastTransitionTime")); !since.IsZero() {
			line += " depuis " + ago(since, in.now)
		}
		msg := text(c, "message")
		if say, ok := nodeMessages[msg]; ok {
			msg = say
		}
		if msg != "" {
			line += ", " + firstLine(msg)
		}
		return line, true
	}
	return "", false
}

func nodePressure(in diagInput) (string, bool) {
	var parts []string
	for _, c := range objects(in.obj, "status", "conditions") {
		typ := text(c, "type")
		if !strings.HasSuffix(typ, "Pressure") || text(c, "status") != "True" {
			continue
		}
		part := typ
		if since := parseStamp(text(c, "lastTransitionTime")); !since.IsZero() {
			part += " depuis " + ago(since, in.now)
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, ", "), true
}

func nodeCordoned(in diagInput) (string, bool) {
	if text(in.obj, "spec", "unschedulable") != "true" {
		return "", false
	}
	return "Cordonné (SchedulingDisabled)", true
}

// ---- volumes

func pvcUnbound(in diagInput) (string, bool) {
	phase := text(in.obj, "status", "phase")
	switch phase {
	case "Lost":
		return "PVC perdu : le volume " + text(in.obj, "spec", "volumeName") + " n'existe plus", true
	case "Pending":
	default:
		return "", false
	}
	line := "PVC non lié"
	if sc := text(in.obj, "spec", "storageClassName"); sc != "" {
		line += " (classe " + sc + ")"
	}
	if e, ok := eventWith(in, "ProvisioningFailed", "FailedBinding"); ok {
		msg := firstLine(text(e, "message"))
		if m := attachShort.FindStringSubmatch(msg); m != nil {
			msg = strings.TrimSpace(m[1])
		}
		return line + " : " + msg + times(e), true
	}
	if _, ok := eventWith(in, "WaitForFirstConsumer"); ok {
		return line + " : attend qu'un pod l'utilise", true
	}
	return line, true
}

// ---- workloads

func workloadDiag(in diagInput) (string, bool) {
	ready, want := 0, 0
	switch in.resource {
	case "daemonsets":
		ready, _ = strconv.Atoi(text(in.obj, "status", "numberReady"))
		want, _ = strconv.Atoi(text(in.obj, "status", "desiredNumberScheduled"))
	default:
		ready, _ = strconv.Atoi(text(in.obj, "status", "readyReplicas"))
		want, _ = strconv.Atoi(text(in.obj, "spec", "replicas"))
		if text(in.obj, "spec", "replicas") == "" {
			want = 1
		}
	}
	line := fmt.Sprintf("%d/%d prêts", ready, want)
	for _, c := range objects(in.obj, "status", "conditions") {
		typ, status, reason := text(c, "type"), text(c, "status"), text(c, "reason")
		switch {
		case typ == "ReplicaFailure" && status == "True":
			return line + ", " + joinColon(reason, firstLine(text(c, "message"))), true
		case typ == "Progressing" && status == "False":
			return line + ", déploiement bloqué (" + reason + ")", true
		}
	}
	if e, ok := eventWith(in, "FailedCreate"); ok {
		return line + ", création de pod refusée : " + firstLine(text(e, "message")) + times(e), true
	}
	if ready < want {
		return line, true
	}
	return "", false
}

func jobDiag(in diagInput) (string, bool) {
	for _, c := range objects(in.obj, "status", "conditions") {
		if text(c, "type") != "Failed" || text(c, "status") != "True" {
			continue
		}
		line := "Échec"
		switch text(c, "reason") {
		case "BackoffLimitExceeded":
			line += " : limite de tentatives atteinte"
		case "DeadlineExceeded":
			line += " : délai dépassé"
		default:
			line += " : " + joinColon(text(c, "reason"), firstLine(text(c, "message")))
		}
		if n := text(in.obj, "status", "failed"); n != "" {
			line += ", " + n + " pods en échec"
		}
		if at := parseStamp(text(c, "lastTransitionTime")); !at.IsZero() {
			line += ", à " + clockOf(at, in)
		}
		return line, true
	}
	return "", false
}

// ---- ArgoCD applications, when Kube lists them

func argoObjectDiag(in diagInput) (string, bool) {
	var res []argoRes
	for _, r := range objects(in.obj, "status", "resources") {
		res = append(res, argoRes{
			Kind:      text(r, "kind"),
			Namespace: text(r, "namespace"),
			Name:      text(r, "name"),
			Status:    text(r, "status"),
			Health:    text(r, "health", "status"),
			Message:   text(r, "health", "message"),
		})
	}
	var conds [][2]string
	for _, c := range objects(in.obj, "status", "conditions") {
		conds = append(conds, [2]string{text(c, "type"), text(c, "message")})
	}
	line := argoLine(argoState{
		Sync:      text(in.obj, "status", "sync", "status"),
		Health:    text(in.obj, "status", "health", "status"),
		HealthMsg: text(in.obj, "status", "health", "message"),
		OpPhase:   text(in.obj, "status", "operationState", "phase"),
		OpMessage: text(in.obj, "status", "operationState", "message"),
		OpAt:      parseStamp(text(in.obj, "status", "operationState", "finishedAt")),
		Conds:     conds,
		Resources: res,
	}, func(t time.Time) string { return clockOf(t, in) })
	return line, line != ""
}

// argoRes and argoState are the parts of an ArgoCD Application the rule
// reads; the Lab app fills them from its own types.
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

func qualifiedName(ns, name string) string {
	if ns == "" {
		return name
	}
	return ns + "/" + name
}
