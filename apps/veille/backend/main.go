// The Veille backend for AppLoad. AppLoad starts it with the path of a
// Unix socket as its only argument. "cli" as first argument runs one task
// from a terminal instead: refresh, show the edition, check feeds, mine
// sources.
package main

import (
	"fmt"
	"log"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const usage = `usage:
  entry <socket>                         serve the AppLoad frontend
  entry cli checkfeeds <candidates.tsv>  fetch every candidate feed, print a TSV report
  entry cli mine <seed.json.gz>          mine 12 months of HN and Lobsters
  entry cli candidates <seed.json.gz>    rank the mined sites, find their feeds
  entry cli edition                      refresh once and print La Une`

func main() {
	log.SetFlags(0)
	log.SetPrefix("[veille] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if os.Args[1] == "cli" {
		if err := runCLI(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	debug.SetMemoryLimit(memoryLimit)
	a := newApp(defaultPaths())
	if err := serve(a, os.Args[1]); err != nil {
		log.Printf("appload: %v", err)
	}
	park()
}

// Soft memory limit of the backend; the UI process and other backends
// share the tablet's 1 GB.
const memoryLimit = 160 << 20

func serve(a *app, socketPath string) error {
	c, err := dial(socketPath)
	if err != nil {
		return err
	}
	defer c.close()
	var sendMu sync.Mutex
	a.emit = func(v any) error {
		body, err := encodeEvent(v)
		if err != nil {
			return err
		}
		sendMu.Lock()
		defer sendMu.Unlock()
		return c.send(msgApp, body)
	}
	err = receive(c, func(typ int32, body []byte) {
		switch typ {
		case msgNewCoordinator:
			a.frontendAppeared()
		case msgLostCoordinator:
			if strings.TrimSpace(string(body)) == "0" {
				a.frontendGone()
			}
		case msgApp:
			a.handle(body)
		}
	})
	// main parks the process: the backend lives until the next UI restart.
	log.Printf("appload socket: %v; no longer reading", err)
	return nil
}

// park keeps the process alive once it has nothing left to do: AppLoad
// crashes xochitl when a backend exits, so the backend lives until the
// next UI restart.
func park() {
	for {
		time.Sleep(time.Hour)
	}
}
