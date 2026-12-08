// The Spotify backend for AppLoad: remote control of the user's Spotify
// Connect devices and artist discovery. AppLoad starts it with the path of
// a Unix socket; the other modes are for a terminal.
package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const usage = `usage:
  entry <socket>         serve the AppLoad frontend
  entry pair             sign in through the PC's browser, print the token JSON
  entry state            print the player, the devices and the queue (read-only)
  entry discover         compute Découvrir and print it (read-only)
  entry library          print the start of the library (read-only)
  entry home             print the Accueil shortcuts and shelves (read-only)
  entry similar <name>   print the artists ListenBrainz finds close to a name
  entry dither <in> <out.png> <w> [h] [round]
                         render an image file as the app draws covers

SPOTIFY_HOME overrides the data directory (default ` + defaultHome + `),
SPOTIFY_API the Web API base (default ` + defaultAPI + `),
SPOTIFY_CACHE the image cache (default ` + defaultCache + `).`

const defaultHome = "/home/root/.config/spotify-rm"

func main() {
	log.SetFlags(0)
	log.SetPrefix("[spotify-rm] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	hc := &http.Client{Timeout: 20 * time.Second}
	if os.Args[1] == "pair" {
		if err := pair(hc); err != nil {
			log.Fatal(err)
		}
		return
	}
	home := os.Getenv("SPOTIFY_HOME")
	if home == "" {
		home = defaultHome
	}
	base := os.Getenv("SPOTIFY_API")
	if base == "" {
		base = defaultAPI
	}
	sp := newClient(base, hc, newTokenStore(filepath.Join(home, "token.json"), hc))
	disc := newDiscoverer(sp, hc, home)
	a := newApp(sp, disc)
	cache := os.Getenv("SPOTIFY_CACHE")
	if cache == "" {
		cache = defaultCache
	}
	a.img = newImager(filepath.Join(cache, "img"), hc)

	switch os.Args[1] {
	case "state":
		cliState(a)
		return
	case "discover":
		cliDiscover(disc)
		return
	case "library":
		cliLibrary(a)
		return
	case "home":
		cliHome(a)
		return
	case "similar":
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		cliSimilar(disc, os.Args[2])
		return
	case "dither":
		if err := cliDither(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	case "-h", "--help", "help":
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	// Never exit in AppLoad mode: a backend that ends crashed the UI.
	if err := serve(a, os.Args[1]); err != nil {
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

func cliFatal(err error) {
	if errors.Is(err, errNotPaired) {
		log.Fatal("not paired: run 'mise run pair' then 'mise run push-token' on the PC")
	}
	_, msg := errorCode(err)
	log.Fatalf("%s (%v)", msg, err)
}

func cliState(a *app) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	me, err := a.user(ctx)
	if err != nil {
		cliFatal(err)
	}
	fmt.Printf("user: %s (%s)\n", me.DisplayName, me.ID)
	p, err := a.player(ctx)
	if err != nil {
		cliFatal(err)
	}
	if p == nil {
		fmt.Println("player: nothing playing, no active device")
	} else {
		state := "paused"
		if p.Playing {
			state = "playing"
		}
		fmt.Printf("player: %s %q by %s on %q (%s), %s/%s, volume %d, shuffle %v, repeat %s\n",
			state, p.Title, p.Artist, p.Device, p.DeviceType, minutes(p.Progress*1000), minutes(p.Duration*1000), p.Volume, p.Shuffle, p.Repeat)
		fmt.Printf("  album %q, context %s, cover %s\n", p.Album, p.Ctx, p.Cover)
	}
	devs, err := a.devices(ctx)
	if err != nil {
		cliFatal(err)
	}
	for _, d := range devs {
		fmt.Printf("device: %q %s active=%v volume=%d\n", d.Name, d.Type, d.Active, d.Volume)
	}
	q, err := a.queue(ctx)
	if err != nil {
		code, _ := errorCode(err)
		fmt.Println("queue:", code)
		return
	}
	for _, r := range q {
		fmt.Printf("queue: %s · %s\n", r.Title, r.Sub)
	}
}

func cliDiscover(d *discoverer) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	d.onUpdate = func(s discoverState) {
		fmt.Fprintf(os.Stderr, "%d/%d seeds, %d artists\n", s.Done, s.Total, len(s.Rows))
	}
	start := time.Now()
	if err := d.run(ctx); err != nil {
		cliFatal(err)
	}
	s := d.snapshot()
	fmt.Printf("%d seeds, %d artists in %s\n", s.Total, len(s.Rows), time.Since(start).Round(time.Second))
	for _, r := range s.Rows {
		fmt.Printf("  %-30s %s  [%s]\n", r.Title, r.Sub, r.Aside)
	}
}

func cliLibrary(a *app) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var events []listEvent
	a.emit = func(v any) error {
		if ev, ok := v.(listEvent); ok {
			events = append(events, ev)
		}
		return nil
	}
	for _, kind := range []string{"playlists", "albums", "tracks"} {
		if err := a.list(ctx, request{Op: "library", Kind: kind}); err != nil {
			cliFatal(err)
		}
	}
	for _, ev := range events {
		fmt.Printf("%s: %d in all\n", strings.TrimPrefix(ev.Key, "lib:"), ev.Total)
		for i, r := range ev.Rows {
			if i == 10 {
				fmt.Printf("  … %d more on this page\n", len(ev.Rows)-i)
				break
			}
			lock := ""
			if r.Locked {
				lock = " (tracks not readable)"
			}
			fmt.Printf("  %s · %s · %s%s\n", r.Title, r.Sub, r.Aside, lock)
		}
	}
	// The first playlist the user can read, to check the items endpoint.
	for _, ev := range events {
		if ev.Key != "lib:playlists" {
			continue
		}
		for _, r := range ev.Rows {
			if r.Locked {
				continue
			}
			events = nil
			if err := a.list(ctx, request{Op: "playlist", ID: r.ID}); err != nil {
				cliFatal(err)
			}
			if len(events) == 1 {
				fmt.Printf("playlist %q: %d tracks, first: ", r.Title, events[0].Total)
				if len(events[0].Rows) > 0 {
					fmt.Printf("%s · %s\n", events[0].Rows[0].Title, events[0].Rows[0].Sub)
				} else {
					fmt.Println(events[0].Note)
				}
			}
			return
		}
	}
}

func cliSimilar(d *discoverer, name string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	mbid, err := d.mbidFor(ctx, "", name)
	if err != nil {
		log.Fatal(err)
	}
	if mbid == "" {
		log.Fatalf("no MusicBrainz artist named %q", name)
	}
	sim, err := d.similar(ctx, mbid)
	if err != nil {
		log.Fatal(err)
	}
	d.saveCaches()
	fmt.Printf("%s: %s, %d similar\n", name, mbid, len(sim))
	for i, s := range sim {
		if i == 20 {
			break
		}
		fmt.Printf("  %6.0f  %s\n", s.Score, s.Name)
	}
}

func cliDither(args []string) error {
	if len(args) < 3 {
		return errors.New("usage: entry dither <in> <out.png> <w> [h] [round]")
	}
	w, err := strconv.Atoi(args[2])
	if err != nil {
		return err
	}
	h := w
	if len(args) > 3 {
		if h, err = strconv.Atoi(args[3]); err != nil {
			return err
		}
	}
	round := len(args) > 4 && args[4] == "round"
	f, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return err
	}
	g := dither(stretch(scaleGray(luma(src), w, h)))
	if round {
		circle(g)
	}
	out, err := os.Create(args[1])
	if err != nil {
		return err
	}
	if err := png.Encode(out, g); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func cliHome(a *app) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var ev homeEvent
	a.emit = func(v any) error {
		if h, ok := v.(homeEvent); ok {
			ev = h
		}
		return nil
	}
	start := time.Now()
	if err := a.home(ctx, request{Op: "home"}); err != nil {
		cliFatal(err)
	}
	fmt.Printf("home in %s\n", time.Since(start).Round(time.Millisecond))
	for _, r := range ev.Shortcuts {
		fmt.Printf("  shortcut %s %q %s\n", r.Kind, r.Title, r.Img)
	}
	for _, s := range ev.Shelves {
		fmt.Printf("%s: %d\n", s.Title, len(s.Rows))
		for i, r := range s.Rows {
			if i == 4 {
				break
			}
			fmt.Printf("  %s %q · %s img=%v\n", r.Kind, r.Title, r.Sub, r.Img != "")
		}
	}
}
