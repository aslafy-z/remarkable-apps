// The Kubernetes backend for AppLoad. AppLoad starts it with the path of a
// Unix socket as its only argument. "cli" as first argument runs one request
// from a terminal instead, to check the path to the cluster without the
// frontend.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const usage = `usage:
  entry <socket>                               serve the AppLoad frontend
  entry cli contexts                           list the kubeconfig contexts
  entry cli kinds                              list the resource types
  entry cli pulse                              count the main kinds and warnings
  entry cli alerts                             list the alerts and silences
  entry cli brief                              update the briefing like the home page
                                               and print it (calls the model for a new set)
  entry cli prompt                             print what the briefing would send,
                                               without sending or writing anything
  entry cli list <resource> [namespace]        list objects, e.g. "list pods media"
  entry cli <info|yaml|logs> <resource> <namespace> <name>
                                               print one object; use - as the
                                               namespace of a cluster-wide one

The kubeconfig is $KUBECONFIG, or ~/.kube/config; the current context is used.`

func main() {
	log.SetFlags(0)
	log.SetPrefix("[kube] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	// xochitl does not always pass HOME to the backends it starts.
	home := os.Getenv("HOME")
	if home == "" {
		home = "/home/root"
	}
	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		kubeconfig = filepath.Join(home, ".kube", "config")
	}
	a := newApp(kubeconfig, filepath.Join(home, ".config", "kube-appload", "state.json"))

	if os.Args[1] == "cli" {
		if err := runCLI(a, os.Args[2:]); err != nil {
			_, message := describeError(err)
			log.Fatal(message)
		}
		return
	}
	serve(a, os.Args[1])
}

// serve never returns, even when the socket cannot be reached.
func serve(a *app, socketPath string) {
	if c, err := dial(socketPath); err != nil {
		log.Print(err)
	} else {
		serveConn(a, c)
	}
	// Never exit on our own: under AppLoad 0.4.2 a backend process that
	// ends makes its socket thread terminate the app from outside the UI
	// thread, which crashed xochitl on 2026-12-02. AppLoad or a UI restart
	// kills the process instead. Sleeping rather than an empty select keeps
	// the runtime from reporting a deadlock.
	for {
		time.Sleep(time.Hour)
	}
}

// serveConn answers AppLoad until the socket closes or fails. It ignores
// AppLoad's terminate message, see serve.
func serveConn(a *app, c *conn) {
	a.emit = func(v any) error {
		body, err := encodeEvent(v)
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
		case msgTerminate:
			a.cancelAll()
		case msgNewCoordinator:
			// Tells a frontend that opened before the socket was up that
			// requests now get through.
			if err := a.emit(readyEvent{Ev: "ready"}); err != nil {
				log.Printf("send: %v", err)
			}
		case msgLostCoordinator:
			a.cancelAll()
		case msgApp:
			a.handle(body)
		}
	}
}

func runCLI(a *app, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	a.emit = printEvent
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	r := request{Op: args[0]}
	switch args[0] {
	case "contexts", "kinds", "pulse", "alerts":
	case "brief":
		// The home page's briefing, waiting up to 90 s for a new one.
		ready := make(chan BriefView, 1)
		a.brief.done = func(v BriefView) { ready <- v }
		ev, err := a.readPulse(ctx, request{Op: "pulse"})
		if err != nil {
			return err
		}
		view := *ev.Brief
		if view.State == "pending" {
			select {
			case view = <-ready:
			case <-time.After(90 * time.Second):
			}
		}
		return printBrief(view)
	case "prompt":
		// What the briefing would send, read from the cluster with nothing
		// written and nothing sent.
		a.brief.keyFile = ""
		a.emit = func(any) error { return nil }
		if _, err := a.readPulse(ctx, request{Op: "pulse"}); err != nil {
			return err
		}
		signals := make([]Signal, len(a.lastSignals))
		for i, s := range a.lastSignals {
			signals[i] = cleanSignal(s)
		}
		fmt.Print(briefPrompt(signals, a.loc))
		return nil
	case "list":
		if len(args) < 2 {
			return errors.New(usage)
		}
		kind, err := resolveKind(a, args[1])
		if err != nil {
			return err
		}
		r.Kind, r.Count, r.Refresh = kind, maxCount, true
		if len(args) > 2 {
			r.NS = args[2]
		}
	case "info", "yaml", "logs":
		if len(args) < 4 {
			return errors.New(usage)
		}
		kind, err := resolveKind(a, args[1])
		if err != nil {
			return err
		}
		r.Op, r.View, r.Kind, r.Name, r.Cols = "get", args[0], kind, args[3], 100
		if args[2] != "-" {
			r.NS = args[2]
		}
	default:
		return errors.New(usage)
	}
	return a.run(ctx, r)
}

// resolveKind finds a resource type by its plural name.
func resolveKind(a *app, resource string) (kindRef, error) {
	c, err := a.kube.cluster("")
	if err != nil {
		return kindRef{}, err
	}
	kinds, err := c.kinds()
	if err != nil {
		return kindRef{}, err
	}
	for _, k := range kinds {
		if k.Resource == resource {
			return k, nil
		}
	}
	return kindRef{}, fmt.Errorf("the cluster has no resource type %q", resource)
}

func printBrief(b BriefView) error {
	fmt.Printf("briefing: %s %s, %d signals. %s\n%s\n", b.State, b.Time, b.Signals, b.Note, b.Budget)
	for _, inc := range b.Incidents {
		open := ""
		if inc.Open != nil {
			open = inc.Open.App + ": " + inc.Open.Kind + " " + qualified(Signal{NS: inc.Open.NS, Name: inc.Open.Name})
		}
		fmt.Printf("- %s\n    %s\n    cause: %s\n    opens %s\n", inc.Title, strings.Join(inc.Steps, " → "), inc.Cause, open)
	}
	return nil
}

// printEvent renders an event as plain text on standard output.
func printEvent(v any) error {
	switch ev := v.(type) {
	case contextsEvent:
		for _, c := range ev.Items {
			mark := " "
			if c.Name == ev.Current {
				mark = "*"
			}
			fmt.Printf("%s %s (cluster %s)\n", mark, c.Name, c.Cluster)
		}
	case kindsEvent:
		for _, k := range ev.Items {
			fmt.Println(strings.TrimPrefix(k.Group+"/"+k.Version+" "+k.Resource, "/"))
		}
	case listEvent:
		fmt.Printf("%d objects, %d needing attention, fetched at %s\n", ev.Total, ev.Bad, ev.Time)
		for _, row := range ev.Items {
			mark := " "
			if row.Bad {
				mark = "!"
			}
			var cells []string
			for i, c := range row.Cells {
				cells = append(cells, ev.Columns[i]+" "+c)
			}
			fmt.Printf("%s %s  %s\n    %s\n", mark, row.NS, row.Title, strings.Join(cells, " · "))
			if row.Diag != "" {
				fmt.Printf("    → %s\n", row.Diag)
			}
		}
	case pulseEvent:
		for _, tile := range ev.Tiles {
			fmt.Printf("%-13s %4d  %d needing attention  %s\n", tile.Label, tile.Total, tile.Bad, tile.Error)
		}
		for _, s := range ev.States {
			fmt.Printf("  pods %-20s %d\n", s.Status, s.Count)
		}
		for _, w := range ev.Warnings {
			fmt.Printf("  %s  %s %s  %s: %s\n", w.Age, w.NS, w.Title, w.Reason, w.Message)
		}
		if s := ev.Alerts; s != nil {
			fmt.Printf("alerts: %d firing (%d critical), %d pending, %d silenced or inhibited %s\n", s.Firing, s.Critical, s.Pending, s.Silenced, s.Error)
		}
		if b := ev.Brief; b != nil && b.State != "off" {
			_ = printBrief(*b)
		}
	case alertsEvent:
		for _, al := range ev.Items {
			fmt.Printf("%-8s %-9s %-28s %5s  %s\n", al.Severity, al.State, al.Name, al.Age, al.Where)
		}
		if ev.Last {
			for _, s := range ev.Silences {
				fmt.Printf("silence %s %s, ends in %s, by %s: %s\n", s.State, strings.Join(s.Matchers, ","), s.EndsIn, s.CreatedBy, s.Comment)
			}
			s := ev.Summary
			fmt.Printf("%d firing (%d critical), %d pending, %d silenced or inhibited; from %s at %s\n", s.Firing, s.Critical, s.Pending, s.Silenced, ev.Source, ev.Time)
			if ev.Note != "" {
				fmt.Println(ev.Note)
			}
		}
	case docEvent:
		for _, line := range ev.Lines {
			fmt.Println(line)
		}
	case errorEvent:
		return errors.New(ev.Message)
	}
	return nil
}
