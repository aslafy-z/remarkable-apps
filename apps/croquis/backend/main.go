package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"
)

const usage = "usage: entry <socket path> | entry cli describe <file.png>"

func main() {
	log.SetFlags(0)
	log.SetPrefix("[croquis] ")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	a := &app{}
	a.describe = a.describeWithClaude

	if os.Args[1] == "cli" {
		if err := runCLI(a, os.Args[2:]); err != nil {
			log.Fatal(friendlyError(err))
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
		body, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return c.send(msgApp, body)
	}
	err = receive(c, func(typ int32, body []byte) {
		switch typ {
		case msgNewCoordinator:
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
	if len(args) != 2 || args[0] != "describe" {
		return fmt.Errorf("%s", usage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	start := time.Now()
	raw, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	text, err := a.describePNG(ctx, raw)
	if err != nil {
		return err
	}
	fmt.Printf("%s\n(%d ms)\n", text, time.Since(start).Milliseconds())
	return nil
}
