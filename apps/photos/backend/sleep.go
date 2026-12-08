package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	screenWidth  = 1404
	screenHeight = 1872
)

// sleepScreen replaces the image the stock UI shows while the tablet
// sleeps. The first replacement copies the original to the companion's
// home, and restore puts that copy back, so the change is reversible. A
// firmware update also restores the original, since it rewrites the root
// partition.
type sleepScreen struct {
	target string
	backup string
	state  string
}

func defaultSleepScreen(home string) sleepScreen {
	target := "/usr/share/remarkable/suspended.png"
	// Lets a run on a PC write somewhere harmless.
	if t := os.Getenv("PHOTOS_RM_SLEEP_TARGET"); t != "" {
		target = t
	}
	return sleepScreen{
		target: target,
		backup: filepath.Join(home, "suspended.orig.png"),
		state:  filepath.Join(home, "sleep.json"),
	}
}

type sleepState struct {
	Asset string `json:"asset"`
	Date  string `json:"date,omitempty"`
	At    string `json:"at"`
}

func (s sleepScreen) status() map[string]any {
	out := map[string]any{"custom": false, "backup": fileExists(s.backup), "asset": ""}
	current, err1 := os.ReadFile(s.target)
	original, err2 := os.ReadFile(s.backup)
	if err1 == nil && err2 == nil && !bytes.Equal(current, original) {
		out["custom"] = true
		var st sleepState
		if raw, err := os.ReadFile(s.state); err == nil && json.Unmarshal(raw, &st) == nil {
			out["asset"] = st.Asset
			out["date"] = st.Date
		}
	}
	return out
}

func (s sleepScreen) set(data []byte, st sleepState) error {
	if !fileExists(s.target) {
		return fmt.Errorf("%s introuvable : ce firmware dessine son écran de veille autrement", s.target)
	}
	if !fileExists(s.backup) {
		if err := copyFile(s.target, s.backup); err != nil {
			return fmt.Errorf("impossible de garder une copie de l'original : %w", err)
		}
		log.Printf("sleep screen: original saved to %s", s.backup)
	}
	if err := enoughRoom(filepath.Dir(s.target), int64(len(data))+4<<20); err != nil {
		return err
	}
	if err := writeAtomic(s.target, data); err != nil {
		return err
	}
	raw, _ := json.Marshal(st)
	_ = os.WriteFile(s.state, raw, 0o600)
	return nil
}

func (s sleepScreen) restore() error {
	if !fileExists(s.backup) {
		return errors.New("aucun original gardé : cette app n'a jamais changé l'écran de veille")
	}
	if err := copyFile(s.backup, s.target); err != nil {
		return err
	}
	os.Remove(s.state)
	return nil
}

func (srv *server) handleSleep(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, srv.sleep.status())
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Action string `json:"action"`
		ID     string `json:"id"`
		Date   string `json:"date"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "bad request"})
		return
	}
	var err error
	switch req.Action {
	case "restore":
		err = srv.sleep.restore()
	case "set":
		if !validID(req.ID) {
			err = errors.New("bad id")
			break
		}
		if srv.client() == nil {
			err = errors.New("cette tablette n'est pas appairée")
			break
		}
		err = srv.setSleep(r.Context(), req.ID, req.Date)
	default:
		err = errors.New("unknown action")
	}
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": err.Error(), "sleep": srv.sleep.status()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sleep": srv.sleep.status()})
}

func (srv *server) setSleep(ctx context.Context, id, date string) error {
	src, err := srv.source(ctx, id, "fullsize")
	if err != nil {
		return err
	}
	img, err := render(src, "fill", screenWidth, screenHeight, 1, 0.5, 0.5)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return err
	}
	return srv.sleep.set(buf.Bytes(), sleepState{Asset: id, Date: date, At: time.Now().UTC().Format(time.RFC3339)})
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	return writeAtomic(dst, data)
}

// writeAtomic replaces path with data so that a reader never sees a half
// written file, keeping the mode of the file it replaces.
func writeAtomic(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp := filepath.Join(filepath.Dir(path), ".photos-rm."+filepath.Base(path)+".tmp")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// enoughRoom refuses to write on a nearly full file system: the root
// partition of the tablet has about 20 MB free.
func enoughRoom(dir string, need int64) error {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return err
	}
	free := int64(st.Bavail) * int64(st.Bsize)
	if free < need {
		return fmt.Errorf("pas assez de place sur la partition système (%s libres)", humanBytes(free))
	}
	return nil
}
