#!/usr/bin/env python3
"""Render a cached Monde scene (JSON) to a PNG, with hotspot boxes."""
import json, sys
from PIL import Image, ImageDraw

def main(src, out, boxes=True):
    sc = json.load(open(src))
    s = 1.0
    img = Image.new("L", (1000, 1000), 255)
    d = ImageDraw.Draw(img)
    for p in sc["prims"]:
        pts = list(zip(p["p"][0::2], p["p"][1::2]))
        if p.get("f", -1) >= 0 and len(pts) >= 3:
            d.polygon(pts, fill=p["f"])
        if p.get("w", 0) > 0:
            if p.get("z"):
                pts = pts + [pts[0]]
            d.line(pts, fill=p.get("s", 0), width=max(1, round(p["w"])), joint="curve")
    if boxes:
        for g in sc["groupes"]:
            if g["id"].startswith("o-"):
                x, y, w, h = g["box"]
                d.rectangle([x, y, x + w, y + h], outline=160, width=2)
    img.save(out)
    print(sc["titre"], len(sc["prims"]), "prims")

if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2], len(sys.argv) < 4)
