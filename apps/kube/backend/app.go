package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"sigs.k8s.io/yaml"
)

const (
	requestTimeout = 45 * time.Second
	// Text bytes per "doc" message. JSON escaping at most doubles them,
	// which stays well under maxRecordLength.
	docChunkBytes = 24 << 10
	// Items per "kinds" or "namespaces" message.
	namesPerMessage = 250
	defaultCount    = 10
	maxCount        = 50
	defaultCols     = 80
	minCols         = 10
	logTailLines    = 500
	logLimitBytes   = 512 << 10
	maxReplicas     = 100
)

// request is a message from the frontend. Req is echoed in every answer so
// that the frontend can drop answers to requests it has moved on from.
type request struct {
	Op  string `json:"op"`
	Req int    `json:"req"`
	// Ctx is a kubeconfig context; empty selects the current one.
	Ctx string `json:"ctx"`
	// NS is a namespace; empty means all of them.
	NS   string  `json:"ns"`
	Kind kindRef `json:"kind"`
	Name string  `json:"name"`

	// list
	Offset   int  `json:"offset"`
	Count    int  `json:"count"`
	Refresh  bool `json:"refresh"`
	Problems bool `json:"problems"`
	// Label and field selectors that narrow the list, as kubectl takes them.
	Labels string `json:"labels"`
	Fields string `json:"fields"`
	// Filter keeps the rows whose namespace or name contains it, whatever
	// the case.
	Filter string `json:"filter"`
	// remember: the kinds used last, most recent first.
	Recents []kindRef `json:"recents"`

	// get: View is overview, info, yaml or logs; Cols is the page width in
	// characters of the text views.
	View      string `json:"view"`
	Cols      int    `json:"cols"`
	Container string `json:"container"`
	Previous  bool   `json:"previous"`

	// act: Action is delete, restart or scale.
	Action   string `json:"action"`
	Replicas int    `json:"replicas"`
}

type readyEvent struct {
	Ev string `json:"ev"`
}

// savedState is the view the frontend asked to reopen next time.
type savedState struct {
	Ctx     string    `json:"ctx"`
	NS      string    `json:"ns"`
	Kind    kindRef   `json:"kind"`
	Recents []kindRef `json:"recents,omitempty"`
}

type contextsEvent struct {
	Ev      string        `json:"ev"`
	Req     int           `json:"req"`
	Items   []contextView `json:"items"`
	Current string        `json:"current"`
	Saved   *savedState   `json:"saved,omitempty"`
}

// namesEvent carries one slice of the namespace names.
type namesEvent struct {
	Ev    string   `json:"ev"`
	Req   int      `json:"req"`
	Seq   int      `json:"seq"`
	Last  bool     `json:"last"`
	Items []string `json:"items"`
}

// kindsEvent carries one slice of the resource types.
type kindsEvent struct {
	Ev    string    `json:"ev"`
	Req   int       `json:"req"`
	Seq   int       `json:"seq"`
	Last  bool      `json:"last"`
	Items []kindRef `json:"items"`
}

type listEvent struct {
	Ev      string    `json:"ev"`
	Req     int       `json:"req"`
	Columns []string  `json:"columns"`
	Items   []rowView `json:"items"`
	Offset  int       `json:"offset"`
	// Total counts the rows the paging runs over, Bad the unhealthy rows of
	// the whole list.
	Total int `json:"total"`
	Bad   int `json:"bad"`
	// Time is when the list was fetched from the cluster.
	Time string `json:"time"`
	// Offline marks a list read from the copy kept on the tablet because
	// the cluster could not be reached.
	Offline bool `json:"offline,omitempty"`
}

// docEvent carries one slice of a text page. The fields after Lines come
// with the first slice only.
type docEvent struct {
	Ev    string   `json:"ev"`
	Req   int      `json:"req"`
	Seq   int      `json:"seq"`
	Last  bool     `json:"last"`
	Lines []string `json:"lines"`
	// Containers of a pod, and for a log the one that was read.
	Containers []string `json:"containers,omitempty"`
	Container  string   `json:"container,omitempty"`
	// Replicas is spec.replicas of a workload that has it.
	Replicas *int `json:"replicas,omitempty"`
}

type doneEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Message string `json:"message"`
}

type errorEvent struct {
	Ev      string `json:"ev"`
	Req     int    `json:"req"`
	Message string `json:"message"`
	// Code is nokubeconfig, nocontext, network, tls or api when the cause is
	// known.
	Code string `json:"code,omitempty"`
}

type app struct {
	kube      *kube
	statePath string
	// emit delivers one event to the frontend.
	emit func(v any) error

	mu sync.Mutex
	// One request in flight per slot, see slotOf.
	cancels map[string]context.CancelFunc
	// The list the frontend is paging through.
	listKey string
	list    *table
	listAt  time.Time
	// The list was read from the disk cache.
	listOffline bool
	// Alerting services found in each context, see alertSources.
	sources map[string]alertSources
	// Last good answers, shown when the cluster cannot be reached.
	cache diskCache
	// loc is the time zone of the diagnostic lines and the briefing.
	loc *time.Location
	// brief is the incident briefing shared with the Lab app.
	brief *briefer
	// lastSignals are the unhealthy things the last summary found.
	lastSignals []Signal
}

func newApp(kubeconfig, statePath string) *app {
	a := &app{
		kube:      &kube{path: kubeconfig},
		statePath: statePath,
		cancels:   map[string]context.CancelFunc{},
		sources:   map[string]alertSources{},
		cache:     diskCache{dir: filepath.Join(filepath.Dir(statePath), "cache")},
		loc:       paris(),
	}
	a.brief = newBriefer("kube", &http.Client{Timeout: 100 * time.Second}, a.loc, a.briefReady)
	return a
}

func paris() *time.Location {
	if loc, err := time.LoadLocation("Europe/Paris"); err == nil {
		return loc
	}
	return time.Local
}

func encodeEvent(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// slotOf groups the operations that replace each other on screen: a new
// list request makes the previous one pointless, but must not cancel a
// picker that is loading.
func slotOf(op string) string {
	switch op {
	case "list":
		return "list"
	case "get":
		return "doc"
	case "act":
		return "act"
	case "contexts":
		return "ctx"
	case "pulse":
		return "pulse"
	case "alerts":
		return "alerts"
	}
	return "pick"
}

// handle starts serving a frontend request, cancelling the one in flight in
// the same slot.
func (a *app) handle(body []byte) {
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		log.Printf("invalid request: %v", err)
		return
	}
	slot := slotOf(r.Op)
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	a.mu.Lock()
	if previous := a.cancels[slot]; previous != nil {
		previous()
	}
	a.cancels[slot] = cancel
	a.mu.Unlock()

	go func() {
		defer cancel()
		// A panic in a request must not end the backend: AppLoad crashes
		// xochitl when a backend goes away.
		defer func() {
			if p := recover(); p != nil {
				log.Printf("request %s: panic: %v", r.Op, p)
			}
		}()
		a.serve(ctx, r)
	}()
}

// cancelAll aborts every request in flight.
func (a *app) cancelAll() {
	a.mu.Lock()
	for slot, cancel := range a.cancels {
		cancel()
		delete(a.cancels, slot)
	}
	a.mu.Unlock()
}

// serve runs one request to completion and reports its failure to the
// frontend, unless the request was cancelled.
func (a *app) serve(ctx context.Context, r request) {
	err := a.run(ctx, r)
	if err == nil || errors.Is(ctx.Err(), context.Canceled) {
		return
	}
	log.Printf("%s failed: %v", r.Op, err)
	code, message := describeError(err)
	a.emit(errorEvent{Ev: "error", Req: r.Req, Message: message, Code: code})
}

// describeError turns a failure into a code the frontend can act on and a
// message a person can read.
func describeError(err error) (code, message string) {
	var api *apiError
	var noContext *noContextError
	var certErr *tls.CertificateVerificationError
	var unknownCA x509.UnknownAuthorityError
	var netErr net.Error
	var opErr *net.OpError
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, errNoKubeconfig):
		return "nokubeconfig", "No kubeconfig on the tablet. On the laptop, run scripts/push-kubeconfig.sh."
	case errors.As(err, &noContext):
		return "nocontext", "The " + noContext.Error() + "."
	case errors.As(err, &api):
		return "api", api.Error()
	case errors.As(err, &certErr), errors.As(err, &unknownCA):
		return "tls", "The cluster certificate was refused: " + err.Error()
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "network", "The cluster did not answer in time. Check the WiFi."
	case errors.As(err, &opErr), errors.As(err, &dnsErr):
		return "network", "Cannot reach the cluster. Check that WiFi is on."
	}
	return "", err.Error()
}

func (a *app) run(ctx context.Context, r request) error {
	switch r.Op {
	case "contexts":
		return a.contexts(r)
	case "remember":
		return a.remember(r)
	case "namespaces":
		return a.namespaces(ctx, r)
	case "kinds":
		return a.kinds(r)
	case "pulse":
		return a.pulse(ctx, r)
	case "alerts":
		return a.alerts(ctx, r)
	case "list":
		return a.listPage(ctx, r)
	case "get":
		return a.get(ctx, r)
	case "act":
		return a.act(ctx, r)
	}
	return fmt.Errorf("unknown operation %q", r.Op)
}

func (a *app) contexts(r request) error {
	items, current, err := a.kube.contexts()
	if err != nil {
		return err
	}
	ev := contextsEvent{Ev: "contexts", Req: r.Req, Items: items, Current: current}
	if data, err := os.ReadFile(a.statePath); err == nil {
		var saved savedState
		if json.Unmarshal(data, &saved) == nil && saved.Kind.valid() {
			ev.Saved = &saved
		}
	}
	return a.emit(ev)
}

// remember stores the view to reopen next time. It has no answer.
func (a *app) remember(r request) error {
	if !r.Kind.valid() {
		return nil
	}
	data, err := json.Marshal(savedState{Ctx: r.Ctx, NS: r.NS, Kind: r.Kind, Recents: r.Recents})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.statePath), 0o755); err != nil {
		log.Printf("remember: %v", err)
		return nil
	}
	if err := os.WriteFile(a.statePath, data, 0o644); err != nil {
		log.Printf("remember: %v", err)
	}
	return nil
}

func (a *app) namespaces(ctx context.Context, r request) error {
	c, err := a.kube.cluster(r.Ctx)
	if err != nil {
		return err
	}
	data, err := c.get(ctx, "/api/v1/namespaces", nil, acceptMetadataList)
	if err != nil {
		return err
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("decode namespaces: %w", err)
	}
	names := make([]string, 0, len(list.Items))
	for _, it := range list.Items {
		names = append(names, it.Metadata.Name)
	}
	sort.Strings(names)
	return slices(names, namesPerMessage, func(seq int, last bool, part []string) error {
		return a.emit(namesEvent{Ev: "namespaces", Req: r.Req, Seq: seq, Last: last, Items: part})
	})
}

func (a *app) kinds(r request) error {
	c, err := a.kube.cluster(r.Ctx)
	if err != nil {
		return err
	}
	kinds, err := c.kinds()
	if err != nil {
		return err
	}
	return slices(kinds, namesPerMessage, func(seq int, last bool, part []kindRef) error {
		return a.emit(kindsEvent{Ev: "kinds", Req: r.Req, Seq: seq, Last: last, Items: part})
	})
}

// slices calls send for consecutive parts of items of at most size
// elements, and once with an empty part when there is nothing to send.
func slices[T any](items []T, size int, send func(seq int, last bool, part []T) error) error {
	if items == nil {
		items = []T{}
	}
	for seq := 0; ; seq++ {
		n := min(size, len(items))
		last := n == len(items)
		if err := send(seq, last, items[:n]); err != nil {
			return err
		}
		if last {
			return nil
		}
		items = items[n:]
	}
}

// cachedTable is a table as the disk cache keeps it.
type cachedTable struct {
	Columns []string  `json:"columns"`
	Rows    []rowView `json:"rows"`
}

// table returns the list a request is about, from the cluster when the
// frontend asks for a refresh or shows another list than the last one.
// When the cluster cannot be reached it returns the last copy kept on the
// tablet, with offline set.
func (a *app) table(ctx context.Context, r request) (t *table, at time.Time, offline bool, err error) {
	key := strings.Join([]string{r.Ctx, r.NS, r.Kind.Group, r.Kind.Version, r.Kind.Resource, r.Labels, r.Fields}, "|")
	a.mu.Lock()
	if !r.Refresh && a.list != nil && a.listKey == key {
		t, at, offline = a.list, a.listAt, a.listOffline
		a.mu.Unlock()
		return t, at, offline, nil
	}
	a.mu.Unlock()

	t, err = a.fetchTable(ctx, r)
	if err == nil {
		at = time.Now()
		a.cache.save("list|"+key, cachedTable{Columns: t.columns, Rows: t.rows}, at)
	} else {
		var cached cachedTable
		var ok bool
		if !unreachable(err) {
			return nil, time.Time{}, false, err
		}
		if at, ok = a.cache.load("list|"+key, &cached); !ok {
			return nil, time.Time{}, false, err
		}
		t, offline = &table{columns: cached.Columns, rows: cached.Rows}, true
	}
	a.mu.Lock()
	a.listKey, a.list, a.listAt, a.listOffline = key, t, at, offline
	a.mu.Unlock()
	return t, at, offline, nil
}

func (a *app) fetchTable(ctx context.Context, r request) (*table, error) {
	c, err := a.kube.cluster(r.Ctx)
	if err != nil {
		return nil, err
	}
	query := url.Values{}
	if diagKind(r.Kind) {
		query.Set("includeObject", "Object")
	}
	if r.Labels != "" {
		query.Set("labelSelector", r.Labels)
	}
	if r.Fields != "" {
		query.Set("fieldSelector", r.Fields)
	}
	data, err := c.get(ctx, r.Kind.path(r.NS, ""), query, acceptTable)
	if err != nil {
		return nil, err
	}
	t, err := parseTable(r.Kind.Resource, data)
	if err != nil {
		return nil, err
	}
	a.diagnoseRows(ctx, c, r.Kind, r.NS, t, nil, time.Now())
	return t, nil
}

func (a *app) forgetList() {
	a.mu.Lock()
	a.list = nil
	a.mu.Unlock()
}

func (a *app) listPage(ctx context.Context, r request) error {
	if !r.Kind.valid() {
		return errors.New("no resource type selected")
	}
	t, at, offline, err := a.table(ctx, r)
	if err != nil {
		return err
	}
	fetched := at.Format("15:04:05")
	if offline {
		fetched = syncLabel(at, time.Now())
	}
	bad := 0
	filter := strings.ToLower(r.Filter)
	rows := make([]rowView, 0, len(t.rows))
	for _, row := range t.rows {
		if filter != "" && !strings.Contains(strings.ToLower(row.NS+"/"+row.Title+"/"+row.Name), filter) {
			continue
		}
		if row.Bad {
			bad++
		}
		if row.Bad || !r.Problems {
			rows = append(rows, row)
		}
	}
	count := r.Count
	if count <= 0 {
		count = defaultCount
	}
	count = min(count, maxCount)
	offset := max(r.Offset, 0)
	if offset >= len(rows) {
		// Shows the last page when the list shrank under the reader.
		offset = max(0, (len(rows)-1)/count*count)
	}
	return a.emit(listEvent{
		Ev:      "list",
		Req:     r.Req,
		Columns: t.columns,
		Items:   rows[offset:min(offset+count, len(rows))],
		Offset:  offset,
		Total:   len(rows),
		Bad:     bad,
		Time:    fetched,
		Offline: offline,
	})
}

func (a *app) get(ctx context.Context, r request) error {
	if !r.Kind.valid() || r.Name == "" {
		return errors.New("no object selected")
	}
	c, err := a.kube.cluster(r.Ctx)
	if err != nil {
		return err
	}
	data, err := c.get(ctx, r.Kind.path(r.NS, r.Name), nil, acceptJSON)
	if err != nil {
		return err
	}
	o, err := decodeObject(data)
	if err != nil {
		return err
	}
	first := docEvent{Replicas: replicas(o)}
	if r.Kind.is("", "pods") {
		first.Containers = containerNames(o)
	}

	if r.View == "overview" {
		events, note := a.eventsAbout(ctx, c, r)
		ev := buildOverview(o, r.Kind, events, note, time.Now())
		ev.Req = r.Req
		ev.Diag = a.objectDiag(ctx, c, r.Kind, o, events, time.Now())
		return a.emit(ev)
	}

	var lines []string
	switch r.View {
	case "info":
		events, note := a.eventsAbout(ctx, c, r)
		lines = renderInfo(o, events, note, time.Now())
	case "yaml":
		if meta, ok := o["metadata"].(map[string]any); ok {
			delete(meta, "managedFields")
		}
		out, err := yaml.Marshal(o)
		if err != nil {
			return err
		}
		lines = []string{string(out)}
	case "logs":
		if !r.Kind.is("", "pods") {
			return errors.New("only pods have logs")
		}
		first.Container = r.Container
		if first.Container == "" {
			first.Container = defaultContainer(o, first.Containers)
		}
		query := url.Values{
			"container":  {first.Container},
			"tailLines":  {strconv.Itoa(logTailLines)},
			"limitBytes": {strconv.Itoa(logLimitBytes)},
		}
		if r.Previous {
			query.Set("previous", "true")
		}
		logs, err := c.get(ctx, r.Kind.path(r.NS, r.Name)+"/log", query, "*/*")
		if err != nil {
			return err
		}
		lines = []string{string(logs)}
		if len(bytes.TrimSpace(logs)) == 0 {
			lines = []string{"(no log lines)"}
		}
	default:
		return fmt.Errorf("unknown view %q", r.View)
	}

	cols := r.Cols
	if cols <= 0 {
		cols = defaultCols
	}
	return a.sendDoc(ctx, r.Req, first, wrapLines(strings.Join(lines, "\n"), max(cols, minCols)))
}

// defaultContainer is the container "kubectl logs" would pick.
func defaultContainer(pod object, names []string) string {
	if name := text(pod, "metadata", "annotations", "kubectl.kubernetes.io/default-container"); name != "" {
		return name
	}
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

// eventsAbout fetches the latest events about the object of a request.
// Failing to read them is not worth losing the page: the note says why they
// are missing.
func (a *app) eventsAbout(ctx context.Context, c *cluster, r request) (events []object, note string) {
	selector := "involvedObject.name=" + r.Name
	if r.Kind.Kind != "" {
		selector += ",involvedObject.kind=" + r.Kind.Kind
	}
	path := "/api/v1/events"
	if r.Kind.Namespaced && r.NS != "" {
		path = "/api/v1/namespaces/" + url.PathEscape(r.NS) + "/events"
	}
	data, err := c.get(ctx, path, url.Values{"fieldSelector": {selector}}, acceptJSON)
	if err != nil {
		_, message := describeError(err)
		return nil, "(events unavailable: " + message + ")"
	}
	list, err := decodeObject(data)
	if err != nil {
		return nil, "(events unavailable: " + err.Error() + ")"
	}
	return latestEvents(objects(list, "items")), ""
}

// sendDoc sends a page of text in slices small enough for one message.
// first carries the fields of the first slice.
func (a *app) sendDoc(ctx context.Context, req int, first docEvent, lines []string) error {
	if lines == nil {
		lines = []string{}
	}
	for seq := 0; ; seq++ {
		n, size := 0, 0
		for n < len(lines) && (n == 0 || size+len(lines[n]) <= docChunkBytes) {
			size += len(lines[n]) + 1
			n++
		}
		ev := docEvent{}
		if seq == 0 {
			ev = first
		}
		ev.Ev, ev.Req, ev.Seq = "doc", req, seq
		ev.Lines = lines[:n]
		ev.Last = n == len(lines)
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := a.emit(ev); err != nil {
			return err
		}
		if ev.Last {
			return nil
		}
		lines = lines[n:]
	}
}

// act changes the cluster. Each action is limited to the kinds where it is
// routine: deleting a pod or a job, restarting or scaling a workload.
func (a *app) act(ctx context.Context, r request) error {
	// An empty name would address the whole collection.
	if !r.Kind.valid() || r.Name == "" || (r.Kind.Namespaced && r.NS == "") {
		return errors.New("no object selected")
	}
	what := strings.ToLower(r.Kind.Kind) + " " + r.Name
	path := r.Kind.path(r.NS, r.Name)

	var method, contentType, message string
	var body []byte
	switch r.Action {
	case "delete":
		if !r.Kind.is("", "pods") && !r.Kind.is("batch", "jobs") {
			return errors.New("only pods and jobs can be deleted from here")
		}
		method, contentType = http.MethodDelete, acceptJSON
		body = []byte(`{"propagationPolicy":"Background"}`)
		message = "Deleted " + what
	case "restart":
		if !r.Kind.is("apps", "deployments", "statefulsets", "daemonsets") {
			return errors.New("only deployments, statefulsets and daemonsets can be restarted")
		}
		method, contentType = http.MethodPatch, mergePatch
		body = fmt.Appendf(nil,
			`{"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":%q}}}}}`,
			time.Now().Format(time.RFC3339))
		message = "Restarted " + what
	case "scale":
		if !r.Kind.is("apps", "deployments", "statefulsets") {
			return errors.New("only deployments and statefulsets can be scaled")
		}
		if r.Replicas < 0 || r.Replicas > maxReplicas {
			return fmt.Errorf("replicas must be between 0 and %d", maxReplicas)
		}
		method, contentType = http.MethodPatch, mergePatch
		path += "/scale"
		body = fmt.Appendf(nil, `{"spec":{"replicas":%d}}`, r.Replicas)
		message = fmt.Sprintf("Scaled %s to %d", what, r.Replicas)
	default:
		return fmt.Errorf("unknown action %q", r.Action)
	}

	c, err := a.kube.cluster(r.Ctx)
	if err != nil {
		return err
	}
	if _, err := c.do(ctx, method, path, nil, acceptJSON, contentType, body); err != nil {
		return err
	}
	a.forgetList()
	return a.emit(doneEvent{Ev: "done", Req: r.Req, Message: message})
}
