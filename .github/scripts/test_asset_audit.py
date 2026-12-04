#!/usr/bin/env python3
"""Unit tests for .github/scripts/asset_audit.py (T28).

Run from the repository root:
    python3 -m unittest discover -s .github/scripts -p 'test_asset_audit.py' -v
"""

from __future__ import annotations

import struct
import sys
import tempfile
import unittest
import zlib
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
if str(SCRIPT_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPT_DIR))

import asset_audit as aa  # noqa: E402


def make_png(width: int, height: int) -> bytes:
    """Build a structurally valid minimal PNG (IHDR + one IDAT)."""
    def chunk(tag: bytes, payload: bytes) -> bytes:
        return (struct.pack(">I", len(payload)) + tag + payload
                + struct.pack(">I", zlib.crc32(tag + payload) & 0xFFFFFFFF))

    raw = b""
    for _ in range(height):
        raw += b"\x00" + b"\xff\xff\xff" * width  # filter 0 + RGB row
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr)
            + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))


def make_jpeg_with_sof(width: int, height: int) -> bytes:
    """Minimal JPEG stream whose first SOF0 segment carries dimensions."""
    sof_payload = struct.pack(">BHHB", 8, height, width, 3)
    sof = b"\xff\xc0" + struct.pack(">H", len(sof_payload) + 2) + sof_payload
    return b"\xff\xd8" + sof + b"\xff\xd9"


class ImageHeaderTest(unittest.TestCase):
    def test_png_dimensions(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            p = Path(td) / "x.png"
            p.write_bytes(make_png(2560, 1440))
            info = aa.read_image_info(p)
            self.assertIsNotNone(info)
            self.assertEqual((info.fmt, info.width, info.height), ("png", 2560, 1440))

    def test_jpeg_dimensions(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            p = Path(td) / "x.jpg"
            p.write_bytes(make_jpeg_with_sof(1024, 1024))
            info = aa.read_image_info(p)
            self.assertIsNotNone(info)
            self.assertEqual((info.fmt, info.width, info.height), ("jpeg", 1024, 1024))

    def test_unknown_bytes(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            p = Path(td) / "x.bin"
            p.write_bytes(b"not an image")
            self.assertIsNone(aa.read_image_info(p))


class CheckAssetTest(unittest.TestCase):
    def _root_with_asset(self, data: bytes, name: str = "store/a.jpg") -> Path:
        td = tempfile.mkdtemp()
        root = Path(td)
        p = root / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(data)
        return root

    def test_ready_asset_passes_spec(self) -> None:
        root = self._root_with_asset(make_jpeg_with_sof(2560, 1440))
        entry = {"id": "landscape", "path": "store/a.jpg", "status": "ready",
                 "width": 2560, "height": 1440, "format": "jpeg",
                 "max_bytes": 5 * 1024 * 1024, "form_max_bytes": 2 * 1024 * 1024}
        errors, line = aa.check_asset(root, entry)
        self.assertEqual(errors, [])
        self.assertTrue(line.startswith("READY"))

    def test_dimension_mismatch_fails(self) -> None:
        root = self._root_with_asset(make_jpeg_with_sof(1920, 1080))
        entry = {"id": "landscape", "path": "store/a.jpg", "status": "ready",
                 "width": 2560, "height": 1440, "format": "jpeg"}
        errors, _ = aa.check_asset(root, entry)
        self.assertTrue(any("width" in e for e in errors), errors)

    def test_form_size_limit_fails(self) -> None:
        root = self._root_with_asset(make_png(1024, 1024), name="store/a.png")
        entry = {"id": "square", "path": "store/a.png", "status": "ready",
                 "width": 1024, "height": 1024, "format": "png",
                 "max_bytes": 5 * 1024 * 1024, "form_max_bytes": 100}
        errors, _ = aa.check_asset(root, entry)
        self.assertTrue(any("store-form line" in e for e in errors), errors)

    def test_sha_mismatch_fails(self) -> None:
        root = self._root_with_asset(make_jpeg_with_sof(1024, 1024))
        entry = {"id": "icon", "path": "store/a.jpg", "status": "ready",
                 "width": 1024, "height": 1024, "format": "jpeg",
                 "sha256": "0" * 64}
        errors, _ = aa.check_asset(root, entry)
        self.assertTrue(any("sha256 mismatch" in e for e in errors), errors)

    def test_pending_asset_reported_not_error(self) -> None:
        root = Path(tempfile.mkdtemp())
        entry = {"id": "detail-home", "path": "store/detail.jpg",
                 "status": "pending-t33"}
        errors, line = aa.check_asset(root, entry)
        self.assertEqual(errors, [])
        self.assertIn("PENDING", line)

    def test_pending_path_now_present_is_error(self) -> None:
        root = self._root_with_asset(make_jpeg_with_sof(2560, 1440),
                                     name="store/detail.jpg")
        entry = {"id": "detail-home", "path": "store/detail.jpg",
                 "status": "pending-t33"}
        errors, _ = aa.check_asset(root, entry)
        self.assertTrue(any("update the manifest" in e for e in errors), errors)


class RealTreeGateTest(unittest.TestCase):
    def test_real_worktree_audit_passes_in_default_mode(self) -> None:
        errors, _info, rc = aa.run_check(aa.ROOT, require_complete=False)
        self.assertEqual(rc, 0, errors)
        self.assertEqual(errors, [])

    def test_require_complete_flags_t33_pending(self) -> None:
        errors, _info, rc = aa.run_check(aa.ROOT, require_complete=True)
        self.assertEqual(rc, 0)
        self.assertTrue(any("pending" in e for e in errors), errors)


if __name__ == "__main__":
    unittest.main(verbosity=2)
