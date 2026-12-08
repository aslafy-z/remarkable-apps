# Testing: PC first, then the device

Passing tests say nothing about how it looks or reaches on e-ink. Every
step below caught bugs the previous one missed.

## 1. Lint and unit tests on the PC

```sh
bins=$(qmake6 -query QT_INSTALL_BINS)
"$bins/qmllint" -I tests/mock ui/*.qml
QT_QPA_PLATFORM=offscreen "$bins/qmltestrunner" -import tests/mock -input tests
```

- `tests/tst_*.qml` are `TestCase`s that create `Main.qml`, tap with
  `mouseClick`, swipe with `mousePress` + two `mouseMove` + `mouseRelease`.
- `Row`, `Column` and `Grid` place children on the next polish: a click
  right after a model change hits rows still at `y = 0`. Wait with
  `tryVerify(() => row.y > 0)` or `waitForPolish(window)`, then look the
  item up again.
- Check every `ui/*.qml` and `ui/*.js` is listed in `application.qrc` (PC
  tests load from disk and would pass anyway).
- Host Qt can be newer than 6.8.2; for the QML subset here no difference
  was seen. Stick to `import QtQuick 2.15` style imports.

## 2. Offscreen screenshots

Render every view at 1404 x 1872 with the software backend (like the
device) and look at each PNG:

```sh
QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
  FONTCONFIG_FILE=build/fonts.conf "$bins/qmltestrunner" -import tests/mock -input tests/shots
```

`grabImage(item).save(path)` in a test, or `grabToImage` from a `qml`
script. Use the tablet's Noto fonts so text wraps like on the device.
Decode QR codes from the PNG (`zbarimg`) rather than trusting them.

## 3. On the device

```sh
export RM_LOCK_OWNER=myapp
rm-screenshot before.png          # someone may be using the tablet: look first
rm-lock take --wait
rm-tap X Y                        # icon, then each view; same pixel space as the screenshot
rm-screenshot view1.png
rm-tap 1000 900 200 900           # swipe left
rm-screenshot view2.png
rm-lock release
```

- Plan the whole tap route before taking the lock, run it in one go,
  release, then read the screenshots.
- Read each screenshot before the next tap. If the screen is not what you
  expected (the app crashed, another app is open, the user is drawing),
  stop.
- `rm-screenshot` reads the frame from `xochitl`'s memory; it needs no
  install on the tablet. External qtfb apps draw into `/dev/shm/qtfb_<id>`
  instead.
- `rm-tap` writes multitouch events to `/dev/input/event2`, whose Y axis
  is mirrored. Injected events cannot be pen strokes with pressure.
- Verify at least the first-launch path of every main view and one error
  path (no network).
- The lock expires after `RM_LOCK_TTL` (300 s) without a tap. The user can
  take it for an hour to keep agents off: `RM_LOCK_OWNER=me RM_LOCK_TTL=3600 rm-lock take`.

## 4. Logs

```sh
ssh root@10.11.99.1 journalctl -u xochitl -f -n 200 | grep --line-buffered -iE 'myapp|appload|qml'
```

- After a restart: `[AppLoad]: Loaded app root .../myapp` means the
  manifest parsed.
- On open: `[AppLoad]: Loading "qrc:/<random>/ui/Main.qml"`. QML errors
  (`is not a type`, `ReferenceError`, `TypeError`) appear only now, since
  the QML is parsed at launch.
- Only `console.warn` (and above) from an app reaches the journal.

## Several agents on one tablet

- One screen driver at a time (`rm-lock`); `rm-restart-ui` refuses while
  someone else holds it.
- One UI restart for everyone: when many builds are pending, install files
  without restarting and let one coordinated `rm-restart-ui --wait --reboot`
  bring them all live.
- Keep the tablet awake during long sessions, or the USB network drops.
