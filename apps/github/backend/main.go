// The GitHub backend for AppLoad. AppLoad starts it with the path of a
// Unix socket as its only argument. "cli" as first argument runs one
// request from a terminal instead, to check the path to GitHub without the
// frontend.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const usage = `usage:
  entry <socket>                    serve the AppLoad frontend
  entry cli login                   sign in with a device code
  entry cli home                    counts and latest notifications
  entry cli list <list> [filter] [repo|query]
                                    inbox [all|participating], repos [starred],
                                    pulls|issues [created|assigned|mentioned|review],
                                    explore <filter> [query] (see explore.go)
  entry cli thread <repo> <number>  an issue or a pull request
  entry cli files <repo> <number>   the diff of a pull request
  entry cli repo <repo>             a repository and its README
  entry cli release <repo> <tag>    the notes of a release
  entry cli prep                    fill the offline pack (read-only)

Credentials live in $HOME/.config/github-rm/.`

func main() {
	log.SetFlags(0)
	log.SetPrefix("[github] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	// xochitl does not always pass HOME to the backends it starts.
	home := os.Getenv("HOME")
	if home == "" {
		home = "/home/root"
	}
	config := filepath.Join(home, ".config", "github-rm")
	gh := &github{http: newHTTPClient(), api: "https://api.github.com", web: "https://github.com", raw: "https://raw.githubusercontent.com",
		offlineFile: filepath.Join(config, "offline")}
	a := newApp(gh, &store{dir: config})
	a.cache = &viewCache{dir: cacheDir(home)}

	if os.Args[1] == "cli" {
		if err := runCLI(a, os.Args[2:]); err != nil {
			_, message := describeError(err)
			log.Fatal(message)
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
	a.emit = func(v any) error {
		body, err := encodeEvent(v)
		if err != nil {
			return err
		}
		return c.send(msgApp, body)
	}
	a.loop(c)
	// main parks the process: the backend lives until the next UI restart.
	return nil
}

func runCLI(a *app, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	a.emit = printEvent
	ctx := context.Background()
	r := request{Op: args[0], Per: 20}
	number := func(i int) error {
		if len(args) <= i {
			return errors.New(usage)
		}
		n, err := strconv.Atoi(strings.TrimPrefix(args[i], "#"))
		r.Number = n
		return err
	}
	switch args[0] {
	case "login":
		ctx, cancel := context.WithTimeout(ctx, requestTimeout*30)
		defer cancel()
		return printEvent(a.deviceLogin(ctx))
	case "prep":
		a.attached = true
		if !a.startPrep(false, defaultPrepPer) {
			return errors.New("no prefetch started: signed out, offline switch on, or one already running")
		}
		a.prep.mu.Lock()
		finished := a.prep.finished
		a.prep.mu.Unlock()
		<-finished
		return nil
	case "home":
	case "list":
		if len(args) < 2 {
			return errors.New(usage)
		}
		r.List = args[1]
		if len(args) > 2 {
			r.Filter = args[2]
		}
		if len(args) > 3 && r.List == "explore" {
			r.Query = args[3]
		} else if len(args) > 3 {
			r.Repo = args[3]
		}
	case "thread", "files":
		if len(args) < 2 {
			return errors.New(usage)
		}
		r.Repo = args[1]
		if err := number(2); err != nil {
			return err
		}
	case "repo":
		if len(args) < 2 {
			return errors.New(usage)
		}
		r.Repo = args[1]
	case "release":
		if len(args) < 3 {
			return errors.New(usage)
		}
		r.Repo, r.Query = args[1], args[2]
	default:
		return errors.New(usage)
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	return a.run(ctx, r)
}

// printEvent renders an event as plain text on standard output.
func printEvent(v any) error {
	switch ev := v.(type) {
	case authEvent:
		switch ev.State {
		case "pending":
			fmt.Printf("Open %s and enter %s (valid %d min).\n", ev.URI, ev.Code, ev.ExpiresIn/60)
		case "ok":
			fmt.Printf("Signed in as %s.\n", ev.Login)
		default:
			fmt.Println("Not signed in. " + ev.Message)
		}
	case homeEvent:
		fmt.Printf("%s at %s\n", ev.Login, ev.Time)
		for _, t := range ev.Tiles {
			more := ""
			if t.More {
				more = "+"
			}
			fmt.Printf("  %-18s %3d%s %s\n", t.Label, t.Count, more, t.Error)
		}
		printRows(ev.Latest)
	case listEvent:
		fmt.Printf("%s page %d, total %d, more %t\n", ev.List, ev.Page, ev.Total, ev.More)
		printRows(ev.Items)
	case docEvent:
		if ev.Head != nil {
			fmt.Printf("%+v\n", ev.Head)
		}
		for _, b := range ev.Blocks {
			fmt.Printf("%s%-4s %s %s\n", strings.Repeat("  ", b.Depth), b.Kind, b.Text, b.Note)
		}
	case imageEvent:
		fmt.Printf("image %d: %s failed=%t\n", ev.ID, ev.Path, ev.Failed)
	case doneEvent:
		fmt.Println(ev.Message)
	case prepEvent:
		if ev.Running {
			fmt.Printf("pack: %d / %d, %d bytes, %d failed\n", ev.Done, ev.Total, ev.Bytes, ev.Failed)
		} else {
			fmt.Printf("pack ready at %s: %d answers, %d bytes, %d failed. %s\n",
				time.Unix(ev.At, 0).Format("15:04"), ev.Items, ev.Bytes, ev.Failed, ev.Message)
		}
	case errorEvent:
		return errors.New(ev.Message)
	}
	return nil
}

func printRows(rows []row) {
	for _, r := range rows {
		mark := " "
		if r.Unread {
			mark = "*"
		}
		ref := r.Repo
		if r.Number > 0 {
			ref += "#" + strconv.Itoa(r.Number)
		}
		fmt.Printf("%s %-7s %s  %s\n    %s\n", mark, r.State, ref, r.Title, r.Meta)
	}
}
