// Command entry is the on-device companion of the Bibliothèque reMarkable
// app. It keeps the OPDS logins, reads the catalogs, scales covers, downloads
// books and hands them to xochitl, and serves the phone pairing page on the
// local network.
//
// AppLoad starts it with the path of its control socket as the only
// argument. Other modes, for a PC or an SSH session:
//
//	entry serve                 run without AppLoad
//	entry feed <catalog> [url]  print a feed of a paired catalog
//	entry search <catalog> <q>  print search results
//	entry web <file>            import a file through the USB web interface
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultPort = 8397

func main() {
	log.SetFlags(0)
	log.SetPrefix("[library-rm] ")
	args := os.Args[1:]
	if len(args) >= 1 {
		switch args[0] {
		case "feed", "search":
			os.Exit(cli(args))
		case "web":
			if len(args) < 2 {
				log.Fatal("usage: entry web <file>")
			}
			if err := uploadToWebInterface(context.Background(), webInterface(), args[1]); err != nil {
				log.Fatal(err)
			}
			fmt.Println("uploaded")
			return
		}
	}
	srv := newServer(homeDir(), port())
	if len(args) >= 1 && args[0] != "serve" {
		go watchAppLoad(args[0])
	}
	if err := srv.run(); err != nil {
		log.Printf("local service stopped: %v", err)
	}
	// Never exit: when an AppLoad backend dies, AppLoad fails to write to
	// its socket and xochitl crashes. Sleeping also keeps the Go runtime from
	// declaring a deadlock once every other goroutine has returned.
	for {
		time.Sleep(time.Hour)
	}
}

func homeDir() string {
	if dir := os.Getenv("LIBRARY_RM_HOME"); dir != "" {
		return dir
	}
	return "/home/root/.config/library-rm"
}

// inboxDir holds downloaded files until xochitl has imported them.
func inboxDir() string {
	if dir := os.Getenv("LIBRARY_RM_INBOX"); dir != "" {
		return dir
	}
	return "/home/root/.local/share/library-rm/inbox"
}

// port reads the listening port from the environment, then from the "port"
// file beside the manifest.
func port() int {
	if v := os.Getenv("LIBRARY_RM_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	if exe, err := os.Executable(); err == nil {
		file := filepath.Join(filepath.Dir(filepath.Dir(exe)), "port")
		if raw, err := os.ReadFile(file); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
				return n
			}
		}
	}
	return defaultPort
}

// watchAppLoad stays connected to AppLoad and reads its messages without
// ever acting on them: the companion never exits on its own. On
// 2026-12-02 a backend that exited (after terminate()) made AppLoad fail
// to send on its socket and crash xochitl ("double free or corruption"),
// which rebooted the tablet.
func watchAppLoad(socket string) {
	c, err := dial(socket)
	if err != nil {
		log.Printf("appload socket: %v", err)
		return
	}
	drain(c)
}

// drain reads AppLoad's messages until the socket ends, then returns
// without closing anything.
func drain(c *conn) {
	for {
		typ, _, err := c.recv()
		if err != nil {
			if err != io.EOF {
				log.Printf("appload socket: %v", err)
			}
			return
		}
		if typ == msgTerminate {
			log.Printf("appload asked to terminate; staying up")
		}
	}
}

func cli(args []string) int {
	if len(args) < 2 {
		fmt.Println("usage: entry feed <catalog id> [url] | entry search <catalog id> <query>")
		return 2
	}
	st := &store{home: homeDir()}
	c, ok := st.catalog(args[1])
	if !ok {
		fmt.Println("unknown catalog; paired:")
		for _, c := range st.catalogs() {
			fmt.Println(" ", c.ID, c.URL)
		}
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	target := ""
	if args[0] == "search" {
		if len(args) < 3 {
			fmt.Println("usage: entry search <catalog id> <query>")
			return 2
		}
		var err error
		if target, err = searchURL(ctx, c, "", strings.Join(args[2:], " ")); err != nil {
			fmt.Println(err)
			return 1
		}
	} else if len(args) >= 3 {
		target = args[2]
	}
	start := time.Now()
	f, err := fetchFeed(ctx, c, target)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	out, _ := json.MarshalIndent(f, "", "  ")
	fmt.Println(string(out))
	fmt.Fprintf(os.Stderr, "%d entries in %s\n", len(f.Entries), time.Since(start).Round(time.Millisecond))
	return 0
}
