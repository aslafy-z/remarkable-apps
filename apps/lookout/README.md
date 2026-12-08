# Lookout for reMarkable

A Kubernetes and Talos client for the reMarkable 2, run as an
[AppLoad](https://github.com/asivery/rm-appload) application (id
`lookout`). It opens on what needs attention, reaches any object through a
search typed or written with the stylus, and reads the Talos machines,
etcd and KubeSpan sites. The screens follow the "Lookout reMarkable"
design canvas: e-ink, grayscale, one hand.

## What it shows

- **Home**: machines, pods, etcd members and firing vmalert alerts; the
  workloads, Argo CD apps, PVCs, certificates and nodes in trouble, the
  first with the line that explains it; a Talos release newer than the
  cluster's; the last hour of warnings and alerts.
- **Search**: AZERTY keys, or handwriting that Claude reads and turns into
  filters, shown and editable before anything runs. Filters: `ns:`,
  `kind:`, `on:<machine>`, `is:failing|degraded|pending|healthy|unhealthy|restarting`,
  `since:08:00` or `since:2h`, `key=value` labels, free words on names.
  Pinned and recent objects.
- **Object**: state, Argo CD ownership (sync, health, auto-sync), the
  objects it connects to (pods, services, routes, PVCs, ConfigMaps, Argo
  app, machine), containers, the last three revisions of a Deployment with
  the image and placement change, and its events.
- **Logs**: 40 lines a page, current or previous run. Follow reloads the
  end every 15 s and redraws only once 40 new lines have arrived.
- **Events**: Kubernetes events and firing vmalert alerts, nine a page,
  repeats folded. New rows show as a count until Actualiser.
- **Explain**: Claude (`claude-opus-5-5`, effort low) reads the object's
  state, logs, events, revision diff and its machine's hardware labels, and
  answers with evidence, a confidence and up to three ways out. The screen
  lists what was sent. Secret values, environment variables and access
  configs are never sent.
- **Talos**: a machine (versions, extensions, Secure Boot, services,
  disks, EPHEMERAL usage), etcd (members, quorum, database size, alarms),
  KubeSpan sites as seen from the control plane, and the plan of a rolling
  upgrade (workers first, control plane last, out-of-service machines
  skipped, PodDisruptionBudgets that block a drain).

Health is a shape (filled circle, triangle, diamond, open circle);
Kubernetes surfaces are plain gray, Talos ones hatched. Nothing animates:
each view says when it was read and reloads on Actualiser.

## Controls

Every control is in the column on the right edge, stacked from the bottom.
Close, Back, Page down and Page up keep their place in every view and are
dimmed when they have nothing to do. Gestures, one finger: swipe left or
right turns a page (right goes back when there is no previous page), a
vertical drag scrolls, a swipe up from the bottom edge closes the app.

## Writes

The app can restart and scale a Deployment or StatefulSet, restart a
DaemonSet, and cordon or uncordon a node, nothing else. A write button has
a double border: a tap only says to hold it, a long press shows the target
and opens a sheet that names it again, then the black button must be held
for two seconds. Under Argo CD selfHeal the sheet warns that a scale is
reverted.

Writes are refused by the backend until `~/.config/lookout/writes` exists
on the tablet, so the app can be tried without changing the cluster:

```sh
ssh root@10.11.99.1 touch /home/root/.config/lookout/writes
```

Talos writes (reboot, upgrade, etcd snapshot and defrag) are not built:
the tablet's talosconfig has the `os:reader` role and those buttons are
dimmed with the role they would need.

## Layout

- `backend/` is the Go program AppLoad starts. `app.go` lists the
  messages; `kube.go` is a small REST client reading a kubeconfig (client
  certificates or tokens); `index.go` lists the indexed kinds and runs the
  search; `talos.go` reads the Talos API. `cmd/talosconfig` signs a
  talosconfig locally.
- `ui/` is the QML frontend. `main.qml` holds the navigation stack, the
  exchange with the backend and the gestures; one file per view.
- `tests/` has the QML tests, the AppLoad stand-in and `screens.qml`,
  which renders every view to PNG from saved backend answers.
- `scripts/` builds, deploys and pushes the access configs.

## Access on the tablet

| File | What | Push |
|---|---|---|
| `/home/root/.kube/config` | kubeconfig, shared with the Kube app | `mise run kubeconfig -- <file>` |
| `/home/root/.config/lookout/talosconfig` | Talos client certificate, role `os:reader` | `mise run talosconfig` |
| `/home/root/.config/croquis/anthropic-key` | Anthropic key shared by the tablet apps | by hand, see the Croquis app |

`mise run talosconfig` signs a client certificate with the Talos OS CA of
the lab's decrypted secrets bundle (`TALOS_SECRETS`, the path to the
cluster's `secrets.yaml`), valid one year, for the
endpoint in `TALOS_ENDPOINT` (default the control plane's public address).
It sends nothing to the cluster and refuses `os:admin`. Pass `os:operator`
only if reboot or upgrade are ever built.

The tablet reaches the API server and the Talos API directly. vmalert is
read through the API server's service proxy with a 3 s timeout; when it
does not answer the home page says so and goes on without it.

## Tasks

```sh
mise run test          # Go tests (writes against a fake API server) and QML tests
mise run deploy        # build and install (RM_HOST, default root@10.11.99.1)
mise run talosconfig   # sign and push an os:reader talosconfig
mise run probe         # home summary computed on the tablet
mise run screens -- <fixtures> <out>   # render every view from saved answers
```

The backend also answers from a terminal: `entry cli home`, `search`,
`object`, `logs`, `events`, `explain`, `machine`, `etcd`, `sites`,
`upgrade`.

`deploy` never kills a running backend. When only the frontend changed it
swaps the files and the next open shows them. When the backend changed it
replaces the tree and restarts the UI through `rm-restart-ui --reboot`,
which reboots the tablet if any AppLoad backend runs; `RM_RESTART=0`
installs without restarting, and the new backend then starts at the next
UI restart.

## Storage

The app is about 40 MB (the Talos API client makes most of the backend).
It writes only `~/.config/lookout/state.json` (pins and recents, a few
hundred bytes). Budget: 60 MB.

## Known limits

- Talos resources are decoded from the YAML spec the API sends: the typed
  decoders of the Talos machinery fail on the tablet's armv7.
- No disk health: Talos 1.14 does not expose SMART.
- Events are the Kubernetes ones the API server keeps, plus vmalert
  alerts; Talos machine events are not read.
- The rolling upgrade is a plan only.
