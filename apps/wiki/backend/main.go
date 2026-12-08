// The Wiki backend for AppLoad: reads Kiwix ZIM files for the frontend.
// AppLoad starts it with the path of a Unix socket as its only argument.
// "cli" as first argument runs one request from a terminal instead.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const usage = `usage:
  entry <socket>                       serve the AppLoad frontend
  entry cli library                    list the ZIM files
  entry cli search <query> [zim]       title search
  entry cli article <zim> [ns/path]    print an article (main page by default)
  entry cli random [zim]               print a random article
  entry cli images <zim> <ns/path>     render the images of an article, timed
  entry cli summary <zim> <ns/path>    print the summary of an article (stored, or new when online)
  entry cli index <file.zim> <out.idx> build the search index of a file

WIKI_ZIM_DIR (default /home/root/zim), WIKI_CACHE_DIR, WIKI_STATE_DIR and
WIKI_IMAGE_DIR override the directories; WIKI_ANTHROPIC_KEY_FILE and
WIKI_ANTHROPIC_URL the key file and API address of the summary.`

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("[wiki] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	home, _ := os.UserHomeDir()
	a := newApp(
		envOr("WIKI_ZIM_DIR", "/home/root/zim"),
		envOr("WIKI_CACHE_DIR", filepath.Join(home, ".cache", "wiki-rm")),
		envOr("WIKI_STATE_DIR", filepath.Join(home, ".config", "wiki-rm")),
		envOr("WIKI_IMAGE_DIR", filepath.Join(os.TempDir(), "wiki-images")),
	)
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
			if err := a.emit(readyEvent{Ev: "ready"}); err != nil {
				log.Printf("send: %v", err)
			}
		case msgLostCoordinator:
			a.cancelCurrent()
		case msgApp:
			a.handle(body)
		}
	})
	log.Printf("appload socket: %v; no longer reading", err)
	return nil
}

func runCLI(a *app, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	a.emit = printEvent
	a.images.emit = func(any) error { return nil }
	ctx := context.Background()
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	start := time.Now()
	defer func() { fmt.Fprintf(os.Stderr, "(%v)\n", time.Since(start).Round(time.Millisecond)) }()
	switch args[0] {
	case "library":
		return a.run(ctx, request{Op: "library"})
	case "search":
		return a.run(ctx, request{Op: "search", Query: arg(1), Book: arg(2)})
	case "article":
		a.lib.scan()
		return a.run(ctx, request{Op: "article", Book: arg(1), Path: arg(2), ImgW: 1084, ImgH: 1500})
	case "random":
		a.lib.scan()
		return a.run(ctx, request{Op: "random", Book: arg(1), ImgW: 1084, ImgH: 1500})
	case "images":
		return timeImages(a, arg(1), arg(2))
	case "summary":
		a.lib.scan()
		return a.run(ctx, request{Op: "summary", Book: arg(1), Path: arg(2)})
	case "index":
		if len(args) < 3 {
			return errors.New(usage)
		}
		z, err := openZim(args[1])
		if err != nil {
			return err
		}
		n, err := buildFoldIndex(z, args[2])
		if err != nil {
			return err
		}
		fmt.Printf("%d titles\n", n)
		return nil
	}
	return errors.New(usage)
}

// printEvent renders an event as plain text on standard output.
func printEvent(v any) error {
	switch ev := v.(type) {
	case libraryEvent:
		for _, b := range ev.Books {
			fmt.Printf("%-40s %-30s %s %7d articles %6.0f MB indexed=%v %s\n", b.ID, b.Title, b.Language,
				b.Articles, float64(b.Bytes)/1e6, b.Indexed, b.Error)
		}
	case resultsEvent:
		for _, r := range ev.Items {
			to := ""
			if r.To != "" {
				to = " -> " + r.To
			}
			fmt.Printf("%-30s %s%s  [%s]\n", r.Source, r.Title, to, r.Path)
		}
	case docEvent:
		if ev.Seq == 0 {
			fmt.Printf("# %s\n[%s %s]\n\n", ev.Title, ev.Source, ev.Path)
		}
		for _, b := range ev.Blocks {
			indent := strings.Repeat("    ", b.Depth)
			switch b.Kind {
			case kindHeading:
				fmt.Printf("%s%s %s\n\n", indent, strings.Repeat("#", b.Level), b.Text)
			case kindImage:
				fmt.Printf("%s[image %d %dx%d %s]\n\n", indent, b.ID, b.W, b.H, b.Text)
			default:
				fmt.Printf("%s%s\n\n", indent, b.Text)
			}
		}
	case summaryEvent:
		if ev.Error != "" {
			return errors.New(ev.Error)
		}
		fmt.Printf("%s\n\n(%s, cached=%v, %d tokens left today)\n", ev.Text, ev.Model, ev.Cached, ev.Left)
	case errorEvent:
		return errors.New(ev.Message)
	}
	return nil
}

// timeImages renders every image of an article at the size the tablet
// shows it and reports how long each one takes.
func timeImages(a *app, bookID, key string) error {
	z, err := openZim(filepath.Join(a.lib.dir, bookID+".zim"))
	if err != nil {
		return err
	}
	ns, p, ok := splitKey(key)
	if !ok {
		return errors.New(usage)
	}
	d, err := z.findPath(ns, p)
	if err != nil {
		return err
	}
	if d, err = z.resolve(d); err != nil {
		return err
	}
	data, _, err := z.content(d)
	if err != nil {
		return err
	}
	doc, err := html.Parse(strings.NewReader(string(data)))
	if err != nil {
		return err
	}
	blocks, refs := articleToBlocks(doc, linkResolver{newScheme: z.newNamespaces(), ns: d.Namespace, path: d.Path}, d.title())
	blocks = placeImages(z, blocks, refs, 1084, 1500)
	dir, _ := os.MkdirTemp("", "wiki-images-")
	defer os.RemoveAll(dir)
	for _, b := range blocks {
		if b.Kind != kindImage {
			continue
		}
		start := time.Now()
		out, err := renderRef(z, refs[b.ID-1], b.W, b.H, filepath.Join(dir, itoa(b.ID)))
		fmt.Printf("%3d %4dx%-4d %-8v %s %v\n", b.ID, b.W, b.H, time.Since(start).Round(time.Millisecond), filepath.Ext(out), err)
	}
	return nil
}
