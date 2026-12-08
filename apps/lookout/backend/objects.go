package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// object is a decoded Kubernetes object.
type object = map[string]any

func decodeObject(data []byte) (object, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var o object
	if err := d.Decode(&o); err != nil {
		return nil, err
	}
	return o, nil
}

func field(o any, path ...string) any {
	cur := o
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

func text(o any, path ...string) string {
	switch v := field(o, path...).(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func number(o any, path ...string) int64 {
	switch v := field(o, path...).(type) {
	case json.Number:
		n, _ := v.Int64()
		return n
	case float64:
		return int64(v)
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	}
	return 0
}

func hasField(o any, path ...string) bool {
	return field(o, path...) != nil
}

func objects(o any, path ...string) []object {
	list, _ := field(o, path...).([]any)
	out := make([]object, 0, len(list))
	for _, v := range list {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func strMap(o any, path ...string) map[string]string {
	m, _ := field(o, path...).(map[string]any)
	out := make(map[string]string, len(m))
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func timeOf(o any, path ...string) time.Time {
	t, _ := time.Parse(time.RFC3339, text(o, path...))
	return t
}

func name(o object) string { return text(o, "metadata", "name") }
func namespace(o object) string {
	return text(o, "metadata", "namespace")
}

// kindInfo is a resource type the app knows how to address and show.
type kindInfo struct {
	Key      string // short name used in messages and filters
	Kind     string // API kind
	Group    string
	Version  string
	Resource string
	// Namespaced is false for cluster-wide kinds.
	Namespaced bool
	// MetadataOnly kinds are listed without their content.
	MetadataOnly bool
	// Family groups results in the search counts.
	Family string
}

// kinds lists what search indexes, in display order.
var kinds = []kindInfo{
	{"deployment", "Deployment", "apps", "v1", "deployments", true, false, "Workloads"},
	{"statefulset", "StatefulSet", "apps", "v1", "statefulsets", true, false, "Workloads"},
	{"daemonset", "DaemonSet", "apps", "v1", "daemonsets", true, false, "Workloads"},
	{"cronjob", "CronJob", "batch", "v1", "cronjobs", true, false, "Workloads"},
	{"job", "Job", "batch", "v1", "jobs", true, false, "Workloads"},
	{"pod", "Pod", "", "v1", "pods", true, false, "Workloads"},
	{"service", "Service", "", "v1", "services", true, false, "Réseau"},
	{"httproute", "HTTPRoute", "gateway.networking.k8s.io", "v1", "httproutes", true, false, "Réseau"},
	{"ingress", "Ingress", "networking.k8s.io", "v1", "ingresses", true, false, "Réseau"},
	{"pvc", "PersistentVolumeClaim", "", "v1", "persistentvolumeclaims", true, false, "Stockage"},
	{"configmap", "ConfigMap", "", "v1", "configmaps", true, true, "Config"},
	{"secret", "Secret", "", "v1", "secrets", true, true, "Secrets"},
	{"certificate", "Certificate", "cert-manager.io", "v1", "certificates", true, false, "Config"},
	{"application", "Application", "argoproj.io", "v1alpha1", "applications", true, false, "Argo CD"},
	{"node", "Node", "", "v1", "nodes", false, false, "Machines"},
	{"namespace", "Namespace", "", "v1", "namespaces", false, true, "Config"},
}

func kindByKey(key string) (kindInfo, bool) {
	key = strings.ToLower(key)
	for _, k := range kinds {
		if k.Key == key || strings.ToLower(k.Kind) == key || k.Resource == key {
			return k, true
		}
	}
	switch key {
	case "deploy":
		return kindByKey("deployment")
	case "sts":
		return kindByKey("statefulset")
	case "ds":
		return kindByKey("daemonset")
	case "svc":
		return kindByKey("service")
	case "cm":
		return kindByKey("configmap")
	case "app", "argo":
		return kindByKey("application")
	case "cert":
		return kindByKey("certificate")
	case "route":
		return kindByKey("httproute")
	case "ns":
		return kindByKey("namespace")
	}
	return kindInfo{}, false
}

func kindByAPIKind(kind string) (kindInfo, bool) {
	for _, k := range kinds {
		if k.Kind == kind {
			return k, true
		}
	}
	return kindInfo{}, false
}

// path is the API path of the collection (name empty) or of one object.
// An empty namespace on a namespaced kind addresses every namespace.
func (k kindInfo) path(ns, n string) string {
	var b strings.Builder
	if k.Group == "" {
		b.WriteString("/api/" + k.Version)
	} else {
		b.WriteString("/apis/" + k.Group + "/" + k.Version)
	}
	if k.Namespaced && ns != "" {
		b.WriteString("/namespaces/" + ns)
	}
	b.WriteString("/" + k.Resource)
	if n != "" {
		b.WriteString("/" + n)
	}
	return b.String()
}

// Health shapes, as the frontend draws them.
const (
	shapeHealthy  = "healthy"
	shapeDegraded = "degraded"
	shapeFailing  = "failing"
	shapeWaiting  = "waiting"
)

var shapeRank = map[string]int{shapeFailing: 0, shapeDegraded: 1, shapeWaiting: 2, shapeHealthy: 3}

// worse returns the less healthy of two shapes.
func worse(a, b string) string {
	if shapeRank[b] < shapeRank[a] {
		return b
	}
	return a
}

// badWaitingReasons are container waiting reasons that mean a failure
// rather than a start in progress.
var badWaitingReasons = map[string]bool{
	"CrashLoopBackOff": true, "ImagePullBackOff": true, "ErrImagePull": true,
	"CreateContainerConfigError": true, "CreateContainerError": true,
	"InvalidImageName": true, "RunContainerError": true,
}

// podState is the shape of a pod and the reason behind it.
func podState(p object) (shape, reason string, restarts int64) {
	phase := text(p, "status", "phase")
	shape, reason = shapeHealthy, phase
	statuses := append(objects(p, "status", "initContainerStatuses"), objects(p, "status", "containerStatuses")...)
	allReady := true
	for _, cs := range statuses {
		restarts += number(cs, "restartCount")
		if w := text(cs, "state", "waiting", "reason"); w != "" {
			if badWaitingReasons[w] {
				shape, reason = shapeFailing, w
			} else if shape != shapeFailing {
				shape, reason = shapeWaiting, w
			}
		}
		if t := text(cs, "state", "terminated", "reason"); t == "Error" || t == "OOMKilled" {
			shape, reason = shapeFailing, t
		}
		if v, _ := field(cs, "ready").(bool); !v {
			allReady = false
		}
	}
	switch phase {
	case "Succeeded":
		return shapeHealthy, "Completed", restarts
	case "Failed":
		r := text(p, "status", "reason")
		if r == "" {
			r = "Failed"
		}
		return shapeFailing, r, restarts
	case "Pending":
		if shape == shapeHealthy {
			shape = shapeWaiting
		}
		if hasField(p, "metadata", "deletionTimestamp") {
			reason = "Terminating"
		}
		return shape, reason, restarts
	}
	if hasField(p, "metadata", "deletionTimestamp") {
		return shapeWaiting, "Terminating", restarts
	}
	if shape == shapeHealthy && !allReady {
		shape, reason = shapeDegraded, "NotReady"
	}
	return shape, reason, restarts
}

// replicaState compares ready and desired replicas.
func replicaState(desired, ready int64) string {
	switch {
	case desired == 0:
		return shapeWaiting
	case ready >= desired:
		return shapeHealthy
	case ready == 0:
		return shapeFailing
	}
	return shapeDegraded
}

// nodeOutOfService reports a node taken out on purpose.
func nodeOutOfService(n object) bool {
	for _, t := range objects(n, "spec", "taints") {
		if text(t, "key") == "node.kubernetes.io/out-of-service" {
			return true
		}
	}
	return false
}

func nodeReady(n object) bool {
	for _, c := range objects(n, "status", "conditions") {
		if text(c, "type") == "Ready" {
			return text(c, "status") == "True"
		}
	}
	return false
}

func conditionOf(o object, typ string) object {
	for _, c := range objects(o, "status", "conditions") {
		if text(c, "type") == typ {
			return c
		}
	}
	return nil
}

// state returns the shape and a one-line summary of any indexed object.
func state(k kindInfo, o object) (shape, summary string) {
	switch k.Key {
	case "deployment", "statefulset":
		desired := number(o, "spec", "replicas")
		if !hasField(o, "spec", "replicas") {
			desired = 1
		}
		ready := number(o, "status", "readyReplicas")
		return replicaState(desired, ready), fmt.Sprintf("%d/%d prêt", ready, desired)
	case "daemonset":
		desired := number(o, "status", "desiredNumberScheduled")
		ready := number(o, "status", "numberReady")
		return replicaState(desired, ready), fmt.Sprintf("%d/%d prêt", ready, desired)
	case "pod":
		shape, reason, restarts := podState(o)
		s := reason
		if n := text(o, "spec", "nodeName"); n != "" {
			s += " · sur " + n
		}
		return shape, fmt.Sprintf("%s · %d restart", s, restarts)
	case "job":
		if number(o, "status", "failed") > 0 && number(o, "status", "succeeded") == 0 {
			return shapeFailing, "en échec"
		}
		if number(o, "status", "succeeded") > 0 {
			return shapeHealthy, "terminé"
		}
		return shapeWaiting, "en cours"
	case "cronjob":
		if v, _ := field(o, "spec", "suspend").(bool); v {
			return shapeWaiting, "suspendu"
		}
		return shapeHealthy, text(o, "spec", "schedule")
	case "pvc":
		switch p := text(o, "status", "phase"); p {
		case "Bound":
			return shapeHealthy, "Bound · " + text(o, "status", "capacity", "storage") + " " + text(o, "spec", "storageClassName")
		case "Lost":
			return shapeFailing, p
		default:
			return shapeWaiting, p
		}
	case "service":
		return shapeHealthy, text(o, "spec", "type")
	case "certificate":
		c := conditionOf(o, "Ready")
		if c == nil {
			return shapeWaiting, "en attente"
		}
		if text(c, "status") != "True" {
			return shapeFailing, text(c, "reason")
		}
		if t := timeOf(o, "status", "notAfter"); !t.IsZero() {
			days := int(time.Until(t).Hours() / 24)
			return shapeHealthy, fmt.Sprintf("%d j restants", days)
		}
		return shapeHealthy, "Ready"
	case "application":
		health := text(o, "status", "health", "status")
		sync := text(o, "status", "sync", "status")
		summary = health + " · " + sync
		switch health {
		case "Healthy":
			if sync == "OutOfSync" {
				return shapeDegraded, summary
			}
			return shapeHealthy, summary
		case "Degraded", "Missing":
			return shapeFailing, summary
		case "Progressing":
			return shapeDegraded, summary
		}
		return shapeWaiting, summary
	case "node":
		if nodeOutOfService(o) {
			return shapeWaiting, "hors service"
		}
		if !nodeReady(o) {
			return shapeFailing, "NotReady"
		}
		if v, _ := field(o, "spec", "unschedulable").(bool); v {
			return shapeDegraded, "cordon"
		}
		return shapeHealthy, "Ready"
	case "secret":
		return shapeHealthy, "valeurs masquées"
	}
	return shapeHealthy, ""
}

func sortByTimeDesc[T any](items []T, at func(T) time.Time) {
	sort.SliceStable(items, func(i, j int) bool { return at(items[i]).After(at(items[j])) })
}

// ago formats a duration the way the screens print it.
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d j", int(d.Hours()/24))
}

func shortImage(img string) string {
	if i := strings.LastIndex(img, "/"); i >= 0 {
		return "…/" + img[i+1:]
	}
	return img
}
