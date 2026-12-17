#!/usr/bin/env python3
"""The 3D bonus set: eight rendered-looking objects, no plate.

Each icon is built as a silhouette mask at four times the target size and then shaded as a
solid: a light from the upper left, a darker rim where the surface turns away, a specular
patch, and a soft glow behind the object when it is awake. Small sizes get a flatter, bolder
version of the same design (fewer facets, no specular) so they stay readable in the tray.
"""
import math
import os
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageEnhance, ImageFilter

SS = 4
SIZES = (16, 32, 48, 128, 256)


# ----------------------------------------------------------------- helpers

def blank(n):
    return Image.new("L", (n, n), 0)


def arr(img):
    return np.asarray(img, dtype=np.float32) / 255.0


def to_img(a):
    return Image.fromarray(np.clip(a * 255, 0, 255).astype(np.uint8))


def disc(d, cx, cy, r, val=255):
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=val)


def shade(mask, base, light=0.42, spec=0.55, rim=0.45, rim_col=(255, 255, 255),
          spec_pos=(0.34, 0.28), spec_size=0.30, ao=0.35, gloss=0.0,
          spec_col=(255, 255, 255)):
    """Turns a silhouette into a lit solid."""
    n = mask.size[0]
    m = arr(mask)
    soft = arr(mask.filter(ImageFilter.GaussianBlur(n * 0.035)))
    edge = np.clip((1.0 - soft) / 0.55, 0, 1)          # 1 at the silhouette edge
    yy, xx = np.mgrid[0:n, 0:n]
    yn = yy / n
    xn = xx / n

    lum = 1.0 + light * (0.55 - yn) - ao * edge
    rgb = np.zeros((n, n, 3), dtype=np.float32)
    for i in range(3):
        rgb[:, :, i] = base[i] / 255.0 * lum

    # rim light along the upper-left edge
    rimf = edge * np.clip(1.25 - yn * 1.6, 0, 1) * rim
    for i in range(3):
        rgb[:, :, i] += rimf * (rim_col[i] / 255.0)

    # specular patch
    if spec > 0:
        sp = Image.new("L", (n, n), 0)
        sd = ImageDraw.Draw(sp)
        cx, cy = spec_pos[0] * n, spec_pos[1] * n
        r = spec_size * n
        sd.ellipse([cx - r, cy - r * 0.75, cx + r, cy + r * 0.75], fill=255)
        sp = sp.filter(ImageFilter.GaussianBlur(n * 0.05))
        s = arr(sp) * spec
        for i in range(3):
            rgb[:, :, i] += s * (spec_col[i] / 255.0)

    # a glossy sweep: a bright band across the upper third
    if gloss > 0:
        band = np.clip(1.0 - abs(yn - 0.30) / 0.10, 0, 1) * gloss
        for i in range(3):
            rgb[:, :, i] += band

    alpha = m
    out = np.dstack([np.clip(rgb, 0, 1), alpha])
    return Image.fromarray((out * 255).astype(np.uint8), "RGBA")


def glow_behind(shape_rgba, color, radius, strength):
    n = shape_rgba.size[0]
    a = arr(shape_rgba.split()[3])
    g = to_img(a).filter(ImageFilter.GaussianBlur(radius)).point(
        lambda v: int(min(255, (v / 255.0) ** 0.75 * 255 * strength)))
    layer = Image.new("RGBA", (n, n), color + (0,))
    layer.putalpha(g)
    return layer


def finish(layers, size):
    """Composites the layers and cuts the result to the target size."""
    n = layers[0].size[0]
    out = Image.new("RGBA", (n, n), (0, 0, 0, 0))
    for l in layers:
        out = Image.alpha_composite(out, l)
    return out.resize((size, size), Image.LANCZOS)


# ----------------------------------------------------------------- the eight

def m_crescent(n, small=False):
    m = blank(n)
    d = ImageDraw.Draw(m)
    R = 0.36 * n if not small else 0.38 * n
    cx, cy = 0.48 * n, 0.50 * n
    disc(d, cx, cy, R)
    cut = blank(n)
    cd = ImageDraw.Draw(cut)
    disc(cd, (cx + 0.26 * n), (cy - 0.15 * n), R * 0.90)
    return Image.fromarray(np.clip(arr(m) - arr(cut), 0, 1).astype(np.float32).__mul__(255).astype(np.uint8))


def i3d_01(size, lit, small):
    n = size * SS
    mask = m_crescent(n, small)
    base = (232, 240, 255) if lit else (110, 124, 148)
    obj = shade(mask, base, light=0.5, spec=0.75 if not small else 0.35, rim=0.6,
                spec_pos=(0.34, 0.30), spec_size=0.26, gloss=0.25 if not small else 0)
    layers = []
    if lit:
        layers.append(glow_behind(obj, (190, 220, 255), n * (0.030 if not small else 0.018), 0.85))
    layers.append(obj)
    return finish(layers, size)


def m_cloud(n, small):
    m = blank(n)
    d = ImageDraw.Draw(m)
    if small:
        disc(d, 0.32 * n, 0.58 * n, 0.22 * n)
        disc(d, 0.54 * n, 0.44 * n, 0.25 * n)
        disc(d, 0.72 * n, 0.58 * n, 0.20 * n)
        d.rounded_rectangle([0.18 * n, 0.58 * n, 0.84 * n, 0.78 * n], radius=0.10 * n, fill=255)
    else:
        disc(d, 0.28 * n, 0.60 * n, 0.15 * n)
        disc(d, 0.42 * n, 0.47 * n, 0.20 * n)
        disc(d, 0.60 * n, 0.44 * n, 0.17 * n)
        disc(d, 0.74 * n, 0.58 * n, 0.14 * n)
        d.rounded_rectangle([0.16 * n, 0.58 * n, 0.84 * n, 0.76 * n], radius=0.08 * n, fill=255)
    return m


def i3d_02(size, lit, small):
    n = size * SS
    mask = m_cloud(n, small)
    base = (222, 168, 120) if lit else (150, 162, 182)
    obj = shade(mask, base, light=0.36, spec=0.22 if not small else 0.12, rim=0.30,
                spec_pos=(0.36, 0.34), spec_size=0.34, ao=0.45)
    layers = []
    if lit:
        layers.append(glow_behind(obj, (255, 226, 186), n * (0.035 if not small else 0.020), 0.8))
    layers.append(obj)
    return finish(layers, size)


def m_lens(n):
    m = blank(n)
    d = ImageDraw.Draw(m)
    top = []
    bot = []
    steps = 60
    for i in range(steps + 1):
        t = i / steps
        x = (0.10 + 0.80 * t) * n
        y = (0.50 - 0.20 * math.sin(math.pi * t)) * n
        top.append((x, y))
    for i in range(steps + 1):
        t = 1 - i / steps
        x = (0.10 + 0.80 * t) * n
        y = (0.50 + 0.20 * math.sin(math.pi * t)) * n
        bot.append((x, y))
    d.polygon(top + bot, fill=255)
    return m


def i3d_03(size, lit, small):
    n = size * SS
    mask = m_lens(n)
    base = (226, 244, 255) if lit else (58, 70, 88)
    obj = shade(mask, base, light=0.45, spec=0.7 if not small else 0.3, rim=0.5,
                spec_pos=(0.38, 0.40), spec_size=0.30, gloss=0.2 if not small else 0)
    layers = []
    if lit:
        layers.append(glow_behind(obj, (170, 240, 255), n * (0.030 if not small else 0.018), 0.85))
    layers.append(obj)
    if lit or not small:
        # the iris: a ring and a pupil, drawn flat on the lens
        iris = Image.new("RGBA", (n, n), (0, 0, 0, 0))
        idr = ImageDraw.Draw(iris)
        cx, cy = 0.50 * n, 0.50 * n
        rr = 0.115 * n
        col = (52, 196, 226, 255) if lit else (96, 110, 130, 255)
        idr.ellipse([cx - rr, cy - rr, cx + rr, cy + rr], outline=col, width=max(1, int(0.035 * n)))
        idr.ellipse([cx - rr * 0.42, cy - rr * 0.42, cx + rr * 0.42, cy + rr * 0.42],
                    fill=(18, 46, 66, 255) if lit else (36, 44, 58, 255))
        iris.putalpha(Image.composite(iris.split()[3], blank(n), mask))
        layers.append(iris)
    return finish(layers, size)


def i3d_04(size, lit, small):
    n = size * SS
    ring = blank(n)
    d = ImageDraw.Draw(ring)
    cx, cy = 0.5 * n, 0.5 * n
    ro, ri = 0.40 * n, 0.28 * n
    disc(d, cx, cy, ro)
    cut = blank(n)
    disc(ImageDraw.Draw(cut), cx, cy, ri)
    ring = Image.fromarray(np.clip(arr(ring) - arr(cut), 0, 1).astype(np.float32).__mul__(255).astype(np.uint8))

    face = blank(n)
    disc(ImageDraw.Draw(face), cx, cy, ri * 0.98)

    # brass: banded gradient around the ring
    yy, xx = np.mgrid[0:n, 0:n]
    ang = np.arctan2(yy - cy, xx - cx)
    band = 0.5 + 0.5 * np.cos(ang * 2.0 - 1.1)
    brass = np.zeros((n, n, 4), dtype=np.float32)
    for i, c in enumerate((212, 178, 112)):
        brass[:, :, i] = (c / 255.0) * (0.62 + 0.55 * band)
    brass[:, :, 3] = arr(ring)
    ring_img = Image.fromarray((np.clip(brass, 0, 1) * 255).astype(np.uint8), "RGBA")

    face_col = (28, 132, 240) if lit else (52, 62, 84)
    face_img = shade(face, face_col, light=0.30, spec=0.35 if not small else 0.15, rim=0.2,
                     spec_pos=(0.44, 0.36), spec_size=0.26)

    glyph = Image.new("RGBA", (n, n), (0, 0, 0, 0))
    gd = ImageDraw.Draw(glyph)
    gr = 0.13 * n
    gcol = (232, 206, 150, 255)
    gd.arc([cx - gr, cy - gr, cx + gr, cy + gr], start=130, end=410, fill=gcol, width=max(2, int(0.035 * n)))
    gd.line([cx, cy - gr * 1.25, cx, cy - gr * 0.15], fill=gcol, width=max(2, int(0.035 * n)))
    glyph.putalpha(Image.composite(glyph.split()[3], blank(n), face))

    layers = []
    if lit:
        layers.append(glow_behind(ring_img, (255, 236, 190), n * (0.032 if not small else 0.019), 0.8))
    layers += [ring_img, face_img, glyph]
    return finish(layers, size)


def i3d_06(size, lit, small):
    n = size * SS
    m = blank(n)
    d = ImageDraw.Draw(m)
    w = int(0.115 * n)
    pts = [(0.26 * n, 0.26 * n), (0.74 * n, 0.26 * n), (0.26 * n, 0.74 * n), (0.74 * n, 0.74 * n)]
    d.line(pts, fill=255, width=w, joint="curve")
    for p in (pts[0], pts[-1]):
        d.rectangle([p[0] - w / 2, p[1] - w / 2, p[0] + w / 2, p[1] + w / 2], fill=255)
    base = (86, 226, 240) if lit else (74, 88, 118)
    obj = shade(m, base, light=0.55, spec=0.6 if not small else 0.25, rim=0.5,
                spec_pos=(0.34, 0.30), spec_size=0.22, ao=0.5)
    layers = []
    if lit:
        layers.append(glow_behind(obj, (150, 245, 255), n * (0.032 if not small else 0.019), 0.9))
    layers.append(obj)
    return finish(layers, size)


def m_shield(n):
    m = blank(n)
    d = ImageDraw.Draw(m)
    pts = [(0.50 * n, 0.10 * n), (0.86 * n, 0.24 * n), (0.82 * n, 0.58 * n),
           (0.50 * n, 0.90 * n), (0.18 * n, 0.58 * n), (0.14 * n, 0.24 * n)]
    d.polygon(pts, fill=255)
    return m


def i3d_07(size, lit, small):
    n = size * SS
    mask = m_shield(n)
    metal = shade(mask, (198, 210, 224), light=0.5, spec=0.5 if not small else 0.2, rim=0.55,
                  spec_pos=(0.40, 0.26), spec_size=0.28, gloss=0.18 if not small else 0)
    # the inset face
    inner = blank(n)
    d = ImageDraw.Draw(inner)
    pts = [(0.50 * n, 0.20 * n), (0.77 * n, 0.30 * n), (0.74 * n, 0.56 * n),
           (0.50 * n, 0.80 * n), (0.26 * n, 0.56 * n), (0.23 * n, 0.30 * n)]
    d.polygon(pts, fill=255)
    face_col = (30, 134, 240) if lit else (44, 54, 70)
    face = shade(inner, face_col, light=0.28, spec=0.28 if not small else 0.1, rim=0.15,
                 spec_pos=(0.44, 0.34), spec_size=0.24)
    layers = []
    if lit:
        layers.append(glow_behind(metal, (200, 228, 255), n * (0.030 if not small else 0.018), 0.8))
    layers += [metal, face]
    return finish(layers, size)


def i3d_08(size, lit, small):
    n = size * SS
    outer = blank(n)
    d = ImageDraw.Draw(outer)
    cx, cy = 0.5 * n, 0.5 * n
    disc(d, cx, cy, 0.40 * n)
    hole = blank(n)
    disc(ImageDraw.Draw(hole), cx, cy, 0.16 * n)
    ring = Image.fromarray(np.clip(arr(outer) - arr(hole), 0, 1).astype(np.float32).__mul__(255).astype(np.uint8))
    base = (76, 168, 255) if lit else (150, 160, 190)
    obj = shade(ring, base, light=0.42, spec=0.30 if not small else 0.18, rim=0.45,
                spec_pos=(0.38, 0.31), spec_size=0.17, gloss=0.0, ao=0.5,
                spec_col=(206, 232, 255))
    # the inside of the hole: a dark crescent of shadow at the top
    shadow = Image.new("RGBA", (n, n), (0, 0, 0, 0))
    sd = ImageDraw.Draw(shadow)
    sd.arc([cx - 0.185 * n, cy - 0.185 * n, cx + 0.185 * n, cy + 0.185 * n], start=195, end=345,
           fill=(16, 26, 44, 170), width=max(2, int(0.055 * n)))
    sd.arc([cx - 0.385 * n, cy - 0.385 * n, cx + 0.385 * n, cy + 0.385 * n], start=20, end=170,
           fill=(0, 0, 0, 70), width=max(2, int(0.04 * n)))
    shadow = shadow.filter(ImageFilter.GaussianBlur(n * 0.012))
    layers = []
    if lit:
        layers.append(glow_behind(obj, (150, 205, 255), n * (0.032 if not small else 0.019), 0.85))
    layers += [obj, shadow]
    return finish(layers, size)


def i3d_09(size, lit, small):
    n = size * SS
    shade_mask = blank(n)
    d = ImageDraw.Draw(shade_mask)
    d.polygon([(0.37 * n, 0.17 * n), (0.63 * n, 0.17 * n), (0.82 * n, 0.52 * n), (0.18 * n, 0.52 * n)], fill=255)
    d.ellipse([0.37 * n, 0.11 * n, 0.63 * n, 0.23 * n], fill=255)
    d.ellipse([0.18 * n, 0.49 * n, 0.82 * n, 0.555 * n], fill=255)
    stem = blank(n)
    sd = ImageDraw.Draw(stem)
    sd.rounded_rectangle([0.455 * n, 0.52 * n, 0.545 * n, 0.78 * n], radius=0.02 * n, fill=255)
    base = blank(n)
    bd = ImageDraw.Draw(base)
    bd.ellipse([0.29 * n, 0.755 * n, 0.71 * n, 0.875 * n], fill=255)

    ceramic = (236, 240, 248) if lit else (198, 208, 222)
    sh = shade(shade_mask, ceramic, light=0.42, spec=0.45 if not small else 0.2, rim=0.35,
               spec_pos=(0.40, 0.26), spec_size=0.30, gloss=0.15 if not small else 0)
    st = shade(stem, (168, 178, 194) if not lit else (208, 214, 226), light=0.3, spec=0.2, rim=0.2, spec_size=0.2)
    bs = shade(base, (176, 186, 200) if not lit else (214, 220, 232), light=0.3, spec=0.25, rim=0.2, spec_size=0.2)
    layers = []
    if lit:
        layers.append(glow_behind(sh, (255, 240, 210), n * (0.035 if not small else 0.020), 0.8))
    layers += [st, bs, sh]
    return finish(layers, size)


ICONS3D = {
    "d01": i3d_01, "d02": i3d_02, "d03": i3d_03, "d04": i3d_04,
    "d06": i3d_06, "d07": i3d_07, "d08": i3d_08, "d09": i3d_09,
}


def fit_small(im, size, fill=0.96):
    """Crops to the object and fills the tile: 16 and 32 px need the pixels."""
    bb = im.split()[3].getbbox()
    if bb:
        im = im.crop(bb)
    target = max(8, int(round(size * fill)))
    im = im.resize((target, target), Image.LANCZOS)
    canvas = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    canvas.paste(im, ((size - target) // 2, (size - target) // 2), im)
    return canvas


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else "assets/icons"
    os.makedirs(out, exist_ok=True)
    for iid, fn in ICONS3D.items():
        for size in SIZES:
            for lit, state in ((True, "on"), (False, "off")):
                if size <= 32:
                    im = fit_small(fn(48, lit, True), size)
                    rgb = ImageEnhance.Contrast(im.convert("RGB")).enhance(1.12)
                    im = Image.merge("RGBA", (*rgb.split(), im.split()[3]))
                else:
                    im = fn(size, lit, False)
                if size <= 128:
                    im.quantize(colors=128, method=Image.FASTOCTREE).save(
                        os.path.join(out, f"{iid}-{state}-{size}.png"), optimize=True)
    print("3d icons written to", out)


if __name__ == "__main__":
    main()
