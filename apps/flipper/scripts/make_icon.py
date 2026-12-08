"""Draws icon.png: a ball above two flippers, black on white."""
from pathlib import Path
from PIL import Image, ImageDraw

img = Image.new("RGB", (256, 256), "white")
d = ImageDraw.Draw(img)
d.rounded_rectangle((8, 8, 248, 248), radius=36, outline="black", width=10)
d.ellipse((104, 52, 152, 100), fill="black")
d.ellipse((116, 62, 128, 74), fill="white")
d.line((52, 160, 116, 196), fill="black", width=22)
d.line((204, 160, 140, 196), fill="black", width=22)
for x, y in ((52, 160), (204, 160)):
    d.ellipse((x - 15, y - 15, x + 15, y + 15), fill="black")
img.save(Path(__file__).resolve().parent.parent / "icon.png")
