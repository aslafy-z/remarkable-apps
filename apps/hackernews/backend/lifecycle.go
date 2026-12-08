package main

// receive reads AppLoad's messages and passes every one but -1 to handle,
// in order. The backend never exits by itself, so -1 (terminate) is
// ignored. It returns the receive error, io.EOF when AppLoad closed the
// socket, without exiting the process.
func receive(c *conn, handle func(typ int32, body []byte)) error {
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
