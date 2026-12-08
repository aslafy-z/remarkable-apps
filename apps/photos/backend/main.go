// Command entry is the on-device companion of the Immich photo viewer for
// the reMarkable 2. It keeps the API key, serves the phone pairing page on
// the local network, and turns Immich thumbnails and previews into dithered
// 16-level grey images sized for the e-ink panel.
//
// AppLoad starts it with the path of its control socket as the only
// argument. "serve" runs it without AppLoad (on a PC), "probe <url>" checks
// that the device can reach a server, "pair <url>" stores the API key read
// from standard input, "dither <in> <out> <w> <h> [fill|fit]" renders a
// local file, to measure the image path on the device.
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultPort = 8395

func main() {
	log.SetFlags(0)
	log.SetPrefix("[photos-rm] ")

	args := os.Args[1:]
	if len(args) >= 1 {
		switch args[0] {
		case "probe":
			if len(args) < 2 {
				log.Fatal("usage: entry probe <server url>")
			}
			os.Exit(probe(args[1]))
		case "pair":
			if len(args) < 2 {
				log.Fatal("usage: entry pair <server url>   (the API key is read from standard input)")
			}
			os.Exit(pairFromStdin(args[1]))
		case "dither":
			os.Exit(ditherFile(args[1:]))
		}
	}

	srv := newServer(homeDir(), cacheDir(), pinsDir(), port())
	if len(args) >= 1 && args[0] != "serve" {
		go watchAppLoad(args[0])
	}
	srv.run()
	// run never returns; if it ever did, the process must still not exit.
	for {
		time.Sleep(time.Hour)
	}
}

func homeDir() string {
	if dir := os.Getenv("PHOTOS_RM_HOME"); dir != "" {
		return dir
	}
	return "/home/root/.config/photos-rm"
}

func cacheDir() string {
	if dir := os.Getenv("PHOTOS_RM_CACHE"); dir != "" {
		return dir
	}
	return "/home/root/.cache/photos-rm"
}

// pinsDir holds the pinned collections, apart from the cache so that its
// trimming never touches them.
func pinsDir() string {
	if dir := os.Getenv("PHOTOS_RM_PINS"); dir != "" {
		return dir
	}
	return "/home/root/.local/share/photos-rm/pinned"
}

// pinCap is the total size of the pinned collections, 600 MB (the share
// of /home set for this app) unless PHOTOS_RM_PIN_CAP_MB says otherwise.
func pinCap() int64 {
	if n, err := strconv.Atoi(os.Getenv("PHOTOS_RM_PIN_CAP_MB")); err == nil && n > 0 {
		return int64(n) << 20
	}
	return defaultPinCap
}

const defaultPinCap = 600 << 20

func port() int {
	if v := os.Getenv("PHOTOS_RM_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultPort
}

// watchAppLoad keeps reading the AppLoad socket and never exits the
// companion: on firmware 3.24 with AppLoad 0.4.2, a backend that goes away
// makes AppLoad write to a dead socket, which crashed xochitl and rebooted
// the tablet (2026-12-02). The companion lives as long as the UI process.
func watchAppLoad(socket string) {
	c, err := dial(socket)
	if err != nil {
		log.Printf("appload socket: %v", err)
		return
	}
	log.Printf("appload socket: %s", watch(c))
}

// watch reads and ignores every AppLoad message, terminate requests
// included, and returns when the socket closes or fails.
func watch(c *conn) string {
	for {
		_, _, err := c.recv()
		if err == io.EOF {
			return "closed by AppLoad"
		}
		if err != nil {
			return err.Error()
		}
	}
}

// pairFromStdin stores a key without the phone, for a tablet reached over
// SSH. The key comes from standard input so that it never shows in a
// process list.
func pairFromStdin(rawServer string) int {
	server, err := normalizeServer(rawServer)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 4096))
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		fmt.Println("no API key on standard input")
		return 1
	}
	creds, err := verifyKey(server, strings.TrimSpace(string(raw)))
	if err == nil {
		err = newServer(homeDir(), cacheDir(), pinsDir(), 0).saveCredentials(creds)
	}
	if err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Printf("paired with %s as %s\n", creds.Server, creds.User)
	return 0
}

func probe(server string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(server, "/")+"/api/server/version", nil)
	if err != nil {
		fmt.Println("bad url:", err)
		return 1
	}
	start := time.Now()
	resp, err := upstream.Do(req)
	if err != nil {
		fmt.Println("unreachable:", err)
		return 1
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	fmt.Printf("%s in %s: %s\n", resp.Status, time.Since(start).Round(time.Millisecond), strings.TrimSpace(string(body)))
	fmt.Println("lan address:", lanAddress())
	return 0
}

func ditherFile(args []string) int {
	if len(args) < 4 {
		fmt.Println("usage: entry dither <in> <out.png> <w> <h> [fill|fit]")
		return 2
	}
	mode := "fit"
	if len(args) > 4 {
		mode = args[4]
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Println(err)
		return 1
	}
	start := time.Now()
	src, err := decodeGray(data)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	decoded := time.Since(start)
	img, err := render(src, mode, atoi(args[2], 1404), atoi(args[3], 1872), 1, 0.5, 0.5)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	rendered := time.Since(start)
	out, err := encodePNG(img)
	if err == nil {
		err = os.WriteFile(args[1], out, 0o644)
	}
	if err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Printf("%dx%d -> %dx%d: decode %s, render %s, total %s\n", src.Rect.Dx(), src.Rect.Dy(),
		img.Rect.Dx(), img.Rect.Dy(), decoded.Round(time.Millisecond), (rendered - decoded).Round(time.Millisecond),
		time.Since(start).Round(time.Millisecond))
	return 0
}
