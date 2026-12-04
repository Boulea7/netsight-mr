#!/usr/bin/env python3
"""Unit tests for .github/scripts/i18n_check.py (T31).

Run from the repository root:
    python3 -m unittest discover -s .github/scripts -p 'test_i18n_check.py' -v
"""

from __future__ import annotations

import sys
import unittest
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
if str(SCRIPT_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPT_DIR))

import i18n_check as ic  # noqa: E402


WEB_SNIPPET = """
const strings = {
  zh: {
    home: '我的电脑', updated: '上次更新', used: '已用', of: '共',
    apostrophe: '伴侣的地址',
  },
  en: {
    home: 'My computer', updated: 'Last updated', used: 'Used', of: 'of',
    apostrophe: "companion's address",
  },
}
type Language = keyof typeof strings
"""


class ParseWebStringsTest(unittest.TestCase):
    def test_parses_both_locales(self) -> None:
        zh, en = ic.parse_web_strings(WEB_SNIPPET)
        self.assertEqual(zh["home"], "我的电脑")
        self.assertEqual(en["home"], "My computer")
        self.assertEqual(zh["updated"], "上次更新")
        # Single-quoted JS value containing an escaped apostrophe round-trips.
        snippet = WEB_SNIPPET.replace(
            "apostrophe: \"companion's address\",",
            "apostrophe: 'companion\\'s address',",
        )
        _, en2 = ic.parse_web_strings(snippet)
        self.assertEqual(en2["apostrophe"], "companion's address")


class LocaleParityTest(unittest.TestCase):
    def test_detects_missing_android_key(self) -> None:
        errors = ic.check_locale_parity(
            {"a": "A", "b": "B"}, {"a": "甲"}, {}, {}
        )
        self.assertTrue(any("panel" in e or "host_panel" in e or "missing" in e
                            for e in errors), errors)

    def test_placeholder_mismatch(self) -> None:
        errors = ic.check_locale_parity(
            {"last": "Last updated %1$s"}, {"last": "上次更新"}, {}, {}
        )
        self.assertTrue(any("placeholder" in e for e in errors), errors)

    def test_placeholder_parity_ok(self) -> None:
        errors = ic.check_locale_parity(
            {"last": "Last updated %1$s"}, {"last": "上次更新 %1$s"}, {}, {}
        )
        self.assertEqual(errors, [])

    def test_web_locale_key_sets_must_match(self) -> None:
        errors = ic.check_locale_parity({}, {}, {"a": "甲"}, {"a": "A", "b": "B"})
        self.assertTrue(any("strings.zh missing" in e for e in errors), errors)


class MappingCoverageTest(unittest.TestCase):
    def _mapping(self, entries):
        return {"version": 1, "entries": entries}

    def test_green_mapping_with_composite_and_android_only(self) -> None:
        mapping = self._mapping([
            {"id": "home", "android": "panel_home", "web": "home"},
            {"id": "ram_detail", "android": "panel_ram_detail", "web": ["used", "of"]},
            {"id": "error_data", "android": "panel_error_data", "web": None},
        ])
        errors = ic.check_mapping_coverage(
            mapping,
            {"panel_home", "panel_ram_detail", "panel_error_data"},
            {"home", "used", "of"},
        )
        self.assertEqual(errors, [])

    def test_detects_unmapped_key_and_duplicate_mapping(self) -> None:
        mapping = self._mapping([
            {"id": "home", "android": "panel_home", "web": "home"},
            {"id": "home2", "android": "panel_home", "web": "home"},
        ])
        errors = ic.check_mapping_coverage(
            mapping, {"panel_home", "panel_extra"}, {"home", "web_extra"}
        )
        joined = "\n".join(errors)
        self.assertIn("already mapped", joined)
        self.assertIn("panel_extra", joined)
        self.assertIn("web_extra", joined)

    def test_detects_missing_source_key(self) -> None:
        mapping = self._mapping([
            {"id": "ghost", "android": "panel_ghost", "web": "ghost"},
        ])
        errors = ic.check_mapping_coverage(mapping, set(), set())
        joined = "\n".join(errors)
        self.assertIn("panel_ghost", joined)
        self.assertIn("ghost", joined)


class RealTreeGateTest(unittest.TestCase):
    def test_real_worktree_is_aligned(self) -> None:
        result = ic.run_check(ic.ROOT)
        if not result.ok:
            self.fail("real E worktree i18n gate failed:\n" + "\n".join(result.errors))


if __name__ == "__main__":
    unittest.main(verbosity=2)
