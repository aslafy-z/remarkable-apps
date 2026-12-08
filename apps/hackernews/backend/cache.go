package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultCacheDir = "/home/root/.cache/hackernews-rm"

// cacheDir is where the last good answers and the offline pack are kept
// between runs. HN_RM_CACHE_DIR overrides it.
func cacheDir() string {
	if dir := os.Getenv("HN_RM_CACHE_DIR"); dir != "" {
		return dir
	}
	return defaultCacheDir
}

// diskCache keeps small state files and the last good page of each feed as
// JSON files, so that the app still shows something when the network is
// down. Documents live in the storyStore.
type diskCache struct {
	dir string
}

// storedDoc is the stored form of an article or a comment thread.
type storedDoc struct {
	Title    string  `json:"title"`
	Source   string  `json:"source"`
	Blocks   []block `json:"blocks"`
	SyncedAt int64   `json:"syncedAt"`
	// Complete is set once every image of an article has been rendered or
	// has failed.
	Complete bool `json:"complete,omitempty"`
	// Largest image box the images were rendered for, in pixels.
	ImgW int `json:"imgw,omitempty"`
	ImgH int `json:"imgh,omitempty"`
	// File name, in the story's directory, of each rendered image by its
	// number in the blocks.
	Images map[int]string `json:"images,omitempty"`
	// Failed holds why the linked page could not be read. The document then
	// only says so; the comments of the story are stored apart.
	Failed string `json:"failed,omitempty"`
}

func storiesKey(feed string, offset int) string {
	return "stories-" + safeName(feed) + "-" + strconv.Itoa(offset)
}

// save writes v under name atomically.
func (d *diskCache) save(name string, v any) error {
	if d == nil {
		return nil
	}
	return writeJSONAtomic(d.dir, name+".json", v)
}

// load reads the payload saved under name. It reports false when there is
// none or it cannot be read.
func (d *diskCache) load(name string, v any) bool {
	if d == nil {
		return false
	}
	data, err := os.ReadFile(filepath.Join(d.dir, name+".json"))
	if err != nil {
		return false
	}
	return json.Unmarshal(data, v) == nil
}

// safeName keeps a request field usable in a file name.
func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, strings.ToLower(s))
}
