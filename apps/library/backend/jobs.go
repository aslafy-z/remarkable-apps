package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// A job downloads one book file into the inbox, then hands it to xochitl.
//
// Two ways into the stock library, tried in this order:
//   - native: the frontend runs inside xochitl and calls its document
//     importer on the downloaded file (the job waits in state "ready");
//   - web: the USB web interface's upload endpoint on the tablet itself,
//     when it is switched on.
type Job struct {
	ID       string   `json:"id"`
	Catalog  string   `json:"catalog"`
	Book     string   `json:"book"`
	Title    string   `json:"title"`
	Authors  []string `json:"authors,omitempty"`
	Format   string   `json:"format"`
	State    string   `json:"state"` // downloading, ready, importing, done, failed
	Received int64    `json:"received"`
	Size     int64    `json:"size"`
	Path     string   `json:"path,omitempty"`
	Method   string   `json:"method,omitempty"`
	Message  string   `json:"message,omitempty"`
	Started  int64    `json:"started"`
	Document string   `json:"document,omitempty"`

	href   string
	native bool
}

type jobs struct {
	store *store
	inbox string
	web   string
	// How long a document may take to show up in xochitl's storage.
	confirmWait time.Duration
	// Whether to put the USB address on the loopback when the cable is out
	// (on the tablet only).
	borrow bool

	mu   sync.Mutex
	list []*Job
	seq  int
}

func newJobs(s *store, inbox string) *jobs {
	j := &jobs{store: s, inbox: inbox, web: webInterface(), confirmWait: 90 * time.Second, borrow: os.Getenv("LIBRARY_RM_WEB") == ""}
	j.prune()
	return j
}

// webInterface is the USB web interface's address as seen from the tablet.
func webInterface() string {
	if v := os.Getenv("LIBRARY_RM_WEB"); v != "" {
		return v
	}
	return "http://10.11.99.1"
}

// prune removes inbox files left by earlier runs. xochitl has copied them
// into its own storage by then.
func (j *jobs) prune() {
	entries, err := os.ReadDir(j.inbox)
	if err != nil {
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			os.Remove(filepath.Join(j.inbox, e.Name()))
		}
	}
}

type downloadRequest struct {
	Catalog string   `json:"catalog"`
	Book    string   `json:"book"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
	Href    string   `json:"href"`
	Type    string   `json:"type"`
	Native  bool     `json:"native"`
}

func (j *jobs) start(req downloadRequest) (*Job, error) {
	c, ok := j.store.catalog(req.Catalog)
	if !ok {
		return nil, errors.New("this catalog is not paired")
	}
	if !importable(req.Type) {
		return nil, fmt.Errorf("the tablet only opens EPUB and PDF, not %s", formatLabel(req.Type))
	}
	if !sameOrigin(c.URL, req.Href) {
		return nil, errors.New("that file is not on the catalog's server")
	}
	j.mu.Lock()
	for _, other := range j.list {
		if other.href == req.Href && (other.State == "downloading" || other.State == "ready" || other.State == "importing") {
			j.mu.Unlock()
			return other, nil
		}
	}
	j.seq++
	job := &Job{
		ID: fmt.Sprintf("%d-%d", time.Now().Unix(), j.seq), Catalog: c.ID, Book: req.Book,
		Title: firstNonEmpty(req.Title, "Untitled"), Authors: req.Authors, Format: formatLabel(req.Type),
		State: "downloading", Started: time.Now().Unix(), href: req.Href, native: req.Native,
	}
	j.list = append(j.list, job)
	if len(j.list) > 30 {
		j.list = j.list[len(j.list)-30:]
	}
	j.mu.Unlock()
	go j.run(c, job)
	return job, nil
}

func (j *jobs) update(job *Job, f func(*Job)) {
	j.mu.Lock()
	f(job)
	j.mu.Unlock()
}

func (j *jobs) snapshot() []Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]Job, 0, len(j.list))
	for i := len(j.list) - 1; i >= 0; i-- {
		out = append(out, *j.list[i])
	}
	return out
}

func (j *jobs) find(id string) *Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, job := range j.list {
		if job.ID == id {
			return job
		}
	}
	return nil
}

func (j *jobs) fail(job *Job, err error) {
	log.Printf("download %q: %v", job.Title, err)
	j.update(job, func(x *Job) { x.State = "failed"; x.Message = err.Error() })
}

func (j *jobs) run(c Catalog, job *Job) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	path, err := j.download(ctx, c, job)
	if err != nil {
		j.fail(job, err)
		return
	}
	j.update(job, func(x *Job) { x.Path = path })
	if job.native {
		// The frontend imports it and reports back through finish().
		j.update(job, func(x *Job) { x.State = "ready"; x.Method = "native" })
		return
	}
	up := webInterfaceUp(j.web)
	if !up && j.borrow && webInterfaceEnabled() {
		release, err := borrowUSBAddress()
		if err != nil {
			log.Printf("web interface without USB: %v", err)
		} else {
			defer release()
			up = webInterfaceUp(j.web)
			log.Printf("web interface without USB cable: answering=%v", up)
		}
	}
	if up {
		j.update(job, func(x *Job) { x.State = "importing"; x.Method = "web" })
		err := uploadToWebInterface(ctx, j.web, path)
		if err == nil {
			j.confirm(job, "web")
			return
		}
		log.Printf("web interface: %v; writing the document instead", err)
	}
	j.storeDocument(job)
}

// storeDocument writes the document into xochitl's folder; it shows in the library
// after the next UI restart.
func (j *jobs) storeDocument(job *Job) {
	id, err := writeDocument(xochitlDir(), job.Path, job.Title, job.Authors)
	if err != nil {
		j.fail(job, fmt.Errorf("could not add the book to the library: %w", err))
		return
	}
	if err := j.store.addPending(pendingDoc{ID: id, Title: job.Title, At: time.Now().Unix()}); err != nil {
		log.Printf("pending: %v", err)
	}
	j.update(job, func(x *Job) {
		x.Document = id
		x.Path = ""
		x.Message = "Saved; it shows in the library after the next restart of the tablet UI."
	})
	j.update(job, func(x *Job) { x.State = "done"; x.Method = "files" })
	log.Printf("stored %q (%s) as %s, visible after the next UI restart", job.Title, job.Format, id)
	if err := j.store.remember(job); err != nil {
		log.Printf("history: %v", err)
	}
}

// finish records the frontend's result for a native import.
func (j *jobs) finish(id string, ok bool, message string) error {
	job := j.find(id)
	if job == nil {
		return errors.New("unknown download")
	}
	if !ok {
		log.Printf("native import of %q: %s; writing the document instead", job.Title, message)
		go j.storeDocument(job)
		return nil
	}
	j.update(job, func(x *Job) { x.State = "importing"; x.Method = "native" })
	go j.confirm(job, "native")
	return nil
}

// confirm waits until xochitl has written the document's metadata, so that
// "done" means the book is in the stock library.
func (j *jobs) confirm(job *Job, method string) {
	names := map[string]bool{strings.TrimSuffix(filepath.Base(job.Path), filepath.Ext(job.Path)): true, job.Title: true}
	since := time.Unix(job.Started, 0).Add(-5 * time.Second)
	deadline := time.Now().Add(j.confirmWait)
	for {
		if uuid := findDocument(xochitlDir(), names, since); uuid != "" {
			j.update(job, func(x *Job) { x.Document = uuid })
			j.done(job, method)
			return
		}
		if time.Now().After(deadline) {
			j.fail(job, errors.New("xochitl took the file but the book did not appear in its library"))
			return
		}
		time.Sleep(time.Second)
	}
}

// findDocument returns the id of a document named like one of names whose
// metadata was written after since.
func findDocument(dir string, names map[string]bool, since time.Time) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".metadata") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().Before(since) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var m struct {
			VisibleName string `json:"visibleName"`
			Deleted     bool   `json:"deleted"`
			Parent      string `json:"parent"`
		}
		if json.Unmarshal(raw, &m) != nil || m.Deleted || m.Parent == "trash" {
			continue
		}
		if names[m.VisibleName] {
			return strings.TrimSuffix(e.Name(), ".metadata")
		}
	}
	return ""
}

func (j *jobs) done(job *Job, method string) {
	j.update(job, func(x *Job) { x.State = "done"; x.Method = method; x.Message = "" })
	log.Printf("imported %q (%s) through %s", job.Title, job.Format, method)
	if err := j.store.remember(job); err != nil {
		log.Printf("history: %v", err)
	}
}

func (j *jobs) download(ctx context.Context, c Catalog, job *Job) (string, error) {
	resp, err := open(ctx, c, job.href, "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	j.update(job, func(x *Job) { x.Size = resp.ContentLength })
	if err := os.MkdirAll(j.inbox, 0o755); err != nil {
		return "", err
	}
	ext := ".epub"
	if job.Format == "PDF" {
		ext = ".pdf"
	}
	// xochitl names the document after the file.
	path := filepath.Join(j.inbox, fileName(job.Title)+ext)
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	buf := make([]byte, 64<<10)
	var total int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				os.Remove(tmp)
				return "", err
			}
			total += int64(n)
			j.update(job, func(x *Job) { x.Received = total })
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmp)
			return "", fmt.Errorf("download interrupted (%s)", shortError(rerr))
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := checkMagic(tmp, job.Format); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return path, os.Rename(tmp, path)
}

// checkMagic refuses a login page or an error saved under a book's name.
func checkMagic(path, format string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 5)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch {
	case format == "PDF" && bytes.HasPrefix(head, []byte("%PDF")):
		return nil
	case format == "EPUB" && bytes.HasPrefix(head, []byte("PK")):
		return nil
	}
	return fmt.Errorf("the server did not send a %s file", format)
}

// fileName turns a title into a safe file name that keeps accents.
func fileName(title string) string {
	var b strings.Builder
	for _, r := range title {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '"' || r == '*' || r == '?' || r == '<' || r == '>' || r == '|':
			b.WriteRune(' ')
		case unicode.IsControl(r):
		default:
			b.WriteRune(r)
		}
	}
	name := strings.Join(strings.Fields(b.String()), " ")
	name = strings.TrimLeft(name, ".")
	if len(name) > 120 {
		name = strings.TrimSpace(string([]rune(name)[:100]))
	}
	if name == "" {
		name = "Book"
	}
	return name
}

// ---- history of imported books, to mark them in the lists

type imported struct {
	Title  string `json:"title"`
	Format string `json:"format"`
	At     int64  `json:"at"`
}

func historyKey(catalog, book string) string { return catalog + "|" + book }

func (s *store) history() map[string]imported {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readHistory()
}

func (s *store) readHistory() map[string]imported {
	h := map[string]imported{}
	raw, err := os.ReadFile(s.path("history.json"))
	if err == nil {
		_ = json.Unmarshal(raw, &h)
	}
	return h
}

func (s *store) remember(job *Job) error {
	if job.Book == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.readHistory()
	h[historyKey(job.Catalog, job.Book)] = imported{Title: job.Title, Format: job.Format, At: time.Now().Unix()}
	if len(h) > 2000 {
		keys := make([]string, 0, len(h))
		for k := range h {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(a, b int) bool { return h[keys[a]].At < h[keys[b]].At })
		for _, k := range keys[:len(h)-2000] {
			delete(h, k)
		}
	}
	if err := os.MkdirAll(s.home, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(h)
	if err != nil {
		return err
	}
	tmp := s.path("history.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path("history.json"))
}
