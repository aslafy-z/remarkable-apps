# Build your own reMarkable 2 apps (xovi + AppLoad)

A starter kit for writing apps that run on a reMarkable 2, next to the
stock notebooks: a launcher icon, a full-screen app, touch, e-ink friendly.
It is also a [Claude Code](https://docs.claude.com/en/docs/claude-code) skill, so
an agent can build and check apps on your tablet with you.

Learned the hard way over about thirty apps (readers, games, API clients,
dashboards). Written against firmware 3.24, Qt 6.8.2 and AppLoad v0.4.2.
Newer versions probably work, but check before trusting a detail.

## What you are getting into

- **xovi** is a loader injected into the tablet's UI process (`xochitl`).
  It loads extensions.
- **AppLoad** is a xovi extension that adds an app launcher. An app is a
  folder with a manifest, an icon and compiled QML. It can ship a backend
  binary for what QML is bad at (parallel HTTP, parsing, images).
- Your QML runs **inside the stock UI**. Mistakes show up on the real
  screen and a crashing backend can reboot the tablet. It is all
  reversible: a reboot returns to the stock UI, nothing is written to the
  system partition.
- You write QML (Qt Quick, a declarative UI language with JavaScript) on
  your computer, test it there, then copy it over SSH.

Not covered here: Paper Pro / Move (AppLoad supports them, but none of this
was checked there), and the `rmkit`/Toltec ecosystem.

## Setup, once (about 30 minutes)

1. **SSH over USB.** Plug the tablet in. On a reMarkable 2 the root password
   is shown in Settings, Help, Copyrights and licenses (bottom). Then:

   ```sh
   ssh root@10.11.99.1        # type the password once
   ssh-copy-id root@10.11.99.1
   ```

   Never paste that password into an agent session; the key is enough.

2. **Install xovi and AppLoad** on the tablet, following upstream:
   - xovi: <https://github.com/asivery/xovi>
   - AppLoad: <https://github.com/asivery/rm-appload>
   - other extensions (`qt-resource-rebuilder` for UI patches):
     <https://github.com/asivery/rm-xovi-extensions>
   - or the Vellum package manager: <https://github.com/vellum-dev/vellum>

   Check your firmware is supported by the versions you pick. After any
   reboot, xovi stays off until you **triple-press the power button**. That
   is the escape hatch: if something goes wrong, reboot and you are on the
   stock UI.

3. **Tools on your computer.**
   - Qt 6 dev tools: `qml`, `qmllint`, `qmltestrunner`, `rcc`
     (Arch: `qt6-declarative qt6-base`; Debian/Ubuntu:
     `qt6-declarative-dev-tools qt6-base-dev-tools qml6-module-*`;
     macOS: `brew install qt`). The scripts find them with
     `qmake6 -query`.
   - [mise](https://mise.jdx.dev) to run tasks, Go (only for backends),
     `rsvg-convert` for icons, Python 3 with `numpy` and `Pillow` for
     screenshots.

4. **Get this kit** and, if you use Claude Code, install it as a skill:

   ```sh
   cp -r skills/remarkable-dev ~/.claude/skills/remarkable-appload-apps   # from a clone of this repository
   chmod +x ~/.claude/skills/remarkable-appload-apps/{new-app.sh,rm-*}
   ```

## Your first app (10 minutes)

> `new-app.sh` lands in the next revision of this kit. Until then, follow `reference-qml.md` to lay out the project by hand.

```sh
K=~/.claude/skills/remarkable-appload-apps
$K/new-app.sh ~/src/rm-hello hello "Hello"
cd ~/src/rm-hello
mise run test      # lint + tests on your computer
mise run shots     # renders every view to build/shots/*.png: look at them
mise run deploy    # copies to the tablet and restarts its UI safely
```

Open AppLoad on the tablet (from its sidebar entry) and tap "Hello". Then:

```sh
$K/rm-screenshot shot.png                # see the tablet screen on your PC
mise run logs                            # follow the UI log
```

Add `--backend` to `new-app.sh` for an app with a Go backend.

## The five rules that save you a reboot

1. Restart the UI only with `rm-restart-ui`. Raw
   `systemctl restart xochitl` five times in ten minutes reboots the tablet.
2. A backend never exits, and the frontend never calls `terminate()`.
   Either one can crash the UI.
3. Every `.qml` and `.js` file goes in `application.qrc`. Forget one and the
   app opens blank on the tablet while your PC tests pass.
4. `QtQuick.Shapes` draws nothing on the device: use `Canvas`.
5. Don't use AppLoad's Reload button: restart the UI instead.

## Designing for e-ink

The short version (details in `reference-ux.md`): no animation, pages
instead of scrolling, black on white, big targets, buttons in one column on
the right edge where the thumb rests, swipe to turn pages, swipe up from
the bottom to close, words instead of icons (the fonts have no symbols).

## Files in this kit

| File | What |
|---|---|
| `SKILL.md` | entry point for Claude Code |
| `new-app.sh` | project generator |
| `rm-restart-ui`, `restart-ui.sh` | safe UI restart |
| `rm-screenshot` | screen capture over SSH |
| `rm-tap`, `rm-lock`, `screen-lock.sh` | synthetic touch, one driver at a time |
| `reference-*.md` | the detailed notes |

## Upstream etiquette

AppLoad's README says agent-written pull requests are not welcome. Keep
AI-written code in your own apps; report upstream bugs as issues written
by you.
