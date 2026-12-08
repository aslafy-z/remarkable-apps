package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

const usage = `usage: entry <socket path>
       entry cli <op> [json fields]   run one request and print its events
example: entry cli creer '{"theme":"estuaire"}'`

// dataRoot holds worlds, scenes and the budget.
func dataRoot() string {
	if p := os.Getenv("MONDE_DATA"); p != "" {
		return p
	}
	return "/home/root/.local/share/monde"
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("[monde] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	root := dataRoot()
	store := &Store{Root: root}
	budget := OpenBudget(filepath.Join(root, "budget.json"), time.Now)
	a := newApp(store, budget, Claude{})

	if os.Args[1] == "cli" {
		if err := runCLI(a, os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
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

func serve(a *app, socketPath string) error {
	c, err := dial(socketPath)
	if err != nil {
		return err
	}
	defer c.close()
	// After AppLoad closed the socket nothing is sent: the descriptor
	// number may already belong to another connection.
	var closed atomic.Bool
	a.emit = func(v any) error {
		if closed.Load() {
			return io.ErrClosedPipe
		}
		body, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return c.send(msgApp, body)
	}
	err = receive(c, func(typ int32, body []byte) {
		switch typ {
		case msgNewCoordinator:
			if err := a.emit(map[string]string{"ev": "ready"}); err != nil {
				log.Printf("send: %v", err)
			}
		case msgLostCoordinator:
			a.cancelCurrent()
		case msgApp:
			a.handle(body)
		}
	})
	log.Printf("appload socket: %v; no longer reading", err)
	a.shutdown()
	closed.Store(true)
	// Left open on purpose: closing would let a late send reach whatever
	// reuses the descriptor number.
	return nil
}

// runCLI runs one request and prints a line per event, drawing items
// counted rather than printed. It measures the same path as the app.
func runCLI(a *app, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("%s", usage)
	}
	r := request{Op: args[0], N: 1}
	if len(args) > 1 {
		if err := json.Unmarshal([]byte(args[1]), &r); err != nil {
			return err
		}
		r.Op = args[0]
	}
	start := time.Now()
	done := make(chan struct{})
	prims := 0
	a.emit = func(v any) error {
		m := v.(map[string]any)
		ms := time.Since(start).Milliseconds()
		switch m["ev"] {
		case "traits":
			if prims == 0 {
				fmt.Printf("%6d ms first lines\n", ms)
			}
			prims += len(m["traits"].([]Prim))
			return nil
		case "scene", "erreur", "mondes", "carte":
			defer close(done)
		}
		raw, _ := json.Marshal(m)
		if len(raw) > 2000 {
			raw = append(raw[:2000], "..."...)
		}
		fmt.Printf("%6d ms %s\n", ms, raw)
		return nil
	}
	a.run(context.Background(), r)
	select {
	case <-done:
	default:
	}
	fmt.Printf("%6d ms done, %d drawing items\n", time.Since(start).Milliseconds(), prims)
	return nil
}
