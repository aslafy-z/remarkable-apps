// Command entry is the on-device companion of the reMarkable client for a
// Supermicro BMC. It keeps the BMC credentials, serves the phone pairing
// page on the local network and relays the frontend's Redfish calls to the
// BMC, through the tablet's Tailscale when the BMC sits behind a subnet
// router.
//
// AppLoad starts it with the path of its control socket as the only
// argument. Other modes:
//
//	serve              run without AppLoad (on a PC)
//	probe [url]        check that the device reaches the BMC, and how
//	pair [url]         store credentials read from standard input
//	                   (user on the first line, password on the second)
//	fake <addr>        serve a fake Supermicro BMC over HTTPS, for tests
package main

import (
	"bufio"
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

const defaultPort = 8459

func main() {
	log.SetFlags(0)
	log.SetPrefix("[bmc-rm] ")
	cfg := loadConfig(homeDir())
	routeDialer = newDialer(cfg)

	args := os.Args[1:]
	mode := ""
	if len(args) > 0 {
		mode = args[0]
	}
	switch mode {
	case "probe":
		os.Exit(probe(argOr(args, 1, cfg.BMC)))
	case "pair":
		os.Exit(pairFromStdin(argOr(args, 1, cfg.BMC)))
	case "fake":
		if len(args) < 2 {
			log.Fatal("usage: entry fake <listen address>")
		}
		log.Fatal(runFake(args[1]))
	}

	srv := newServer(homeDir(), port())
	if mode == "serve" {
		log.Fatal(srv.run())
	}
	if mode != "" {
		go watchAppLoad(mode)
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

func argOr(args []string, i int, fallback string) string {
	if len(args) > i {
		return args[i]
	}
	return fallback
}

// homeDir is where the credentials and the network settings live.
func homeDir() string {
	if dir := os.Getenv("BMC_RM_HOME"); dir != "" {
		return dir
	}
	return "/home/root/.config/bmc-rm"
}

// port reads the listening port from the environment, then from the "port"
// file beside the manifest, so that two variants never share a port.
func port() int {
	if v := os.Getenv("BMC_RM_PORT"); v != "" {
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
// away while AppLoad still wrote to it crashed the UI on 2026-12-02.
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

// pairFromStdin stores credentials without the phone, for a tablet reached
// over SSH. They come from standard input so that they never show in a
// process list. When the BMC cannot be reached they are stored anyway and
// its certificate is pinned at the first successful connection.
func pairFromStdin(rawBMC string) int {
	bmc, err := normalizeBMC(rawBMC)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	sc := bufio.NewScanner(io.LimitReader(os.Stdin, 4096))
	var lines []string
	for sc.Scan() {
		lines = append(lines, strings.TrimRight(sc.Text(), "\r"))
	}
	if len(lines) < 2 || lines[0] == "" || lines[1] == "" {
		fmt.Println("expected the user on the first line and the password on the second")
		return 1
	}
	creds, err := verifyCredentials(bmc, lines[0], lines[1])
	if err != nil {
		if !isUnreachable(err) {
			fmt.Println(err)
			return 1
		}
		fmt.Printf("not verified, %v; stored anyway\n", err)
		creds = credentials{BMC: bmc, User: lines[0], Password: lines[1]}
	}
	if err := newServer(homeDir(), 0).saveCredentials(creds); err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Printf("paired with %s as %s %s\n", creds.BMC, creds.User, strings.TrimSpace(creds.Model))
	return 0
}

func probe(rawBMC string) int {
	bmc, err := normalizeBMC(rawBMC)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, bmc+"/redfish/v1/", nil)
	start := time.Now()
	resp, err := newClient("").Do(req)
	if err != nil {
		fmt.Println("unreachable:", shortError(err))
		if e := lastTailnetError.get(); e != "" {
			fmt.Println("tailnet:", e)
		}
		return 1
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	fmt.Printf("%s in %s: %s\n", resp.Status, time.Since(start).Round(time.Millisecond), strings.TrimSpace(string(body)))
	fmt.Println("route:", lastRoute.get())
	if e := lastTailnetError.get(); e != "" {
		fmt.Println("tailnet:", e)
	}
	fmt.Println("lan address:", lanAddress())
	return 0
}
