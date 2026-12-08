package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// Headers that tell the frontend where an answer comes from. JSON objects
// also carry the same facts as the "offline" and "syncedAt" fields.
const (
	offlineHeader  = "X-Streamline-Offline"
	syncedAtHeader = "X-Streamline-Synced-At"
)

// Bounds of the answers kept for offline use: per answer, and per
// application variant (one cache directory each).
const (
	maxCachedBody  = 8 << 20
	maxCachedFiles = 200
	maxCacheBytes  = 40 << 20
)

// cachedAnswer is the last good answer of one read request.
type cachedAnswer struct {
	SyncedAt    int64           `json:"syncedAt"`
	ContentType string          `json:"contentType"`
	Body        json.RawMessage `json:"body"`
}

// cacheFile names the copy of one request: the server and the path with its
// query, hashed.
func (s *server) cacheFile(serverURL, pathQuery string) string {
	sum := sha256.Sum256([]byte(serverURL + "\n" + pathQuery))
	return filepath.Join(s.cacheDir(), hex.EncodeToString(sum[:])+".json")
}

// cacheDir holds this instance's copies. Each port has its own, so that two
// variants of the application never share files.
func (s *server) cacheDir() string {
	return filepath.Join(s.cacheRoot, strconv.Itoa(s.port))
}

func (s *server) loadCached(file string) (cachedAnswer, bool) {
	var a cachedAnswer
	raw, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(raw, &a) != nil || len(a.Body) == 0 {
		return cachedAnswer{}, false
	}
	return a, true
}

// storeCached writes the copy atomically: a reader sees the old or the new
// file, never a partial one.
func (s *server) storeCached(file string, a cachedAnswer) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), file)
	}
	if werr != nil {
		os.Remove(tmp.Name())
		return werr
	}
	pruneDir(filepath.Dir(file), maxCachedFiles, maxCacheBytes)
	return nil
}

// clearCache drops the copies of every variant: they belong to the
// credentials that were just replaced or removed.
func (s *server) clearCache() {
	_ = os.RemoveAll(s.cacheRoot)
}

// writeStamped answers with a JSON body marked fresh or served from the
// cache.
func writeStamped(w http.ResponseWriter, contentType string, body []byte, offline bool, syncedAt int64) {
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set(offlineHeader, strconv.FormatBool(offline))
	w.Header().Set(syncedAtHeader, strconv.FormatInt(syncedAt, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(stamp(body, offline, syncedAt))
}

// stamp adds "offline" and "syncedAt" to a JSON object. Any other JSON value
// is returned as is; the headers carry the same facts.
func stamp(body []byte, offline bool, syncedAt int64) []byte {
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil || obj == nil {
		return body
	}
	obj["offline"] = json.RawMessage(strconv.FormatBool(offline))
	obj["syncedAt"] = json.RawMessage(strconv.FormatInt(syncedAt, 10))
	out, err := json.Marshal(obj)
	if err != nil {
		return body
	}
	return out
}
