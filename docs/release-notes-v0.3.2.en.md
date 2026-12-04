# NetSight MR v0.3.2 Release Notes (Draft)

- Document: T29 release prep (partition E, 2026-12-04). **This is a draft: no GitHub Release has been created, no assets uploaded, no branch pushed.** Publishing and asset replacement require user authorization (U2/U3/U9).
- Version alignment: Android `versionName=0.3.2` (`versionCode=5`; the base commit `adb0135` already contains the 0.3.1/0.3.2 headset-network diagnostic increments); Web `package.json` 0.3.2; `android/vibelab.yaml` `version.name="0.3.2"`. The bridge `ServiceVersion` in the E worktree baseline is still `0.2.0`; partition A's T19 constant alignment to 0.3.x lives on `claude/ns-xr-A` (T18/T19 still pending in A). **Official release artifacts must be rebuilt from the integrated A–F branch and checksums regenerated** (see `docs/release-v0.3.2-checklist.md`).
- Scope: these notes cover the planned v0.3.2 changes across all six partitions of the iterate workflow, each mapped to a T number. Partition E has committed T09, T10, T11, T12, T26, T27, T28, T30, T31 on the local-only branch `claude/ns-xr-E`. Partitions A/B/C/D round 1 are committed in their own worktrees (A: T01, T13–T17; B: T02, T04, T05, T20, T21; C: T03, T04, T05, T22–T24; D: T07, T08, T25). F real-device acceptance T06/T32/T33/T34 awaits the user's PICO window booking (U7).

## Product

NetSight MR shows the processor, memory and available GPU readings of **your own computer** in a shared-space panel on PICO Space Pro. It restores an existing pairing on launch, polls every five seconds, keeps the last readings and their timestamp during a disconnection, and shows "No data" for sensors that report nothing — never fabricated 0 or 100. It ships with a headless Go bridge (`netdeck-bridge` for Windows/macOS/Linux), a isomorphic React Web panel, and a headset network diagnostic (Wi-Fi association and multi-link details, a 1 MiB reachability sample against official PICO endpoints). The UI is bilingual Chinese/English.

## Security & pairing lifecycle

- **T01 (A)**: new `POST /api/v1/pair/revoke` with `RevokeToken`; repeated claims invalidate the previous session per client_name+platform; malformed auto-pair JSON returns 400 and `host_only` defaults to true (fixing the fail-open full-scope default).
- **T02 (B) / T03 (C)**: client state machine splits 401 (invalid → clear → re-pair) from 403 `insufficient_scope` (session kept, dedicated version/permission mismatch state); pair response scopes are validated — a missing `host:read` marks a legacy broad token; unpair calls revoke best-effort and never blocks local cleanup; session origin validation; polling generation markers.
- **T13 (A)**: `?token=` query parameters are restricted to WS/MJPEG endpoints that cannot set headers and replaced with short-lived one-time tickets; business APIs such as `/api/v1/host` reject query tokens; all JSON responses carry `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`; the public health endpoint no longer returns `hostname`/`bridge_id`.
- **T14 (A)**: default listen is loopback `127.0.0.1:9477`; `flag.Visit` distinguishes an explicit `-listen` from config-file/default values; an explicit LAN listen prints a prominent warning; CORS becomes a configured allowlist; mDNS broadcasts only when listening on a non-loopback address; the pairing code is masked in startup logs.
- **T17 (A)**: failure counters are bucketed per source IP with a smaller global cap; pairing codes rotate before expiry / can be viewed locally; explicit fixed `--pair-code` TTL behavior is tested; log masking.
- **T18 (A)**: Windows credential/session files are protected with a current-user-only DACL or DPAPI (`store_windows.go`/`store_other.go` build tags); macOS tests and Windows cross-compile pass; the Windows ACL screenshot check is folded into T06.
- **T11 (E)**: the release build type attaches no signing config by default, so `assembleRelease` emits an unsigned APK (Vibe Lab cloud signing or the maintainer's own keystore); `-Pvibelab.localDebugSigning=true` signs the release variant with the Android debug certificate for local side-loading only; `keystore.properties`, `*.jks`, `*.keystore` and `*.apk` are git-ignored; explicit v2/v3 signing and `apksigner verify` steps are documented.

## Honest telemetry & sampling

- **T15 (A)**: when CPU/memory sampling is unavailable, keys are omitted or null instead of writing confident 0/100 into the engine device node, `/api/v1/devices` and WS frames; a Linux host without `MemAvailable` returns zero values and never computes 100%.
- **T16 (A)**: `Collector.mu` guards only cache read/write and TTL; the CPU interval state uses an independent lock/singleflight; subprocess sampling (`system_profiler` etc.) runs outside the lock; `lastSample` is stamped when sampling completes; concurrent sampling tests and benchmarks added.

## Client UX (Android B · Web C)

- **T04 (B/C)**: Android `BackHandler` dispatches by page/session (History→Home; Settings→source page; paired Pair→Settings/Home; only Home and unpaired Pair allow exit); the Web panel adds Escape fallback for Settings/Pair. Real-headset controller Y/B step-back evidence is part of T06.
- **T05 (B/C)**: scheme-less input gets a scheme from host type (loopback → http, others → https); the primary CTA probes `/api/v1/health` first and on failure shows "No channel from the headset to the computer" with three copyable paths (adb reverse / SSH reverse tunnel / LAN); first-run help with a three-step guide; `network_security_config.xml` and copy aligned.
- **T20/T21 (B)**: type scale and tabular numerals, deep forest-green primary and shared tokens, unified tracked thin progress bars, 44–48 dp history rows, localized table headers, `HH:mm:ss` times, assertive error live region, 1 px input borders and strong contrast, visible hover, indeterminate pairing progress; IA rework with one primary CTA plus chevron secondary code entry, corrected Cancel-to-Home, three-step empty state, generic nav landmark, Globe language button, icon-only header under 360 dp, masked host:port address, corrected "liquid glass" switch semantics, grouped destructive actions with gap.
- **T22/T23/T24 (C)**: stale-response tests use waitFor/multiple flushes plus mutation verification; 403 component tests; unique history row keys; i18n table headers; switch `aria-labelledby`; 60 px hit targets; forced-colors progress outline; narrow-breakpoint type scale with `text-wrap: balance`, aligned tokens, unified gauges, compact history, thin scrollbars, sticky-header gap fix; disconnect alert card with `role="alert"`, concrete next step and in-card retry; IA/glass semantics/address masking/destructive grouping.
- **T31 (E table & script; B/C extend per table)**: `docs/I18N_KEYS.md` aligns the 42 baseline keys across the three sources (with composite placeholder conventions); `.github/scripts/i18n_check.py` asserts key sets, placeholders and mapping coverage with 9 unit tests; the 49 new keys added by B/C round 1 are queued for integration per `docs/iterate/contracts/E-T31-i18n-key-table.md`.

## Route convergence & original naming (D)

- **T07 (D; route B adopted per workflow decision U1)**: the unreachable legacy HUD (`NetSightHudScreen`/`NetSightViewModel`/`OnboardingWizardView` and friends) and the legacy Web shell (`App.tsx`, old components/engine/i18n/styles) are deleted; the launcher entry mounts `ComputerPanel` directly; E's T27 `entry_guard.py` guards the "packaged entry must be ComputerPanel" rule in CI. Git history retains the code and commits are reversible; an `archive/legacy-hud` branch can be created at integration if desired.
- **T08 (D/B/C/E per map)**: third-party-derived brand words are replaced wholesale with the candidate original names **Cyber Optics / 赛博光学** and **Metro Frost / 都市霜白** (plus **OptiScan / 光鉴**); the lexicon scan `.github/scripts/ip_word_audit.py` is in CI. **Final naming awaits user confirmation (U3)**; E-zone README/docs/vibelab/assets use the current product name NetSight MR with candidate-name annotations and the commit notes flag the pending confirmation.
- **T25 (D)**: the long-lived query-token paths in the legacy `NetDeckBridgeClient` media/WS URLs and Web `bridge/client.ts` are closed by the route-B deletion; route C would instead use the T13 one-time tickets.

## Compliance, docs, assets & release engineering (E)

- **T09 (E, reversible in-repo parts)**: the frame-redacted `docs/media/preview.webp` (50 frames, Vision OCR with zero personal/device-name hits) is committed; the old PNGs and banners with baked legacy brand pixels are removed; `docs/MEDIA_PRIVACY_HANDOFF.md` records the handling. **No history rewrite, force-push, tag change or published Release touch**; the v0.2 Release video replacement and history recall remain U2.
- **T10 (E)**: bilingual `PRIVACY.md` (ten Chinese sections + full English text) and a README privacy section; operator entity `<operator-entity>` and contact email `<contact-email>` remain placeholders pending U6 and a stably hosted CN-accessible privacy URL.
- **T12 (E)**: `android/vibelab.yaml` fixed to exactly one legal preset tag, contest prefix on the description first line, `ai_tool` within the ≤10-char preset, complete landscape/detail/video/store fields; rerun against the `android/` Gradle root after T28 gives **PASS 20 · WARN 0 · FAIL 3** (the only 3 FAILs are the T33 real-device detail images).
- **T26 (E)**: README first screen now shows the current entry's real screenshots; Quick Start/build/Windows sections moved out of collapsed `<details>`; 5 s success / 10 s failure polling, tunnel commands and `-discovery=false` semantics documented; `docs/PROTOCOL.md` adds `--discovery`, `/api/v1/host`, `host:read`, `/api/v1/pair/revoke` and 403 scope semantics; `skills/netsight/SKILL.md` and `docs/CONTEST_SUBMISSION_KIT.md` aligned.
- **T27 (E)**: hardened CI four jobs; new `ip_word_audit.py`, `entry_guard.py`, `test_count_reconcile.py` (Web/Android count and key-test reconciliation); Windows target gets `-ldflags="-s -w"` and a telemetry compile-only step; triage of PR #1's 30 inline and 3 issue comments in `docs/pr1-triage.md` (reply drafts not sent; external replies need authorization).
- **T28 (E)**: rebuilt store media under `android/assets/store/` (2560×1440 landscape poster, 1024 square poster, video cover, 1024 JPG icon — all composited from OCR-clean current-panel captures and the R1001 icon, under 0.25 MiB); `docs/STORE_ASSETS_MANIFEST.md` with source-SHA ledger; `asset_audit.py` plus 11 unit tests; R1001 six-layer icon contract verified complete (`make_icon --check` side padding 20.7% PASS). The three real-device detail images and video belong to T33 (device verification pending).
- **T30 (E)**: `docs/STORE_SUBMISSION_PACK.md` with paste-ready bilingual store descriptions, keywords, IARC worksheet answers, review notes and reproducible demo environment, plus CN/Global PICO account, organization certification, distribution agreement, software copyright / App filing and privacy-URL steps, each marked as user-executed (U4/U6/U9).
- **T29 (E)**: this release prep — full tests, four-platform bridge builds, Android dual APKs, SHA-256 manifest, bilingual release notes and the Release draft / asset replacement checklist.

## Verification (E worktree, 2026-12-04)

- Go: `go vet ./...` and `go test -race -count=1 ./...` green (10 packages with tests ok).
- Web: `npm test -- --run` 6 files **32/32 passed**; `npm run typecheck` (tsc --noEmit) 0 errors; `npm run build` succeeds (125 modules).
- Android: `:app:testDebugUnitTest :app:lintDebug :app:assembleDebug :app:assembleRelease --offline --max-workers=2` succeeds; 34 JVM tests across 8 classes, 0 failures; a clean `:app:clean :app:assembleRelease` run produces the unsigned release APK (see checklist).
- Repo gates: `zero_leak_audit.py` 221 files pass; `i18n_check.py` + 9 tests pass; `asset_audit.py` + 11 tests pass; `vibelab_check.py android` PASS 20 / WARN 0 / FAIL 3 (T33 media only).
- Expected cross-partition red items (cleared at integration): the E branch lacks D's T07/T08 commits, so on the E tree `entry_guard.py` reports legacy paths and `ip_word_audit.py` reports 121 legacy-word hits; both should be zero after merging D. The E `i18n_check` mapping covers only the 42 E-baseline keys; after merging B/C's 49 new keys the table must be extended per the T31 contract.

## Device verification pending

T06 (fixed-head candidate walkthrough on a physical PICO Space Pro in Chinese: first-run pairing, Home metrics and GPU missing state, 12 samples, Settings two transparency states, controller Y/B back, gaze hover, headset↔Windows direct readings), T32 (PXRC frame rate/frame-time, thermal curve, 45-minute soak, cold start, system keys, hand/eye permission declaration) and T33 (store screenshots and ≤3-minute video with desensitization) require the user's device window (U7, recommended before 2026-12-18). Until head-device evidence exists, headless replays or older build screenshots must not be presented as current-head device evidence (review B6).

## User decision gates

U2 media-history rewrite and Release asset replacement authorization; U3 original naming confirmation and v0.2 Release title handling; U4 employer COI check and contest/push authorization; U5 release keystore custody; U6 operator entity/email/privacy URL/developer accounts and qualifications; U7 device window; U9 final store console actions.

## Checksums

SHA-256 for the T29 E-branch pipeline-validation artifacts are in `docs/release-v0.3.2-checklist.md` and the local `release/SHA256SUMS.txt` (`release/` is git-ignored). The official v0.3.2 Release assets must be rebuilt on the integrated tree and a new checksum manifest generated.
