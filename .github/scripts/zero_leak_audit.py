#!/usr/bin/env python3
"""Zero-leak security & repository hygiene audit for NetSight MR."""

import os
import re
import subprocess
import sys

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
os.chdir(ROOT)

# A linked `git worktree` checkout has a `.git` *file* (gitdir pointer), not a
# directory; always ask git for the file list so .gitignore (e.g. /release/,
# node_modules symlinks) is honored. Fall back to a tree walk only when git is
# unavailable (plain source copy).
files = []
try:
    raw = subprocess.check_output(
        ["git", "-C", ROOT, "ls-files", "--cached", "--others",
         "--exclude-standard", "-z"],
        stderr=subprocess.DEVNULL,
    )
    files = [p.decode("utf-8", "replace") for p in raw.split(b"\0") if p]
except (OSError, subprocess.CalledProcessError):
    files = []

if not files:
    skip_dirs = {".git", "node_modules", "dist", ".gradle", "build", ".kotlin",
                 ".capture-out", "release", ".venv", "venv"}
    for root, dirs, names in os.walk("."):
        dirs[:] = [d for d in dirs if d not in skip_dirs]
        for name in names:
            files.append(os.path.relpath(os.path.join(root, name), "."))

PATTERNS = [
    ("PICO Space Pro serial number", re.compile(r"PB3110[A-Z0-9]{6,}")),
    (
        "Tailscale CGNAT IP",
        re.compile(r"\b100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.[0-9]{1,3}\.[0-9]{1,3}\b"),
    ),
    (
        "RFC1918 private IPv4",
        re.compile(
            r"\b(192\.168\.[0-9]{1,3}\.[0-9]{1,3}|10\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}|172\.(1[6-9]|2[0-9]|3[01])\.[0-9]{1,3}\.[0-9]{1,3})\b"
        ),
    ),
    (
        "Tokens or API keys",
        re.compile(r"(ghp_|gho_|github_pat_|tskey-|sk-[A-Za-z0-9]{16,})"),
    ),
    (
        "Private or SSH key",
        re.compile(r"BEGIN (RSA |OPENSSH |EC |DSA )?PRIVATE KEY|ssh-(ed25519|rsa) AAAA"),
    ),
    (
        "Absolute macOS home path",
        re.compile(r"/Users/[A-Za-z0-9._-]+/"),
    ),
    (
        "Internal corporate URL",
        re.compile(r"bytedance\.larkoffice\.com", re.IGNORECASE),
    ),
]

FORBIDDEN_EXTS = (".apk", ".aab", ".webm", ".mp4", ".mov")
SELF_REL = os.path.join(".github", "scripts", "zero_leak_audit.py")

failures = 0
checked = 0
for rel in sorted(files):
    if rel == SELF_REL:
        continue
    checked += 1
    if rel.lower().endswith(FORBIDDEN_EXTS):
        print(f"[AUDIT FAIL] Forbidden binary/media artifact in repo tree: {rel}", file=sys.stderr)
        failures += 1
        continue
    try:
        with open(rel, "rb") as f:
            data = f.read()
        if b"\x00" in data[:4096]:
            continue
        text = data.decode("utf-8", "replace")
    except OSError:
        continue
    for idx, line in enumerate(text.splitlines(), 1):
        for label, pat in PATTERNS:
            if pat.search(line):
                print(f"[AUDIT FAIL] {label}: {rel}:{idx}", file=sys.stderr)
                failures += 1

if failures:
    sys.exit(1)

print(f"Zero-leak audit passed ({checked} files checked).")
