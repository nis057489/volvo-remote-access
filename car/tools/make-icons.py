#!/usr/bin/env python3
"""Makes the app's pictures and those of the phone app (needs Pillow). The results are in the repository, so this is only needed to change them.

The unit scales the whole canvas, so what is drawn in assets/ takes up only 68 % of it, as in Homebrew and Weather: SIZES.
The other icons in qml/icons/ are Google's, in white."""
import os

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WEB = os.path.join(os.path.dirname(HERE), "server", "web")
SIZES = {"app_pane": (84, 56), "icon": (84, 56), "mini": (80, 54), "tile_icon": (176, 120)}      # canvas, drawing
WHITE, NONE = (255, 255, 255, 255), (0, 0, 0, 0)


def car(n):
    """a car from the front, with waves above it"""
    im = Image.new("RGBA", (n * 4, n * 4))
    d, u = ImageDraw.Draw(im), n * 4 / 24
    b = lambda *a: [x * u for x in a]
    for r in (3.2, 6):
        d.arc(b(12 - r, 6.6 - r, 12 + r, 6.6 + r), 215, 325, fill=WHITE, width=int(1.3 * u))
    d.polygon([(x * u, y * u) for x, y in ((7, 9), (17, 9), (19.4, 14.5), (4.6, 14.5))], fill=WHITE)
    d.rounded_rectangle(b(3.4, 13.4, 20.6, 19.6), 1.6 * u, fill=WHITE)
    d.rectangle(b(4.4, 19, 7.4, 21.6), fill=WHITE); d.rectangle(b(16.6, 19, 19.6, 21.6), fill=WHITE)
    d.polygon([(x * u, y * u) for x, y in ((8, 10.4), (16, 10.4), (17.2, 13.4), (6.8, 13.4))], fill=NONE)
    d.ellipse(b(5.2, 15.2, 7.8, 17.8), fill=NONE); d.ellipse(b(16.2, 15.2, 18.8, 17.8), fill=NONE)
    return im.resize((n, n), Image.LANCZOS)


def app_icon(canvas, size, round_=True):
    s = size * 4
    im = Image.new("RGBA", (s, s))
    for y in range(s):
        ImageDraw.Draw(im).line((0, y, s, y), fill=tuple(int(a + (b - a) * y / s) for a, b in zip((46, 134, 171), (18, 58, 92))) + (255,))
    p = car(int(s * .72)); im.alpha_composite(p, (int(s * .14), int(s * .13)))
    if round_:
        m = Image.new("L", (s, s)); ImageDraw.Draw(m).rounded_rectangle((0, 0, s - 1, s - 1), s * .22, fill=255); im.putalpha(m)
    out = Image.new("RGBA", (canvas, canvas))
    out.alpha_composite(im.resize((size, size), Image.LANCZOS), ((canvas - size) // 2,) * 2)
    return out


car(130).save(os.path.join(HERE, "qml", "icons", "car.png"), optimize=True)
for name, (canvas, size) in SIZES.items():
    app_icon(canvas, size).save(os.path.join(HERE, "assets", name + ".png"), optimize=True)
os.makedirs(WEB, exist_ok=True)
for size in (180, 512):
    app_icon(size, size, False).convert("RGB").save(os.path.join(WEB, "icon-%d.png" % size), optimize=True)
