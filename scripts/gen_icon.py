#!/usr/bin/env python3
"""Generate the tray/app icon (and later per-state icons) as PNG.

Uses only the Python standard library so it can run anywhere, including
inside the devcontainer if needed.

Design: rounded-square background (Breeze-ish blue) with a white status
ring — a placeholder for the future Resilio Sync status colors.

Usage:
    python3 scripts/gen_icon.py                 # writes assets/icon.png
    python3 scripts/gen_icon.py --bg 3dae4e --out assets/icon-green.png
"""

import argparse
import math
import struct
import zlib
from pathlib import Path

SIZE = 128  # output resolution; trays scale it down


def png_chunk(tag: bytes, data: bytes) -> bytes:
    body = tag + data
    return struct.pack(">I", len(data)) + body + struct.pack(">I", zlib.crc32(body) & 0xFFFFFFFF)


def write_png(path: Path, width: int, height: int, rows: list[list[tuple[int, int, int, int]]]) -> None:
    raw = b"".join(
        b"\x00" + b"".join(struct.pack("BBBB", *px) for px in row) for row in rows
    )
    data = (
        b"\x89PNG\r\n\x1a\n"
        + png_chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0))
        + png_chunk(b"IDAT", zlib.compress(raw, 9))
        + png_chunk(b"IEND", b"")
    )
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)


def clamp(v: float, lo: float = 0.0, hi: float = 1.0) -> float:
    return max(lo, min(hi, v))


def rounded_rect_coverage(x: float, y: float, half: float, radius: float) -> float:
    """Signed-distance-based coverage for anti-aliased rounded square edges."""
    dx = abs(x) - half + radius
    dy = abs(y) - half + radius
    ax, ay = max(dx, 0.0), max(dy, 0.0)
    dist = math.hypot(ax, ay) + min(max(dx, dy), 0.0) - radius
    return clamp(0.5 - dist)


def make_rows(bg: tuple[int, int, int]):
    c = (SIZE - 1) / 2.0
    half = SIZE / 2.0 - 4.0  # small margin
    radius = SIZE * 0.22
    ring_outer, ring_inner = SIZE * 0.30, SIZE * 0.20
    rows = []
    for py in range(SIZE):
        row = []
        for px in range(SIZE):
            x, y = px - c, py - c
            bg_cov = rounded_rect_coverage(x, y, half, radius)
            d = math.hypot(x, y)
            # Anti-aliased ring: 1 inside the band, fading at both edges.
            ring_cov = clamp(min(d - ring_inner, ring_outer - d) + 0.5)
            # Composite the white ring over the background, then fade the
            # whole pixel out via the rounded-square alpha.
            r = int((bg[0] * (1 - ring_cov) + 255 * ring_cov) * 1.0)
            g = int((bg[1] * (1 - ring_cov) + 255 * ring_cov) * 1.0)
            b = int((bg[2] * (1 - ring_cov) + 255 * ring_cov) * 1.0)
            a = int(255 * bg_cov)
            row.append((r, g, b, a))
        rows.append(row)
    return rows


def main() -> None:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--bg", default="3daee9", help="background color as RRGGBB hex")
    ap.add_argument("--out", default="assets/icon.png", help="output PNG path")
    args = ap.parse_args()

    bg = tuple(int(args.bg[i : i + 2], 16) for i in (0, 2, 4))
    out = Path(args.out)
    write_png(out, SIZE, SIZE, make_rows(bg))
    print(f"wrote {out} ({SIZE}x{SIZE}, bg #{args.bg})")


if __name__ == "__main__":
    main()