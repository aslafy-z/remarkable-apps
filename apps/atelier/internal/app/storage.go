package app

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"atelier/internal/brush"
)

// Storage limits set for the shared tablet: Atelier may use 200 MB in all
// (drawings, undo spill, exports), and never writes when /home would drop
// below 1.5 GB free. Past either limit it refuses to write and says so; it
// never deletes drawings by itself.
const (
	Budget  = 200 << 20
	MinFree = 1536 << 20
)

// usage adds up everything Atelier wrote: its data directory, its PNG
// exports and the notebook PDFs it created.
func (a *App) usage() int64 {
	var n int64
	add := func(p string) {
		if fi, err := os.Stat(p); err == nil {
			n += fi.Size()
		}
	}
	filepath.WalkDir(a.cfg.DataDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	if a.cfg.ExportDir != "" {
		m, _ := filepath.Glob(filepath.Join(a.cfg.ExportDir, "atelier-*.png"))
		for _, p := range m {
			add(p)
		}
	}
	for _, id := range a.notebookIDs() {
		add(filepath.Join(a.cfg.NotebookDir, id+".pdf"))
	}
	return n
}

func (a *App) refreshUsage() { a.used.Store(a.usage()) }

func (a *App) freeBytes() int64 {
	if a.cfg.FreeBytes != nil {
		return a.cfg.FreeBytes()
	}
	var st syscall.Statfs_t
	dir := a.cfg.DataDir
	for dir != "" && dir != "/" {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		dir = filepath.Dir(dir)
	}
	if err := syscall.Statfs(dir, &st); err != nil {
		return 1 << 62
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

// room checks that n more bytes fit; otherwise it returns the message to
// show.
func (a *App) room(n int64) (bool, string) {
	if used := a.used.Load(); used+n > Budget {
		return false, fmt.Sprintf("Atelier plein : %d Mo sur 200. Supprimez des dessins (Dessins) ou des exports (Exporter).", (used+n)>>20)
	}
	if a.freeBytes()-n < MinFree {
		return false, "Moins de 1,5 Go libre sur la tablette : rien n'est enregistré."
	}
	return true, ""
}

func (a *App) notebooksPath() string { return filepath.Join(a.cfg.DataDir, "notebooks.txt") }

// notebookIDs lists the notebook documents Atelier created.
func (a *App) notebookIDs() []string {
	b, err := os.ReadFile(a.notebooksPath())
	if err != nil {
		return nil
	}
	return strings.Fields(string(b))
}

func (a *App) addNotebookID(id string) {
	f, err := os.OpenFile(a.notebooksPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		fmt.Fprintln(f, id)
		f.Close()
	}
}

// pngExports returns the PNG exports and their total size.
func (a *App) pngExports() ([]string, int64) {
	m, _ := filepath.Glob(filepath.Join(a.cfg.ExportDir, "atelier-*.png"))
	var n int64
	for _, p := range m {
		if fi, err := os.Stat(p); err == nil {
			n += fi.Size()
		}
	}
	return m, n
}

// logEntry is one line of a drawing's strokes.jsonl.
type logEntry struct {
	Op     string        `json:"op"` // stroke, undo, redo
	Stroke *brush.Record `json:"stroke,omitempty"`
}

// logOp appends to the drawing's stroke log, the input history kept apart
// from the pixels so other tools can replay or read the strokes.
func (a *App) logOp(e logEntry) {
	if a.cfg.DataDir == "" {
		return
	}
	b, _ := json.Marshal(e)
	if ok, _ := a.room(int64(len(b))); !ok {
		return
	}
	dir := filepath.Join(a.drawingsDir(), a.docID)
	if ensureDir(dir) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "strokes.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	f.Write(append(b, '\n'))
	f.Close()
	a.used.Add(int64(len(b) + 1))
}
