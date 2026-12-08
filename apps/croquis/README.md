# Croquis

AppLoad app for the reMarkable 2: draw with the pen or a finger, tap
**Décrire**, and Claude says in French what the drawing shows. Everything
runs on the tablet: a QML frontend and a static armv7 Go backend that calls
the Claude API directly.

## Setup

Put an Anthropic API key (`sk-ant-api…`, from console.anthropic.com) on the
tablet. The backend reads it at each request, so changing it needs no
redeploy.

```sh
ssh root@10.11.99.1 'umask 077; mkdir -p /home/root/.config/croquis; cat > /home/root/.config/croquis/anthropic-key'
```

Paste the key, press Enter, then Ctrl-D.

## Tasks

| Task | What it does |
|------|--------------|
| `mise run test` | Go tests, qmllint and QML tests against the AppLoad mock |
| `mise run build` | Builds `build/croquis` (rcc resources + armv7 backend) |
| `mise run deploy` | Copies the app to the tablet; never restarts the UI |
| `mise run probe -- /tmp/x.png` | Describes a PNG already on the tablet, from the shell |
| `mise run logs` | Follows the tablet's xochitl log for this app |

A newly installed app shows in the launcher only after a UI restart: use
`tools/rm-restart-ui`, never `systemctl restart xochitl`.

## How it works

- `ui/DrawingCanvas.qml`: strokes drawn as small `Canvas` chunks (no
  `clip`, no `Shape`: neither shows on the device), from the pen (position taken from hover,
  since the pen handler reports 0,0 on press), touch and mouse; one source
  at a time, so synthesized mouse events do not draw twice.
- `ui/main.qml`: sends the strokes as integer point lists,
  `{"op":"describe","width","height","lineWidth","strokes"}` (AppLoad type
  1), thinned out to fit one socket record. Grabbing the screen
  (`grabToImage`) crashes xochitl, so QML never renders the PNG. Answers
  are `{"ev":"described","text","ms"}` or `{"ev":"error","message"}`.
- `backend/`: draws the strokes into a PNG, scales it to 1024 px max, calls
  `claude-opus-5-5` at effort `low`, one request at a time with a 60 s
  timeout.
