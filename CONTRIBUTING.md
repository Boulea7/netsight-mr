# Contributing to NetSight MR

[简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [English](README.md) · [日本語](README.ja.md) · [Русский](README.ru.md)

## Choose a starting point

| Area | Implementation | What to verify |
| --- | --- | --- |
| Headset | [Wizard, HUD and video](android/app/src/main/kotlin/dev/netsight/mr/ui/) | Check English and Simplified Chinese labels, missing video and window dismissal. |
| Browser | [App](web/src/App.tsx) and [LiveDeviceFeed](web/src/components/LiveDeviceFeed.tsx) | Check unsupported formats and switching devices while a feed is open. |
| Bridge | [Entry point](bridge/cmd/netdeck-bridge/main.go) and [internal packages](bridge/internal/) | Compare any response changes with the [protocol](docs/PROTOCOL.md) and both clients. |

## Build and verify

From the repository root, run the checks for the component you changed. The [Makefile](Makefile) groups the checks used by [CI](.github/workflows/ci.yml). The Go race detector needs a supported platform and a C compiler.

| Component | Toolchain | Commands |
| --- | --- | --- |
| Bridge | Go 1.26 | `make test-bridge` then `make build-bridge` |
| Web | Node.js 22 and npm | `(cd web && npm ci)` then `make test-web build-web` |
| Android | JDK 21, Android SDK 35 and Build Tools 35.0.0 | Set `ANDROID_HOME` to the SDK directory, then run `make test-android build-android` |

For Android packaging changes, check both APK variants in CI for arm64-v8a, 16 KB alignment and the R1001 icon assets. A successful build alone cannot confirm playback or anchor placement.

For documentation, keep the five language links and setup instructions in sync. Preview the tables and local media, then run `git diff --check` and `make audit`. Check screenshots separately for visible private information.

## Pull requests

Describe what changed, which client or bridge version you used, and what you verified. For video changes, report the transport and whether you saw a changing image from your own camera. Distinguish headset observations from browser or unit tests. Mention anything you could not test.

Remove pairing codes, stream URLs, identifiers and private images from examples and logs. Keep release binaries out of the source tree. See the [MIT license](LICENSE).
