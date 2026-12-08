"""Draws assets/icon.png: an easel-like frame with a brush stroke."""
import math
import sys
from PIL import Image, ImageDraw

S = 4  # supersampling
W = 256 * S
img = Image.new("L", (W, W), 255)
d = ImageDraw.Draw(img)
# Canvas frame, rounded, thick outline like the other launcher icons.
d.rounded_rectangle([28 * S, 20 * S, 228 * S, 196 * S], radius=22 * S, outline=0, width=14 * S, fill=255)
# Easel legs.
d.line([(70 * S, 196 * S), (48 * S, 244 * S)], fill=0, width=14 * S)
d.line([(186 * S, 196 * S), (208 * S, 244 * S)], fill=0, width=14 * S)
# A pressure stroke: thin to thick wave.
pts = []
for i in range(0, 101):
    t = i / 100
    x = 58 + 140 * t
    y = 128 - 34 * math.sin(t * math.pi * 1.6)
    pts.append((x * S, y * S, (2 + 14 * t) * S))
for x, y, r in pts:
    d.ellipse([x - r, y - r, x + r, y + r], fill=0)
# Grey dabs, dithered look.
for k, (cx, cy) in enumerate([(78, 70), (102, 62)]):
    for yy in range(-14, 15, 3):
        for xx in range(-14, 15, 3):
            if xx * xx + yy * yy <= 196 and (xx // 3 + yy // 3 + k) % 2 == 0:
                d.rectangle([(cx + xx) * S, (cy + yy) * S, (cx + xx + 2) * S, (cy + yy + 2) * S], fill=0)
img = img.resize((256, 256), Image.LANCZOS)
img.save(sys.argv[1] if len(sys.argv) > 1 else "assets/icon.png")
