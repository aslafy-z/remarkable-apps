// Command entry is the on-device companion of the TelltaleDNS reMarkable
// client. It keeps the API token, serves the phone pairing page on the local
// network and relays the frontend's API calls to the TelltaleDNS server,
// through the tablet's Tailscale when the server is on the tailnet.
//
// AppLoad starts it with the path of its control socket as the only
// argument. "serve" runs it without AppLoad (on a PC), "probe <url>" checks
// that the device can reach a server, "pair <url>" stores the API token read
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

const defaultPort = 8453

func main() {
	log.SetFlags(0)
	log.SetPrefix("[telltale-rm] ")
	upstream = newUpstream(loadConfig(homeDir()))

	args := os.Args[1:]
	if len(args) >= 1 && args[0] == "probe" {
		if len(args) < 2 {
			log.Fatal("usage: entry probe <server url>")
		}
		os.Exit(probe(args[1]))
	}

	if len(args) >= 1 && args[0] == "pair" {
		if len(args) < 2 {
			log.Fatal("usage: entry pair <server url>   (the API token is read from standard input)")
		}
		os.Exit(pairFromStdin(args[1]))
	}

	srv := newServer(homeDir(), port())
	if len(args) >= 1 && args[0] != "serve" {
		go watchAppLoad(args[0])
	}
	if len(args) >= 1 && args[0] == "serve" {
		log.Fatal(srv.run())
	}
	// Under AppLoad the process never ends by itself, even if serving
	// fails: a backend that exits while AppLoad still writes to its socket
	// crashes the UI. It stops with the UI process or a reboot.
	if err := srv.run(); err != nil {
		log.Printf("serving stopped: %v", err)
	}
	for {
		time.Sleep(time.Hour)
	}
}

// homeDir is where the credentials and the network settings live.
func homeDir() string {
	if dir := os.Getenv("TELLTALE_RM_HOME"); dir != "" {
		return dir
	}
	return "/home/root/.config/telltale-rm"
}

// port reads the listening port from the environment, then from the "port"
// file beside the manifest, so that two variants never share a port.
func port() int {
	if v := os.Getenv("TELLTALE_RM_PORT"); v != "" {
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

// watchAppLoad holds the AppLoad connection and reads what AppLoad sends
// without ever acting on it. The companion never exits by itself, not even
// on AppLoad's terminate message or a closed socket: a backend that went
// away while AppLoad still wrote to it crashed the UI on 2026-12-02 (05:41
// and 06:51). It stops with the UI process or a reboot.
func watchAppLoad(socket string) {
	c, err := dial(socket)
	if err != nil {
		log.Printf("appload socket: %v", err)
		return
	}
	for {
		if _, _, err := c.recv(); err != nil {
			if err != io.EOF {
				log.Printf("appload socket: %v", err)
			}
			return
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
		fmt.Println("no API token on standard input")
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(server, "/")+"/api/v1/auth/status", nil)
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
	fmt.Println("route:", lastRoute.get())
	if e := lastTailnetError.get(); e != "" {
		fmt.Println("tailnet:", e)
	}
	fmt.Println("lan address:", lanAddress())
	return 0
}
