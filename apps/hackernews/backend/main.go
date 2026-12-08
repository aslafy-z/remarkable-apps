// The Hacker News backend for AppLoad. AppLoad starts it with the path of a
// Unix socket as its only argument. "cli" as first argument runs one request
// from a terminal instead, to check the network path without the frontend.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Soft memory limit of the backend; the UI process and other backends
// share the tablet's 1 GB.
const memoryLimit = 200 << 20

// Image box of the reader on the rM2, for the cli commands.
const cliImageWidth, cliImageHeight = 1064, 1664

const usage = `usage:
  entry <socket>             serve the AppLoad frontend
  entry cli stories [feed]   list a feed (top, new, best, ask, show)
  entry cli article <id>     print the text of the page a story links to
  entry cli comments <id>    print the comments of a story
  entry cli page <url>       print the text of any page
  entry cli images <url>     render the images of a page as on the tablet
  entry cli pack             build the offline pack and print its progress
  entry cli store <id>...    store stories for offline reading, like Garder
  entry cli card <url>       print the card of a link`

func main() {
	log.SetFlags(0)
	log.SetPrefix("[hackernews] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	client := newHTTPClient(false)
	cache := &diskCache{dir: cacheDir()}
	removeLegacyDocs(cache.dir)
	a := &app{
		hn:      newHNClient(client),
		fetcher: &fetcher{http: client},
		cache:   cache,
		store:   newStoryStore(cache.dir),
		pack:    newPacker(cache),
		meta:    newMetaClient(client),
		cards:   &cardCache{dir: filepath.Join(cache.dir, "cards")},
	}

	if os.Args[1] == "cli" {
		if err := runCLI(a, os.Args[2:]); err != nil {
			log.Fatal(friendlyError(err))
		}
		return
	}
	// The kernel's OOM killer would end the backend, and a backend that
	// ends takes the UI down: make the garbage collector work harder
	// before memory grows that far.
	debug.SetMemoryLimit(memoryLimit)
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

	err = receive(c, func(typ int32, body []byte) {
		switch typ {
		case msgNewCoordinator:
			// Tells a frontend that opened before the socket was up that
			// requests now get through.
			a.frontendAppeared()
		case msgLostCoordinator:
			// The body is the number of frontends left.
			if strings.TrimSpace(string(body)) == "0" {
				a.frontendGone()
			}
			a.cancelCurrent()
		case msgApp:
			a.handle(body)
		}
	})
	// main parks the process: the backend lives until the next UI restart.
	log.Printf("appload socket: %v; no longer reading", err)
	return nil
}

func runCLI(a *app, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	a.emit = printEvent
	ctx, cancel := context.WithTimeout(context.Background(), imagesTimeout)
	defer cancel()

	r := request{Op: args[0]}
	switch args[0] {
	case "stories":
		r.Feed = "top"
		if len(args) > 1 {
			r.Feed = args[1]
		}
		r.Count = maxCount
	case "article", "comments":
		if len(args) < 2 {
			return errors.New(usage)
		}
		id, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("invalid story id %q", args[1])
		}
		r.ID = id
	case "page":
		if len(args) < 2 {
			return errors.New(usage)
		}
		fetched, err := a.fetcher.fetch(ctx, args[1])
		if err != nil {
			return err
		}
		return a.sendDoc(ctx, 0, fetched.Title, hostOf(args[1]), withoutImages(fetched.Blocks))
	case "pack":
		return runPackCLI(a)
	case "store":
		return runStoreCLI(ctx, a, args[1:])
	case "card":
		if len(args) < 2 {
			return errors.New(usage)
		}
		c := a.cardFor(ctx, &item{ID: -1, URL: args[1]}, nil, nil)
		if c == nil {
			return errors.New("no card for this link")
		}
		fmt.Printf("%s\n%s\n%s\n%s\n", c.Line, c.Title, strings.Join(c.Facts, "\n"), c.Text)
		return nil
	case "images":
		if len(args) < 2 {
			return errors.New(usage)
		}
		return renderPageImages(ctx, a, args[1])
	default:
		return errors.New(usage)
	}
	return a.run(ctx, r)
}

// runStoreCLI stores stories with their card, as the pack does.
func runStoreCLI(ctx context.Context, a *app, args []string) error {
	for _, arg := range args {
		id, err := strconv.Atoi(arg)
		if err != nil {
			return fmt.Errorf("invalid story id %q", arg)
		}
		if err := a.storeStory(ctx, id, cliImageWidth, cliImageHeight); err != nil {
			return err
		}
		fmt.Printf("%d: %s\n", id, a.store.availability(id))
	}
	return nil
}

// runPackCLI builds the offline pack at the size of the tablet's text
// column and prints its progress, the time it took and the store's size.
func runPackCLI(a *app) error {
	a.imgW, a.imgH = cliImageWidth, cliImageHeight
	a.attached = true
	start := time.Now()
	finished := make(chan packEvent, 1)
	a.emit = func(v any) error {
		if ev, ok := v.(packEvent); ok {
			fmt.Printf("%s %d/%d  +%v\n", ev.State, ev.Done, ev.Total, time.Since(start).Round(time.Second))
			if ev.State != "running" {
				select {
				case finished <- ev:
				default:
				}
			}
		}
		return nil
	}
	a.startPack(true)
	ev := <-finished
	count, bytes := a.store.usage()
	fmt.Printf("%s in %v: %d stories stored, %.1f MB, %d without article\n",
		ev.State, time.Since(start).Round(time.Second), count, float64(bytes)/(1<<20), ev.NoArticle)
	if ev.State != "done" {
		return errors.New(ev.Error)
	}
	return nil
}

// renderPageImages runs the image pipeline of an article at the size of the
// tablet's text column and reports how long each step takes.
func renderPageImages(ctx context.Context, a *app, pageURL string) error {
	const columnWidth, pageHeight = cliImageWidth, cliImageHeight
	fetched, err := a.fetcher.fetch(ctx, pageURL)
	if err != nil {
		return err
	}
	start := time.Now()
	jobs := downloadImages(ctx, a.fetcher.http, fetched.URL, fetched.Images)
	waitForImages(ctx, jobs, requestTimeout)
	fmt.Printf("%d images downloaded in %v\n", len(jobs), time.Since(start).Round(time.Millisecond))
	placeImages(fetched.Blocks, jobs, columnWidth, pageHeight)
	a.emit = func(v any) error {
		if ev, ok := v.(imageEvent); ok {
			job := jobs[ev.ID-1]
			fmt.Printf("%2d  %4dx%-4d -> %4dx%-4d  +%-8v %s%s\n", ev.ID, job.w, job.h, job.boxW, job.boxH,
				time.Since(start).Round(time.Millisecond), ev.Path, job.ref.URL[:min(len(job.ref.URL), 70)])
			start = time.Now()
		}
		return nil
	}
	start = time.Now()
	dir := os.TempDir()
	a.deliverImages(ctx, 0, jobs, func(n int) string { return fmt.Sprintf("%s/hackernews-cli-%d.jpg", dir, n) })
	return nil
}

// printEvent renders an event as plain text on standard output.
func printEvent(v any) error {
	switch ev := v.(type) {
	case storiesEvent:
		for _, s := range ev.Items {
			fmt.Printf("%3d. %s (%s)\n     %d points · %d comments · %s · id %d\n",
				s.Rank, s.Title, s.Host, s.Points, s.Comments, s.Age, s.ID)
		}
	case docEvent:
		if ev.Seq == 0 {
			fmt.Printf("# %s\n[%s]\n\n", ev.Title, ev.Source)
		}
		for _, b := range ev.Blocks {
			indent := strings.Repeat("    ", b.Depth)
			text := strings.ReplaceAll(b.Text, "\n", "\n"+indent)
			switch b.Kind {
			case kindHeading:
				fmt.Printf("%s## %s\n\n", indent, text)
			case kindComment:
				fmt.Printf("%s--- %s\n", indent, text)
			default:
				fmt.Printf("%s%s\n\n", indent, text)
			}
		}
	case errorEvent:
		return errors.New(ev.Message)
	}
	return nil
}
