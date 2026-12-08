// Command entry is the on-device companion of the Lab app for the
// reMarkable 2. It keeps the ntfy token and the GoAlert API key, follows
// the ntfy topics, reads GoAlert, the Kener status page, ArgoCD and
// Forecastle, and serves the phone pairing page on the local network.
//
// AppLoad starts it with the path of its control socket as the only
// argument. Other modes:
//
//	entry serve              run without AppLoad
//	entry demo               run against built-in fake services (screenshots, UI tests)
//	entry cli <view> [tab]   print one view as text (home, alerts, ntfy, status, argocd, services, setup)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultPort = 8393

func main() {
	log.SetFlags(0)
	log.SetPrefix("[lab-rm] ")

	args := os.Args[1:]
	mode := ""
	if len(args) > 0 {
		mode = args[0]
	}
	switch mode {
	case "cli":
		os.Exit(cli(args[1:]))
	case "demo":
		home, err := os.MkdirTemp("", "lab-demo-")
		if err != nil {
			log.Printf("demo home: %v", err)
			home = os.TempDir()
		}
		fake := startFake()
		st := fake.store(home)
		l := newLab(st)
		l.now = fake.now
		fake.briefing(l, home)
		l.start()
		log.Printf("demo against %s", fake.URL)
		newServer(l, port()).serveForever()
	}

	l := newLab(openStore(homeDir()))
	l.start()
	if mode != "" && mode != "serve" {
		safeGo("appload", func() { watchAppLoad(mode) })
	}
	safeGo("http", newServer(l, port()).serveForever)
	// Never return: the process must outlive any failure while AppLoad
	// holds its socket. The only exits are the cli mode and a UI restart.
	for {
		time.Sleep(time.Hour)
	}
}

func homeDir() string {
	if dir := os.Getenv("LAB_RM_HOME"); dir != "" {
		return dir
	}
	return "/home/root/.config/lab-rm"
}

func port() int {
	if v := os.Getenv("LAB_RM_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultPort
}

// safeGo runs fn in a goroutine that logs a panic instead of letting it end
// the process.
func safeGo(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("%s: panic: %v", name, r)
			}
		}()
		fn()
	}()
}

// watchAppLoad holds the AppLoad connection and drains its messages. The
// companion never exits on its own, not even when asked to terminate or
// when the socket ends: a backend that goes away while AppLoad still
// writes to it crashed xochitl twice on 2026-12-02 ("double free or
// corruption"), which rebooted the tablet. It stops with the UI.
func watchAppLoad(socket string) {
	c, err := dial(socket)
	if err != nil {
		log.Printf("appload socket: %v", err)
		return
	}
	drain(c)
	log.Printf("appload socket closed; the companion stays up")
}

// drain reads and ignores every message until the socket ends.
func drain(c *conn) {
	for {
		if _, _, err := c.recv(); err != nil {
			return
		}
	}
}

// cli prints a view, to check from a terminal (or over SSH on the tablet)
// what the app would show.
func cli(args []string) int {
	if len(args) == 0 {
		fmt.Println("usage: entry cli <home|brief|alerts|ntfy|status|argocd|services|setup> [tab] [--json]")
		return 2
	}
	asJSON := false
	var rest []string
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		} else {
			rest = append(rest, a)
		}
	}
	l := newLab(openStore(homeDir()))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if rest[0] == "ntfy" {
		// Give the stream a moment to replay the last 24 hours.
		l.start()
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) && !l.ntfy.snapshot().Live && l.ntfy.snapshot().Err == "" {
			time.Sleep(200 * time.Millisecond)
		}
		time.Sleep(time.Second)
	}
	if rest[0] == "brief" {
		// The home page's briefing, waiting up to 90 s for a new one.
		ready := make(chan BriefView, 1)
		l.brief.done = func(v BriefView) { ready <- v }
		h := l.homePage(ctx)
		view := h.Brief
		if view.State == "pending" {
			select {
			case view = <-ready:
			case <-time.After(90 * time.Second):
			}
		}
		fmt.Printf("briefing: %s %s, %d signals. %s\n%s\n", view.State, view.Time, view.Signals, view.Note, view.Budget)
		for _, inc := range view.Incidents {
			open := ""
			if inc.Open != nil {
				open = inc.Open.App + ": " + inc.Open.Kind + " " + inc.Open.Name
			}
			fmt.Printf("- %s\n    %s\n    cause: %s\n    opens %s\n", inc.Title, strings.Join(inc.Steps, " → "), inc.Cause, open)
		}
		return 0
	}
	var out any
	if rest[0] == "home" {
		out = l.home(ctx)
	} else {
		tab := ""
		if len(rest) > 1 {
			tab = rest[1]
		}
		out = l.view(ctx, rest[0], tab, nil)
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		return 0
	}
	switch v := out.(type) {
	case []Card:
		for _, c := range v {
			fmt.Printf("== %s: %s (%s)\n", c.Label, c.Value, c.Caption)
			for _, ln := range c.Lines {
				fmt.Printf("   %-50s %s\n", ln[0], ln[1])
			}
		}
	case View:
		if v.Error != "" {
			fmt.Println("error:", v.Error)
		}
		for _, r := range v.Rows {
			fmt.Printf("%-40.40s | %-50.50s | %-12s | %s\n", r.Title, strings.ReplaceAll(r.Sub, "  ·  ", " · "), r.Chip, r.Right)
		}
		fmt.Printf("-- %d rows. %s\n", len(v.Rows), v.Note)
		if v.Error != "" {
			return 1
		}
	}
	return 0
}
