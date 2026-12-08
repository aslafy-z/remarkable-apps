# Croquis: sketch recognition on the reMarkable 2

## Intent

A playful technical demo: draw something on the tablet with the stylus or a
finger, and an AI says what it is. Image generation (sketch to photo) is a
later step and out of scope here.

## Goals

- Draw on a full-screen canvas with the pen or a finger.
- "Décrire" sends the drawing to Claude and shows a short French
  description of what the sketch depicts.
- Runs on the tablet alone: no PC, no homelab service.

## Non-goals

- Sketch to photo or SVG redraw (later; ChatGPT image generation was tested
  on the PC and works, see Approaches).
- Saving drawings into xochitl notebooks.
- In-app sign-in flow: the API key is placed on the tablet by the user.

## Anti-goals

- The key never appears in the repository, logs, or chat.
- No restart of the tablet UI outside `rm-restart-ui`.

## Constraints

- reMarkable 2, armv7, firmware 3.24, xovi + AppLoad v0.4.2.
- AppLoad backend protocol and build layout as in
  `apps/hackernews` (see
  `docs/skills/remarkable-appload-backend-app.md`).
- Pen delivery to QML is unverified on the device
  (`docs/skills/remarkable-appload-pinball.md`, open question). Verify first.
- UX rules from `docs/skills/remarkable-app-ux-preferences.md`: controls
  grouped at the bottom, stable positions, fingers-only bottom-edge swipe to
  close since the pen draws there, input-device indicator.

## Approaches

1. **Claude API from a Go backend on the tablet (chosen by the user).** The
   QML canvas exports a PNG, the Go backend posts it to the Messages API
   with the official Go SDK and returns the text. One API key, nothing
   else running anywhere.
2. agy (Gemini) or Codex (ChatGPT) on a server as a relay. Both were tested
   on the PC: agy described the test sketch in 20 s, Codex described it and
   generated a matching photo in 52 s. Rejected: neither binary runs on
   armv7 and the user wants no PC dependency.
3. Reimplementing the ChatGPT subscription endpoint in Go. Kept for the
   later photo step; undocumented endpoint, may break.

## Decided

- App id `croquis`, AppLoad app with QML frontend and Go backend.
- Model `claude-opus-5-5` (default; no model named by the user).
- Key file: `/home/root/.config/croquis/anthropic-key`, mode 600, written
  by the user over SSH. The backend reads it at each request, so a new key
  needs no redeploy. Missing key: the app says where to put it.
- Screen: canvas fills the screen; bottom bar Effacer, Annuler, Décrire,
  Fermer; result panel shows the description and elapsed time.

## Left to the builder

- Canvas implementation (QML `Canvas` vs. `Shape` paths) and PNG export
  path, chosen after the pen check on the device.
- Prompt wording, image size sent to the API (downscale for cost/latency).
