#!/usr/bin/env python3
"""Store asset & icon contract gate for NetSight MR (T28).

Validates the store media inventory declared in the machine-readable JSON
block of ``docs/STORE_ASSETS_MANIFEST.md`` and the PXRC-Package-R1001 icon
contract:

* ready assets must exist, have the exact required pixel dimensions and
  format, stay under the checker hard limit (``max_bytes``) and the store
  form line (``form_max_bytes`` when set), and match the recorded SHA-256;
* ``pending-t33`` detail shots (real-device captures owned by F/T33) are
  reported as pending in the default mode and only fail with
  ``--require-complete`` (the release gate after the device window);
* R1001 layered icon files exist at 1024x1024 and the adaptive icon /
  ``drawables_3d.xml`` references resolve inside ``res/``;
* every image path referenced by ``android/vibelab.yaml`` is declared in
  the manifest.

Image headers are parsed with the standard library (PNG IHDR and JPEG SOF
markers), like the team vibelab checker. Exit codes: 0 = pass (pending
allowed), 1 = contract violation, 2 = usage/IO/parse error.

Usage:
    python3 .github/scripts/asset_audit.py [--root DIR] [--json]
                                           [--require-complete]
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import struct
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
MANIFEST_REL = "docs/STORE_ASSETS_MANIFEST.md"
VIBELAB_REL = "android/vibelab.yaml"
RES_DIR = "android/app/src/main/res"

JSON_FENCE_RE = re.compile(r"```json\s*(.*?)```", re.DOTALL)
VIBELAB_IMG_RE = re.compile(r"assets/[\w./-]+\.(?:jpg|jpeg|png)", re.IGNORECASE)
DRAWABLE_REF_RE = re.compile(r"@drawable/([A-Za-z0-9_]+)")


@dataclass
class ImageInfo:
    fmt: str
    width: int
    height: int


def read_image_info(path: Path) -> ImageInfo | None:
    """Return format/dimensions from PNG/JPEG headers; None if unknown."""
    try:
        data = path.read_bytes()
    except OSError:
        return None
    if len(data) >= 24 and data[:8] == b"\x89PNG\r\n\x1a\n":
        if data[12:16] == b"IHDR":
            width, height = struct.unpack(">II", data[16:24])
            return ImageInfo("png", width, height)
        return None
    if data[:2] == b"\xff\xd8":  # JPEG
        i = 2
        n = len(data)
        while i + 9 < n:
            if data[i] != 0xFF:
                i += 1
                continue
            marker = data[i + 1]
            if marker in (0xD8, 0xD9) or 0xD0 <= marker <= 0xD7:
                i += 2
                continue
            if i + 4 > n:
                break
            seg_len = struct.unpack(">H", data[i + 2:i + 4])[0]
            # SOF0..SOF15 except DHT(C4), DAC(CC), RST markers handled above
            if marker in (0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7,
                          0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF):
                if seg_len >= 7 and i + 9 < n:
                    height, width = struct.unpack(">HH", data[i + 5:i + 9])
                    return ImageInfo("jpeg", width, height)
            i += 2 + seg_len
    return None


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def load_manifest(doc_path: Path) -> dict[str, Any]:
    text = doc_path.read_text(encoding="utf-8")
    candidates = []
    for fence in JSON_FENCE_RE.findall(text):
        try:
            data = json.loads(fence)
        except json.JSONDecodeError:
            continue
        if isinstance(data, dict) and isinstance(data.get("assets"), list):
            candidates.append(data)
    if not candidates:
        raise ValueError(f"{doc_path}: no ```json block with an 'assets' array")
    return candidates[-1]


def check_asset(root: Path, entry: dict[str, Any]) -> tuple[list[str], str]:
    """Return (errors, status_line)."""
    errors: list[str] = []
    rel = entry.get("path", "")
    status = entry.get("status", "ready")
    path = root / rel
    role = entry.get("role", entry.get("id", rel))

    if status in ("pending", "pending-t33"):
        if path.is_file():
            errors.append(
                f"{role}: manifest status is {status} but {rel} now exists; "
                "update the manifest to ready with sha256/provenance"
            )
        return errors, f"PENDING {role} -> {rel} (T33 real-device capture)"

    if status != "ready":
        errors.append(f"{role}: unknown manifest status {status!r}")
        return errors, f"UNKNOWN {role}"

    if not path.is_file():
        errors.append(f"{role}: ready asset missing: {rel}")
        return errors, f"MISSING {role} -> {rel}"

    info = read_image_info(path)
    if info is None:
        errors.append(f"{role}: cannot read image header of {rel}")
        return errors, f"BADHEADER {role}"

    want_w = entry.get("width")
    want_h = entry.get("height")
    if want_w and info.width != want_w:
        errors.append(f"{role}: {rel} width {info.width} != required {want_w}")
    if want_h and info.height != want_h:
        errors.append(f"{role}: {rel} height {info.height} != required {want_h}")

    want_fmt = entry.get("format")
    if want_fmt and info.fmt != want_fmt:
        errors.append(f"{role}: {rel} format {info.fmt} != required {want_fmt}")
    ext = path.suffix.lower().lstrip(".")
    if want_fmt == "jpeg" and ext not in ("jpg", "jpeg"):
        errors.append(f"{role}: {rel} extension .{ext} inconsistent with JPEG content")
    if want_fmt == "png" and ext != "png":
        errors.append(f"{role}: {rel} extension .{ext} inconsistent with PNG content")

    size = path.stat().st_size
    max_bytes = entry.get("max_bytes")
    if max_bytes and size > int(max_bytes):
        errors.append(
            f"{role}: {rel} size {size} bytes exceeds hard limit {max_bytes}"
        )
    form_max = entry.get("form_max_bytes")
    if form_max and size > int(form_max):
        errors.append(
            f"{role}: {rel} size {size} bytes exceeds store-form line {form_max}"
        )

    recorded_sha = entry.get("sha256")
    if recorded_sha:
        actual = sha256_file(path)
        if actual != recorded_sha:
            errors.append(
                f"{role}: {rel} sha256 mismatch (manifest {recorded_sha[:12]}… "
                f"vs file {actual[:12]}…); regenerate and update the manifest"
            )

    return errors, (
        f"READY {role}: {info.fmt} {info.width}x{info.height} "
        f"{size / 1024:.0f} KiB {path.name}"
    )


def check_icon_contract(root: Path, manifest: dict[str, Any]) -> list[str]:
    errors: list[str] = []
    for icon in manifest.get("icon_contract", {}).get("files", []):
        rel = icon["path"]
        path = root / rel
        if not path.is_file():
            errors.append(f"icon contract: missing {rel}")
            continue
        info = read_image_info(path)
        if info is None:
            errors.append(f"icon contract: cannot read {rel}")
            continue
        if icon.get("width") and info.width != icon["width"]:
            errors.append(f"icon contract: {rel} width {info.width} != {icon['width']}")
        if icon.get("height") and info.height != icon["height"]:
            errors.append(f"icon contract: {rel} height {info.height} != {icon['height']}")
        max_bytes = icon.get("max_bytes")
        if max_bytes and path.stat().st_size > int(max_bytes):
            errors.append(f"icon contract: {rel} exceeds {max_bytes} bytes")

    # Resolve @drawable refs in the adaptive icon and the PICO 3D lists.
    for rel in (
        f"{RES_DIR}/mipmap-anydpi-v26/ic_spatial_launcher.xml",
        f"{RES_DIR}/values/drawables_3d.xml",
    ):
        xml_path = root / rel
        if not xml_path.is_file():
            errors.append(f"icon contract: missing config {rel}")
            continue
        text = xml_path.read_text(encoding="utf-8")
        for name in sorted(set(DRAWABLE_REF_RE.findall(text))):
            candidates = list((root / RES_DIR / "drawable").glob(f"{name}.*"))
            candidates += list((root / RES_DIR / "drawable-nodpi").glob(f"{name}.*"))
            if not candidates:
                errors.append(f"icon contract: {rel} references @drawable/{name} "
                              f"but no drawable file exists")
    return errors


def check_vibelab_paths(root: Path, manifest: dict[str, Any]) -> list[str]:
    errors: list[str] = []
    vib = root / VIBELAB_REL
    if not vib.is_file():
        return [f"vibelab: {VIBELAB_REL} missing"]
    text = vib.read_text(encoding="utf-8")
    declared = {a["path"] for a in manifest.get("assets", [])}
    for raw in sorted(set(VIBELAB_IMG_RE.findall(text))):
        repo_rel = f"android/{raw}"
        if repo_rel not in declared:
            errors.append(
                f"vibelab.yaml references {raw} but docs/STORE_ASSETS_MANIFEST.md "
                f"does not declare {repo_rel}"
            )
    return errors


def run_check(root: Path, require_complete: bool = False) -> tuple[list[str], list[str], int]:
    errors: list[str] = []
    info: list[str] = []
    manifest_path = root / MANIFEST_REL
    if not manifest_path.is_file():
        return [f"required file missing: {MANIFEST_REL}"], info, 2
    try:
        manifest = load_manifest(manifest_path)
    except (ValueError, OSError, json.JSONDecodeError) as exc:
        return [f"failed to load asset manifest: {exc}"], info, 2

    pending = 0
    ready = 0
    for entry in manifest.get("assets", []):
        entry_errors, line = check_asset(root, entry)
        errors.extend(entry_errors)
        info.append(line)
        if line.startswith("PENDING"):
            pending += 1
        elif line.startswith("READY"):
            ready += 1

    errors.extend(check_icon_contract(root, manifest))
    errors.extend(check_vibelab_paths(root, manifest))

    if require_complete and pending:
        errors.append(
            f"--require-complete: {pending} store asset(s) still pending "
            "(T33 real-device detail shots)"
        )

    info.append(f"asset audit: {ready} ready, {pending} pending, "
                f"{len(manifest.get('assets', []))} declared; icon contract checked")
    return errors, info, 0


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--root", default=str(ROOT), help="repository root")
    ap.add_argument("--json", action="store_true", help="emit JSON result")
    ap.add_argument("--require-complete", action="store_true",
                    help="fail when T33 pending detail shots are not yet ingested")
    args = ap.parse_args(argv)

    root = Path(args.root).resolve()
    if not root.is_dir():
        print(f"asset_audit: root not a directory: {root}", file=sys.stderr)
        return 2

    errors, info, rc = run_check(root, args.require_complete)
    if rc == 2:
        for err in errors:
            print(f"[ASSET AUDIT ERROR] {err}", file=sys.stderr)
        return 2
    if args.json:
        print(json.dumps({"tool": "asset_audit", "root": str(root),
                          "ok": not errors, "errors": errors, "info": info},
                         ensure_ascii=False, indent=2))
    else:
        for line in info:
            print(f"[asset] {line}")
        for err in errors:
            print(f"[ASSET FAIL] {err}", file=sys.stderr)
        if errors:
            print(f"asset audit FAILED: {len(errors)} problem(s).", file=sys.stderr)
            return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
