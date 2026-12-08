package main

// readAppLoad reads AppLoad's messages until the socket ends and passes
// each one to handle, except message -1 (terminate), which it ignores: the
// companion never exits by itself and stays up until the next UI restart.
// It returns on the end of the socket or a receive error, leaving the
// process running.
func readAppLoad(c *conn, handle func(typ int32, body []byte)) error {
	for {
		typ, body, err := c.recv()
		if err != nil {
			return err
		}
		if typ == msgTerminate {
			continue
		}
		handle(typ, body)
	}
}
