#!/usr/bin/env python3
"""Squircle Glass treatment for the eighteen Never Sleep symbols.

A squircle plate of tinted glass: a soft vertical gradient, a lit rim along the top edge and
a dark one along the bottom, a specular sweep, and the symbol sitting on it in Cupertino blue
while the PC is being kept awake, grey while it is allowed to sleep.

The symbol geometry is the one already checked in the flat set (gen.py); this only puts it on
the glass plate. 16 and 32 px get a flatter plate and a bolder symbol, because gradients and
a specular sweep turn to mush at that size.
"""
import os
import sys

from PIL import Image, ImageDraw, ImageFilter

import gen
from gen import C, BLUE, GREY

SS = 4
SIZES = (16, 32, 48, 128, 256)

BLUE_GLASS = (10, 132, 255, 255)   # the symbol while awake
GREY_GLASS = (166, 166, 173, 255)  # the symbol while stopped
TINT_ON = (0, 122, 255)            # the glass picks up the blue when it is awake
TINT_OFF = (150, 160, 175)

GLASS_TOP = (44, 54, 68)
GLASS_BOTTOM = (18, 23, 31)


def squircle(size_px, radius=0.30):
    """A squircle mask: a rounded square with a generous radius."""
    m = Image.new("L", (size_px, size_px), 0)
    d = ImageDraw.Draw(m)
    d.rounded_rectangle([0, 0, size_px - 1, size_px - 1], radius=radius * size_px, fill=255)
    return m


def vgrad(size_px, top, bottom):
    g = Image.new("RGB", (1, size_px))
    for y in range(size_px):
        t = y / max(1, size_px - 1)
        g.putpixel((0, y), tuple(int(top[i] + (bottom[i] - top[i]) * t) for i in range(3)))
    return g.resize((size_px, size_px), Image.BILINEAR)


def mix(c1, c2, t):
    return tuple(int(c1[i] + (c2[i] - c1[i]) * t) for i in range(3))


def plate(size, lit):
    """The glass squircle at four times the target size."""
    n = size * SS
    small = size <= 32
    m = squircle(n)

    # the glass itself: a vertical gradient, tinted a little by the state
    tint = TINT_ON if lit else TINT_OFF
    amount = 0.16 if lit else 0.06
    top = mix(GLASS_TOP, tint, amount)
    bottom = mix(GLASS_BOTTOM, tint, amount * 0.6)
    glass = vgrad(n, top, bottom).convert("RGBA")
    out = Image.new("RGBA", (n, n), (0, 0, 0, 0))
    out.paste(glass, (0, 0), m)

    if not small:
        # the rim: bright along the top, dark along the bottom
        rim = Image.new("RGBA", (n, n), (0, 0, 0, 0))
        rd = ImageDraw.Draw(rim)
        w = max(1, int(0.012 * n))
        rd.rounded_rectangle([w / 2, w / 2, n - w / 2 - 1, n - w / 2 - 1], radius=0.30 * n,
                             outline=(255, 255, 255, 110), width=w)
        shade = Image.new("RGBA", (n, n), (0, 0, 0, 0))
        sd = ImageDraw.Draw(shade)
        sd.rounded_rectangle([w / 2, n * 0.45, n - w / 2 - 1, n - w / 2 - 1], radius=0.30 * n,
                             outline=(0, 0, 0, 90), width=w)
        out = Image.alpha_composite(out, Image.composite(rim, Image.new("RGBA", (n, n), (0, 0, 0, 0)), m))
        out = Image.alpha_composite(out, Image.composite(shade, Image.new("RGBA", (n, n), (0, 0, 0, 0)), m))

        # a soft specular sweep across the top third
        spec = Image.new("L", (n, n), 0)
        spd = ImageDraw.Draw(spec)
        spd.ellipse([n * 0.10, -n * 0.46, n * 0.90, n * 0.34], fill=44)
        spec = spec.filter(ImageFilter.GaussianBlur(n * 0.09))
        white = Image.new("RGBA", (n, n), (255, 255, 255, 0))
        white.putalpha(Image.composite(spec, Image.new("L", (n, n), 0), m))
        out = Image.alpha_composite(out, white)
    else:
        # 16 and 32: one crisp rim, nothing else
        rim = Image.new("RGBA", (n, n), (0, 0, 0, 0))
        rd = ImageDraw.Draw(rim)
        w = max(1, int(round(0.06 * n)))
        rd.rounded_rectangle([w / 2, w / 2, n - w / 2 - 1, n - w / 2 - 1], radius=0.30 * n,
                             outline=(255, 255, 255, 120), width=w)
        out = Image.alpha_composite(out, Image.composite(rim, Image.new("RGBA", (n, n), (0, 0, 0, 0)), m))
    return out, m


def symbol(size, on_fn, off_fn, lit, small):
    """The symbol, drawn on its own transparent canvas at 62 percent of the plate."""
    inner = max(6, int(round(size * 0.66)))
    c = C(inner)
    fn = on_fn if lit else off_fn
    col = BLUE_GLASS if lit else GREY_GLASS
    w = 0.095 * (1.25 if small else 1.0)
    try:
        fn(c, col, w, small)
    except TypeError:
        fn(c, col, w)
    return c.img


def render(iid, size, lit):
    name, on_fn, off_fn = gen.ICONS[iid]
    small = size <= 32
    n = size * SS
    base, mask = plate(size, lit)
    sym = symbol(size, on_fn, off_fn, lit, small)
    pad = (n - sym.width) // 2
    out = base.copy()
    out.paste(sym, (pad, pad), sym)
    # keep every pixel inside the squircle
    clipped = Image.new("RGBA", (n, n), (0, 0, 0, 0))
    clipped.paste(out, (0, 0), mask)
    return clipped.resize((size, size), Image.LANCZOS)


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else "assets/icons"
    ico = sys.argv[2] if len(sys.argv) > 2 else "ico"
    os.makedirs(out, exist_ok=True)
    os.makedirs(ico, exist_ok=True)
    for iid in gen.ICONS:
        for size in SIZES:
            for lit, state in ((True, "on"), (False, "off")):
                im = render(iid, size, lit)
                if size <= 128:
                    im.quantize(colors=96, method=Image.FASTOCTREE).save(
                        os.path.join(out, f"{iid}-{state}-{size}.png"), optimize=True)
                if iid == "i06" and lit:
                    im.save(os.path.join(ico, f"icon{size}.png"), optimize=True)
    print("squircle glass icons:", len(os.listdir(out)), "files in", out)


if __name__ == "__main__":
    main()
