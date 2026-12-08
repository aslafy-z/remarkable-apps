// The Lookout backend for AppLoad: Kubernetes and Talos for the reMarkable 2.
// AppLoad starts it with the path of a Unix socket as its only argument.
// "cli <op> [args]" runs one request from a terminal and prints the answer
// as JSON, to check the paths to the cluster without the frontend.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"time"
)

const usage = `usage:
  entry <socket>                       serve the AppLoad frontend
  entry cli home
  entry cli search <query>
  entry cli object <kind> <namespace|-> <name>
  entry cli logs <namespace> <pod> [container] [previous]
  entry cli events [ns]
  entry cli explain <kind> <namespace> <name>
  entry cli machine <node>
  entry cli etcd | sites | upgrade`

func main() {
	log.SetFlags(0)
	log.SetPrefix("[lookout] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	// xochitl does not always pass HOME to the backends it starts.
	home := os.Getenv("HOME")
	if home == "" {
		home = "/home/root"
	}
	a := newApp(home)
	if os.Args[1] == "cli" {
		if err := runCLI(a, os.Args[2:]); err != nil {
			log.Fatal(describeError(err))
		}
		return
	}
	serve(a, os.Args[1])
}

// serve never returns. Under AppLoad 0.4.2 a backend that exits while
// AppLoad still holds its socket made xochitl crash, so the process waits
// for AppLoad or a UI restart to kill it.
func serve(a *app, socketPath string) {
	if c, err := dial(socketPath); err != nil {
		log.Print(err)
	} else {
		serveConn(a, c)
	}
	for {
		time.Sleep(time.Hour)
	}
}

// serveConn answers AppLoad until the socket closes. It ignores AppLoad's
// terminate message, see serve.
func serveConn(a *app, c *conn) {
	a.emit = func(v any) error {
		body, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return c.send(msgApp, body)
	}
	for {
		typ, body, err := c.recv()
		if errors.Is(err, io.EOF) {
			log.Printf("AppLoad closed the socket")
			a.cancelAll()
			return
		}
		if err != nil {
			log.Printf("receive: %v", err)
			a.cancelAll()
			return
		}
		switch typ {
		case msgTerminate, msgLostCoordinator:
			a.cancelAll()
		case msgNewCoordinator:
			// Tells a frontend that opened before the socket was up that
			// requests now get through.
			a.send(readyEvent{Ev: "ready"})
		case msgApp:
			a.handle(body)
		}
	}
}

func runCLI(a *app, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	r := request{Op: args[0]}
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	switch r.Op {
	case "search":
		r.Query = arg(1)
	case "object", "explain":
		r.Kind, r.NS, r.Name = arg(1), arg(2), arg(3)
		if r.NS == "-" {
			r.NS = ""
		}
	case "logs":
		r.NS, r.Name, r.Container = arg(1), arg(2), arg(3)
		r.Previous = arg(4) == "previous"
		r.Page = -1
	case "events":
		r.NS, r.Fold = arg(1), true
	case "machine":
		r.Name = arg(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout(r.Op))
	defer cancel()
	ev, err := a.run(ctx, r)
	if err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	out.SetEscapeHTML(false)
	return out.Encode(ev)
}
