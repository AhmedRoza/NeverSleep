#!/usr/bin/env python3
"""His artwork, used exactly as delivered: the full square with its own background, scaled.

No crop, no mask, no glow change, no redraw. The stopped state is the same picture dimmed to
grey, the way the rest of the set looks when the app is off.
"""
import os
import sys

from PIL import Image, ImageDraw, ImageFilter, ImageOps

SRC = os.path.join(os.path.dirname(os.path.abspath(__file__)), "artwork", "crescent.jpg")
SIZES = (16, 32, 48, 128, 256)

# Windows 11 app icons are a rounded square; this is the radius they use, as a share of the side.
RADIUS = 0.20


def scaled(size, sharpen=False):
    im = Image.open(SRC).convert("RGB")
    out = im.resize((size, size), Image.LANCZOS)
    if sharpen:
        out = out.filter(ImageFilter.UnsharpMask(radius=1.2, percent=90, threshold=2))
    return out


def rounded(im, radius=RADIUS):
    """Cuts the square into a rounded square. Everything outside the corners is transparent;
    nothing inside is touched."""
    size = im.size[0]
    n = size * 4
    mask = Image.new("L", (n, n), 0)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, n - 1, n - 1], radius=int(round(n * radius)), fill=255)
    mask = mask.resize((size, size), Image.LANCZOS)
    out = im.convert("RGBA")
    out.putalpha(mask)
    return out


def dimmed(im):
    """The same picture, dimmed to a grey slate."""
    g = ImageOps.grayscale(im)
    return ImageOps.colorize(g, black=(7, 8, 10), white=(126, 132, 146)).convert("RGB")


def main():
    icons_dir = sys.argv[1]
    winres_dir = sys.argv[2]
    os.makedirs(icons_dir, exist_ok=True)
    os.makedirs(winres_dir, exist_ok=True)
    for size in SIZES:
        on = rounded(scaled(size))
        if size <= 128:
            on.save(f"{icons_dir}/d11-on-{size}.png", optimize=True)
            rounded(dimmed(scaled(size))).save(f"{icons_dir}/d11-off-{size}.png", optimize=True)
        on.save(f"{winres_dir}/icon{size}.png")
    print("artwork icons written")


if __name__ == "__main__":
    main()
