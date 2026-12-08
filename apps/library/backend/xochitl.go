package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// xochitlDir is where xochitl keeps its documents.
func xochitlDir() string {
	if dir := os.Getenv("LIBRARY_RM_XOCHITL"); dir != "" {
		return dir
	}
	return "/home/root/.local/share/remarkable/xochitl"
}

// ---- USB web interface

// webInterfaceUp reports whether the USB web interface answers. xochitl
// binds it to 10.11.99.1 only, so it needs the USB cable as well as the
// setting.
func webInterfaceUp(base string) bool {
	c := http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := c.Get(base + "/documents/")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode < 500
}

// uploadToWebInterface posts the file like the browser page of the USB web
// interface does: one multipart field named "file". The body is built in a
// temporary file first, because xochitl's HTTP server rejects a chunked
// request ("invalid first line") and needs a Content-Length.
func uploadToWebInterface(ctx context.Context, base, path string) error {
	if !webInterfaceUp(base) {
		return errors.New("the USB web interface does not answer")
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	body, err := os.CreateTemp(filepath.Dir(path), ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(body.Name())
	defer body.Close()
	mw := multipart.NewWriter(body)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filepath.Base(path)))
	ct := typeEPUB
	if strings.HasSuffix(path, ".pdf") {
		ct = typePDF
	}
	h.Set("Content-Type", ct)
	part, err := mw.CreatePart(h)
	if err == nil {
		_, err = io.Copy(part, src)
	}
	if err == nil {
		err = mw.Close()
	}
	if err != nil {
		return err
	}
	size, err := body.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/upload", body)
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", base)
	req.Header.Set("Referer", base+"/")
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if err != nil {
		return fmt.Errorf("the web interface did not take the file (%s)", shortError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("the web interface refused the file (%s)", resp.Status)
	}
	return nil
}

// webInterfaceEnabled reports whether the USB web interface is switched on
// in xochitl's settings.
func webInterfaceEnabled() bool {
	raw, err := os.ReadFile(xochitlConf())
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "WebInterfaceEnabled=true" {
			return true
		}
	}
	return false
}

func xochitlConf() string {
	if v := os.Getenv("LIBRARY_RM_XOCHITL_CONF"); v != "" {
		return v
	}
	return "/home/root/.config/remarkable/xochitl.conf"
}

const usbAddress = "10.11.99.1"

// hasAddress reports whether an interface carries ip.
func hasAddress(ip string) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.String() == ip {
			return true
		}
	}
	return false
}

// borrowUSBAddress puts 10.11.99.1 on the loopback interface while the USB
// cable is out, so that the web interface xochitl bound to that address is
// reachable from the tablet itself. The returned function removes it.
func borrowUSBAddress() (func(), error) {
	if hasAddress(usbAddress) {
		return func() {}, nil
	}
	if out, err := exec.Command("ip", "addr", "add", usbAddress+"/32", "dev", "lo").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ip addr add: %v %s", err, strings.TrimSpace(string(out)))
	}
	log.Printf("added %s to lo for the web interface", usbAddress)
	return func() {
		if out, err := exec.Command("ip", "addr", "del", usbAddress+"/32", "dev", "lo").CombinedOutput(); err != nil {
			log.Printf("ip addr del: %v %s", err, strings.TrimSpace(string(out)))
			return
		}
		log.Printf("removed %s from lo", usbAddress)
	}, nil
}

// ---- writing a document into xochitl's storage

func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// writeDocument stores the file the way xochitl does: <uuid>.epub or .pdf,
// <uuid>.content, then <uuid>.metadata, which makes it a document. xochitl
// reads its folder when it starts, so the book shows after the next UI
// restart; deleting it from the library removes these files.
func writeDocument(dir, path, title string, authors []string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	fileType := strings.TrimPrefix(ext, ".")
	if fileType != "epub" && fileType != "pdf" {
		return "", fmt.Errorf("cannot store a %s file", fileType)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	id := newUUID()
	base := filepath.Join(dir, id)
	cleanup := func() {
		for _, s := range []string{ext, ".content", ".metadata"} {
			os.Remove(base + s)
		}
		os.Remove(base)
	}
	if err := moveFile(path, base+ext); err != nil {
		return "", err
	}
	if authors == nil {
		authors = []string{}
	}
	content := map[string]any{
		"coverPageNumber":  0,
		"documentMetadata": map[string]any{"title": title, "authors": authors},
		"extraMetadata":    map[string]any{},
		"fileType":         fileType,
		"fontName":         "",
		"lineHeight":       -1,
		"margins":          180,
		"orientation":      "portrait",
		"pageCount":        0,
		"sizeInBytes":      strconv.FormatInt(info.Size(), 10),
		"tags":             []string{},
		"textAlignment":    "justify",
		"textScale":        1,
	}
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	metadata := map[string]any{
		"createdTime":    now,
		"lastModified":   now,
		"lastOpened":     "0",
		"lastOpenedPage": 0,
		"new":            false,
		"parent":         "",
		"pinned":         false,
		"source":         "",
		"type":           "DocumentType",
		"visibleName":    title,
	}
	if err := writeJSONFile(base+".content", content); err != nil {
		cleanup()
		return "", err
	}
	if err := writeJSONFile(base+".metadata", metadata); err != nil {
		cleanup()
		return "", err
	}
	return id, nil
}

func writeJSONFile(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "    ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Remove(src)
}

// ---- books waiting for a UI restart

type pendingDoc struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	At    int64  `json:"at"`
}

// uiStart returns when the running xochitl started, or zero.
func uiStart() time.Time {
	if v := os.Getenv("LIBRARY_RM_UI_START"); v != "" {
		n, _ := strconv.ParseInt(v, 10, 64)
		return time.Unix(n, 0)
	}
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		comm, err := os.ReadFile(filepath.Join("/proc", e.Name(), "comm"))
		if err != nil || strings.TrimSpace(string(comm)) != "xochitl" {
			continue
		}
		return procStart(e.Name())
	}
	return time.Time{}
}

// procStart reads a process's start time from /proc/<pid>/stat and the
// boot time in /proc/stat.
func procStart(pid string) time.Time {
	raw, err := os.ReadFile(filepath.Join("/proc", pid, "stat"))
	if err != nil {
		return time.Time{}
	}
	s := string(raw)
	fields := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	if len(fields) < 20 {
		return time.Time{}
	}
	ticks, _ := strconv.ParseInt(fields[19], 10, 64)
	f, err := os.Open("/proc/stat")
	if err != nil {
		return time.Time{}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "btime "); ok {
			boot, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			// USER_HZ is 100 on this kernel.
			return time.Unix(boot, 0).Add(time.Duration(ticks) * 10 * time.Millisecond)
		}
	}
	return time.Time{}
}

// pending lists the books written since xochitl started, which it has not
// read yet.
func (s *store) pending() []pendingDoc {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readPending(uiStart())
}

func (s *store) readPending(since time.Time) []pendingDoc {
	var list, keep []pendingDoc
	raw, err := os.ReadFile(s.path("pending.json"))
	if err == nil {
		_ = json.Unmarshal(raw, &list)
	}
	for _, p := range list {
		if time.Unix(p.At, 0).After(since) {
			if _, err := os.Stat(filepath.Join(xochitlDir(), p.ID+".metadata")); err == nil {
				keep = append(keep, p)
			}
		}
	}
	return keep
}

func (s *store) addPending(p pendingDoc) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := append(s.readPending(uiStart()), p)
	if err := os.MkdirAll(s.home, 0o700); err != nil {
		return err
	}
	return writeJSONFile(s.path("pending.json"), list)
}
