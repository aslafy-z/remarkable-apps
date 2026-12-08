# Backends: the AppLoad socket protocol and Go

Use a backend for what QML does badly: many requests in parallel, HTML
parsing, image decoding and scaling, talking to local daemons. Set
`"loadsBackend": true` and ship the executable as `backend/entry`.

## Protocol (AppLoad v0.4.2, read from `src/management.cpp`)

- AppLoad starts `backend/entry <socket path>` (`/tmp/<app id>.sock`), in
  the app directory, without `LD_PRELOAD`. stdout and stderr go to
  `journalctl -u xochitl`.
- Socket: `AF_UNIX`, **`SOCK_SEQPACKET`**. The backend connects.
- A message is **two records**: an 8-byte header (`int32` type, `int32`
  body length, little-endian), then the UTF-8 body. AppLoad always sends
  the body record, even empty. Send yours only when non-empty.
- Reserved types: `-1` terminate, `-2` a frontend appeared, `-3` a frontend
  went away (body: number of frontends). Positive types are yours.
- QML side:

  ```qml
  import net.asivery.AppLoad 1.0
  AppLoad {
      id: backend
      applicationID: "myapp"
      onMessageReceived: (type, contents) => root.handle(JSON.parse(contents))
  }
  // backend.sendMessage(1, JSON.stringify({ id: 1, op: "list" }))
  ```

### Record size cap

A body is read with one `read()`, so it must fit in one record, and the
kernel caps a record at the socket send buffer: `wmem_default` was 180224
bytes. The 10 MiB protocol constant is unreachable. Keep bodies under about
120 kB and split larger payloads (`seq`, `last` fields). For images, write
a file under `/tmp` and send its path.

### Startup race

AppLoad starts the process, then loads the QML. A message sent before the
backend connected is dropped (`No active socket`). Pattern:

1. The frontend sends nothing at start.
2. The backend answers every `-2` with a `ready` event.
3. The frontend sends its first request on `ready`.
4. A 2 s watchdog in the frontend resends the first request while nothing
   at all came back.

### Lifetime: the rule that prevents reboots

- Closing the window does not stop the backend: it gets `-3` and stays.
  The next launch reuses it and sends `-2` again.
- **A backend must never exit** (not on `-1`, not on EOF, not on error):
  an exit while AppLoad holds the socket crashes `xochitl`, which reboots.
  After the socket closes, park: `for { time.Sleep(time.Hour) }`.
- `log.Fatal` and `os.Exit` only in a `cli` mode.
- **The frontend never calls `terminate()`**, it crashed the UI too.
- Ship a Go test that runs the built binary against a closed socket and a
  missing socket and fails if the process exits.

### One request at a time

Every request carries a number the backend echoes. The frontend drops
answers that are not for the latest number; the backend cancels the
request in flight when a new one arrives (`context.WithCancel`). This
removes all ordering bugs when the user taps faster than the network.

## Go on armv7

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
  go build -trimpath -ldflags='-s -w' -o build/myapp/backend/entry .
```

- No cross-compiler; static binary. Pure Go resolver and
  `/etc/ssl/certs/ca-certificates.crt` work for HTTPS.
- `net.Dial("unixpacket")` reports a zero-length record as `io.EOF`, which
  breaks on AppLoad's empty bodies. Use raw `syscall.Socket`, `Connect`,
  `Read`, `Sendto(..., MSG_NOSIGNAL)` (the scaffold's `appload.go`).
- Retry `connect` for a few seconds on `ENOENT` / `ECONNREFUSED`: the
  socket is bound on another AppLoad thread.
- Use `atomic.Int64`, not atomic ops on a plain `int64` field: unaligned
  64-bit atomics panic only on 32-bit ARM. Run tests with `GOARCH=386` to
  catch it on a PC.
- Give the binary a `cli` mode that runs one request and prints text: the
  same code runs from a PC terminal and over SSH on the tablet, which
  separates "no network" from "protocol broken" before anyone opens the app.
- Fetching URLs chosen by others from a device on your LAN: refuse loopback,
  private and link-local addresses in the dialer's `Control` hook.

## Measured on the device

| Operation | Time |
|---|---|
| 31 HTTPS requests, 8 in parallel | 1.6 s |
| Fetch an article and extract its text | 1.8 s |
| Decode, scale, encode a 2860 x 1812 PNG | 3.0 s |
| Same for a 1720 x 968 JPEG | 1.0 s |

The backend was rarely the slow part; laying out QML was.

## Images on e-ink

- Backend downloads, decodes (add `golang.org/x/image/webp`), scales to the
  column width, converts to 8-bit gray, writes a JPEG under `/tmp`, sends
  the path. Never reuse a file name: the QML image cache is keyed by path.
- `draw.BiLinear` took 5 s on 5 MP; halving with `draw.ApproxBiLinear`
  until under 2x, then one last step, took 3 s.
- Reserve the box before the image exists (read the size with
  `image.DecodeConfig`), so text never moves and page numbers stay valid.
- In QML, set `Image.source` only near the current page and use
  `cache: false`.

## Deploying an app with a backend

- Copy to a staging dir, then `mv` into place: overwriting a running binary
  fails with "Text file busy", and AppLoad must never scan a half-copied
  app.
- **Do not stop the old backend.** It keeps the old binary until the next
  UI restart (or `rm-restart-ui --reboot`, since a running backend blocks a
  plain restart).
- Find backends by `readlink /proc/<pid>/exe`, never by name: every backend
  is called `entry`, and `pgrep -f` over SSH matches its own shell.
- `tar --owner=0 --group=0 -cf - . | ssh host 'tar -C dir -xf -'`.
- A deploy that replaces the backend closes the app under the user's
  hands: if the binary's hash is unchanged, only swap the frontend.

## Testing a backend without the tablet

- `syscall.Socketpair(AF_UNIX, SOCK_SEQPACKET)` plays AppLoad: send header
  and body as two records like `management.cpp`. `httptest` plays the APIs.
- QML: a mock module `tests/mock/net/asivery/AppLoad/` (`qmldir` +
  `AppLoad.qml` recording `sendMessage`) lets `qmltestrunner` load the real
  `Main.qml`; tests emit `messageReceived` to play the backend.
