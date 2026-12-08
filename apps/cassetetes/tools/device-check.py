#!/usr/bin/env python3
"""Plays each genre on the tablet through rm-tap and saves screenshots.

Run with the app's home page on screen and the screen lock held
(RM_LOCK_OWNER=cassetetes rm-lock take). Taps are computed from the layout
at full screen (1404 x 1872) and from the puzzle each new game saved in
/home/root/.config/cassetetes.ini, so they land on real cells.

    tools/device-check.py <output dir>
"""
import json
import os
import subprocess
import sys
import time

T = os.environ.get("RM_TOOLS") or os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "..", "tools")
HOST = os.environ.get("RM_HOST", "root@10.11.99.1")
OUT = sys.argv[1]

# Layout at scale 1, see GameView.qml, Rail.qml, Home.qml.
AREA = (30, 134, 1142, 1782)  # left, top, right, bottom
RAIL = {"undo": (1236, 1498), "redo": (1340, 1498), "verify": (1236, 1596), "hint": (1340, 1596),
        "home": (1288, 1694), "close": (1288, 1792), "new": (1288, 68)}
KEYS = {d: (1219 + 69 * ((d - 1) % 3), 1014 + 95 * ((d - 1) // 3)) for d in range(1, 10)}
NOTES = (1340, 1302)
CROSS = (1340, 1400)
TILE_X = [131, 355, 579, 803, 1027]
TILE_Y = {"sudoku": 901, "nonogram": 1185, "hashi": 1468, "loop": 1751}


def tap(x, y, x2=None, y2=None, steps=None):
    args = [f"{T}/rm-tap", str(int(x)), str(int(y))]
    if x2 is not None:
        args += [str(int(x2)), str(int(y2))]
        if steps:
            args.append(str(steps))
    subprocess.run(args, check=True)
    time.sleep(0.8)


def shot(name):
    time.sleep(1.2)
    subprocess.run([f"{T}/rm-screenshot", f"{OUT}/{name}.png"], check=True, stdout=subprocess.DEVNULL)


def game(slot):
    # Saved two seconds after a change.
    time.sleep(2.5)
    raw = subprocess.run(["ssh", HOST, "cat /home/root/.config/cassetetes.ini"], check=True,
                         capture_output=True, text=True).stdout
    for line in raw.splitlines():
        if line.startswith("games="):
            value = line[len("games="):]
            if value.startswith('"'):
                value = value[1:-1].encode().decode("unicode_escape")
            return json.loads(value)[slot]
    raise SystemExit("no games in the settings file")


def bottom_centred(width, height):
    left = AREA[0] + ((AREA[2] - AREA[0]) - width) // 2
    return left, AREA[3] - height


def sudoku():
    tap(TILE_X[0], TILE_Y["sudoku"])
    shot("10-sudoku-open")
    g = game("sudoku/facile")
    cell = min(124, min(AREA[2] - AREA[0], AREA[3] - AREA[1]) // 9)
    x0, y0 = bottom_centred(cell * 9, cell * 9)
    sol = g["puzzle"]["solution"]
    empty = [i for i, d in enumerate(g["puzzle"]["givens"]) if d == "0"]
    at = lambda i: (x0 + (i % 9 + 0.5) * cell, y0 + (i // 9 + 0.5) * cell)
    # Cell then key, twice; then a note; then undo the note.
    for i in empty[:2]:
        tap(*at(i))
        tap(*KEYS[int(sol[i])])
    tap(*at(empty[2]))
    tap(*NOTES)
    tap(*KEYS[1])
    tap(*KEYS[2])
    tap(*NOTES)
    shot("11-sudoku-moves")
    tap(*RAIL["undo"])
    shot("12-sudoku-undo")
    tap(*RAIL["verify"])
    shot("13-sudoku-verify")
    tap(*RAIL["home"])


def nonogram():
    tap(TILE_X[0], TILE_Y["nonogram"])
    g = game("nonogram/10")
    size = g["puzzle"]["size"]
    sol = g["puzzle"]["solution"]
    rows = [[len(r) for r in sol[k * size:(k + 1) * size].split("0") if r] for k in range(size)]
    cols = [[len(r) for r in "".join(sol[k + size * t] for t in range(size)).split("0") if r] for k in range(size)]
    rmax = max(1, max(len(r) for r in rows))
    cmax = max(1, max(len(c) for c in cols))
    w, h = AREA[2] - AREA[0], AREA[3] - AREA[1]
    cell = int(min(90, w / (size + rmax * 0.66 + 0.4), h / (size + cmax * 0.56 + 0.4)))
    rw = -(-int(rmax * 0.66 * cell + 0.3 * cell * 1000) // 1000) if False else int(rmax * 0.66 * cell + 0.3 * cell + 0.999)
    ch = int(cmax * 0.56 * cell + 0.3 * cell + 0.999)
    x0, y0 = bottom_centred(rw + cell * size, ch + cell * size)
    bx, by = x0 + rw, y0 + ch
    at = lambda r, c: (bx + (c + 0.5) * cell, by + (r + 0.5) * cell)
    # Drag along the first row's first filled run, then a cross.
    first = sol[:size]
    start = first.find("1")
    end = start + len(first[start:].split("0")[0]) - 1 if start >= 0 else 2
    start = max(start, 0)
    x1, y1 = at(0, start)
    x2, y2 = at(0, end)
    tap(x1, y1, x2, y2, 12)
    tap(*CROSS)
    zero = sol.find("0", size)
    tap(*at(zero // size, zero % size))
    shot("20-nonogram-moves")
    tap(*RAIL["undo"])
    shot("21-nonogram-undo")
    tap(*RAIL["home"])


def hashi():
    tap(TILE_X[0], TILE_Y["hashi"])
    g = game("hashi/facile")
    size = g["puzzle"]["size"]
    islands = g["puzzle"]["islands"]
    cell = int(min(110, (AREA[2] - AREA[0]) / size, (AREA[3] - AREA[1]) / size))
    x0, y0 = bottom_centred(cell * size, cell * size)
    at = lambda r, c: (x0 + (c + 0.5) * cell, y0 + (r + 0.5) * cell)
    taken = {(i[0], i[1]) for i in islands}
    # A horizontal pair with a gap: tap the gap twice (two bridges).
    for r, c, n in islands:
        cc = c + 1
        while cc < size and (r, cc) not in taken:
            cc += 1
        if cc < size and cc > c + 1:
            tap(*at(r, c + 1))
            tap(*at(r, c + 1))
            break
    tap(*RAIL["hint"])
    shot("30-hashi-moves")
    tap(*RAIL["undo"])
    shot("31-hashi-undo")
    tap(*RAIL["home"])


def loop():
    tap(TILE_X[0], TILE_Y["loop"])
    g = game("loop/facile")
    w, h = g["puzzle"]["w"], g["puzzle"]["h"]
    aw, ah = AREA[2] - AREA[0], AREA[3] - AREA[1]
    cell = int(min(112, aw / (w + 0.8), ah / (h + 0.8)))
    m = round(cell * 0.4)
    x0, y0 = bottom_centred(cell * w + 2 * m, cell * h + 2 * m)
    dot = lambda r, c: (x0 + m + c * cell, y0 + m + r * cell)
    # Tap the top side of cell (0, 0) twice (line, then cross), then drag
    # down the left border over two sides.
    x, y = dot(0, 0)
    tap(x + cell / 2, y + 4)
    tap(x + cell / 2, y + 4)
    xa, ya = dot(1, 0)
    xb, yb = dot(3, 0)
    tap(xa, ya, xb, yb, 16)
    shot("40-loop-moves")
    tap(*RAIL["undo"])
    shot("41-loop-undo")
    tap(*RAIL["home"])


def main():
    os.makedirs(OUT, exist_ok=True)
    shot("00-home")
    sudoku()
    nonogram()
    hashi()
    loop()
    shot("50-home-after")
    tap(*RAIL["close"])
    shot("51-closed")


if __name__ == "__main__":
    main()
