// The Tailscale backend for AppLoad. AppLoad starts it with the path of a
// Unix socket as its only argument. "cli" as first argument runs one
// request from a terminal instead, to check the path to tailscaled without
// the frontend.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"
)

const usage = `usage:
  entry <socket>     serve the AppLoad frontend
  entry cli status   print what the app would show (read-only)
  entry cli home F   write the home screen indicator state to file F (read-only)

TAILSCALED_SOCKET overrides the daemon socket (default ` + defaultSocket + `).
TAILSCALE_RM_CACHE overrides the directory of the last good status
(default ` + defaultCacheDir + `).`

const defaultSocket = "/run/tailscale/tailscaled.sock"

func main() {
	log.SetFlags(0)
	log.SetPrefix("[tailscale-rm] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	socket := os.Getenv("TAILSCALED_SOCKET")
	if socket == "" {
		socket = defaultSocket
	}
	a := newApp(newLocalDaemon(socket))

	if len(os.Args) == 4 && os.Args[1] == "cli" && os.Args[2] == "home" {
		lc := newLocalDaemon(socket).Client
		hs := readHomeStatus(context.Background(), lc.StatusWithoutPeers, tailnetLookup(lc.QueryDNS), lc.UserDial, defaultLabProbe, time.Now())
		if err := writeHomeStatus(os.Args[3], hs); err != nil {
			log.Fatal(err)
		}
		return
	}
	if os.Args[1] == "cli" {
		if len(os.Args) != 3 || os.Args[2] != "status" {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		ev, err := a.status(ctx)
		if err != nil {
			log.Fatal(describe(err))
		}
		printStatus(ev)
		return
	}
	a.cache = newStatusCache(cacheDir())
	if err := serve(a, os.Args[1]); err != nil {
		log.Printf("appload: %v", err)
	}
	park()
}

// park keeps the process alive once it has nothing left to do: AppLoad
// crashes xochitl when a backend exits, so the backend lives until the
// next UI restart.
func park() {
	for {
		time.Sleep(time.Hour)
	}
}

// serve answers the AppLoad frontend. The backend never exits by itself:
// it runs until the next UI restart, like other AppLoad backends, and
// keeps running when AppLoad's socket ends.
func serve(a *app, socketPath string) error {
	c, err := dial(socketPath)
	if err != nil {
		return err
	}
	if err := runAppLoad(c, a); err != nil {
		log.Print(err)
	}
	c.close()
	return nil
}

// runAppLoad reads AppLoad's messages and hands requests to a. It ignores
// message -1 (terminate) and returns at the end of the socket or on a
// receive error.
func runAppLoad(c *conn, a *app) error {
	a.emit = func(v any) error {
		body, err := encodeEvent(v)
		if err != nil {
			return err
		}
		return c.send(msgApp, body)
	}
	defer a.cancelAll()

	for {
		typ, body, err := c.recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("receive: %w", err)
		}
		switch typ {
		case msgTerminate:
			// Ignored: exiting while AppLoad unloads a frontend crashes the UI.
		case msgNewCoordinator:
			// Tells a frontend that opened before the socket was up that
			// requests now get through.
			a.send(readyEvent{Ev: "ready"})
			a.startWatch()
		case msgLostCoordinator:
			a.cancelAll()
		case msgApp:
			a.handle(body)
		}
	}
}

func printStatus(ev statusEvent) {
	mode := "TUN"
	if ev.Userspace {
		mode = "userspace networking"
	}
	fmt.Printf("tailscaled %s, %s\n", ev.Version, mode)
	fmt.Printf("state %s, want running %t, logged in %t\n", ev.State, ev.WantRunning, ev.LoggedIn)
	if ev.Self != nil {
		fmt.Printf("self %s %s %s\n", ev.Self.Name, ev.Self.IPv4, ev.Self.DNS)
	}
	if ev.Tailnet != "" {
		fmt.Printf("tailnet %s as %s\n", ev.Tailnet, ev.Account)
	}
	if ev.ExitNode != "" {
		fmt.Printf("exit node %s (%s)\n", ev.ExitNodeName, ev.ExitNode)
	}
	fmt.Printf("prefs %+v\n", ev.Prefs)
	for _, h := range ev.Health {
		fmt.Println("health: " + h)
	}
	for _, p := range ev.Profiles {
		mark := " "
		if p.Current {
			mark = "*"
		}
		fmt.Printf("%s profile %s %s\n", mark, p.Account, p.Tailnet)
	}
	for _, p := range ev.Peers {
		fmt.Printf("  %-20s %-15s %-8s %s %s\n", p.Name, p.IPv4, p.OS, p.Seen, strings.Join(p.Tags, ","))
	}
}
