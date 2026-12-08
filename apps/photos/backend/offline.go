package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"
)

// offline keeps the last good answer of a JSON route on the tablet and
// serves it again when Immich cannot be reached, so the app opens with the
// last library it saw. Every answer carries "synced" (when its data came
// from Immich) and "offline" (true when it is a stored copy).
func (s *server) offline(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := answerKey(r.URL.Path, r.URL.Query())
		// Just after Immich failed, a pinned collection opens at once
		// instead of waiting for the network to fail again.
		if s.recentlyOffline() {
			if stored, ok := s.pins.answer(key); ok {
				writeRaw(w, http.StatusOK, stamp(stored.Body, stored.At, true))
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), jsonTimeout)
		defer cancel()
		rec := httptest.NewRecorder()
		next(rec, r.WithContext(ctx))
		path := s.offlinePath(key)
		offline := unreachable(rec)
		if !offline {
			// Immich answered, even if to refuse: the network is back.
			s.onlineAgain()
		}
		if rec.Code == http.StatusOK {
			now := time.Now()
			body := stamp(rec.Body.Bytes(), now, false)
			raw, _ := json.Marshal(storedAnswer{At: now, Body: rec.Body.Bytes()})
			if os.MkdirAll(filepath.Dir(path), 0o700) == nil && os.WriteFile(path, raw, 0o600) == nil {
				pruneDir(filepath.Dir(path), maxOfflineFiles, maxOfflineBytes)
			}
			writeRaw(w, http.StatusOK, body)
			return
		}
		if offline {
			s.markOffline()
			// A pinned collection's copy is never pruned: it comes first.
			if stored, ok := s.pins.answer(key); ok {
				writeRaw(w, http.StatusOK, stamp(stored.Body, stored.At, true))
				return
			}
			var stored storedAnswer
			if raw, err := os.ReadFile(path); err == nil && json.Unmarshal(raw, &stored) == nil {
				writeRaw(w, http.StatusOK, stamp(stored.Body, stored.At, true))
				return
			}
		}
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	}
}

// jsonTimeout bounds a list asked by the frontend: on a plane's Wi-Fi a
// request can hang until the client's own 60 s timeout.
var jsonTimeout = 15 * time.Second

// Bounds of the stored answers: one file per route and query (months,
// buckets, searches), the most recent kept.
const (
	maxOfflineFiles = 300
	maxOfflineBytes = 30 << 20
)

type storedAnswer struct {
	At   time.Time       `json:"at"`
	Body json.RawMessage `json:"body"`
}

func (s *server) offlineDir() string { return filepath.Join(s.home, "offline") }

func (s *server) offlinePath(key string) string {
	return filepath.Join(s.offlineDir(), hashName(key)+".json")
}

// unreachable tells a network or server failure, worth a stored copy, from
// a refused key or a bad request, which the user must see.
func unreachable(rec *httptest.ResponseRecorder) bool {
	if rec.Code != http.StatusBadGateway {
		return false
	}
	var e struct {
		Code   string `json:"code"`
		Status int    `json:"status"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &e) != nil {
		return false
	}
	return offlineError(&upstreamError{code: e.Code, status: e.Status})
}

// offlineError tells a failure to reach Immich (no network, a timeout, a
// server error, or a captive portal's redirect or page in place of the
// API) from a refusal by Immich.
func offlineError(e *upstreamError) bool {
	switch e.code {
	case "unreachable", "bad_answer":
		return true
	case "upstream":
		return e.status >= 500 || (e.status >= 300 && e.status < 400)
	}
	return false
}

// stamp adds the sync time to a JSON object.
func stamp(body []byte, at time.Time, offline bool) []byte {
	var obj map[string]any
	if json.Unmarshal(body, &obj) != nil {
		return body
	}
	obj["synced"] = syncLabel(at)
	obj["offline"] = offline
	out, err := json.Marshal(obj)
	if err != nil {
		return body
	}
	return out
}

// monthsFR are the abbreviated month names of the French interface.
var monthsFR = [...]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}

// syncLabel formats when data came from Immich: "15:04" today, "2 déc.
// 15:04" on another day, in the tablet's time zone.
func syncLabel(at time.Time) string {
	local := at.Local()
	y1, m1, d1 := local.Date()
	if y2, m2, d2 := time.Now().Local().Date(); y1 != y2 || m1 != m2 || d1 != d2 {
		return fmt.Sprintf("%d %s %s", d1, monthsFR[m1-1], local.Format("15:04"))
	}
	return local.Format("15:04")
}

func writeRaw(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(bytes.TrimSpace(body))
}
