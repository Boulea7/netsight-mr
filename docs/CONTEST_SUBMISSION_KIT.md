# NetSight MR — PICO Vibe Lab & Space Program 2026 Submission Kit

> **CN Vibe Lab Prefix / 中国区参赛标题前缀**: `【PICO Space Program 参赛作品】NetSight MR — 混合现实多协议局域网雷达与实时视频空间工作台`  
> **Global Devpost Track**: Android Track (Kotlin Spatial Compose 6.3.4) · *Best Agentic Workflow* · *Most Viral on Social*  
> **Repository**: `https://github.com/Boulea7/netsight-mr` (MIT License, Open-Source & Extensible `SignalAdapter` Architecture)

> **2026-12-04 路线收敛状态（T07/T08/T26）**：当前 PR 迭代的打包入口已收敛为浅色 sage/森林绿的「配对电脑指标小窗」`ComputerPanel`（Android `NetSightApp.kt` 直接挂载；Web `ComputerPanel.tsx`）。本 KIT 第 2–3 节中描述的双主题旧 HUD、三容器多窗口与 `02:40` 分镜是 **v0.2 旧栈的历史口径**，随 T07 路线 B 删除/归档旧栈、T28/T33 用当前面板真机素材重建商店材料后更新；旧第三方派生风格名已按看板仓 `docs/IP_RENAME_MAP.md` 的 NetSight 映射（3.3 节）先行替换为候选原创名 **Cyber Optics / 赛博光学** 与 **Metro Frost / 都市霜白**，**最终命名待用户确认（U3）**。第 4 节素材清单的 T09 媒体处置状态以 `docs/MEDIA_PRIVACY_HANDOFF.md` 为准。

---

## 1. README Showcase Badges (Ready to Embed)

```markdown
[![License: MIT](https://img.shields.io/badge/License-MIT-0ea5e9.svg)](LICENSE)
[![PICO OS 6](https://img.shields.io/badge/PICO%20OS%206-Spatial%20Compose%206.3.4-f59e0b.svg)](android/vibelab.yaml)
[![PXRC-Package-R1001](https://img.shields.io/badge/PXRC--R1001-3--Layer%201024px%20Icon-10b981.svg)](android/app/src/main/res/drawable/)
[![Android 16 16KB ELF](https://img.shields.io/badge/Android%2016-arm64--v8a%20%7C%2016KB%20ELF-6366f1.svg)](android/app/build.gradle.kts)
[![PICO Space Program 2026](https://img.shields.io/badge/PICO%20Space%20Program-2026%20Ready-ec4899.svg)](docs/CONTEST_SUBMISSION_KIT.md)
```

---

## 2. Award Rubric Alignment (CN 100-Pt + Global 4×25%)

| Criterion | NetSight MR Implementation |
| :--- | :--- |
| **Spatial Native Value & Multi-Window** | 3 coordinated PICO OS 6 spatial containers (`NetSightOpticsDeck` primary planar deck + detached `NetSightVideoStream` live RTSP/MJPEG/desktop feed window + `NetSightMRStage` mixed-reality passthrough stage) linked by an animated Bézier cyber-tether. |
| **Zero Fake Data / Real Multi-Protocol Discovery** | Static Go `netdeck-bridge` (`:9477`) runs genuine concurrent mDNS/DNS-SD + SSDP/UPnP + ONVIF WS-Discovery + BSD ARP/OUI LAN scanning with real Home Assistant, Matter (`:5580`), Mi Home (`miIO`), LG/Samsung/AirPlay/Chromecast TV, macOS/DDC-CI, and SSH/WoL adapters. |
| **Cloud Crystal Visuals & Ergonomics** | Dual **Cyber Optics (Amber/Cyan)** & **Metro Frost (White/Cyan)** original Cloud Crystal themes (T08 candidate rename per `docs/IP_RENAME_MAP.md`; final naming pending user confirmation U3; these themes belong to the archived v0.2 HUD stack), AGSL optical reticle with `2.0s` gaze-dwell expansion ring, `>=60dp` hit targets, `1.5s` Tier-3 Hold-to-Breach confirmation ring, zero hover audio/haptic spam. |
| **Input & Hardware Parity** | Eye-gaze + pinch, bare hand tracking, 6DoF Space Controller raycast + `rememberSpatialHapticFeedback()` + `OnBackInvokedCallback` (Y/B safe dismissal), and keyboard/mouse fallback. |
| **Package & Release Hygiene** | `arm64-v8a`-only, 16 KB ELF aligned (`p_align >= 0x4000`, `useLegacyPackaging = false`), pixel-verified `PXRC-Package-R1001` 3-layer `1024×1024` spatial icon (`layer_0` inscribed circle `alpha == 255`), official `android/vibelab.yaml`, zero hardcoded IPs/tokens. |

---

## 3. `<3 Min` Real On-Headset Demo Shotlist (`02:40` Total)

| Timecode | Segment | Exact On-Headset Action & Narration |
| :---: | :--- | :--- |
| **`0:00 – 0:15`** | **Spatial Wonder Hook** | Start directly inside PICO Space Pro `<10ms` VST passthrough. Gaze at a real LAN workstation/camera -> circular iris reticle & glowing cyan corner HUD (`ONLINE`) snaps on -> 2.0s dwell ring fills -> animated Bézier tether pulls out a crisp floating `NetSightVideoStream` window in mid-air. |
| **`0:15 – 0:40`** | **Real-World Problem & Live Scan** | Show 1-tap loopback bridge connect (`127.0.0.1:9477`) discovering real LAN devices (Mac, speakers, TVs, cameras) via mDNS/SSDP/ONVIF/ARP — emphasize zero fake demo stubs and zero manual YAML editing required. |
| **`0:40 – 1:40`** | **Multi-Window & Protocol Control Loop (v0.2 legacy shot; T33 rebuilds the story around the current ComputerPanel six-beat flow)** | Toggle **Cyber Optics ↔ Metro Frost** theme (candidate names pending U3) -> open Protocol Hub -> trigger safe read telemetry & real device action -> demonstrate Tier-3 `1.5s` Hold-to-Breach safety ring with release-cancel recovery -> pop out a second live desktop/camera window side-by-side. |
| **`1:40 – 2:15`** | **Open Architecture & AI Workflow** | Display the Go `SignalAdapter` + Kotlin Spatial Compose + WebSpatial 2.0 Mermaid diagram; show `go test ./...`, `./gradlew assembleDebug`, and `spatial-lint --strict` green outputs. |
| **`2:15 – 2:40`** | **1-Command Repro & Closing** | Show `git clone` -> `./bridge/bin/netdeck-bridge` + APK install on Space Pro; highlight MIT open-source extensibility & 6DoF controller/tracker roadmap. |

---

## 4. Vibe Lab Media & Verification Asset Checklist

- [x] `PXRC-Package-R1001` 3-layer `1024×1024` icon (`icon_3d_layer_0/1/2.png` + `icon_3d_sdf_0/1/2.png`, `layer_0` `circleMinA == 255`)
- [x] `2560×1440` Wide Showcase Banner — rebuilt in T28 as `android/assets/store/landscape-2560x1440.jpg` (exact 2560×1440 JPEG, 207 KiB, form ≤2 MB / checker ≤5 MB), composited from OCR-clean current-panel captures; manifest + SHA-256 in `docs/STORE_ASSETS_MANIFEST.md`
- [x] `1024×1024` Square Showcase Banner — rebuilt in T28 as `android/assets/store/square-poster-1024x1024.jpg` (1024×1024 JPEG, 86 KiB; Space Program rule requires JPG); vibelab checker now PASSes it
- [x] Store-form `1024×1024` JPG icon `android/assets/store/icon-1024.jpg` (140 KiB, derived from the opaque R1001 flat artwork whose SHA matches `docs/APP_ICON.md`); designed video cover candidate `android/assets/store/video-cover-2560x1440.jpg` (114 KiB)
- [ ] `1–7 × 2560×1440` real-device detail screenshots (`android/assets/store/detail-{home,history,settings}-2560x1440.jpg` planned in `android/vibelab.yaml`) and the ≤3 min story video — produced by F-zone T33 in the PICO/Windows window with OCR + manual dual check; `asset_audit.py` tracks them as `pending-t33` and `vibelab_check` currently reports exactly these 3 FAILs (PASS 20 / WARN 0 / FAIL 3 after T28)
- [~] Animated WebP preview (`docs/media/preview.webp`) replaced with the frame-redacted capture from the local redact branch (blob `0ea84c9b`); all 50 frames pass OCR with no personal device names. It still depicts the archived legacy HUD and is superseded by current-panel media in T26/T28. The v0.2.0 Release MP4 (`netsight-mr-v0.2.0-showcase.mp4`, first frames contain the same real device names) is a published external asset and must be replaced only after user authorization (U2); see `docs/MEDIA_PRIVACY_HANDOFF.md`
- [x] `spacepro system preflight` (5/5 OK), `spatial-lint --strict` (33 files, 0/0), & zero-leak privacy audit passed (historical v0.2 evidence; re-run against the T09+ tree)
