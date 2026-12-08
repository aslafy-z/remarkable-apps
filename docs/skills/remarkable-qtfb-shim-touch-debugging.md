---
title: "reMarkable 2: qtfb shim 0.4.2 ignores taps in libremarkable apps (Chessmarkable)"
category: skills
tags:
  - topic/remarkable
  - topic/debugging
  - topic/evdev
sources:
  - "conversation:2026-12-02"
created: 2026-12-02T02:53:52Z
updated: 2026-12-02T02:53:52Z
summary: >-
  Two bugs in the AppLoad 0.4.2 qtfb shim make libremarkable apps deaf to taps (evdev panic on BTN_TOUCH, no ABS_MT_PRESSURE). Diagnosis method and the two-instruction binary patch.
provenance:
  extracted: 0.85
  inferred: 0.15
base_confidence: 0.85
lifecycle: draft
lifecycle_changed: 2026-12-02
---

# reMarkable 2: qtfb shim 0.4.2 ignores taps in libremarkable apps

Chessmarkable 0.8.1 launched through AppLoad 0.4.2 on the tablet described in
[[entities/remarkable-2-tablet]] drew its menu, but no button reacted. The app
is an `external.manifest.json` app (see [[skills/remarkable-appload-qml-app]])
loaded with `LD_PRELOAD=/home/root/shims/qtfb-shim-32bit.so`. The shim replaces
`/dev/input/event0..2` with pipes and answers the evdev ioctls itself.

## Symptoms

- Every launch, about 3 s after start (the first tap), the journal shows
  `panicked at evdev-0.12.2/src/device_state.rs:115: got a key event despite
  not supporting keys`. Only the input thread dies, the app keeps drawing.
- After that panic is fixed, each tap logs
  `libremarkable::input::multitouch Unknown event type for [type: KEY code: 330 ...]`
  and still nothing happens.

## Root causes (both in the 0.4.2 shim, both fixed upstream in v0.5.3, commit 194def7)

1. The fake touchscreen answers `EVIOCGBIT(0)` with `EV_REL | EV_ABS` only,
   but emits `EV_KEY BTN_TOUCH` on each press and release. The `evdev` crate
   allocates key state only when `EV_KEY` is declared and panics on an
   undeclared key event.
2. The shim never emits `ABS_MT_PRESSURE`. libremarkable 0.7.0 sets
   `finger.pressed = true` only on `ABS_MT_PRESSURE > 0`, so no Press and no
   Release event is ever produced. Chessmarkable acts on Release.

Fixing only the first one removes the crash and changes nothing visible. Read
the whole upstream fix commit before porting part of it.

## Fix applied on the tablet

Binary patch of `/home/root/shims/qtfb-shim-32bit.so` (md5 of the original:
`2253fb64b6846d9611179e435d185f1c`, kept as `qtfb-shim-32bit.so.orig`). In
`pollInputUpdates`, the single site that builds the touch `BTN_TOUCH` event is
turned into `EV_ABS ABS_MT_PRESSURE` carrying the same value (1 on press, 0 on
release):

| File offset | Original | Patched | Meaning |
|---|---|---|---|
| `0x55ec` | `01 20 a0 e3` | `03 20 a0 e3` | `mov r2, #3` (type `EV_ABS`) |
| `0x55f0` | `4a 21 40 e3` | `3a 20 40 e3` | `movt r2, #0x3a` (code `ABS_MT_PRESSURE`) |

No key event is sent any more, so the missing `EV_KEY` declaration is
harmless. The shim is loaded per app launch: no xochitl restart, but a running
instance keeps the old shim until it is closed. Confirmed by the user: taps
start a game after the patch.

The clean alternative is the v0.5.3 shim. Its wire protocol with the qtfb
server only adds constants compared to 0.4.2, so it should work against the
0.4.2 `appload.so`. Not tried. ^[inferred]

## Mirrored touch (left and right swapped)

The 0.4.2 shim spoofs `/sys/devices/soc0/machine` as a reMarkable 1 by default
(`QTFB_SHIM_MODEL` defaults to true), while `QTFB_SHIM_INPUT_MODE=NATIVE` sends
rM2-oriented touch coordinates. libremarkable then applies the Gen1 placement
(Rot180, no `invert_x`) to rM2 data and mirrors X. `"QTFB_SHIM_MODEL": "0"` in
the manifest environment lets the app see the real model. Applied on the
tablet; AppLoad needs `systemctl restart xochitl` to reread a manifest. Newer
shims do not spoof the model when the variable is unset.

## Rebuilt shim with pen support (replaces the binary patch)

Since 2026-12-02 15:10 the tablet runs a shim rebuilt from the v0.4.2
sources: upstream commit 194def7 (declare `EV_KEY`, emit `ABS_MT_PRESSURE`)
plus a local option, `QTFB_SHIM_PEN_AS_TOUCH=1`, which turns pen
press/move/release messages from AppLoad into finger touches before
translation. Chessmarkable only reads the touchscreen, so this is what makes
the stylus usable. Patch and build script:
`tools/qtfb-shim-0.4.2-fixed/` (cross-compiled in
`debian:bookworm-slim` with `g++-arm-linux-gnueabihf`; needs at most
GLIBC 2.34, the tablet has 2.39). The binary-patched file is kept as
`qtfb-shim-32bit.so.binpatched`, the stock one as `.orig`.

AppLoad parses `external.manifest.json` when it loads its library, so a new
environment variable needs a UI restart. Not checked on the device: another
app was on screen at deploy time, and the stylus cannot be driven by `rm-tap`.

## Method that worked

- `journalctl -u xochitl` contains the stderr of external apps (panics, Rust
  `warn!` lines), under the child PID.
- qtfb leaves the app framebuffer in `/dev/shm/qtfb_<id>` (RGB565, 1404x1872,
  5256576 bytes) even after the app exits. Copy it and convert it with numpy
  and PIL to see what the app drew. This is the only way to "see" an external
  app over SSH; it showed the Exit button was drawn.
- The shim binaries are not stripped. `llvm-objdump -d
  --disassemble-symbols=_Z14inputShimIoctlimPcPFiimS_E` shows the capability
  bits as immediates (`orr r3, r3, #12` is `EV_REL | EV_ABS`). The file mtime
  is not a reliable version indicator; `absinfo->maximum = 3` and the
  `TouchSlotState` type identified v0.4.2.
- `QTFB_SHIM_INPUT_MODE=NATIVE` resolves to the real device type (RM2 here), it
  is not a passthrough. `QTFB_SHIM_INPUT=0` is the passthrough.

## Known limits

- The pen does nothing in Chessmarkable: the app only starts the GPIO and
  multitouch evdev contexts, the Wacom one is commented out in `main.rs`, and
  the scenes only match `MultitouchEvent`. Not a shim problem.
- Other libremarkable apps run through this shim build had the same two bugs
  before the patch. ^[inferred]

## Related

- [[entities/remarkable-2-tablet]]
- [[skills/remarkable-appload-qml-app]]
- [[skills/remarkable-appload-apps-in-sidebar]] (four-finger tap closes the app)

- 2026-12-04 (Atelier): a qtfb client needs no shim. Protocol and a Go client (no cgo) in `apps/atelier/internal/qtfb`: 24-byte records on `/tmp/qtfb.sock`, RGB565 shared memory, partial updates. Refresh modes map to xochitl's `Epaper.ScreenModeItem` modes (UFAST `Pen`, FAST `Mono`, ANIMATE `Animation`, CONTENT `Content`, UI `UI`, the default); AppLoad sleeps 1 s on the connection after a mode change. One update per pen report overloads xochitl: merge for about 20 ms. See [[skills/remarkable-atelier-drawing-app]].
