# Icon forge

The scripts that draw the icon family in `src/assets/icons`, kept here so the artwork is
reproducible rather than hand-made.

Each one takes the icon folder and the winres folder as arguments, and writes the same bytes
that are committed:

```sh
python3 tools/iconforge/gen_glass.py src/assets/icons build/winres   # the eighteen flat designs, Squircle Glass
python3 tools/iconforge/gen_3d.py    src/assets/icons build/winres   # the eight 3D designs
python3 tools/iconforge/gen_art.py   src/assets/icons build/winres   # the crescent artwork, as delivered
```

`gen_art.py` reads `artwork/crescent.jpg` and only scales it, cuts the Windows 11 rounded
corners, and dims it for the stopped state; nothing inside the picture is redrawn. The six
legacy letters (`a` to `f`) are assets from 2027.1.0 and are not generated here.

Requires Python 3 with Pillow (and numpy for `gen_glass.py`).
