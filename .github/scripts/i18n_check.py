#!/usr/bin/env python3
"""Three-end panel copy key alignment gate for NetSight MR (T31).

The paired-computer panel ships the same user-facing copy in three places:

* Android default (English) resources:
  ``android/app/src/main/res/values/host_panel.xml``
* Android Simplified-Chinese resources:
  ``android/app/src/main/res/values-zh-rCN/host_panel.xml``
* Web inline bilingual dictionaries in
  ``web/src/ComputerPanel.tsx`` (``strings.zh`` / ``strings.en``).

The canonical key alignment is the machine-readable JSON block embedded in
``docs/I18N_KEYS.md`` (one ``entries`` array). Android uses ``panel_*``
resource names while the Web panel uses short camelCase message keys; a few
rows are composite (one Android template with ``%1$s``/``%2$s`` maps to two
Web label keys that are composed in JSX, or one Android-only error string).

The gate asserts:

1. The two Android XML files expose identical string key sets and matching
   ``%n$s`` placeholder sets per key.
2. The Web ``strings.zh`` / ``strings.en`` dictionaries expose identical key
   sets.
3. Every Android key and every Web key is covered by exactly one mapping
   entry; every mapped key exists in its source. Mapping entries may declare
   ``web`` as a string, a list of strings (composite), or ``null``
   (Android-only copy).

Exit codes: 0 = aligned; 1 = consistency failure; 2 = usage / IO / parse error.

Usage:
    python3 .github/scripts/i18n_check.py [--root DIR] [--json]
"""

from __future__ import annotations

import argparse
import json
import re
import sys
import xml.etree.ElementTree as ET
from dataclasses import dataclass
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]

ANDROID_EN_REL = "android/app/src/main/res/values/host_panel.xml"
ANDROID_ZH_REL = "android/app/src/main/res/values-zh-rCN/host_panel.xml"
WEB_REL = "web/src/ComputerPanel.tsx"
KEY_DOC_REL = "docs/I18N_KEYS.md"

JSON_FENCE_RE = re.compile(r"```json\s*(.*?)```", re.DOTALL)
PLACEHOLDER_RE = re.compile(r"%(?:\d+\$)?[sd]")
WEB_LOCALE_RE_TEMPLATE = r"{locale}:\s*\{{(.*?)\n  \}}"
WEB_PAIR_RE = re.compile(r"(\w+):\s*'((?:[^'\\]|\\.)*)'")
STRINGS_BLOCK_RE = re.compile(r"const strings = \{(.*?)\n\}\s*(?:\n|$)", re.DOTALL)


@dataclass
class CheckResult:
    errors: list[str]
    info: list[str]

    @property
    def ok(self) -> bool:
        return not self.errors


def parse_android_strings(path: Path) -> dict[str, str]:
    """Parse an Android ``<resources>`` string file into name -> text."""
    tree = ET.parse(path)  # noqa: S314 - trusted in-repo resource file
    root = tree.getroot()
    result: dict[str, str] = {}
    for node in root.findall("string"):
        name = node.get("name")
        if name:
            result[name] = node.text or ""
    return result


def placeholder_set(text: str) -> set[str]:
    return set(PLACEHOLDER_RE.findall(text))


def unescape_js_single_quoted(value: str) -> str:
    return value.replace("\\'", "'").replace("\\\\", "\\")


def parse_web_locale(block: str, locale: str) -> dict[str, str]:
    """Extract one ``zh: { ... }`` / ``en: { ... }`` flat dictionary."""
    match = re.search(WEB_LOCALE_RE_TEMPLATE.format(locale=locale), block, re.DOTALL)
    if not match:
        raise ValueError(f"web strings locale block {locale!r} not found")
    body = match.group(1)
    return {
        key: unescape_js_single_quoted(value)
        for key, value in WEB_PAIR_RE.findall(body)
    }


def parse_web_strings(ts_source: str) -> tuple[dict[str, str], dict[str, str]]:
    """Return ``(zh, en)`` inline string dictionaries from ComputerPanel.tsx."""
    block_match = STRINGS_BLOCK_RE.search(ts_source)
    if not block_match:
        raise ValueError("const strings block not found in ComputerPanel.tsx")
    block = block_match.group(1)
    return parse_web_locale(block, "zh"), parse_web_locale(block, "en")


def load_key_mapping(doc_path: Path) -> dict[str, Any]:
    """Load the canonical mapping JSON from the fenced block in I18N_KEYS.md."""
    text = doc_path.read_text(encoding="utf-8")
    candidates: list[dict[str, Any]] = []
    for fence in JSON_FENCE_RE.findall(text):
        try:
            data = json.loads(fence)
        except json.JSONDecodeError:
            continue
        if isinstance(data, dict) and isinstance(data.get("entries"), list):
            candidates.append(data)
    if not candidates:
        raise ValueError(
            f"{doc_path}: no ```json block with an 'entries' array found"
        )
    return candidates[-1]


def check_locale_parity(
    android_en: dict[str, str],
    android_zh: dict[str, str],
    web_zh: dict[str, str],
    web_en: dict[str, str],
) -> list[str]:
    errors: list[str] = []

    if set(android_en) != set(android_zh):
        missing_zh = sorted(set(android_en) - set(android_zh))
        missing_en = sorted(set(android_zh) - set(android_en))
        if missing_zh:
            errors.append(
                "Android zh-rCN host_panel.xml missing keys present in values/: "
                + ", ".join(missing_zh)
            )
        if missing_en:
            errors.append(
                "Android values/ host_panel.xml missing keys present in zh-rCN/: "
                + ", ".join(missing_en)
            )

    for key in sorted(set(android_en) & set(android_zh)):
        ph_en = placeholder_set(android_en[key])
        ph_zh = placeholder_set(android_zh[key])
        if ph_en != ph_zh:
            errors.append(
                f"Android placeholder mismatch for {key}: en {sorted(ph_en)} "
                f"vs zh {sorted(ph_zh)}"
            )
        if not android_en[key].strip():
            errors.append(f"Android English string empty for {key}")
        if not android_zh[key].strip():
            errors.append(f"Android Chinese string empty for {key}")

    if set(web_zh) != set(web_en):
        missing_en = sorted(set(web_zh) - set(web_en))
        missing_zh = sorted(set(web_en) - set(web_zh))
        if missing_en:
            errors.append(
                "Web strings.en missing keys present in strings.zh: "
                + ", ".join(missing_en)
            )
        if missing_zh:
            errors.append(
                "Web strings.zh missing keys present in strings.en: "
                + ", ".join(missing_zh)
            )

    for locale_name, locale in (("zh", web_zh), ("en", web_en)):
        for key, value in locale.items():
            if not value.strip():
                errors.append(f"Web strings.{locale_name}.{key} is empty")

    return errors


def check_mapping_coverage(
    mapping: dict[str, Any],
    android_keys: set[str],
    web_keys: set[str],
) -> list[str]:
    errors: list[str] = []
    entries = mapping.get("entries", [])

    seen_ids: set[str] = set()
    mapped_android: dict[str, str] = {}
    mapped_web: dict[str, str] = {}

    for idx, entry in enumerate(entries):
        if not isinstance(entry, dict):
            errors.append(f"mapping entry #{idx} is not an object")
            continue
        entry_id = entry.get("id") or f"#{idx}"
        if entry_id in seen_ids:
            errors.append(f"mapping entry id duplicated: {entry_id}")
        seen_ids.add(entry_id)

        android_key = entry.get("android")
        if android_key is not None:
            if not isinstance(android_key, str):
                errors.append(f"mapping {entry_id}: 'android' must be a string or null")
            elif android_key in mapped_android:
                errors.append(
                    f"mapping {entry_id}: Android key {android_key} already mapped "
                    f"by {mapped_android[android_key]}"
                )
            else:
                mapped_android[android_key] = entry_id
                if android_key not in android_keys:
                    errors.append(
                        f"mapping {entry_id}: Android key {android_key!r} not found "
                        f"in {ANDROID_EN_REL}"
                    )

        web_value = entry.get("web", "__MISSING__")
        if web_value == "__MISSING__":
            errors.append(f"mapping {entry_id}: missing 'web' field (use null for Android-only)")
            continue
        if web_value is None:
            continue
        web_names = web_value if isinstance(web_value, list) else [web_value]
        if not all(isinstance(name, str) for name in web_names):
            errors.append(f"mapping {entry_id}: 'web' must be a string, list or null")
            continue
        for web_key in web_names:
            if web_key in mapped_web:
                errors.append(
                    f"mapping {entry_id}: Web key {web_key} already mapped by "
                    f"{mapped_web[web_key]}"
                )
            else:
                mapped_web[web_key] = entry_id
                if web_key not in web_keys:
                    errors.append(
                        f"mapping {entry_id}: Web key {web_key!r} not found in "
                        f"{WEB_REL} strings"
                    )

    unmapped_android = sorted(android_keys - set(mapped_android))
    if unmapped_android:
        errors.append(
            "Android keys not covered by docs/I18N_KEYS.md mapping: "
            + ", ".join(unmapped_android)
        )
    unmapped_web = sorted(web_keys - set(mapped_web))
    if unmapped_web:
        errors.append(
            "Web keys not covered by docs/I18N_KEYS.md mapping: "
            + ", ".join(unmapped_web)
        )

    return errors


def run_check(root: Path) -> CheckResult:
    errors: list[str] = []
    info: list[str] = []

    android_en_path = root / ANDROID_EN_REL
    android_zh_path = root / ANDROID_ZH_REL
    web_path = root / WEB_REL
    doc_path = root / KEY_DOC_REL

    for path in (android_en_path, android_zh_path, web_path, doc_path):
        if not path.is_file():
            return CheckResult(
                [f"required file missing: {path.relative_to(root)}"], info
            )

    try:
        android_en = parse_android_strings(android_en_path)
        android_zh = parse_android_strings(android_zh_path)
        web_zh, web_en = parse_web_strings(web_path.read_text(encoding="utf-8"))
        mapping = load_key_mapping(doc_path)
    except (ET.ParseError, ValueError, OSError) as exc:
        return CheckResult([f"failed to parse i18n sources: {exc}"], info)

    errors.extend(check_locale_parity(android_en, android_zh, web_zh, web_en))
    errors.extend(
        check_mapping_coverage(
            mapping, set(android_en), set(web_zh) | set(web_en)
        )
    )

    info.append(
        f"Android host_panel keys: {len(android_en)} (en) / {len(android_zh)} (zh); "
        f"Web string keys: {len(web_en)} (en) / {len(web_zh)} (zh); "
        f"mapping entries: {len(mapping.get('entries', []))}"
    )
    return CheckResult(errors, info)


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--root", default=str(ROOT),
                    help="repository root (default: derived from script path)")
    ap.add_argument("--json", action="store_true", help="emit JSON result")
    args = ap.parse_args(argv)

    root = Path(args.root).resolve()
    if not root.is_dir():
        print(f"i18n_check: root not a directory: {root}", file=sys.stderr)
        return 2

    result = run_check(root)
    if args.json:
        print(json.dumps({"tool": "i18n_check", "root": str(root),
                          "ok": result.ok, "errors": result.errors,
                          "info": result.info}, ensure_ascii=False, indent=2))
    else:
        for line in result.info:
            print(f"[i18n] {line}")
        for err in result.errors:
            print(f"[I18N FAIL] {err}", file=sys.stderr)
        if result.ok:
            print("i18n key alignment passed (three panel copy sources aligned).")
        else:
            print(f"i18n key alignment FAILED: {len(result.errors)} problem(s).",
                  file=sys.stderr)
    return 0 if result.ok else 1


if __name__ == "__main__":
    sys.exit(main())
