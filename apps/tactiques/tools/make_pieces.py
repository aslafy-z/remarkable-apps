"""Converts the Cburnett chess piece SVGs into ui/Pieces.js.

Usage: python3 -I tools/make_pieces.py <dir with Chess_{k,q,r,b,n,p}{l,d}t45.svg> > ui/Pieces.js

Each piece becomes a list of drawing operations for a QML Canvas: an SVG
path string (Context2D accepts one as `path`), fill and stroke colours,
line width, caps and joins, in the 45 x 45 coordinate space of the
originals. Circles become two arcs. Transforms are baked into the path
data (absolute commands only), since a Canvas transform set around a
`path` assignment misplaced the knight's eye on the device's Qt.
"""
import json
import math
import re
import sys
import xml.etree.ElementTree as ET
from pathlib import Path

NS = "{http://www.w3.org/2000/svg}"


def style_of(el, inherited):
    st = dict(inherited)
    for part in (el.get("style") or "").split(";"):
        if ":" in part:
            k, v = part.split(":", 1)
            st[k.strip()] = v.strip()
    for k in ("fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin"):
        if el.get(k) is not None:
            st[k] = el.get(k)
    return st


def matrix_of(text):
    if not text:
        return None
    m = re.match(r"\s*(matrix|translate)\(([^)]*)\)", text)
    nums = [float(x) for x in re.split(r"[ ,]+", m.group(2).strip())]
    if m.group(1) == "translate":
        return [1, 0, 0, 1, nums[0], nums[1] if len(nums) > 1 else 0]
    return nums


def mul(a, b):
    # a then b in SVG terms: the result applies b first, then a.
    if a is None:
        return b
    if b is None:
        return a
    return [
        a[0] * b[0] + a[2] * b[1], a[1] * b[0] + a[3] * b[1],
        a[0] * b[2] + a[2] * b[3], a[1] * b[2] + a[3] * b[3],
        a[0] * b[4] + a[2] * b[5] + a[4], a[1] * b[4] + a[3] * b[5] + a[5],
    ]


TOKEN = re.compile(r"[MmLlHhVvCcSsQqTtAaZz]|[-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?")
ARGS = {"M": 2, "L": 2, "H": 1, "V": 1, "C": 6, "S": 4, "Q": 4, "T": 2, "A": 7, "Z": 0}


def absolute(d):
    """Parses path data into absolute M, L, C, Q, A and Z commands."""
    toks = TOKEN.findall(d)
    out, i, cmd = [], 0, None
    x = y = sx = sy = 0.0
    last_c = None
    while i < len(toks):
        if toks[i].isalpha():
            cmd = toks[i]
            i += 1
            if cmd in "Zz":
                out.append(("Z",))
                x, y = sx, sy
                last_c = None
                continue
        n = ARGS[cmd.upper()]
        a = [float(t) for t in toks[i:i + n]]
        i += n
        rel = cmd.islower()
        c = cmd.upper()
        if c == "M":
            x, y = (x + a[0], y + a[1]) if rel else (a[0], a[1])
            sx, sy = x, y
            out.append(("M", x, y))
            cmd = "l" if rel else "L"
            last_c = None
        elif c == "L":
            x, y = (x + a[0], y + a[1]) if rel else (a[0], a[1])
            out.append(("L", x, y))
            last_c = None
        elif c == "H":
            x = x + a[0] if rel else a[0]
            out.append(("L", x, y))
            last_c = None
        elif c == "V":
            y = y + a[0] if rel else a[0]
            out.append(("L", x, y))
            last_c = None
        elif c in "CS":
            if c == "S":
                c1 = (2 * x - last_c[0], 2 * y - last_c[1]) if last_c else (x, y)
                p = [x + a[0], y + a[1], x + a[2], y + a[3]] if rel else a
                pts = [c1[0], c1[1]] + p
            else:
                pts = [x + a[k] if k % 2 == 0 else y + a[k] for k in range(6)] if rel else a
            out.append(("C",) + tuple(pts))
            last_c = (pts[2], pts[3])
            x, y = pts[4], pts[5]
        elif c == "A":
            ex, ey = (x + a[5], y + a[6]) if rel else (a[5], a[6])
            out.append(("A", a[0], a[1], a[2], a[3], a[4], ex, ey))
            x, y = ex, ey
            last_c = None
        else:
            raise ValueError("unsupported path command " + cmd)
    return out


def transformed(cmds, m):
    """Applies an affine transform made of a rotation, a uniform scale and
    a translation, which is all these files use."""
    if m is None:
        return cmds

    def pt(px, py):
        return (m[0] * px + m[2] * py + m[4], m[1] * px + m[3] * py + m[5])

    scale = math.sqrt(abs(m[0] * m[3] - m[1] * m[2]))
    angle = math.degrees(math.atan2(m[1], m[0]))
    out = []
    for c in cmds:
        if c[0] == "Z":
            out.append(c)
        elif c[0] == "A":
            ex, ey = pt(c[6], c[7])
            out.append(("A", c[1] * scale, c[2] * scale, c[3] + angle, c[4], c[5], ex, ey))
        else:
            vals = []
            for k in range(1, len(c), 2):
                vals.extend(pt(c[k], c[k + 1]))
            out.append((c[0],) + tuple(vals))
    return out


def fmt(cmds):
    def n(v):
        return ("%.3f" % v).rstrip("0").rstrip(".")
    parts = []
    for c in cmds:
        if c[0] == "A":
            parts.append("A%s %s %s %d %d %s %s" % (n(c[1]), n(c[2]), n(c[3]), c[4], c[5], n(c[6]), n(c[7])))
        else:
            parts.append(c[0] + " ".join(n(v) for v in c[1:]))
    return " ".join(parts)


def colour(v):
    if v is None or v == "none":
        return ""
    return v.lower()


def walk(el, st, m, out):
    st = style_of(el, st)
    m = mul(m, matrix_of(el.get("transform")))
    tag = el.tag.replace(NS, "")
    d = None
    if tag == "path":
        d = " ".join(el.get("d").split())
    elif tag == "circle":
        cx, cy, r = (float(el.get(k)) for k in ("cx", "cy", "r"))
        d = f"M {cx - r},{cy} A {r},{r} 0 1 1 {cx + r},{cy} A {r},{r} 0 1 1 {cx - r},{cy} Z"
    if d is not None:
        op = {
            "d": d,
            "fill": colour(st.get("fill")),
            "stroke": colour(st.get("stroke")),
            "w": float(st.get("stroke-width", "1")),
            "cap": st.get("stroke-linecap", "butt"),
            "join": st.get("stroke-linejoin", "miter"),
        }
        op["d"] = fmt(transformed(absolute(d), m))
        out.append(op)
    for child in el:
        walk(child, st, m, out)


def main():
    src = Path(sys.argv[1])
    pieces = {}
    for kind in "kqrbnp":
        for side, key in (("l", kind.upper()), ("d", kind)):
            root = ET.parse(src / f"Chess_{kind}{side}t45.svg").getroot()
            ops = []
            walk(root, {"fill": "#000000"}, None, ops)
            pieces[key] = ops
    print(".pragma library")
    print()
    print("// Chess pieces by Colin M.L. Burnett (Cburnett), used under the BSD")
    print("// license, one of the licenses the author offers on Wikimedia Commons.")
    print("// Generated by tools/make_pieces.py: drawing operations in a 45 x 45 box.")
    print()
    print("var ops = " + json.dumps(pieces, separators=(",", ":")) + ";")


main()
