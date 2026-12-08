# Croquis (sketch recognition) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An AppLoad app on the reMarkable 2 where the user draws with pen or finger and Claude describes the drawing in French.

**Architecture:** QML frontend (canvas, bottom bar, result panel) talks to a static armv7 Go backend over the AppLoad socket, using the JSON-over-type-1 convention of `apps/hackernews`. The frontend saves the canvas to a PNG file and sends its path; the backend downscales it, calls the Claude Messages API with the official Go SDK and returns the text.

**Tech Stack:** Qt 6 QML (AppLoad v0.4.2), Go 1.27, `github.com/anthropics/anthropic-sdk-go/v2`, `golang.org/x/image/draw`, mise.

**Spec:** `docs/superpowers/specs/2026-12-02-croquis-recognition-design.md`

## Global Constraints

- App id `croquis`, name "Croquis", installed in `/home/root/xovi/exthome/appload/croquis`.
- Model `claude-opus-5-5`, effort `low`, `max_tokens` 1024.
- Key file `/home/root/.config/croquis/anthropic-key` (env `CROQUIS_KEY_FILE` overrides, for tests). Read at each request, whitespace trimmed. Never logged, never in the repo.
- Deploy only copies files (pattern of `apps/hackernews/scripts/deploy.sh`). Never restart the UI except via `tools/rm-restart-ui`, and never while an AppLoad app is open.
- The backend never exits (AppLoad crashes xochitl when a backend exits): reuse `park()`.
- UI text in French; code, comments, commits in English. Conventional commits with scope.
- UX: controls grouped at the bottom, stable positions (disabled = dimmed, not hidden); bottom-edge swipe-up close accepts fingers only; a line shows the last input device.

## Review Focus

1. Empty canvas + Décrire: no API call; panel says "Dessine quelque chose d'abord."
2. Missing or empty key file: panel says where to put the key (the path above), no crash.
3. No network / API error / 401: panel shows a short French message; the app stays usable and Décrire works again.
4. Décrire tapped twice while a request runs: a single request (button disabled while busy).
5. `stop_reason == "refusal"`: panel says "Claude a refusé de décrire ce dessin." instead of an empty text.

---

### Task 1: Skeleton app and pen check on the device

Copies the Hacker News scaffolding and ships a canvas that draws, to answer the open question: does xochitl deliver the pen to QML?

**Files:**
- Create: `manifest.json`, `icon.svg`, `application.qrc`, `mise.toml`, `scripts/build.sh`, `scripts/deploy.sh` (adapted copies from `apps/hackernews`, id `croquis`)
- Create: `ui/main.qml`, `ui/DrawingCanvas.qml`
- Create: `backend/go.mod` (module `croquis`), `backend/main.go`, `backend/appload.go` (copied from HN), `backend/lifecycle.go`
- Create: `.gitignore` (`build/`, `backend/croquis-backend`)
- Test: `tests/tst_canvas.qml`, `tests/mock/` (copy HN's AppLoad mock)

**Interfaces:**
- Produces: `DrawingCanvas` with `property var strokes` (list of point arrays), `function clear()`, `function undo()`, `function isEmpty(): bool`, `function saveTo(path: string): bool` (wraps `Canvas.save`), `property string lastDevice` ("stylet" | "doigt" | "souris").

- [ ] **Step 1:** Write `tests/tst_canvas.qml`: `test_empty_initially` (`isEmpty()` true), `test_stroke_then_undo` (simulate press/move/release with `mousePress`/`mouseMove`/`mouseRelease`, `strokes.length === 1`, `undo()` → 0), `test_clear`, `test_save_writes_png` (`saveTo(tmp + "/c.png")` true).
- [ ] **Step 2:** Run `mise run test:frontend`. Expected: FAIL, `DrawingCanvas` missing.
- [ ] **Step 3:** Implement `DrawingCanvas.qml`: white `Canvas` that repaints all strokes (line width 4, black, round caps). Input through `PointHandler`s filtered by `acceptedDevices` (stylus, touch, mouse) as in `apps/flipper`, each setting `lastDevice`. A stroke starts on press, extends on move, ends on release. `main.qml`: canvas fills the window above a 96 px bottom bar with Effacer, Annuler, Fermer (`TapHandler { acceptedDevices: PointerDevice.AllDevices }`), the `lastDevice` line, a fingers-only bottom-edge swipe-up that closes.
- [ ] **Step 4:** Run `mise run test:frontend`. Expected: PASS, qmllint clean.
- [ ] **Step 5:** `backend/main.go`: dial the socket, answer `msgNewCoordinator` with `{"ev":"ready"}`, then `park()`. `go vet` clean. `mise run build && mise run deploy`. A new app appears in the launcher only after a UI restart: run `tools/rm-restart-ui` (it refuses while an AppLoad backend runs; then ask the user before `--reboot`).
- [ ] **Step 6: Device check.** Ask the user to open Croquis and draw with the pen, then a finger. Check with `tools/rm-screenshot` (see `docs/skills/remarkable-screenshot-and-tap-over-ssh.md`) that strokes appear and that the device line reads "stylet". If the pen draws nothing, stop and report: the canvas approach must change before Task 3.
- [ ] **Step 7:** Commit `feat(croquis): add drawing canvas app skeleton`.

### Task 2: Backend `describe` with Claude

**Files:**
- Create: `backend/describe.go`, `backend/describe_test.go`, `backend/key.go`, `backend/key_test.go`

**Interfaces:**
- Produces: `func readKey(path string) (string, error)` (error `errNoKey` when the file is missing or empty); `type describer struct { client anthropic.Client; model string }`; `func (d *describer) describe(ctx context.Context, png []byte) (string, error)`; errors `errRefused`, `errEmpty`; `func prepareImage(png []byte, maxSide int) ([]byte, error)` (downscale so the longer side is at most 1024, re-encode PNG); `func friendlyError(err error) string` (French message for each error class).
- CLI: `entry cli describe <file.png>` prints the description.

- [ ] **Step 1:** Tests: `TestReadKeyMissing`, `TestReadKeyTrims`; `TestPrepareImageDownscales` (2000×1500 → 1024×768), `TestPrepareImageKeepsSmall`; `TestDescribeSendsImageAndReturnsText` against an `httptest.Server` (client built with `option.WithBaseURL`, `option.WithAPIKey("test")`): asserts the request has model `claude-opus-5-5`, one image block `image/png`, and returns the text block; `TestDescribeRefusal` (`stop_reason: "refusal"` → `errRefused`); `TestFriendlyError` table for `errNoKey` (mentions the key path), `errRefused`, a 401, a network error, `errEmpty`.
- [ ] **Step 2:** Run `cd backend && go test ./...`. Expected: FAIL, undefined symbols.
- [ ] **Step 3:** Implement. Prompt (system): "Tu reçois un croquis dessiné à main levée sur une tablette e-ink. Dis en une ou deux phrases, en français, ce qu'il représente. S'il est ambigu, donne ta meilleure hypothèse puis une alternative." Request: `output_config.effort = "low"`, `max_tokens` 1024, user content = image block + text "Que représente ce croquis ?". `errEmpty` when no text block. Image block constructor: use the SDK's base64 image helper; let the compiler name it.
- [ ] **Step 4:** Run `go vet ./... && go test ./...`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(croquis): describe sketches with Claude`.

### Task 3: Wire Décrire end to end

**Files:**
- Modify: `backend/main.go` (handle `{"op":"describe","path":...}`), `ui/main.qml`
- Create: `ui/ResultPanel.qml`
- Test: `backend/app_test.go`, `tests/tst_app.qml`

**Interfaces:**
- Consumes: `DrawingCanvas.saveTo/isEmpty` (Task 1), `describer.describe`, `prepareImage`, `friendlyError`, `readKey` (Task 2).
- Messages, AppLoad type 1 JSON. Frontend → backend: `{"op":"describe","path":"/tmp/croquis.png"}`. Backend → frontend: `{"ev":"ready"}`, `{"ev":"described","text":"...","ms":1234}`, `{"ev":"error","message":"..."}`.

- [ ] **Step 1:** Backend test `TestHandleDescribe` (fake describer: emits `described` with text and `ms`), `TestHandleDescribeNoKey` (emits `error` with the key path), `TestHandleDescribeBusy` (second request while one runs → ignored, one call to the describer). QML tests with the mock: `test_describe_empty_canvas` (no message sent, panel text "Dessine quelque chose d'abord."), `test_describe_sends_path` (one message, `op` describe), `test_busy_disables_button`, `test_described_shows_text`, `test_error_reenables`.
- [ ] **Step 2:** Run `mise run test`. Expected: FAIL.
- [ ] **Step 3:** Implement. Add "Décrire" to the bar (order: Effacer, Annuler, Décrire, Fermer). Busy: button dimmed, panel shows "Claude regarde ton dessin…" with elapsed seconds. `ResultPanel` sits above the bar, over the lower part of the canvas, dismissed by a tap or by drawing again. The backend runs one describe at a time with a 60 s timeout and cancels it on `msgLostCoordinator`.
- [ ] **Step 4:** Run `mise run test`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(croquis): describe the drawing from the app`.

### Task 4: On-device verification and notes

- [ ] **Step 1:** `mise run build && mise run deploy`. If the backend binary changed while the app is open, ask the user to close it first (the old backend keeps running otherwise, see deploy output).
- [ ] **Step 2:** Once the user has placed the key, run `ssh root@10.11.99.1 /home/root/xovi/exthome/appload/croquis/backend/entry cli describe /tmp/test.png` with a pushed test sketch. Expected: a French sentence.
- [ ] **Step 3:** Ask the user to draw and tap Décrire; check with a screenshot that the description shows. Note the measured latency.
- [ ] **Step 4:** `README.md` (what it does, key setup command, mise tasks). Commit `docs(croquis): add readme`.
- [ ] **Step 5:** Capture findings in the knowledge notes under `docs/` (pen-in-QML answer, latency, what stays unverified).
