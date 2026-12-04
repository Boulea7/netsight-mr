#!/usr/bin/env python3
"""IP-derived brand lexicon audit for NetSight MR (T27 / T08 gate).

Scans the repository text tree for the third-party-derived brand lexicon
published in the board repo ``docs/IP_RENAME_MAP.md`` (core word list,
2026-12-04 evidence baseline). The gate complements ``zero_leak_audit.py``
(secrets / IPs / serials): this script flags trademark-derived naming that
must be renamed by the T08 partition work (D owns the full-repo rescan;
B/C/E rename their own files per the map).

Design:
- Uses ``git ls-files --cached --others --exclude-standard`` like
  ``zero_leak_audit.py`` so untracked work-in-progress is scanned too.
- Skips binary/media/archive/lockfile extensions (images, video, APKs,
  fonts, lockfiles) — visual/OCR content is gated by
  ``acceptance/scripts/ocr_media_audit.py`` (F/T33) wired in CI.
- Latin terms match on word boundaries, case-insensitively; Chinese
  variants match literally (including the U+5C90 variant 岐路司).
- Compliance/audit records that quote the lexicon as evidence are
  allowlisted by exact repo-relative path. This script excludes itself.

Exit codes: 0 = no findings outside the allowlist; 1 = findings; 2 = usage
or environment error.

Usage:
    python3 .github/scripts/ip_word_audit.py [--root DIR] [--json]
                                             [--allow PATH]...
                                             [--path SUBSTR]...
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SELF_REL = os.path.relpath(__file__, ROOT).replace(os.sep, "/")

# Core lexicon from IP_RENAME_MAP.md section 1 (core table). Latin entries
# are matched with case-insensitive word boundaries; entries containing CJK
# are matched as literal substrings. Keep this list in sync with the map.
LATIN_WORDS = [
    "Kiroshi",
    "Arasaka",
    "Militech",
    "Cyberpunk 2077",
    "Night City",
    "Night-City",
    "ctOS",
    "Watch Dogs",
    "Hogwarts",
    "Harry Potter",
    "Lumos",
    "Trisolaran",
    "Sophon",
    "Netrunner",
    "Quickhack",
    "Edgerunners",
    "Silverhand",
    "2077",
]
CJK_WORDS = [
    "歧路司",
    "岐路司",  # U+5C90 variant actually used in NetSight zh resources
    "荒坂",
    "夜之城",
    "霓虹夜城",
    "霍格沃茨",
    "哈利波特",
    "奶龙",
    "奶蛙",
    "三体",
    "智子",
    "面壁者",
    "边缘行者",
]

# Binary / generated / lockfile suffixes that text scanning must skip.
SKIP_EXTS = {
    ".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico", ".bmp", ".tiff",
    ".mp3", ".mp4", ".webm", ".mov", ".m4v", ".avi", ".mkv",
    ".zip", ".jar", ".aar", ".apk", ".aab", ".keystore", ".jks",
    ".ttf", ".otf", ".woff", ".woff2", ".eot",
    ".pdf", ".wasm", ".dex", ".so", ".dylib", ".dll", ".class",
}
SKIP_NAMES = {"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lockb"}

# Evidence/compliance/triage records that quote the lexicon to document the
# cleanup, the OCR audit, or the gate's own planted-sample verification.
# These are D-class analytical references, not product branding.
DEFAULT_ALLOWLIST = {
    SELF_REL,
    "docs/MEDIA_PRIVACY_HANDOFF.md",
    "docs/pr1-triage.md",
    # Integration PR description documents the rename with the old candidate
    # names as the before-state (D-T08 section 3 allows analysis/evidence refs).
    "docs/iterate/PR_DESCRIPTION.zh-en.md",
}

# Directory prefixes of handover/contract evidence that quote the lexicon while
# recording the cross-zone rename contracts (docs/iterate/contracts/*.md).
DEFAULT_ALLOW_PREFIXES = (
    "docs/iterate/contracts/",
)


def is_allowlisted(rel_posix: str, allow: set[str], allow_prefixes: tuple[str, ...]) -> bool:
    if rel_posix in allow:
        return True
    return any(rel_posix.startswith(prefix) for prefix in allow_prefixes)


@dataclass
class Finding:
    path: str
    line: int
    word: str
    text: str


def build_patterns() -> list[tuple[str, re.Pattern[str]]]:
    patterns: list[tuple[str, re.Pattern[str]]] = []
    for word in LATIN_WORDS:
        if " " in word or "-" in word:
            # Multi-word / hyphenated phrases: escape and match case-insensitively
            # without requiring boundaries around internal spaces.
            pat = re.compile(re.escape(word), re.IGNORECASE)
        elif word == "2077":
            # Standalone number (avoid matching longer digit runs like 20770).
            pat = re.compile(r"(?<!\d)2077(?!\d)")
        else:
            pat = re.compile(rf"(?<![A-Za-z0-9]){re.escape(word)}(?![A-Za-z0-9])", re.IGNORECASE)
        patterns.append((word, pat))
    for word in CJK_WORDS:
        patterns.append((word, re.compile(re.escape(word))))
    return patterns


PATTERNS = build_patterns()


def list_files(root: Path) -> list[str]:
    """Repo-relative tracked + untracked (exclude-standard) files."""
    try:
        raw = subprocess.check_output(
            ["git", "-C", str(root), "ls-files", "--cached", "--others",
             "--exclude-standard", "-z"],
            stderr=subprocess.DEVNULL,
        )
        files = [p.decode("utf-8", "replace") for p in raw.split(b"\0") if p]
        if files:
            return files
    except (OSError, subprocess.CalledProcessError):
        pass
    # Non-git fallback: walk the tree.
    skip_dirs = {".git", "node_modules", "dist", ".gradle", "build", ".kotlin",
                 ".capture-out", "__pycache__", ".venv", "venv"}
    out: list[str] = []
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in skip_dirs]
        for name in filenames:
            out.append(os.path.relpath(os.path.join(dirpath, name), root))
    return out


def is_text_candidate(rel: str) -> bool:
    name = os.path.basename(rel)
    if name in SKIP_NAMES:
        return False
    ext = Path(name).suffix.lower()
    if ext in SKIP_EXTS:
        return False
    return True


def scan(root: Path, allow: set[str], path_substrs: list[str]) -> list[Finding]:
    findings: list[Finding] = []
    for rel in sorted(list_files(root)):
        rel_posix = rel.replace(os.sep, "/")
        if is_allowlisted(rel_posix, allow, DEFAULT_ALLOW_PREFIXES):
            continue
        if path_substrs and not any(s in rel_posix for s in path_substrs):
            continue
        if not is_text_candidate(rel_posix):
            continue
        full = root / rel
        try:
            data = full.read_bytes()
        except OSError:
            continue
        if b"\x00" in data[:4096]:
            continue
        text = data.decode("utf-8", "replace")
        for idx, line in enumerate(text.splitlines(), 1):
            for word, pat in PATTERNS:
                if pat.search(line):
                    findings.append(Finding(rel_posix, idx, word, line.strip()[:200]))
                    break  # one finding per line (first matching term)
    return findings


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--root", default=str(ROOT), help="repository root (default: derived from script path)")
    ap.add_argument("--json", action="store_true", help="emit JSON findings")
    ap.add_argument("--allow", action="append", default=[],
                    help="repo-relative path to allowlist (repeatable; exact match)")
    ap.add_argument("--path", dest="path_substr", action="append", default=[],
                    help="only scan paths containing this substring (repeatable)")
    args = ap.parse_args(argv)

    root = Path(args.root).resolve()
    if not root.is_dir():
        print(f"ip_word_audit: root not a directory: {root}", file=sys.stderr)
        return 2

    allow = set(DEFAULT_ALLOWLIST) | {a.replace(os.sep, "/") for a in args.allow}
    findings = scan(root, allow, args.path_substr)

    if args.json:
        print(json.dumps({"tool": "ip_word_audit", "root": str(root),
                          "count": len(findings),
                          "findings": [f.__dict__ for f in findings]},
                         ensure_ascii=False, indent=2))
    else:
        by_file: dict[str, int] = {}
        for f in findings:
            by_file[f.path] = by_file.get(f.path, 0) + 1
            print(f"[IP-WORD FAIL] {f.path}:{f.line}: {f.word}")
            print(f"    {f.text}")
        print("-" * 72)
        if findings:
            print(f"IP word audit FAILED: {len(findings)} hit(s) in {len(by_file)} file(s).")
            print("Rename per docs/IP_RENAME_MAP.md (NetSight: Kiroshi/岐路司/歧路司 -> "
                  "Cyber Optics/赛博光学; ctOS -> Metro Frost/都市霜白). "
                  "Compliance evidence records may be added to the script allowlist.")
            return 1
        print(f"IP word audit passed ({len(list_files(root))} files considered, "
              f"allowlist {sorted(allow)}).")
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main())
