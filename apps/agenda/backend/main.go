// The Agenda backend for AppLoad: downloads the user's calendars from their
// iCal addresses, keeps a copy for offline use, expands recurring events
// and serves the phone page that adds calendars. AppLoad starts it with the
// path of a Unix socket; the other modes are for a terminal.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"time"
)

const usage = `usage:
  entry <socket>            serve the AppLoad frontend
  entry list [days]         print the coming days from the cache (default 7)
  entry sync                download every calendar, then list
  entry probe <url>         download and parse an address without saving it
  entry add                 subscribe to the addresses read from stdin
  entry page                open the phone page for 15 minutes, print its address

AGENDA_HOME overrides the data directory (default ` + defaultHome + `),
AGENDA_PORT the port of the phone page (default 8391).`

const defaultHome = "/home/root/.config/agenda-rm"

func main() {
	log.SetFlags(0)
	log.SetPrefix("[agenda-rm] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	home := os.Getenv("AGENDA_HOME")
	if home == "" {
		home = defaultHome
	}
	port := 8391
	if p, err := strconv.Atoi(os.Getenv("AGENDA_PORT")); err == nil {
		port = p
	}
	loc := time.Local
	st := newStore(home, loc)
	if err := st.load(); err != nil {
		log.Printf("load: %v", err)
	}

	switch os.Args[1] {
	case "list":
		n := 7
		if len(os.Args) > 2 {
			n, _ = strconv.Atoi(os.Args[2])
		}
		printDays(st, n)
		return
	case "sync":
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		st.syncAll(ctx)
		for _, c := range st.calendars() {
			fmt.Printf("%s %q: %d events, synced %s %s\n", c.conf.ID, c.name, c.count, c.meta.Synced.Format(time.RFC3339), c.meta.Error)
		}
		printDays(st, 7)
		return
	case "probe":
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		probe(st, os.Args[2])
		return
	case "add":
		addFromStdin(st)
		return
	case "page":
		p := newPairing(st, port)
		done := make(chan struct{})
		p.onAdded = func(names []string) { fmt.Println("added", names) }
		url, err := p.start()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(url)
		time.AfterFunc(p.ttl, func() { close(done) })
		<-done
		return
	}
	// Never exit in AppLoad mode: a backend that ends crashed the UI.
	if err := serve(newApp(st, newPairing(st, port), loc), os.Args[1]); err != nil {
		log.Print(err)
	}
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
	serveConn(a, c)
	return nil
}

// serveConn answers AppLoad. It never returns: a backend that exits makes
// AppLoad write to a dead socket and unload frontends from its socket
// thread, which crashed the UI and rebooted the tablet on 2026-12-02. The
// terminate message is ignored too; AppLoad stops the backend with the UI.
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
		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Printf("receive: %v", err)
			}
			a.disconnected()
			// Not select {}: with no other goroutine left, the runtime
			// would abort with "all goroutines are asleep".
			for {
				time.Sleep(time.Hour)
			}
		}
		switch typ {
		case msgNewCoordinator:
			a.connected()
		case msgLostCoordinator:
			a.disconnected()
		case msgApp:
			a.handle(body)
		}
	}
}

func printDays(st *store, n int) {
	for _, d := range buildDays(st.calendars(), time.Now(), n, st.local, nil) {
		fmt.Println(d.Date)
		for _, it := range d.Items {
			when := it.Start + "-" + it.End
			if it.AllDay {
				when = "journée"
			}
			fmt.Printf("  %-11s [%d] %s\n", when, it.Cal, it.Title)
		}
	}
}

func probe(st *store, raw string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	start := time.Now()
	c, err := st.check(ctx, raw)
	if err != nil {
		log.Fatal(err)
	}
	fetched := time.Since(start)
	f, _ := parseFeed(c.body.body, st.local)
	ix := newIndex(f)
	parsed := time.Since(start) - fetched
	from := dayStart(time.Now(), st.local)
	occ := ix.between(from, from.AddDate(0, 0, 60))
	fmt.Printf("%q: %d bytes, %d events, fetched in %s, parsed in %s\n", c.name, len(c.body.body), len(f.Events), fetched.Round(time.Millisecond), parsed.Round(time.Millisecond))
	for i, o := range occ {
		if i == 15 {
			fmt.Printf("  … %d more in 60 days\n", len(occ)-i)
			break
		}
		fmt.Printf("  %s  %s\n", o.start.In(st.local).Format("2006-01-02 15:04"), o.ev.Summary)
	}
}

func addFromStdin(st *store) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var cands []candidate
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		c, err := st.check(ctx, line)
		if err != nil {
			log.Print(err)
			continue
		}
		cands = append(cands, c)
	}
	if len(cands) == 0 {
		log.Fatal("no calendar added")
	}
	names, err := st.add(cands)
	if err != nil {
		log.Fatal(err)
	}
	for _, n := range names {
		fmt.Println("added", n)
	}
}
