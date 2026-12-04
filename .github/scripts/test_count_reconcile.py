#!/usr/bin/env python3
"""CI test-count and panel-coverage reconciliation for NetSight MR (T27).

The iteration gate (NETSIGHT_BACKLOG.md section 3, merge order) requires the
integrated tree to keep the panel test surface: Web 32+ Vitest cases including
the component-level 403 ``insufficient_scope`` state machine (T03, review
comment #22), and Android 25+ JUnit cases including the HostMonitor and
ComputerPanel/PanelNavigation suites (T02/T04). This script reads the machine
reports produced by the CI test steps and reconciles counts and required
coverage markers; it is the "CI 计数对账" deliverable of T27.

Inputs (all optional flags, but at least one source must be given):
  --web-json PATH              Vitest JSON report (``vitest --reporter=json``)
  --android-glob PATTERN       JUnit XML glob, e.g.
                               'android/app/build/test-results/testDebugUnitTest/*.xml'
  --min-web N                  minimum Vitest test count (default 32)
  --min-android N              minimum JUnit testcase count (default 25)
  --require-web-test SUBSTR    substring that must occur in a Vitest full name
                               (repeatable)
  --require-android-class SUBSTR  substring that must occur in a JUnit
                               classname (repeatable)

Exit codes: 0 = every reconciliation passed; 1 = count/coverage mismatch or
report missing; 2 = usage error.
"""

from __future__ import annotations

import argparse
import glob
import json
import sys
import xml.etree.ElementTree as ET
from dataclasses import dataclass


@dataclass
class WebReport:
    path: str
    total: int
    passed: int
    full_names: list[str]


@dataclass
class AndroidReport:
    pattern: str
    files: list[str]
    total: int
    failures: int
    errors: int
    classnames: list[str]


def parse_vitest_json(path: str) -> WebReport:
    with open(path, encoding="utf-8") as f:
        data = json.load(f)
    names: list[str] = []
    total = int(data.get("numTotalTests") or 0)
    passed = int(data.get("numPassedTests") or 0)
    for file_result in data.get("testResults", []):
        for assertion in file_result.get("assertionResults", []):
            full = assertion.get("fullName") or " > ".join(
                [p for p in assertion.get("ancestorTitles", []) if p]
                + [assertion.get("title", "")]
            )
            if full:
                names.append(full)
    if total == 0:
        total = len(names)
    if passed == 0:
        passed = sum(
            1
            for fr in data.get("testResults", [])
            for a in fr.get("assertionResults", [])
            if a.get("status") == "passed"
        )
    return WebReport(path=path, total=total, passed=passed, full_names=names)


def parse_junit_glob(pattern: str) -> AndroidReport:
    files = sorted(glob.glob(pattern))
    total = failures = errors = 0
    classnames: set[str] = set()
    for path in files:
        try:
            root = ET.parse(path).getroot()
        except (ET.ParseError, OSError) as exc:
            raise SystemExit(f"[COUNT-RECONCILE FAIL] cannot parse JUnit XML {path}: {exc}")
        suites = [root] if root.tag == "testsuite" else list(root.iter("testsuite"))
        for suite in suites:
            total += int(suite.get("tests", 0) or 0)
            failures += int(suite.get("failures", 0) or 0)
            errors += int(suite.get("errors", 0) or 0)
        for tc in root.iter("testcase"):
            cn = tc.get("classname")
            if cn:
                classnames.add(cn)
    return AndroidReport(pattern=pattern, files=files, total=total,
                         failures=failures, errors=errors,
                         classnames=sorted(classnames))


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--web-json", help="Vitest JSON report path")
    ap.add_argument("--android-glob", help="JUnit XML glob pattern")
    ap.add_argument("--min-web", type=int, default=32)
    ap.add_argument("--min-android", type=int, default=25)
    ap.add_argument("--require-web-test", action="append", default=[],
                    help="required substring in a Vitest full name (repeatable)")
    ap.add_argument("--require-android-class", action="append", default=[],
                    help="required substring in a JUnit classname (repeatable)")
    args = ap.parse_args(argv)

    if not args.web_json and not args.android_glob:
        ap.error("at least one of --web-json / --android-glob is required")

    failures: list[str] = []

    if args.web_json:
        try:
            web = parse_vitest_json(args.web_json)
        except (OSError, json.JSONDecodeError) as exc:
            print(f"[COUNT-RECONCILE FAIL] cannot read Vitest JSON {args.web_json}: {exc}",
                  file=sys.stderr)
            return 1
        print(f"[WEB] {web.path}: {web.total} tests ({web.passed} passed); "
              f"floor {args.min_web}")
        if web.total < args.min_web:
            failures.append(
                f"Web test count {web.total} below floor {args.min_web} "
                f"(T03/T07 gate: Web 32+ cases)")
        for needle in args.require_web_test:
            hits = [n for n in web.full_names if needle in n]
            if hits:
                print(f"[WEB] required test marker {needle!r} found: {hits[0]}")
            else:
                failures.append(
                    f"Web suite missing required test name substring {needle!r} "
                    f"(T03 component-level 403 insufficient_scope coverage)")

    if args.android_glob:
        android = parse_junit_glob(args.android_glob)
        if not android.files:
            print(f"[COUNT-RECONCILE FAIL] no JUnit XML matched {args.android_glob!r}; "
                  f"run :app:testDebugUnitTest first", file=sys.stderr)
            return 1
        print(f"[ANDROID] {len(android.files)} JUnit XML file(s): {android.total} testcases "
              f"({android.failures} failures, {android.errors} errors); floor {args.min_android}")
        if android.failures or android.errors:
            failures.append(
                f"Android JUnit reports contain {android.failures} failures / "
                f"{android.errors} errors")
        if android.total < args.min_android:
            failures.append(
                f"Android test count {android.total} below floor {args.min_android} "
                f"(T07 gate: Android 25+ tests)")
        for needle in args.require_android_class:
            hits = [c for c in android.classnames if needle in c]
            if hits:
                print(f"[ANDROID] required class marker {needle!r} found: {hits[0]}")
            else:
                failures.append(
                    f"Android test classes missing required substring {needle!r} "
                    f"(T02/T04 panel/navigation suites)")

    if failures:
        print("-" * 72)
        for msg in failures:
            print(f"[COUNT-RECONCILE FAIL] {msg}", file=sys.stderr)
        print(f"Count reconciliation FAILED: {len(failures)} issue(s).", file=sys.stderr)
        return 1
    print("Test count and panel-coverage reconciliation passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
