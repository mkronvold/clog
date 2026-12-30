#!/usr/bin/env python3
"""Rasterize the Citizen Log space-drain icon into PNG and ICO assets."""

from __future__ import annotations

import io
import math
import os
import struct
from PIL import Image, ImageDraw

ROOT = os.path.dirname(os.path.abspath(__file__))
BG = (14, 16, 20, 255)
RING = (62, 198, 216, 255)
INNER = (29, 78, 87, 255)
SWIRL = (122, 208, 168, 255)
STAR = (230, 237, 245, 255)
CRATE = (201, 162, 39, 255)
HOLE = (14, 16, 20, 255)


def draw_icon(size: int) -> Image.Image:
    img = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    pad = max(1, size // 16)
    radius = max(2, size // 6)
    d.rounded_rectangle((0, 0, size - 1, size - 1), radius=radius, fill=BG)

    cx = cy = size / 2
    outer = size * 0.38
    ring_w = max(2, size // 18)
    d.ellipse((cx - outer, cy - outer, cx + outer, cy + outer), outline=RING, width=ring_w)

    # Spiral arms. At 16px keep only the ring and a simple vortex.
    arms = 3 if size <= 24 else 5
    turns = 1.15
    steps = max(24, size)
    for arm in range(arms):
        pts = []
        phase = arm * (2 * math.pi / arms)
        for i in range(steps):
            t = i / (steps - 1)
            ang = phase + t * turns * 2 * math.pi
            r = outer * (0.82 - 0.62 * t)
            pts.append((cx + r * math.cos(ang), cy + r * math.sin(ang)))
        color = RING if arm % 2 == 0 else SWIRL
        width = max(1, size // (14 if size > 24 else 10))
        d.line(pts, fill=color, width=width, joint="curve")

    hole = max(2, size * 0.07)
    d.ellipse((cx - hole, cy - hole, cx + hole, cy + hole), fill=HOLE, outline=RING, width=max(1, size // 64))

    if size >= 32:
        star_r = max(1, size // 80)
        for sx, sy in ((0.24, 0.24), (0.78, 0.22), (0.80, 0.76), (0.22, 0.74)):
            x, y = size * sx, size * sy
            d.ellipse((x - star_r, y - star_r, x + star_r, y + star_r), fill=STAR)
        # cargo crate being pulled inward
        crate = max(4, size // 14)
        x0 = size * 0.68
        y0 = size * 0.28
        d.rounded_rectangle((x0, y0, x0 + crate, y0 + crate * 0.75), radius=max(1, size // 80), fill=CRATE)
        d.line((x0, y0 + crate * 0.28, x0 + crate, y0 + crate * 0.28), fill=BG, width=max(1, size // 128))
        d.line((x0 + crate * 0.38, y0, x0 + crate * 0.38, y0 + crate * 0.75), fill=BG, width=max(1, size // 128))
    return img


def write_ico(path: str, images: list[Image.Image]) -> None:
    """Write a multi-size ICO with PNG-compressed frames (Vista+)."""
    frames = []
    for im in images:
        buf = io.BytesIO()
        im.save(buf, format="PNG")
        frames.append((im.size[0], im.size[1], buf.getvalue()))
    offset = 6 + 16 * len(frames)
    out = io.BytesIO()
    out.write(struct.pack("<HHH", 0, 1, len(frames)))
    payloads = []
    for w, h, data in frames:
        out.write(struct.pack("<BBBBHHII", w if w < 256 else 0, h if h < 256 else 0, 0, 0, 1, 32, len(data), offset))
        payloads.append(data)
        offset += len(data)
    for data in payloads:
        out.write(data)
    with open(path, "wb") as f:
        f.write(out.getvalue())


def main() -> None:
    os.makedirs(os.path.join(ROOT, "windows"), exist_ok=True)
    master = draw_icon(1024)
    master.save(os.path.join(ROOT, "appicon.png"))
    sizes = [16, 24, 32, 48, 64, 256]
    write_ico(os.path.join(ROOT, "windows", "icon.ico"), [draw_icon(s) for s in sizes])
    for s in (16, 32, 256):
        draw_icon(s).save(os.path.join(ROOT, f"icon-{s}.png"))
    # Linux desktop / favicon copies
    draw_icon(256).save(os.path.join(ROOT, "icon-256.png"))
    print("wrote icons")


if __name__ == "__main__":
    main()
