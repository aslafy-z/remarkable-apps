package main

import (
	"errors"
	"io"
	"log"
	"strings"
)

// loop answers AppLoad's messages until the socket closes or a receive
// fails, then returns. It never ends the process: the backend runs until
// the next UI restart, and message -1 (terminate) is ignored, because
// AppLoad crashes xochitl when a backend exits while its window is open.
func (a *app) loop(c *conn) {
	for {
		typ, body, err := c.recv()
		if errors.Is(err, io.EOF) {
			log.Print("appload closed the socket")
			return
		}
		if err != nil {
			log.Printf("receive: %v", err)
			return
		}
		switch typ {
		case msgNewCoordinator:
			// Tells a frontend that opened before the socket was up that
			// requests now get through.
			a.setAttached(true)
			a.emit(readyEvent{Ev: "ready"})
			a.emit(a.bookmarksEvent(0))
		case msgLostCoordinator:
			// The body counts the frontends left.
			a.setAttached(strings.TrimSpace(string(body)) != "0" && len(body) > 0)
			a.cancelAll()
		case msgApp:
			a.handle(body)
		}
	}
}
