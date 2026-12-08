#!/usr/bin/env bash
# Drives Monde on the tablet through a short walk and saves a screenshot
# after each step: create a world, tap an object, step back, walk to a
# neighbour, open the map, then go offline and revisit. Object and exit
# positions come from the scene files, read over SSH.
#
# Start with the AppLoad home grid on screen and Monde at the given
# position. Needs the screen lock: RM_LOCK_OWNER=monde rm-lock take.
# Usage: tools/device-walk.sh OUT_DIR ICON_X ICON_Y [THEME_ROW]
set -euo pipefail
out=$1 icon_x=$2 icon_y=$3 row=${4:-1}
T=${RM_TOOLS:-$(cd "$(dirname "$0")/../../.." && pwd)/tools}
host=${RM_HOST:-root@10.11.99.1}
data=/home/root/.local/share/monde/worlds
mkdir -p "$out"
log() { echo "$(date +%T) $*" | tee -a "$out/route.log"; }
shot() { sleep "${2:-1.5}"; $T/rm-screenshot "$out/$1.png" >/dev/null; log "shot $1"; }
# Rail slot centre (slot 1 is the bottom button).
slot() { echo "1306 $((1872 - 16 - 92 - ($1 - 1) * 104 + 46))"; }
# Screenshots every ~3 s until the backend logs the end of a generation.
stream() {
    local name=$1 since=$2 i=0
    while (( i < 12 )); do
        i=$((i + 1))
        $T/rm-screenshot "$out/$name-$i.png" >/dev/null
        log "shot $name-$i"
        if ssh "$host" "journalctl -u xochitl --since '$since' --no-pager -o cat | grep -q '\[monde\].*total\|\[monde\] [a-z]*: '"; then
            break
        fi
    done
    shot "$name-done" 1
}
newest() { ssh "$host" "ls -t $data | head -n 1"; }
scene() { ssh "$host" "cat $data/$1/scenes/$2.json"; }
# Screen centre of the first object of a scene.
object_xy() {
    python3 -c '
import json, sys
sc = json.load(sys.stdin)
o = [g for g in sc["groupes"] if g["id"].startswith("o-")][int(sys.argv[1])]
x, y, w, h = o["box"]
print(o["id"], round((x + w / 2) * 1.204), round(168 + (y + h / 2) * 1.204))' "$1"
}
swipe() {
    case $1 in
        n) $T/rm-tap 600 1250 600 450 ;;
        s) $T/rm-tap 600 450 600 1250 ;;
        e) $T/rm-tap 250 800 1000 800 ;;
        o) $T/rm-tap 1000 800 250 800 ;;
    esac
}
since() { ssh "$host" date '+%Y-%m-%d\ %H:%M:%S'; }

log "open"
$T/rm-tap "$icon_x" "$icon_y"; shot 01-open 4
$T/rm-tap $(slot 4); shot 02-themes
$T/rm-tap 600 $((140 + 95 + (row - 1) * 190)); shot 03-theme 1
s=$(since); t0=$(date +%s.%N)
$T/rm-tap $(slot 3); log "create tapped"
stream 04-create "$s"
world=$(newest); log "world $world"
read -r obj ox oy < <(scene "$world" p0_0 | object_xy 0)
log "tap object $obj at $ox,$oy"
s=$(since); $T/rm-tap "$ox" "$oy"; stream 05-detail "$s"
log "swipe down: back to the place"
swipe s; shot 06-back 2
dir=$(ssh "$host" "cat $data/$world/world.json" | python3 -c '
import json, sys
w = json.load(sys.stdin)
ex = w["lieux"][w["ici"]]["sorties"]
print([d for d in "eons" if d in ex][0])')
log "walk $dir"
s=$(since); swipe "$dir"; stream 07-walk "$s"
$T/rm-tap $(slot 3); shot 08-map 2
log "offline: proxy file moved away"
ssh "$host" "mv /home/root/.config/monde/proxy /home/root/.config/monde/proxy.off"
# The start place sits in the middle of the map's other cell; tap it from
# the map layout the frontend uses.
read -r mx my < <(ssh "$host" "cat $data/$world/world.json" | python3 -c '
import json, sys
w = json.load(sys.stdin)
cells = [(p["x"], p["y"]) for p in w["lieux"].values()]
for p in w["lieux"].values():
    for d, (dx, dy) in {"n": (0, -1), "e": (1, 0), "s": (0, 1), "o": (-1, 0)}.items():
        if d in p["sorties"]:
            c = (p["x"] + dx, p["y"] + dy)
            if c not in cells:
                cells.append(c)
xs = [c[0] for c in cells]; ys = [c[1] for c in cells]
sx, sy = max(xs) - min(xs) + 1, max(ys) - min(ys) + 1
cell = max(80, min(240, int(min(1204 / (sx + 1), 1204 / (sy + 1)))))
ox = (1204 - sx * cell) / 2 - min(xs) * cell
oy = (1204 - sy * cell) / 2 - min(ys) * cell
print(round(ox + cell / 2), round(168 + oy + cell / 2))')
log "map tap start cell at $mx,$my"
$T/rm-tap "$mx" "$my"; shot 09-revisit-offline 2
log "tap the same object again (cached detail)"
$T/rm-tap "$ox" "$oy"; shot 10-detail-offline 2
swipe s; shot 11-back-offline 2
unknown=$(ssh "$host" "cat $data/$world/world.json" | python3 -c '
import json, sys
w = json.load(sys.stdin)
p = w["lieux"][w["ici"]]
d = {"n": (0, -1), "e": (1, 0), "s": (0, 1), "o": (-1, 0)}
for k in "neso":
    if k in p["sorties"] and "p%d_%d" % (p["x"] + d[k][0], p["y"] + d[k][1]) not in w["lieux"]:
        print(k); break')
if [[ -n $unknown ]]; then
    log "offline walk $unknown (expect Hors ligne)"
    swipe "$unknown"; shot 12-offline-unknown 4
fi
ssh "$host" "mv /home/root/.config/monde/proxy.off /home/root/.config/monde/proxy"
log "proxy back"
$T/rm-tap $(slot 1); shot 13-closed 2
log "done, create took from $t0"
