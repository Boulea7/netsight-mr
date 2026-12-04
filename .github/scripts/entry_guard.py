#!/usr/bin/env python3
"""T07 route-B packaging entry guard, wired into CI by T27.

The shipping package entry must be the read-only paired-computer panel
(``ComputerPanel``) on both platforms:

* Android: ``android/app/src/main/kotlin/dev/netsight/mr/NetSightApp.kt``
  mounts ``PicoTheme { ComputerPanel() }``.
* Web: ``web/src/main.tsx`` renders ``<ComputerPanel />`` with
  ``./styles/computer.css`` only.

The user-decided route B (T07, D commit 4b0e883) deleted the unreachable
legacy full-HUD / onboarding-wizard / stage / video-window stack and the old
Web shell (App.tsx, engine FSM, legacy i18n and styles). The pre-deletion
tree is preserved on the local ``archive/legacy-hud`` branch; the deletion
set below is the regression lock: if any deleted production/test/script path
reappears, or an entry file references a legacy symbol/window id, CI fails.

This is a fast static reference/presence check; the Kotlin reference graph is
also covered by D's ``LegacySharedContractTest`` and the full Android suite.

Exit codes: 0 = guard passed; 1 = contract violation; 2 = usage/environment error.
"""

from __future__ import annotations

import argparse
import sys
from pathlib import Path

ANDROID_ENTRY = "android/app/src/main/kotlin/dev/netsight/mr/NetSightApp.kt"
WEB_ENTRY = "web/src/main.tsx"

ANDROID_ENTRY_REQUIRED = (
    "import dev.netsight.mr.ui.ComputerPanel",
    "ComputerPanel()",
)
WEB_ENTRY_REQUIRED = (
    "from './ComputerPanel'",
    "<ComputerPanel />",
    "import './styles/computer.css'",
)

# Legacy symbols / window ids that must not be referenced from the entry file
# after the route-B convergence.
ENTRY_FORBIDDEN_TOKENS = (
    "NetSightHudScreen",
    "NetSightStageScreen",
    "VideoStreamWindowScreen",
    "OnboardingWizardView",
    "HardwareVideoPlayer",
    "NetSightViewModel",
    "NetSightI18n",
    "NetSightTheme",
    "TacticalSfxEngine",
    "SpatialTrackingController",
    "OpticsShaders",
    "plugin.SignalAdapter",
    "GazeOpticsFsm",
    "RamBudgetEngine",
    "VIDEO_STREAM_WINDOW_ID",
    "NETSIGHT_MR_STAGE_ID",
)

# Exact deletion set of D T07 (commit 4b0e883, --diff-filter=D). Re-appearing
# paths mean the legacy stack was re-introduced into the integrated tree.
LEGACY_PATHS = (
    "android/app/src/main/kotlin/dev/netsight/mr/audio/TacticalSfxEngine.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/core/GazeOpticsFsm.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/core/RamBudgetEngine.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/graphics/OpticsShaders.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/plugin/SignalAdapter.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/spatial/SpatialTrackingController.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/ui/HardwareVideoPlayer.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/ui/i18n/NetSightI18n.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/ui/NetSightHudScreen.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/ui/NetSightStageScreen.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/ui/NetSightViewModel.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/ui/OnboardingWizardView.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/ui/theme/NetSightTheme.kt",
    "android/app/src/main/kotlin/dev/netsight/mr/ui/VideoStreamWindowScreen.kt",
    "android/app/src/test/kotlin/dev/netsight/mr/core/GazeOpticsFsmTest.kt",
    "android/app/src/test/kotlin/dev/netsight/mr/core/HoldToBreachAndSpatialTest.kt",
    "android/app/src/test/kotlin/dev/netsight/mr/core/RamBudgetEngineTest.kt",
    "web/scripts/capture-demo.mjs",
    "web/src/App.tsx",
    "web/src/audio/sfx.ts",
    "web/src/components/__tests__/App.test.tsx",
    "web/src/components/BezierTether.tsx",
    "web/src/components/BottomStatusPill.tsx",
    "web/src/components/BridgeConnectView.tsx",
    "web/src/components/Icons.tsx",
    "web/src/components/LiveDeviceFeed.tsx",
    "web/src/components/SignalActionDeck.tsx",
    "web/src/components/SignalLogView.tsx",
    "web/src/components/SpatialRail.tsx",
    "web/src/components/SpatialStage.tsx",
    "web/src/engine/__tests__/events.test.ts",
    "web/src/engine/__tests__/fsm.test.ts",
    "web/src/engine/events.ts",
    "web/src/engine/fsm.ts",
    "web/src/i18n/index.ts",
    "web/src/styles/app.css",
    "web/src/styles/tokens.css",
)


def read_text(path: Path) -> str | None:
    try:
        return path.read_text(encoding="utf-8")
    except OSError:
        return None


def check(root: Path) -> list[str]:
    violations: list[str] = []

    android_entry = root / ANDROID_ENTRY
    android_text = read_text(android_entry)
    if android_text is None:
        violations.append(f"missing Android entry file: {ANDROID_ENTRY}")
    else:
        for token in ANDROID_ENTRY_REQUIRED:
            if token not in android_text:
                violations.append(
                    f"{ANDROID_ENTRY}: required ComputerPanel entry marker not found: {token!r}")
        for token in ENTRY_FORBIDDEN_TOKENS:
            if token in android_text:
                violations.append(
                    f"{ANDROID_ENTRY}: legacy route-B symbol/window id still referenced: {token!r}")

    web_entry = root / WEB_ENTRY
    web_text = read_text(web_entry)
    if web_text is None:
        violations.append(f"missing Web entry file: {WEB_ENTRY}")
    else:
        for token in WEB_ENTRY_REQUIRED:
            if token not in web_text:
                violations.append(
                    f"{WEB_ENTRY}: required ComputerPanel entry marker not found: {token!r}")
        for forbidden in ("from './App'", "styles/app.css", "styles/tokens.css",
                          "import App"):
            if forbidden in web_text:
                violations.append(
                    f"{WEB_ENTRY}: legacy Web shell import/style still present: {forbidden!r}")

    for rel in LEGACY_PATHS:
        if (root / rel).exists():
            violations.append(f"T07 legacy path must stay deleted (route B): {rel}")

    return violations


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--root", default=str(Path(__file__).resolve().parents[2]),
                    help="repository root (default: derived from script path)")
    args = ap.parse_args(argv)

    root = Path(args.root).resolve()
    if not root.is_dir():
        print(f"entry_guard: root not a directory: {root}", file=sys.stderr)
        return 2

    violations = check(root)
    if violations:
        print("[ENTRY-GUARD FAIL] Packaging entry must be ComputerPanel (T07 route B):",
              file=sys.stderr)
        for v in violations:
            print(f"  - {v}", file=sys.stderr)
        print(f"Entry guard FAILED: {len(violations)} violation(s).", file=sys.stderr)
        return 1
    print(f"Entry guard passed: both entries mount ComputerPanel and all "
          f"{len(LEGACY_PATHS)} T07 legacy paths remain deleted ({root}).")
    return 0


if __name__ == "__main__":
    sys.exit(main())
