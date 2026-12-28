#!/usr/bin/env python3
"""Generate status badge overlays for the tray icon.

Each badge is a full-size transparent PNG (same dimensions as
assets/icon.png) with a small circular badge in the bottom-right corner,
ready to be alpha-composited over the base icon at runtime (no positioning
logic needed in Go).

IMPORTANT: SIZE below must match the dimensions of assets/icon.png — the
Go compositor (internal/trayicon) draws the badge overlay at the base
icon's bounds and errors out on a size mismatch. If you change the base
icon's size, update SIZE here and re-run this script.

Badges: paused, download, upload, both (download+upload), error.
The circle is white with a thin dark ring for separation from any
background; glyphs are colored per state.

Run from the repo root:  python3 scripts/gen_badges.py
Also writes /tmp/badges_preview.png (base + each badge composited) for
visual checks.
"""

import os
import sys

from PIL import Image, ImageDraw

SIZE = 256  # must match assets/icon.png
# Badge circle: centered at (194, 194), radius 56 -> 6px margin from edges.
CX, CY, R = 194, 194, 56
RING_W = 6  # dark separation ring width
WHITE = (255, 255, 255, 255)
RING = (15, 23, 42, 255)  # slate-900, thin separation ring
GLYPH = {
    "paused": (217, 119, 6, 255),   # amber-600
    "down": (37, 99, 235, 255),     # blue-600
    "up": (22, 163, 74, 255),       # green-600
    "both_up": (22, 163, 74, 255),
    "both_down": (37, 99, 235, 255),
    "error": (220, 38, 38, 255),    # red-600
}

OUT_DIR = os.path.join(os.path.dirname(__file__), "..", "internal",
                       "trayicon", "badges")
BASE_ICON = os.path.join(os.path.dirname(__file__), "..", "assets", "icon.png")


def new_canvas():
    img = Image.new("RGBA", (SIZE, SIZE), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    # Dark ring first (slightly larger), then white fill on top.
    d.ellipse([CX - R, CY - R, CX + R, CY + R], fill=RING)
    d.ellipse([CX - R + RING_W, CY - R + RING_W,
               CX + R - RING_W, CY + R - RING_W], fill=WHITE)
    return img, d


def arrow(d, cx, cy, direction, color, half_len=26, shaft_w=14, head_w=44, head_h=22):
    """Draw a vertical arrow centered at (cx, cy); direction is +1 down / -1 up."""
    tip_y = cy + direction * half_len
    base_y = tip_y - direction * head_h
    # Shaft.
    d.rectangle([cx - shaft_w // 2, min(cy - direction * half_len, base_y),
                 cx + shaft_w // 2 - 1, max(cy - direction * half_len, base_y)],
                fill=color)
    # Head (triangle).
    d.polygon([(cx - head_w // 2, base_y), (cx + head_w // 2, base_y), (cx, tip_y)],
              fill=color)


def make(name):
    img, d = new_canvas()
    if name == "paused":
        c = GLYPH["paused"]
        # Two vertical bars.
        for dx in (-18, 6):
            d.rounded_rectangle([CX + dx, CY - 26, CX + dx + 12, CY + 26],
                                radius=4, fill=c)
    elif name == "down":
        arrow(d, CX, CY, +1, GLYPH["down"])
    elif name == "up":
        arrow(d, CX, CY, -1, GLYPH["up"])
    elif name == "both":
        arrow(d, CX - 22, CY, -1, GLYPH["both_up"])
        arrow(d, CX + 22, CY, +1, GLYPH["both_down"])
    elif name == "error":
        c = GLYPH["error"]
        d.rounded_rectangle([CX - 8, CY - 30, CX + 6, CY + 8], radius=6, fill=c)
        d.ellipse([CX - 8, CY + 16, CX + 6, CY + 30], fill=c)
    else:
        raise ValueError(name)
    return img


def main():
    # Guard against base-icon/badge size drift: the Go compositor requires
    # the overlay to exactly match the base icon's dimensions.
    base = Image.open(BASE_ICON).convert("RGBA")
    if base.size != (SIZE, SIZE):
        sys.exit(f"error: assets/icon.png is {base.size[0]}x{base.size[1]} "
                 f"but SIZE is {SIZE}x{SIZE} — update SIZE in this script "
                 f"(and the badge geometry) to match the base icon")

    os.makedirs(OUT_DIR, exist_ok=True)
    names = ["paused", "down", "up", "both", "error"]
    badges = {}
    for n in names:
        img = make(n)
        img.save(os.path.join(OUT_DIR, n + ".png"))
        badges[n] = img
        print("wrote", os.path.join(OUT_DIR, n + ".png"))

    # Preview: base icon with each badge composited, in a row.
    gap = 16
    preview = Image.new("RGBA", (len(names) * (SIZE + gap) + gap, SIZE + 2 * gap),
                        (240, 240, 240, 255))
    for i, n in enumerate(names):
        comp = Image.alpha_composite(base, badges[n])
        preview.alpha_composite(comp, (gap + i * (SIZE + gap), gap))
    preview.save("/tmp/badges_preview.png")
    print("wrote /tmp/badges_preview.png")


if __name__ == "__main__":
    main()