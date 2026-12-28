#!/usr/bin/env python3
"""Generate status badge overlays for the tray icon.

Each badge is a full-size 128x128 transparent PNG with a small circular
badge in the bottom-right corner, ready to be alpha-composited over the
base icon at runtime (no positioning logic needed in Go).

Badges: paused, download, upload, both (download+upload), error.
The circle is white with a thin dark ring for separation from any
background; glyphs are colored per state.

Run from the repo root:  python3 scripts/gen_badges.py
Also writes /tmp/badges_preview.png (base + each badge composited) for
visual checks.
"""

import os

from PIL import Image, ImageDraw

SIZE = 128
# Badge circle: diameter 56, centered at (97, 97) -> 3px margin from edges.
CX, CY, R = 97, 97, 28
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


def new_canvas():
    img = Image.new("RGBA", (SIZE, SIZE), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    # Dark ring first (slightly larger), then white fill on top.
    d.ellipse([CX - R, CY - R, CX + R, CY + R], fill=RING)
    d.ellipse([CX - R + 3, CY - R + 3, CX + R - 3, CY + R - 3], fill=WHITE)
    return img, d


def arrow(d, cx, cy, direction, color, half_len=13, shaft_w=7, head_w=22, head_h=11):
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
        for dx in (-9, 3):
            d.rounded_rectangle([CX + dx, CY - 13, CX + dx + 6, CY + 13],
                                radius=2, fill=c)
    elif name == "down":
        arrow(d, CX, CY, +1, GLYPH["down"])
    elif name == "up":
        arrow(d, CX, CY, -1, GLYPH["up"])
    elif name == "both":
        arrow(d, CX - 11, CY, -1, GLYPH["both_up"])
        arrow(d, CX + 11, CY, +1, GLYPH["both_down"])
    elif name == "error":
        c = GLYPH["error"]
        d.rounded_rectangle([CX - 4, CY - 15, CX + 3, CY + 4], radius=3, fill=c)
        d.ellipse([CX - 4, CY + 8, CX + 3, CY + 15], fill=c)
    else:
        raise ValueError(name)
    return img


def main():
    os.makedirs(OUT_DIR, exist_ok=True)
    names = ["paused", "down", "up", "both", "error"]
    badges = {}
    for n in names:
        img = make(n)
        img.save(os.path.join(OUT_DIR, n + ".png"))
        badges[n] = img
        print("wrote", os.path.join(OUT_DIR, n + ".png"))

    # Preview: base icon with each badge composited, in a row.
    base = Image.open(os.path.join(os.path.dirname(__file__), "..",
                                   "assets", "icon.png")).convert("RGBA")
    gap = 8
    preview = Image.new("RGBA", (len(names) * (SIZE + gap) + gap, SIZE + 2 * gap),
                        (240, 240, 240, 255))
    for i, n in enumerate(names):
        comp = Image.alpha_composite(base, badges[n])
        preview.alpha_composite(comp, (gap + i * (SIZE + gap), gap))
    preview.save("/tmp/badges_preview.png")
    print("wrote /tmp/badges_preview.png")


if __name__ == "__main__":
    main()