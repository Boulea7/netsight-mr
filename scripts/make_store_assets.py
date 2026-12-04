#!/usr/bin/env python3
"""Generate NetSight MR store/marketing image assets (T28).

Rebuilds the store media that the T09 privacy cleanup removed (the legacy
banner/poster had third-party-derived brand words baked into their pixels).
All imagery is composed from the repository's own OCR-clean current-panel
captures under ``docs/media/`` and the opaque R1001 launcher artwork; no
rendered mock UI is used for the 2560x1440 detail screenshots (those are
produced by the F-zone T33 real-device shoot and ingested separately).

Outputs (default ``android/assets/store/``):

* ``icon-1024.jpg``                 1024x1024 store-form icon (JPG <= 4 MiB)
* ``landscape-2560x1440.jpg``       required wide poster (exact 2560x1440,
                                    target <= 2 MiB form line, hard <= 5 MiB)
* ``square-poster-1024x1024.jpg``   Space Program square poster (1024x1024)
* ``video-cover-2560x1440.jpg``     candidate store video cover

Requirements: Pillow (``pip install pillow``; the team vibelab-starter
virtualenv already provides it). CJK font resolution order:
``--font-cjk`` / ``NETSIGHT_STORE_FONT`` env, PingFang, Hiragino Sans GB,
STHeiti Medium, Noto Sans SC. The generator prints a JSON report with
SHA-256 and byte sizes for ``docs/STORE_ASSETS_MANIFEST.md``.

Usage:
    python3 scripts/make_store_assets.py [--root DIR] [--out-dir DIR]
                                         [--font-cjk PATH] [--quality N]
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import sys
from pathlib import Path

try:
    from PIL import Image, ImageDraw, ImageFilter, ImageFont
except ImportError:  # pragma: no cover
    sys.stderr.write(
        "ERROR: Pillow is required. Use the vibelab-starter venv or "
        "`python3 -m pip install pillow`.\n"
    )
    raise

# ---- palette aligned with web/src/styles/computer.css and the Android panel
DEEP_GREEN = (53, 90, 69)        # #355a45 primary button
PROGRESS_GREEN = (57, 112, 90)   # #39705a
INK = (32, 37, 34)               # #202522 near-black green
BODY = (83, 93, 85)              # #535d55 secondary text
CARD_BG = (252, 253, 251)        # #fcfdfb
SAGE_0 = (238, 242, 234)         # gradient top
SAGE_1 = (227, 235, 227)
SAGE_2 = (220, 230, 224)         # gradient bottom
WHITE = (255, 255, 255)

CJK_FONT_CANDIDATES = [
    "/System/Library/Fonts/PingFang.ttc",
    "/System/Library/Fonts/Hiragino Sans GB.ttc",
    "/System/Library/Fonts/STHeiti Medium.ttc",
    "/System/Library/Fonts/STHeiti Light.ttc",
    os.path.expanduser("~/Developer/Personal/vibelab-starter/tools/fonts/NotoSansSC-VF.ttf"),
]


def find_cjk_font(explicit: str | None) -> str:
    candidates = []
    env_font = os.environ.get("NETSIGHT_STORE_FONT")
    if explicit:
        candidates.append(explicit)
    if env_font:
        candidates.append(env_font)
    candidates.extend(CJK_FONT_CANDIDATES)
    for path in candidates:
        if path and Path(path).is_file():
            return path
    raise SystemExit("ERROR: no CJK font found; pass --font-cjk or set NETSIGHT_STORE_FONT")


def font(path: str, size: int, weight: int = 400) -> ImageFont.FreeTypeFont:
    try:
        fnt = ImageFont.truetype(path, size)
    except Exception:
        fnt = ImageFont.truetype(path, size, index=0)
    # The bundled Noto Sans SC is a variable font (wght 100-900); system
    # PingFang/STHeiti TTCs ignore the axis call and keep their default face.
    try:
        axes = fnt.get_variation_axes()
        if axes and any(a.get("name") == b"Weight" or a.get("name") == "Weight"
                        for a in axes):
            fnt.set_variation_by_axes([weight])
    except Exception:
        pass
    return fnt


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def vertical_gradient(size: tuple[int, int], stops: list[tuple[float, tuple[int, int, int]]]) -> Image.Image:
    w, h = size
    base = Image.new("RGB", (1, h))
    px = base.load()
    for y in range(h):
        t = y / max(1, h - 1)
        for i in range(len(stops) - 1):
            t0, c0 = stops[i]
            t1, c1 = stops[i + 1]
            if t0 <= t <= t1:
                k = (t - t0) / max(1e-6, t1 - t0)
                px[0, y] = tuple(int(c0[j] + (c1[j] - c0[j]) * k) for j in range(3))
                break
        else:
            px[0, y] = stops[-1][1]
    return base.resize((w, h))


def add_soft_blobs(canvas: Image.Image, blobs: list[tuple[int, int, int, tuple[int, int, int], int]]) -> None:
    overlay = Image.new("RGBA", canvas.size, (0, 0, 0, 0))
    draw = ImageDraw.Draw(overlay)
    for cx, cy, r, color, alpha in blobs:
        draw.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(*color, alpha))
    overlay = overlay.filter(ImageFilter.GaussianBlur(120))
    canvas.alpha_composite(overlay)


def flatten_source(path: Path, target_size: tuple[int, int]) -> Image.Image:
    """Load a capture, flatten transparency onto card bg, resize exactly."""
    src = Image.open(path).convert("RGBA")
    flat = Image.new("RGBA", src.size, (*CARD_BG, 255))
    flat.alpha_composite(src)
    return flat.convert("RGB").resize(target_size, Image.LANCZOS)


def paste_rounded_card(
    canvas: Image.Image,
    source: Path | Image.Image,
    box: tuple[int, int, int, int],
    radius: int,
    *,
    shadow: bool = True,
    shadow_blur: int = 26,
    border_alpha: int = 210,
) -> None:
    x, y, w, h = box
    if shadow:
        sh = Image.new("RGBA", canvas.size, (0, 0, 0, 0))
        sd = ImageDraw.Draw(sh)
        sd.rounded_rectangle(
            [x + 4, y + 16, x + w - 4, y + h + 22],
            radius=radius, fill=(18, 38, 28, 96),
        )
        sh = sh.filter(ImageFilter.GaussianBlur(shadow_blur))
        canvas.alpha_composite(sh)

    if isinstance(source, Path):
        card = flatten_source(source, (w, h)).convert("RGBA")
    else:
        card = source.resize((w, h), Image.LANCZOS).convert("RGBA")
    mask = Image.new("L", (w, h), 0)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, w, h], radius=radius, fill=255)
    card.putalpha(mask)
    canvas.alpha_composite(card, (x, y))

    draw = ImageDraw.Draw(canvas)
    draw.rounded_rectangle(
        [x, y, x + w - 1, y + h - 1], radius=radius,
        outline=(255, 255, 255, border_alpha), width=3,
    )


def draw_text(
    draw: ImageDraw.ImageDraw,
    xy: tuple[int, int],
    text: str,
    fnt: ImageFont.FreeTypeFont,
    fill: tuple[int, int, int],
    *,
    anchor: str = "lt",
    stroke: int = 0,
    stroke_fill: tuple[int, int, int] | None = None,
) -> None:
    draw.text(xy, text, font=fnt, fill=fill, anchor=anchor,
              stroke_width=stroke, stroke_fill=stroke_fill or fill)


def pill(
    canvas: Image.Image,
    x: int, y: int,
    text: str,
    fnt: ImageFont.FreeTypeFont,
    *,
    fill: tuple[int, int, int, int] = (255, 255, 255, 235),
    text_color: tuple[int, int, int] = DEEP_GREEN,
    dot: bool = True,
    pad_x: int = 26, pad_y: int = 15,
    radius: int = 999,
) -> tuple[int, int]:
    """Draw a pill starting at (x,y); return (width, height)."""
    draw = ImageDraw.Draw(canvas)
    tw = draw.textlength(text, font=fnt)
    th = fnt.size
    dot_w = 26 if dot else 0
    w = int(tw + pad_x * 2 + dot_w)
    h = int(th + pad_y * 2 + 6)
    draw.rounded_rectangle([x, y, x + w, y + h], radius=min(radius, h // 2), fill=fill)
    tx = x + pad_x + (dot_w if dot else 0)
    ty = y + pad_y - 2
    if dot:
        dr = 9
        draw.ellipse([x + pad_x, y + h // 2 - dr, x + pad_x + dr * 2, y + h // 2 + dr],
                     fill=(*PROGRESS_GREEN, 255))
    draw.text((tx, ty), text, font=fnt, fill=text_color)
    return w, h


def render_landscape(root: Path, font_path: str, cover: bool = False) -> Image.Image:
    W, H = 2560, 1440
    canvas = vertical_gradient((W, H), [(0.0, SAGE_0), (0.55, SAGE_1), (1.0, SAGE_2)]).convert("RGBA")
    add_soft_blobs(canvas, [
        (2350, 120, 520, DEEP_GREEN, 26),
        (180, 1380, 460, PROGRESS_GREEN, 20),
        (1500, 700, 700, WHITE, 60),
    ])

    f_word = font(font_path, 92, 700)
    f_badge = font(font_path, 27, 600)
    f_head = font(font_path, 66, 700)
    f_en = font(font_path, 33, 400)
    f_chip = font(font_path, 30, 500)
    f_foot = font(font_path, 26, 400)

    icon_path = root / "android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png"
    connect = root / "docs/media/paired-computer-headset.webp"
    metrics = root / "docs/media/host-metrics-headset.webp"

    if not cover:
        # ---- left text column
        icon_tile = Image.open(icon_path).convert("RGB").resize((184, 184), Image.LANCZOS)
        paste_rounded_card(canvas, icon_tile, (120, 132, 184, 184), 42,
                           shadow_blur=22, border_alpha=0)
        draw = ImageDraw.Draw(canvas)
        draw_text(draw, (336, 150), "NetSight MR", f_word, INK)
        pill(canvas, 338, 268, "PICO Space Pro · PICO OS 6", f_badge,
             fill=(*DEEP_GREEN, 255), text_color=WHITE, dot=False,
             pad_x=22, pad_y=12)

        draw_text(draw, (120, 402), "在 PICO 空间小窗中", f_head, INK)
        draw_text(draw, (120, 492), "查看配对电脑实时指标", f_head, INK)
        en_lines = [
            "Your paired computer's CPU, memory and GPU",
            "readings in a calm PICO spatial window.",
        ]
        for i, line in enumerate(en_lines):
            draw_text(draw, (122, 640 + i * 46), line, f_en, BODY)

        chips = [
            "CPU · 内存 · GPU 实时读数",
            "最近 12 次采样 · 伴侣精度",
            "中英双语 · 数据不出局域网",
        ]
        cy = 800
        for text in chips:
            w, h = pill(canvas, 120, cy, text, f_chip)
            cy += h + 20

        draw_text(draw, (122, 1300), "开源 MIT · 无账号 · 无广告 · 无云服务", f_foot, BODY)

        # ---- right visual stack (boxes keep each source's aspect ratio)
        paste_rounded_card(canvas, connect, (1090, 120, 1330, 878), 38)
        paste_rounded_card(canvas, metrics, (1090, 1030, 1330, 329), 30, shadow_blur=30)
    else:
        # ---- video cover: centered key art with the connect screen
        icon_tile = Image.open(icon_path).convert("RGB").resize((150, 150), Image.LANCZOS)
        paste_rounded_card(canvas, icon_tile, (W // 2 - 75, 96, 150, 150), 34,
                           shadow_blur=20, border_alpha=0)
        draw = ImageDraw.Draw(canvas)
        draw_text(draw, (W // 2, 286), "NetSight MR", font(font_path, 84, 700), INK,
                  anchor="mt")
        draw_text(draw, (W // 2, 402), "配对电脑指标 · PICO 空间小窗", font(font_path, 46, 600),
                  DEEP_GREEN, anchor="mt")
        draw_text(draw, (W // 2, 470), "CPU · Memory · GPU for your paired computer",
                  font(font_path, 30, 400), BODY, anchor="mt")
        paste_rounded_card(canvas, connect, (600, 520, 1360, 898), 40)

    return canvas.convert("RGB")


def render_square(root: Path, font_path: str) -> Image.Image:
    W, H = 1024, 1024
    canvas = vertical_gradient((W, H), [(0.0, SAGE_0), (0.6, SAGE_1), (1.0, SAGE_2)]).convert("RGBA")
    add_soft_blobs(canvas, [
        (900, 60, 260, DEEP_GREEN, 24),
        (120, 980, 240, PROGRESS_GREEN, 18),
    ])
    icon_path = root / "android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png"
    metrics = root / "docs/media/host-metrics-headset.webp"

    icon_tile = Image.open(icon_path).convert("RGB").resize((220, 220), Image.LANCZOS)
    paste_rounded_card(canvas, icon_tile, ((W - 220) // 2, 110, 220, 220), 48,
                       shadow_blur=24, border_alpha=0)
    draw = ImageDraw.Draw(canvas)
    draw_text(draw, (W // 2, 372), "NetSight MR", font(font_path, 86, 700), INK,
              anchor="mt")
    draw_text(draw, (W // 2, 492), "配对电脑指标 · PICO 空间小窗", font(font_path, 42, 600),
              DEEP_GREEN, anchor="mt")
    draw_text(draw, (W // 2, 556), "CPU · Memory · GPU for your paired computer",
              font(font_path, 25, 400), BODY, anchor="mt")
    paste_rounded_card(canvas, metrics, (82, 648, 860, 213), 26, shadow_blur=26)
    chip_font = font(font_path, 25, 500)
    chip_text = "中英双语 · 开源 MIT · 数据不出局域网"
    chip_w = int(ImageDraw.Draw(canvas).textlength(chip_text, font=chip_font)) + 24 * 2 + 26
    pill(canvas, (W - chip_w) // 2, 906, chip_text, chip_font, pad_x=24, pad_y=13)
    return canvas.convert("RGB")


def save_jpg(image: Image.Image, path: Path, quality: int) -> dict:
    path.parent.mkdir(parents=True, exist_ok=True)
    image.save(path, "JPEG", quality=quality, optimize=True, progressive=True)
    data = path.read_bytes()
    return {"path": str(path), "bytes": len(data), "sha256": hashlib.sha256(data).hexdigest(),
            "width": image.width, "height": image.height}


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    default_root = Path(__file__).resolve().parents[1]
    ap.add_argument("--root", default=str(default_root), help="NetSight repo root")
    ap.add_argument("--out-dir", default=None, help="output directory (default android/assets/store)")
    ap.add_argument("--font-cjk", default=None, help="CJK TTF/TTC path")
    ap.add_argument("--quality", type=int, default=88)
    args = ap.parse_args(argv)

    root = Path(args.root).resolve()
    out_dir = Path(args.out_dir).resolve() if args.out_dir else root / "android/assets/store"
    font_path = find_cjk_font(args.font_cjk)
    print(f"[make_store_assets] root={root}")
    print(f"[make_store_assets] font={font_path}")
    print(f"[make_store_assets] out={out_dir}")

    report = {"font": font_path, "outputs": []}

    icon_src = root / "android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png"
    icon_img = Image.open(icon_src).convert("RGB").resize((1024, 1024), Image.LANCZOS)
    report["outputs"].append(save_jpg(icon_img, out_dir / "icon-1024.jpg", 92))

    landscape = render_landscape(root, font_path, cover=False)
    report["outputs"].append(save_jpg(landscape, out_dir / "landscape-2560x1440.jpg", args.quality))

    cover = render_landscape(root, font_path, cover=True)
    report["outputs"].append(save_jpg(cover, out_dir / "video-cover-2560x1440.jpg", args.quality))

    square = render_square(root, font_path)
    report["outputs"].append(save_jpg(square, out_dir / "square-poster-1024x1024.jpg", 90))

    print(json.dumps(report, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
