package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	// Bounds of the per-story store, offline pack and read documents
	// together. With the card cache (maxCardBytes) they make the app's
	// 300 MB share of the tablet's /home. Pinned stories are never evicted
	// but count in both.
	maxStoredStories = 300
	maxStoredBytes   = 295 << 20
	// A stored document younger than this is not fetched again by a pack.
	freshFor = 6 * time.Hour
	// Image files of a story that no document refers to are removed once
	// they are this old: a render may still be writing a younger one.
	orphanImageAge = 10 * time.Minute

	articleFile  = "article.json"
	commentsFile = "comments.json"
	storyFile    = "story.json"
	// Written instead of article.json when the linked page cannot be read
	// (HTTP error, PDF, no text). It never replaces a readable article.
	failedFile = "article-failed.json"

	// Free space every app leaves on the tablet's /home: nothing large is
	// written when it would drop below this.
	minFreeBytes = 1536 << 20
	// Space reserved for storing one story (article, images, comments).
	storyWriteBytes = 16 << 20
)

// storyStore keeps what is needed to read a story without network, one
// directory per story: story.json (the list row), article.json,
// comments.json and the article's rendered images.
type storyStore struct {
	dir      string
	pinsPath string
	// Bounds, see maxStoredStories and maxStoredBytes.
	maxStories int
	maxBytes   int64
	// Free space to leave on the file system, see minFreeBytes.
	minFree int64

	mu   sync.Mutex
	pins map[int]int64 // story id -> pinned at, Unix seconds; nil until loaded
}

func newStoryStore(cacheDir string) *storyStore {
	return &storyStore{
		dir:        filepath.Join(cacheDir, "docs"),
		pinsPath:   filepath.Join(cacheDir, "pins.json"),
		maxStories: maxStoredStories,
		maxBytes:   maxStoredBytes,
		minFree:    minFreeBytes,
	}
}

// storedStory is the list row of a story as last fetched.
type storedStory struct {
	Item      *item `json:"item"`
	FetchedAt int64 `json:"fetchedAt"`
}

func (s *storyStore) storyDir(id int) string {
	return filepath.Join(s.dir, strconv.Itoa(id))
}

// save writes v as name in the directory of story id, atomically.
func (s *storyStore) save(id int, name string, v any) error {
	return writeJSONAtomic(s.storyDir(id), name, v)
}

func (s *storyStore) load(id int, name string, v any) bool {
	data, err := os.ReadFile(filepath.Join(s.storyDir(id), name))
	if err != nil {
		return false
	}
	return json.Unmarshal(data, v) == nil
}

func (s *storyStore) has(id int, name string) bool {
	_, err := os.Stat(filepath.Join(s.storyDir(id), name))
	return err == nil
}

// touch marks a story as just used, so that eviction takes it last.
func (s *storyStore) touch(id int) {
	now := time.Now()
	os.Chtimes(s.storyDir(id), now, now)
}

func (s *storyStore) saveStory(it *item) error {
	return s.save(it.ID, storyFile, storedStory{Item: it, FetchedAt: time.Now().Unix()})
}

func (s *storyStore) loadStory(id int) (*item, bool) {
	var st storedStory
	if !s.load(id, storyFile, &st) || st.Item == nil {
		return nil, false
	}
	return st.Item, true
}

// availability tells what of a story can be read offline: "full" (article
// and comments), "comments" (comments only; the article could not be read
// or was not fetched), "article" (article only) or "".
func (s *storyStore) availability(id int) string {
	article, comments := s.has(id, articleFile), s.has(id, commentsFile)
	switch {
	case article && comments:
		return "full"
	case comments:
		return "comments"
	case article:
		return "article"
	}
	return ""
}

// fresh reports whether a document is stored, complete, younger than
// freshFor and, for an article, rendered for images of at most imgW by
// imgH pixels. A page that could not be read is fresh for as long.
func (s *storyStore) fresh(id int, name string, imgW, imgH int) bool {
	var d storedDoc
	if name == articleFile && !s.has(id, articleFile) {
		return s.load(id, failedFile, &d) && time.Since(time.Unix(d.SyncedAt, 0)) < freshFor
	}
	if !s.load(id, name, &d) || !d.Complete {
		return false
	}
	if time.Since(time.Unix(d.SyncedAt, 0)) >= freshFor {
		return false
	}
	return name != articleFile || (d.ImgW == imgW && d.ImgH == imgH)
}

// imagePath is where the image number n of a document goes. token keeps
// the names of two fetches of the same article apart: the frontend caches
// images by path.
func (s *storyStore) imagePath(id int, token string, n int) string {
	return filepath.Join(s.storyDir(id), token+"-"+strconv.Itoa(n)+".jpg")
}

func newImageToken() string {
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

// dropOrphanImages removes the image files of a story that the stored
// article does not refer to, once they are old enough not to be renders
// in progress.
func (s *storyStore) dropOrphanImages(id int) {
	var d storedDoc
	s.load(id, articleFile, &d)
	used := map[string]bool{}
	for _, name := range d.Images {
		used[name] = true
	}
	paths, _ := filepath.Glob(filepath.Join(s.storyDir(id), "*.jpg"))
	for _, p := range paths {
		if used[filepath.Base(p)] {
			continue
		}
		if info, err := os.Stat(p); err == nil && time.Since(info.ModTime()) > orphanImageAge {
			os.Remove(p)
		}
	}
}

// Pins.

func (s *storyStore) loadPinsLocked() {
	if s.pins != nil {
		return
	}
	s.pins = map[int]int64{}
	data, err := os.ReadFile(s.pinsPath)
	if err != nil {
		return
	}
	var stored map[string]int64
	if json.Unmarshal(data, &stored) != nil {
		return
	}
	for k, at := range stored {
		if id, err := strconv.Atoi(k); err == nil {
			s.pins[id] = at
		}
	}
}

func (s *storyStore) pinned(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadPinsLocked()
	_, ok := s.pins[id]
	return ok
}

var errPinLimit = errors.New("pinned stories already take half of the cache")

// setPinned pins or unpins a story and saves the pins. Pinning is refused
// once pinned stories take half of maxBytes, so that pins never push every
// other story out.
func (s *storyStore) setPinned(id int, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadPinsLocked()
	if on {
		if _, ok := s.pins[id]; !ok && s.pinnedBytesLocked() >= s.maxBytes/2 {
			return errPinLimit
		}
		if _, ok := s.pins[id]; !ok {
			s.pins[id] = time.Now().Unix()
		}
	} else {
		delete(s.pins, id)
	}
	stored := make(map[string]int64, len(s.pins))
	for id, at := range s.pins {
		stored[strconv.Itoa(id)] = at
	}
	return writeJSONAtomic(filepath.Dir(s.pinsPath), filepath.Base(s.pinsPath), stored)
}

func (s *storyStore) pinnedBytesLocked() int64 {
	var total int64
	for id := range s.pins {
		total += dirSize(s.storyDir(id))
	}
	return total
}

func dirSize(dir string) int64 {
	files, _ := os.ReadDir(dir)
	var total int64
	for _, f := range files {
		if fi, err := f.Info(); err == nil && fi.Mode().IsRegular() {
			total += fi.Size()
		}
	}
	return total
}

// pinnedIDs returns the pinned stories, the most recently pinned first.
func (s *storyStore) pinnedIDs() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadPinsLocked()
	ids := make([]int, 0, len(s.pins))
	for id := range s.pins {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if s.pins[ids[i]] != s.pins[ids[j]] {
			return s.pins[ids[i]] > s.pins[ids[j]]
		}
		return ids[i] < ids[j]
	})
	return ids
}

// prune keeps the store within its bounds by removing the least recently
// used story directories. Pinned stories, protected ones (open in the
// reader, part of a running pack) and the newest one are kept; they still
// count towards the bounds.
func (s *storyStore) prune(protected map[int]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadPinsLocked()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	type storyUsage struct {
		path   string
		size   int64
		used   int64
		pinned bool
	}
	stories := make([]storyUsage, 0, len(entries))
	var total int64
	for _, e := range entries {
		id, err := strconv.Atoi(e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		u := storyUsage{path: filepath.Join(s.dir, e.Name()), used: info.ModTime().UnixNano()}
		u.size = dirSize(u.path)
		_, u.pinned = s.pins[id]
		u.pinned = u.pinned || protected[id]
		total += u.size
		stories = append(stories, u)
	}
	// Newest first; eviction walks from the end.
	sort.Slice(stories, func(i, j int) bool { return stories[i].used > stories[j].used })
	count := len(stories)
	for i := len(stories) - 1; i > 0 && (count > s.maxStories || total > s.maxBytes); i-- {
		if stories[i].pinned {
			continue
		}
		if os.RemoveAll(stories[i].path) == nil {
			count--
			total -= stories[i].size
		}
	}
}

// usage returns the number of stored stories and their size in bytes.
func (s *storyStore) usage() (int, int64) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, 0
	}
	count := 0
	var total int64
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		count++
		total += dirSize(filepath.Join(s.dir, e.Name()))
	}
	return count, total
}

// roomFor reports whether need bytes can be written while leaving
// minFree bytes free. It answers true when the free space cannot be read.
func (s *storyStore) roomFor(need int64) bool {
	free := s.freeBytes()
	return free < 0 || free-need >= s.minFree
}

// freeBytes returns the space left for the store on its file system, or
// -1 when it cannot be read.
func (s *storyStore) freeBytes() int64 {
	dir := s.dir
	if _, err := os.Stat(dir); err != nil {
		dir = filepath.Dir(dir)
	}
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil {
		return -1
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

// writeJSONAtomic writes v as dir/name through a temporary file renamed in
// place, so that a reader never sees half a file.
func writeJSONAtomic(dir, name string, v any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), filepath.Join(dir, name))
	}
	if werr != nil {
		os.Remove(tmp.Name())
	}
	return werr
}

// removeLegacyDocs deletes doc-*.json files written by previous versions of
// the backend, which nothing reads.
func removeLegacyDocs(cacheDir string) {
	paths, _ := filepath.Glob(filepath.Join(cacheDir, "doc-*.json"))
	for _, p := range paths {
		if strings.HasPrefix(filepath.Base(p), "doc-") {
			os.Remove(p)
		}
	}
}
