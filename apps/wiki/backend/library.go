package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// book is one ZIM file as the library view shows it.
type book struct {
	// File name without ".zim", the id the frontend uses.
	ID          string `json:"id"`
	Title       string `json:"title"`
	Short       string `json:"short"`
	Description string `json:"desc"`
	Language    string `json:"lang"`
	Date        string `json:"date"`
	Articles    int    `json:"articles"`
	Bytes       int64  `json:"bytes"`
	// Grayscale PNG of the ZIM illustration, "" when absent.
	Icon string `json:"icon,omitempty"`
	// Empty when the file opened; why it cannot be read otherwise.
	Error string `json:"error,omitempty"`
	// Accent-insensitive search index available.
	Indexed bool `json:"indexed"`
	// Why the index could not be built, "" otherwise.
	Note string `json:"note,omitempty"`

	// Size and modification time the cached metadata belongs to.
	Size  int64 `json:"size"`
	MTime int64 `json:"mtime"`
}

// library is the set of ZIM files in one directory. Files stay open once
// opened; metadata is cached on disk so that the library view does not
// decompress metadata clusters at every start.
type library struct {
	dir      string
	cacheDir string

	mu     sync.Mutex
	books  []book
	files  map[string]*zimFile
	index  map[string]*foldIndex
	loaded bool
	// Index builds run one at a time, in the background.
	building bool
}

func newLibrary(dir, cacheDir string) *library {
	return &library{dir: dir, cacheDir: cacheDir, files: map[string]*zimFile{}, index: map[string]*foldIndex{}}
}

func (l *library) cachePath() string { return filepath.Join(l.cacheDir, "library.json") }

// scan lists the ZIM files and refreshes the metadata of new or changed
// ones. It is cheap when nothing changed: one stat per file.
func (l *library) scan() []book {
	l.mu.Lock()
	defer l.mu.Unlock()
	cached := map[string]book{}
	if data, err := os.ReadFile(l.cachePath()); err == nil {
		var old []book
		if json.Unmarshal(data, &old) == nil {
			for _, b := range old {
				cached[b.ID] = b
			}
		}
	}
	paths, _ := filepath.Glob(filepath.Join(l.dir, "*.zim"))
	var books []book
	changed := false
	for _, p := range paths {
		id := strings.TrimSuffix(filepath.Base(p), ".zim")
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		b, ok := cached[id]
		if !ok || b.Size != st.Size() || b.MTime != st.ModTime().Unix() || b.Error != "" {
			b = l.describe(id, p, st)
			changed = true
		}
		b.Indexed = l.indexPath(b) != ""
		books = append(books, b)
	}
	sort.Slice(books, func(i, j int) bool { return books[i].Title < books[j].Title })
	if changed || len(books) != len(cached) {
		if data, err := json.Marshal(books); err == nil {
			os.MkdirAll(l.cacheDir, 0o755)
			writeFileAtomic(l.cachePath(), data)
		}
	}
	l.books = books
	l.loaded = true
	return append([]book(nil), books...)
}

// describe reads the metadata of one file.
func (l *library) describe(id, path string, st os.FileInfo) book {
	b := book{ID: id, Title: id, Short: id, Bytes: st.Size(), Size: st.Size(), MTime: st.ModTime().Unix()}
	z, err := l.openLocked(id)
	if err != nil {
		b.Error = "illisible : " + strings.TrimPrefix(err.Error(), path+": ")
		return b
	}
	if t := z.metadata("Title"); t != "" {
		b.Title = t
		// "Informatique par Wikipédia" reads "Informatique" on a button.
		b.Short = strings.TrimSuffix(t, " par Wikipédia")
	}
	b.Description = z.metadata("Description")
	b.Language = z.metadata("Language")
	b.Date = z.metadata("Date")
	b.Articles = z.articleCount()
	if _, err := z.mainEntry(); err != nil {
		if _, err := z.titleAt(0); err != nil {
			b.Error = "aucun article lisible"
		}
	}
	if icon := z.metadataBytes("Illustration_48x48@1"); icon != nil {
		if p, err := l.writeIcon(id, icon); err == nil {
			b.Icon = p
		}
	}
	return b
}

func (l *library) writeIcon(id string, data []byte) (string, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	bounds := img.Bounds()
	gray := image.NewGray(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			// Composite on white.
			white := 0xffff - a
			lum := (299*(r+white) + 587*(g+white) + 114*(b+white)) / 1000
			gray.Pix[(y-bounds.Min.Y)*gray.Stride+(x-bounds.Min.X)] = uint8(min(lum, 0xffff) >> 8)
		}
	}
	dir := filepath.Join(l.cacheDir, "icons")
	os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, id+".png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, gray); err != nil {
		return "", err
	}
	return p, writeFileAtomic(p, buf.Bytes())
}

// open returns the open archive of a book.
func (l *library) open(id string) (*zimFile, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.openLocked(id)
}

func (l *library) openLocked(id string) (*zimFile, error) {
	if z, ok := l.files[id]; ok {
		return z, nil
	}
	if strings.ContainsAny(id, "/\\") || id == "" {
		return nil, errNotFound
	}
	z, err := openZim(filepath.Join(l.dir, id+".zim"))
	if err != nil {
		return nil, err
	}
	l.files[id] = z
	return z, nil
}

// list returns the books, scanning the directory on first use.
func (l *library) list() []book {
	l.mu.Lock()
	loaded := l.loaded
	books := append([]book(nil), l.books...)
	l.mu.Unlock()
	if !loaded {
		return l.scan()
	}
	return books
}

func (l *library) get(id string) (book, bool) {
	for _, b := range l.list() {
		if b.ID == id {
			return b, true
		}
	}
	return book{}, false
}

// indexPath returns the folded title index of a book: next to the ZIM
// file when it was shipped with it, else in the cache. "" when none.
func (l *library) indexPath(b book) string {
	for _, p := range []string{
		filepath.Join(l.dir, b.ID+".idx"),
		l.builtIndexPath(b),
	} {
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
	}
	return ""
}

func (l *library) builtIndexPath(b book) string {
	return filepath.Join(l.cacheDir, "index", b.ID+"-"+itoa(int(b.Size%1_000_000_007))+".idx")
}

// foldIndex returns the open search index of a book, nil when it has none
// yet.
func (l *library) foldIndex(b book) *foldIndex {
	l.mu.Lock()
	defer l.mu.Unlock()
	if x, ok := l.index[b.ID]; ok {
		return x
	}
	p := l.indexPath(b)
	if p == "" {
		return nil
	}
	x, err := openFoldIndex(p)
	if err != nil {
		log.Printf("index %s: %v", p, err)
		return nil
	}
	l.index[b.ID] = x
	return x
}

// buildMissingIndexes builds, one after the other in the background, the
// search index of every book that lacks one.
func (l *library) buildMissingIndexes() {
	l.mu.Lock()
	if l.building {
		l.mu.Unlock()
		return
	}
	l.building = true
	l.mu.Unlock()
	go func() {
		defer func() {
			if p := recover(); p != nil {
				log.Printf("index build: panic: %v", p)
			}
			l.mu.Lock()
			l.building = false
			l.mu.Unlock()
		}()
		for _, b := range l.list() {
			if b.Error != "" || l.indexPath(b) != "" {
				continue
			}
			z, err := l.open(b.ID)
			if err != nil {
				continue
			}
			p := l.builtIndexPath(b)
			// An index holds about 30 bytes per article.
			if err := ensureRoom(filepath.Dir(p), int64(b.Articles)*40); err != nil {
				log.Printf("index %s: %v", b.ID, err)
				l.setNote(b.ID, "sans index : espace insuffisant")
				continue
			}
			start := time.Now()
			n, err := buildFoldIndex(z, p)
			if err != nil {
				log.Printf("index %s: %v", b.ID, err)
				continue
			}
			log.Printf("index %s: %d titles in %v", b.ID, n, time.Since(start).Round(time.Millisecond))
			l.mu.Lock()
			for i := range l.books {
				if l.books[i].ID == b.ID {
					l.books[i].Indexed = true
				}
			}
			l.mu.Unlock()
		}
	}()
}

func (l *library) setNote(id, note string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.books {
		if l.books[i].ID == id {
			l.books[i].Note = note
		}
	}
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
