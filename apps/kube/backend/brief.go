package main

// The incident briefing shared by the Kube and Lab apps. The same file is
// in remarkable-kube/backend and remarkable-lab/backend: keep both copies
// identical (brief_test.go too).
//
// Each app writes the unhealthy things it sees (signals) to a directory
// both read. The briefing is computed over the union, at most once per set
// of unhealthy things: the set is hashed, the answer is kept per hash, and
// Claude Haiku is called only for a hash never seen, never on a timer, and
// within a daily token budget shared by both apps. Without the key file
// nothing is written or sent and the apps show no briefing.
//
// Only names, kinds, reasons, counts, timestamps and the computed
// diagnostic lines leave the tablet, each passed through redact. The
// answer is shown as text: nothing in it is ever run or acted upon.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	briefModel = "claude-haiku-5-5"
	// Hard daily budget shared by both apps, in tokens. At Haiku 5.5
	// prices ($0.10 and $0.50 per million) at most 0.013 USD a day.
	briefDailyInput  = 80_000
	briefDailyOutput = 10_000
	briefMaxTokens   = 900
	// Shortest time between two calls, whatever the apps do.
	briefMinGap = 3 * time.Minute
	// Signals of the other app older than this are left out.
	briefPeerMaxAge = time.Hour
	// A signal stays in the set this long after it was last seen, so that
	// a pod flapping or a source failing one read does not change the set.
	briefGrace = 10 * time.Minute
	// A set whose briefing failed is not tried again before this.
	briefRetry = 30 * time.Minute
	// Signals sent per app, most urgent first.
	briefMaxSignals = 40
	// Briefings kept on disk, newest first.
	briefKeep = 30
	// A generation still marked as running after this is considered dead.
	briefPendingTTL = 2 * time.Minute
	// Free space /home keeps; writes are refused below it.
	briefMinFree = 1536 << 20
	// Longest diagnostic or log line kept in a signal.
	briefLineRunes = 140
)

// briefDir is the directory both apps share.
const briefDir = "/home/root/.local/share/homelab-brief"

// briefKeyFile is the Anthropic API key of the Croquis app.
const briefKeyFile = "/home/root/.config/croquis/anthropic-key"

// Signal is one unhealthy thing an app sees.
type Signal struct {
	// Source is kube, alertmanager, argocd, goalert or kener.
	Source string `json:"source"`
	Kind   string `json:"kind"`
	NS     string `json:"ns,omitempty"`
	Name   string `json:"name"`
	// Reason is a short stable word (NotReady, CrashLoopBackOff, degraded).
	Reason string `json:"reason"`
	// Diag is the computed diagnostic line.
	Diag  string    `json:"diag,omitempty"`
	Since time.Time `json:"since,omitzero"`
	// Rank orders signals by urgency, 0 first.
	Rank int `json:"rank,omitempty"`
	// Seen is when the app last saw it; not part of the key.
	Seen time.Time `json:"seen,omitzero"`
	// App is the app that opens the object (kube or lab), Ref what that
	// app needs to find it.
	App string `json:"app"`
	Ref string `json:"ref,omitempty"`
}

func (s Signal) key() string {
	return strings.Join([]string{s.Source, s.Kind, s.NS, s.Name, s.Reason}, "|")
}

// Target is the object an incident opens.
type Target struct {
	App  string `json:"app"`
	Ref  string `json:"ref,omitempty"`
	Kind string `json:"kind"`
	NS   string `json:"ns,omitempty"`
	Name string `json:"name"`
}

// Incident is one block of the briefing. Title and Cause are written by
// the model; Steps are rendered from the signals it picked, so no name or
// time in them comes from the model.
type Incident struct {
	Title string   `json:"title"`
	Steps []string `json:"steps"`
	Cause string   `json:"cause,omitempty"`
	Open  *Target  `json:"open,omitempty"`
}

// briefDoc is a briefing as kept on disk.
type briefDoc struct {
	Hash      string     `json:"hash"`
	At        time.Time  `json:"at"`
	Signals   int        `json:"signals"`
	Incidents []Incident `json:"incidents"`
}

// BriefView is what the frontends draw.
type BriefView struct {
	// State is off (no key: nothing shown), clear, single, ready, pending,
	// stale, budget or error.
	State     string     `json:"state"`
	Time      string     `json:"time,omitempty"`
	Signals   int        `json:"signals"`
	Incidents []Incident `json:"incidents"`
	Note      string     `json:"note,omitempty"`
	// Budget is today's use of the shared token budget.
	Budget string `json:"budget,omitempty"`
}

type briefUsage struct {
	Day       string    `json:"day"`
	Input     int       `json:"input"`
	Output    int       `json:"output"`
	Calls     int       `json:"calls"`
	LastCall  time.Time `json:"lastCall,omitzero"`
	LastError string    `json:"lastError,omitempty"`
	// FailedHash is the set whose last call failed, at FailedAt.
	FailedHash string    `json:"failedHash,omitempty"`
	FailedAt   time.Time `json:"failedAt,omitzero"`
}

type signalFile struct {
	At      time.Time `json:"at"`
	Signals []Signal  `json:"signals"`
}

type briefer struct {
	dir     string
	keyFile string
	app     string
	http    *http.Client
	loc     *time.Location
	now     func() time.Time
	// call sends one prompt; tests replace it.
	call func(ctx context.Context, key, system, prompt string) (text string, in, out int, err error)
	// done is called with a new briefing once it is on disk.
	done func(BriefView)
	// free reports the free bytes under dir; tests replace it.
	free func(dir string) (uint64, error)

	mu      sync.Mutex
	running bool
}

func newBriefer(app string, client *http.Client, loc *time.Location, done func(BriefView)) *briefer {
	b := &briefer{
		dir:     briefDir,
		keyFile: briefKeyFile,
		app:     app,
		http:    client,
		loc:     loc,
		now:     time.Now,
		done:    done,
		free:    freeBytes,
	}
	if dir := os.Getenv("HOMELAB_BRIEF_DIR"); dir != "" {
		b.dir = dir
	}
	b.call = b.callAPI
	return b
}

func freeBytes(dir string) (uint64, error) {
	var st syscall.Statfs_t
	for d := dir; ; d = filepath.Dir(d) {
		if err := syscall.Statfs(d, &st); err == nil {
			return uint64(st.Bavail) * uint64(st.Bsize), nil
		}
		if d == filepath.Dir(d) {
			return 0, errors.New("statfs failed")
		}
	}
}

func (b *briefer) key() string {
	if b == nil || b.keyFile == "" {
		return ""
	}
	data, err := os.ReadFile(b.keyFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// ---- redaction

var (
	redactPEM    = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]+-----.*?(-----END [A-Z ]+-----|$)`)
	redactURL    = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^\s/?#@]*:\S*@`)
	redactBearer = regexp.MustCompile(`(?i)\b(bearer|basic|token)\s+[A-Za-z0-9._~+/=-]{8,}`)
	redactPair   = regexp.MustCompile(`(?i)([a-z0-9_.-]*(?:password|passwd|pwd\b|pass\b|pw\b|secret|token|api[_-]?key|apikey|auth|authorization|credential|private[_-]?key|access[_-]?key|session|cookie)[a-z0-9_.-]*"?\s*(?:=>|[:=])\s*)((?i:bearer|basic|token)\s+\S+|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|[^\s,;&]+)`)
	redactFlag   = regexp.MustCompile(`(?i)(--?[a-z0-9-]*(?:password|passwd|pass|pwd|token|secret|api-?key)\s+)(\S+)`)
	redactJWT    = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]*`)
	redactKnown  = regexp.MustCompile(`\b(?:sk-ant-[A-Za-z0-9_-]+|sk-[A-Za-z0-9]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{16,}|xox[abprs]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|tskey-[A-Za-z0-9-]{10,})`)
	// Long runs that may be opaque: base64, hex digests, random tokens.
	// See opaque for which are removed.
	redactOpaque = regexp.MustCompile(`[A-Za-z0-9+/_=-]{24,}`)
	redactMarkup = regexp.MustCompile(`[<>]`)
	redactSpace  = regexp.MustCompile(`\s+`)
)

// redact removes what may be a secret from a line of text, folds it to one
// line and clips it to limit runes (0: no clip).
func redact(s string, limit int) string {
	s = redactPEM.ReplaceAllString(s, "[clé]")
	s = redactURL.ReplaceAllString(s, "${1}…@")
	s = redactBearer.ReplaceAllString(s, "$1 …")
	s = redactJWT.ReplaceAllString(s, "…")
	s = redactKnown.ReplaceAllString(s, "…")
	s = redactPair.ReplaceAllString(s, "${1}…")
	s = redactFlag.ReplaceAllString(s, "${1}…")
	s = redactOpaque.ReplaceAllStringFunc(s, opaque)
	s = strings.TrimSpace(redactSpace.ReplaceAllString(s, " "))
	return clipRunes(s, limit)
}

// opaque replaces a long run by "…" when it looks random: a part of 16
// characters or more, between dashes and underscores, that mixes letters
// and digits, or a run of 32 or more with no separator. Names made of
// short parts (a PVC UUID, snake_case words) stay.
func opaque(run string) string {
	parts := strings.FieldsFunc(run, func(r rune) bool { return r == '-' || r == '_' })
	if len(parts) == 1 && len(run) >= 32 {
		return "…"
	}
	for _, p := range parts {
		if len(p) >= 16 && strings.ContainsAny(p, "0123456789") && strings.IndexFunc(p, isLetter) >= 0 {
			return "…"
		}
	}
	return run
}

func isLetter(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }

func clipRunes(s string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(s) <= limit {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:limit-1])) + "…"
}

// cleanSignal redacts every text field of a signal.
func cleanSignal(s Signal) Signal {
	s.Kind = redact(s.Kind, 40)
	s.NS = redact(s.NS, 80)
	s.Name = redact(s.Name, 100)
	s.Reason = redact(s.Reason, 60)
	s.Diag = redact(s.Diag, briefLineRunes)
	return s
}

// ---- files

func (b *briefer) path(name string) string { return filepath.Join(b.dir, name) }

func (b *briefer) roomToWrite() bool {
	free, err := b.free(b.dir)
	return err == nil && free >= briefMinFree
}

// writeJSONFile replaces a file atomically.
func (b *briefer) writeJSONFile(name string, v any) error {
	if !b.roomToWrite() {
		return errors.New("moins de 1,5 Go libres sur /home")
	}
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(b.dir, ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), b.path(name))
}

func (b *briefer) readJSONFile(name string, v any) bool {
	data, err := os.ReadFile(b.path(name))
	return err == nil && json.Unmarshal(data, v) == nil
}

// locked runs fn while holding the directory's lock, shared by both apps.
func (b *briefer) locked(fn func()) {
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		fn()
		return
	}
	f, err := os.OpenFile(b.path("lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		fn()
		return
	}
	defer f.Close()
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	fn()
}

func (b *briefer) usage(now time.Time) briefUsage {
	var u briefUsage
	b.readJSONFile("usage.json", &u)
	if day := now.In(b.loc).Format("2006-01-02"); u.Day != day {
		u = briefUsage{Day: day, LastCall: u.LastCall, LastError: u.LastError, FailedHash: u.FailedHash, FailedAt: u.FailedAt}
	}
	// A clock that jumped back must not block the briefing until it
	// catches up.
	if u.LastCall.After(now) {
		u.LastCall = time.Time{}
	}
	if u.FailedAt.After(now) {
		u.FailedAt = time.Time{}
	}
	return u
}

func budgetLabel(u briefUsage) string {
	return fmt.Sprintf("IA : %s, %s / %s jetons aujourd'hui",
		plural2(u.Calls, "appel", "appels"), spaced(u.Input+u.Output), spaced(briefDailyInput+briefDailyOutput))
}

func plural2(n int, one, many string) string {
	if n <= 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// spaced writes 12345 as "12 345".
func spaced(n int) string {
	s := strconv.Itoa(n)
	var out []byte
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ' ')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// ---- the set of unhealthy things

// gather writes this app's signals and returns them with the other app's
// fresh ones, sorted, and the hash of the set.
func (b *briefer) gather(own []Signal, now time.Time) ([]Signal, string) {
	clean := make([]Signal, 0, len(own))
	for _, s := range own {
		s = cleanSignal(s)
		s.App = firstOf(s.App, b.app)
		clean = append(clean, s)
	}
	// Signals seen in the last minutes stay, so the set does not change
	// with a pod that flaps or a source that fails one read.
	seen := map[string]bool{}
	for i := range clean {
		clean[i].Seen = now
		seen[clean[i].key()] = true
	}
	var before signalFile
	if b.readJSONFile("signals-"+b.app+".json", &before) {
		for _, s := range before.Signals {
			if !seen[s.key()] && !s.Seen.IsZero() && now.Sub(s.Seen) < briefGrace && !s.Seen.After(now) {
				seen[s.key()] = true
				clean = append(clean, s)
			}
		}
	}
	sort.SliceStable(clean, func(i, j int) bool { return clean[i].Rank < clean[j].Rank })
	if len(clean) > briefMaxSignals {
		clean = clean[:briefMaxSignals]
	}
	if err := b.writeJSONFile("signals-"+b.app+".json", signalFile{At: now, Signals: clean}); err != nil {
		log.Printf("brief: signals not written: %v", err)
	}
	all := append([]Signal(nil), clean...)
	entries, _ := os.ReadDir(b.dir)
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "signals-") || name == "signals-"+b.app+".json" {
			continue
		}
		var peer signalFile
		if b.readJSONFile(name, &peer) && now.Sub(peer.At) <= briefPeerMaxAge {
			for _, s := range peer.Signals {
				all = append(all, cleanSignal(s))
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Rank != all[j].Rank {
			return all[i].Rank < all[j].Rank
		}
		return all[i].key() < all[j].key()
	})
	keys := make([]string, len(all))
	for i, s := range all {
		keys[i] = s.key()
	}
	sort.Strings(keys)
	sum := sha256.Sum256([]byte(strings.Join(keys, "\n")))
	return all, hex.EncodeToString(sum[:8])
}

func firstOf(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// update records this app's unhealthy things and returns the briefing to
// show. A briefing for a new set is generated in the background; done is
// called when it is ready.
func (b *briefer) update(own []Signal) BriefView {
	if b.key() == "" {
		return BriefView{State: "off", Incidents: []Incident{}}
	}
	now := b.now()
	all, hash := b.gather(own, now)
	v := BriefView{Signals: len(all), Incidents: []Incident{}, Budget: budgetLabel(b.usage(now)), Time: b.clock(now)}
	switch len(all) {
	case 0:
		v.State = "clear"
		v.Note = "Rien à signaler."
		b.remember(briefDoc{Hash: hash, At: now, Incidents: []Incident{}})
		return v
	case 1:
		// Nothing to correlate: the diagnostic line says it all.
		v.State = "single"
		v.Incidents = []Incident{singleIncident(all[0], b.loc, now)}
		b.remember(briefDoc{Hash: hash, At: now, Signals: 1, Incidents: v.Incidents})
		return v
	}
	var doc briefDoc
	if b.readJSONFile("brief-"+hash+".json", &doc) {
		b.remember(doc)
		return b.viewOf(doc, "ready", "", now)
	}
	state, note := b.start(hash, all, now)
	var last briefDoc
	if b.readJSONFile("last.json", &last) {
		v = b.viewOf(last, "stale", note, now)
	} else {
		v.Note = note
	}
	if state != "" {
		v.State = state
	}
	return v
}

// remember makes doc the briefing shown offline, unless it already is.
func (b *briefer) remember(doc briefDoc) {
	var last briefDoc
	if b.readJSONFile("last.json", &last) && last.Hash == doc.Hash {
		return
	}
	_ = b.writeJSONFile("last.json", doc)
}

// latest returns the last briefing without recording anything, for when
// the apps cannot reach their sources.
func (b *briefer) latest(note string) BriefView {
	if b.key() == "" {
		return BriefView{State: "off", Incidents: []Incident{}}
	}
	now := b.now()
	var last briefDoc
	if !b.readJSONFile("last.json", &last) {
		return BriefView{State: "stale", Incidents: []Incident{}, Note: note, Budget: budgetLabel(b.usage(now))}
	}
	return b.viewOf(last, "stale", note, now)
}

func (b *briefer) viewOf(doc briefDoc, state, note string, now time.Time) BriefView {
	v := BriefView{
		State:     state,
		Time:      b.clock(doc.At),
		Signals:   doc.Signals,
		Incidents: doc.Incidents,
		Note:      note,
		Budget:    budgetLabel(b.usage(now)),
	}
	if v.Incidents == nil {
		v.Incidents = []Incident{}
	}
	return v
}

func (b *briefer) clock(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(b.loc).Format("15:04")
}

// start launches the generation for hash unless the budget, the minimum
// gap or a generation already running stands in the way. It returns the
// state and note to show meanwhile.
func (b *briefer) start(hash string, all []Signal, now time.Time) (state, note string) {
	b.mu.Lock()
	if b.running {
		b.mu.Unlock()
		return "pending", "Nouveau briefing en cours…"
	}
	b.mu.Unlock()
	launch := false
	b.locked(func() {
		u := b.usage(now)
		var pending struct {
			Hash string    `json:"hash"`
			At   time.Time `json:"at"`
		}
		if b.readJSONFile("pending.json", &pending) && now.Sub(pending.At) < briefPendingTTL && !pending.At.After(now) {
			state, note = "pending", "Nouveau briefing en cours…"
			return
		}
		if u.Input+estimateTokens(all) > briefDailyInput || u.Output+briefMaxTokens > briefDailyOutput {
			state, note = "budget", "Budget IA du jour épuisé : briefing non mis à jour."
			return
		}
		if u.FailedHash == hash && !u.FailedAt.IsZero() && now.Sub(u.FailedAt) < briefRetry {
			state, note = "error", "Briefing en échec ("+u.LastError+"), nouvel essai après "+b.clock(u.FailedAt.Add(briefRetry))+"."
			return
		}
		if !u.LastCall.IsZero() && now.Sub(u.LastCall) < briefMinGap {
			state, note = "stale", "L'état a changé : nouveau briefing à la prochaine mise à jour après "+b.clock(u.LastCall.Add(briefMinGap))+"."
			return
		}
		if !b.roomToWrite() {
			state, note = "error", "Moins de 1,5 Go libres sur /home : briefing non mis à jour."
			return
		}
		// The tokens are counted before the call, so that a backend that
		// stops during it never leaves them uncounted; generate settles
		// the real use.
		u.LastCall = now
		u.Input += estimateTokens(all)
		u.Output += briefMaxTokens
		if err := b.writeJSONFile("usage.json", u); err != nil {
			state, note = "error", "Briefing non mis à jour : "+err.Error()
			return
		}
		pending.Hash, pending.At = hash, now
		_ = b.writeJSONFile("pending.json", pending)
		launch = true
	})
	if !launch {
		return state, note
	}
	b.mu.Lock()
	b.running = true
	b.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("brief: panic: %v", r)
			}
			b.mu.Lock()
			b.running = false
			b.mu.Unlock()
		}()
		b.generate(hash, all, now)
	}()
	return "pending", "Nouveau briefing en cours…"
}

func estimateTokens(all []Signal) int {
	return (len(briefSystem) + len(briefPrompt(all, time.UTC))) / 3
}

func (b *briefer) generate(hash string, all []Signal, started time.Time) {
	key := b.key()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	text, in, out, err := b.call(ctx, key, briefSystem, briefPrompt(all, b.loc))
	var doc briefDoc
	if err == nil {
		doc = briefDoc{Hash: hash, At: b.now(), Signals: len(all), Incidents: parseBrief(text, all, b.loc, b.now())}
		if len(doc.Incidents) == 0 {
			err = errors.New("réponse illisible")
		}
	}
	b.locked(func() {
		u := b.usage(started)
		u.Input += in - estimateTokens(all)
		u.Output += out - briefMaxTokens
		u.Input, u.Output = max(u.Input, 0), max(u.Output, 0)
		u.Calls++
		u.LastError, u.FailedHash, u.FailedAt = "", "", time.Time{}
		if err != nil {
			u.LastError = redact(err.Error(), 120)
			u.FailedHash, u.FailedAt = hash, b.now()
		}
		_ = b.writeJSONFile("usage.json", u)
		os.Remove(b.path("pending.json"))
		if err != nil {
			log.Printf("brief: %s", u.LastError)
			return
		}
		if werr := b.writeJSONFile("brief-"+hash+".json", doc); werr == nil {
			_ = b.writeJSONFile("last.json", doc)
		}
		b.prune()
	})
	if err == nil && b.done != nil {
		b.done(b.viewOf(doc, "ready", "", b.now()))
	}
}

// prune keeps the newest briefKeep briefings.
func (b *briefer) prune() {
	entries, _ := os.ReadDir(b.dir)
	type file struct {
		name string
		at   time.Time
	}
	var files []file
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "brief-") {
			continue
		}
		if info, err := e.Info(); err == nil {
			files = append(files, file{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].at.After(files[j].at) })
	for _, f := range files[min(len(files), briefKeep):] {
		os.Remove(b.path(f.name))
	}
}

// ---- prompt and answer

const briefSystem = `Tu aides un ingénieur SRE à lire l'état de son homelab sur une liseuse e-ink, sans rien taper.
Tu reçois des signaux numérotés (S1, S2…) : des objets en mauvaise santé vus par Kubernetes, Alertmanager, ArgoCD, GoAlert et la page de statut Kener, chacun avec un diagnostic déjà calculé et l'heure de début quand elle est connue.
Regroupe-les en 3 incidents au plus, du plus grave au moins grave. Un incident relie les signaux qui ont vraisemblablement la même origine (par exemple : nœud saturé ou injoignable, puis pods évincés ou en attente, puis alerte, puis application ArgoCD dégradée), dans l'ordre où ils se sont enchaînés. Un signal isolé peut former un incident à lui seul s'il est grave.
Règles :
- N'invente aucun objet, nom, heure ou chiffre absent des signaux.
- Ne propose aucune commande et aucune action à exécuter.
- "title" : 60 caractères au plus, en français, nomme ce qui ne va pas.
- "signals" : les identifiants des signaux de l'incident, dans l'ordre de l'enchaînement.
- "cause" : la cause probable en 110 caractères au plus, en français ; écris « probable » si tu n'en es pas sûr.
- "open" : l'identifiant du signal à ouvrir en premier pour enquêter (souvent l'origine).
Réponds uniquement par du JSON, sans texte autour :
{"incidents":[{"title":"...","signals":["S1","S4"],"cause":"...","open":"S1"}]}`

func briefPrompt(all []Signal, loc *time.Location) string {
	var sb strings.Builder
	for i, s := range all {
		fmt.Fprintf(&sb, "S%d | %s | %s | %s | %s", i+1, s.Source, s.Kind, qualified(s), s.Reason)
		if !s.Since.IsZero() {
			fmt.Fprintf(&sb, " | depuis %s", s.Since.In(loc).Format("2006-01-02 15:04"))
		}
		if s.Diag != "" {
			fmt.Fprintf(&sb, " | %s", s.Diag)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func qualified(s Signal) string {
	if s.NS != "" {
		return s.NS + "/" + s.Name
	}
	return s.Name
}

var briefJSON = regexp.MustCompile(`(?s)\{.*\}`)

// parseBrief reads the model's answer. Signal ids that do not exist are
// dropped, and an incident without a known signal is dropped.
func parseBrief(text string, all []Signal, loc *time.Location, now time.Time) []Incident {
	var raw struct {
		Incidents []struct {
			Title   string   `json:"title"`
			Signals []string `json:"signals"`
			Cause   string   `json:"cause"`
			Open    string   `json:"open"`
		} `json:"incidents"`
	}
	m := briefJSON.FindString(text)
	if m == "" || json.Unmarshal([]byte(m), &raw) != nil {
		return nil
	}
	lookup := func(id string) (Signal, bool) {
		n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(id), "S"))
		if err != nil || n < 1 || n > len(all) {
			return Signal{}, false
		}
		return all[n-1], true
	}
	out := []Incident{}
	for _, r := range raw.Incidents {
		if len(out) == 3 {
			break
		}
		var picked []Signal
		seen := map[string]bool{}
		for _, id := range r.Signals {
			if s, ok := lookup(id); ok && !seen[s.key()] {
				seen[s.key()] = true
				picked = append(picked, s)
			}
		}
		if len(picked) == 0 {
			continue
		}
		open, ok := lookup(r.Open)
		if !ok {
			open = picked[0]
		}
		title := redact(redactMarkup.ReplaceAllString(r.Title, " "), 70)
		if title == "" {
			title = picked[0].Kind + " " + picked[0].Name
		}
		out = append(out, Incident{
			Title: title,
			Steps: steps(picked, loc, now),
			Cause: redact(redactMarkup.ReplaceAllString(r.Cause, " "), 140),
			Open:  targetOf(open),
		})
	}
	return out
}

func targetOf(s Signal) *Target {
	return &Target{App: s.App, Ref: s.Ref, Kind: s.Kind, NS: s.NS, Name: s.Name}
}

// steps renders the signals of an incident, folding runs of the same kind
// and reason ("5 Pod Pending").
func steps(picked []Signal, loc *time.Location, now time.Time) []string {
	var out []string
	for i := 0; i < len(picked); {
		j := i + 1
		for j < len(picked) && picked[j].Kind == picked[i].Kind && picked[j].Reason == picked[i].Reason {
			j++
		}
		s := picked[i]
		reason := s.Reason
		if genericReason[reason] {
			reason = ""
		}
		var line string
		withDiag := j-i == 1 && s.Diag != ""
		if j-i == 1 {
			line = s.Kind + " " + s.Name
			if what := firstOf(clipRunes(s.Diag, 60), reason); what != "" {
				line += " : " + what
			}
		} else {
			line = strings.TrimSpace(fmt.Sprintf("%d %s %s", j-i, s.Kind, reason)) + " (" + s.Name + "…)"
		}
		// A diagnostic line already says since when.
		if since := earliest(picked[i:j]); !since.IsZero() && !withDiag {
			line += ", depuis " + frenchDate(since.In(loc), now)
		}
		out = append(out, clipRunes(line, 90))
		i = j
	}
	if len(out) > 5 {
		out = append(out[:4], fmt.Sprintf("et %d autres", len(out)-4))
	}
	return out
}

// genericReason marks the reasons that only key a signal; the steps do
// not print them.
var genericReason = map[string]bool{"problem": true, "unhealthy": true, "open": true}

func earliest(list []Signal) time.Time {
	var t time.Time
	for _, s := range list {
		if !s.Since.IsZero() && (t.IsZero() || s.Since.Before(t)) {
			t = s.Since
		}
	}
	return t
}

var frenchMonths = []string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}

// frenchDate writes a time as "13:57" when it is today, else "2 déc. 13:57".
func frenchDate(t, now time.Time) string {
	now = now.In(t.Location())
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return fmt.Sprintf("%d %s %s", t.Day(), frenchMonths[t.Month()-1], t.Format("15:04"))
}

func singleIncident(s Signal, loc *time.Location, now time.Time) Incident {
	inc := Incident{Title: s.Kind + " " + qualified(s), Steps: steps([]Signal{s}, loc, now), Open: targetOf(s)}
	if s.Diag != "" {
		inc.Cause = s.Diag
	}
	return inc
}

func (b *briefer) callAPI(ctx context.Context, key, system, prompt string) (string, int, int, error) {
	client := anthropic.NewClient(option.WithAPIKey(key), option.WithHTTPClient(b.http), option.WithMaxRetries(1))
	resp, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     briefModel,
		MaxTokens: briefMaxTokens,
		Thinking:  anthropic.ThinkingConfigParamUnion{OfDisabled: &anthropic.ThinkingConfigDisabledParam{}},
		System:    []anthropic.TextBlockParam{{Text: system}},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(prompt))},
	})
	if err != nil {
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			return "", 0, 0, fmt.Errorf("API Claude : HTTP %d", apiErr.StatusCode)
		}
		return "", 0, 0, errors.New("API Claude injoignable")
	}
	in, out := int(resp.Usage.InputTokens), int(resp.Usage.OutputTokens)
	if resp.StopReason == "refusal" {
		return "", in, out, errors.New("requête refusée par le modèle")
	}
	var sb strings.Builder
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			sb.WriteString(t.Text)
		}
	}
	return sb.String(), in, out, nil
}
