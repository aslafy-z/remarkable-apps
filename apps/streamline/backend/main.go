// Command entry is the on-device companion of the Streamline reMarkable
// client. It keeps the API key, serves the phone pairing page on the local
// network and relays the frontend's API calls to the Streamline server.
//
// AppLoad starts it with the path of its control socket as the only
// argument. "serve" runs it without AppLoad (on a PC), "probe <url>" checks
// that the device can reach a server, "pair <url>" stores the API key read
// from standard input.
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultPort = 8377

func main() {
	log.SetFlags(0)
	log.SetPrefix("[streamline-rm] ")

	args := os.Args[1:]
	if len(args) >= 1 && args[0] == "probe" {
		if len(args) < 2 {
			log.Fatal("usage: entry probe <server url>")
		}
		os.Exit(probe(args[1]))
	}

	if len(args) >= 1 && args[0] == "pair" {
		if len(args) < 2 {
			log.Fatal("usage: entry pair <server url>   (the API key is read from standard input)")
		}
		os.Exit(pairFromStdin(args[1]))
	}

	srv := newServer(homeDir(), port())
	if len(args) >= 1 && args[0] != "serve" {
		go watchAppLoad(args[0])
	}
	if err := srv.run(); err != nil {
		log.Printf("http server: %v", err)
	}
	park()
}

// listenRetry is how long the companion waits before trying a taken port
// again.
var listenRetry = 5 * time.Second

// park keeps the process alive once it has nothing left to do: AppLoad
// crashes xochitl when a backend exits, so the backend lives until the
// next UI restart.
func park() {
	for {
		time.Sleep(time.Hour)
	}
}

// homeDir is where the credentials and the default server URL live. It is
// shared by every variant of the application installed on the tablet.
func homeDir() string {
	if dir := os.Getenv("STREAMLINE_RM_HOME"); dir != "" {
		return dir
	}
	return "/home/root/.config/streamline-rm"
}

// port reads the listening port from the environment, then from the "port"
// file beside the manifest, so that two variants never share a port.
func port() int {
	if v := os.Getenv("STREAMLINE_RM_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	if exe, err := os.Executable(); err == nil {
		file := filepath.Join(filepath.Dir(filepath.Dir(exe)), "port")
		if raw, err := os.ReadFile(file); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
				return n
			}
		}
	}
	return defaultPort
}

// watchAppLoad stays connected to AppLoad while the socket lasts. The
// frontend talks to the companion over HTTP, so no AppLoad message needs a
// reply; the HTTP server keeps running after the socket ends.
func watchAppLoad(socket string) {
	c, err := dial(socket)
	if err != nil {
		log.Printf("appload socket: %v", err)
		return
	}
	defer c.close()
	err = readAppLoad(c, func(int32, []byte) {})
	log.Printf("appload socket closed: %v", err)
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
		err = newServer(homeDir(), 0).saveCredentials(creds)
	}
	if err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Printf("paired with %s as %s (%s)\n", creds.Server, creds.User, creds.Role)
	return 0
}

func probe(server string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(server, "/")+"/health", nil)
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
