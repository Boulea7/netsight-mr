# NetSight MR

**Open-source Mixed Reality Device Profiler, Tactical Optics HUD & Signal Action Deck for PICO Space Pro (PICO OS 6 & WebSpatial React 2.0)**  
**面向 PICO Space Pro（PICO OS 6 原生 Spatial Compose & WebSpatial React 2.0）的开源混合现实设备透视分析器与信号指令台**

[![MIT License](https://img.shields.io/badge/License-MIT-0ea5e9.svg)](LICENSE)
[![PICO OS 6](https://img.shields.io/badge/PICO%20OS%206-Spatial%20Compose%206.3.4-f59e0b.svg)](#pico-space-pro-architecture)
[![WebSpatial 2.0](https://img.shields.io/badge/WebSpatial-React%202.0-38bdf8.svg)](#quick-start-simgrid-zero-backend)
[![Go Bridge](https://img.shields.io/badge/netdeck--bridge-Go%201.24%20Zero--Dep-10b981.svg)](#live-bridge-mode-netdeck-bridge)

---

## English | [中文说明](#中文说明)

**NetSight MR** turns your physical workspace into an interactive mixed-reality diagnostics and control field. Look at (or aim a 6DoF Space Controller / pointer at) a physical workstation, media deck, ambient lighting node, or IP camera: a tactical **Optics Reticle** locks onto the target, fires a live animated **Bézier Data Tether**, floats a **VideoStreamWindow** live screen/camera feed beside the device, and opens a tiered **Signal Action Deck** backed by a regenerating **12-RAM Budget Gauge**.

Built as a clean, trademark-free MIT open-source stack inspired by futuristic tactical optics and minimal urban OS telemetry HUDs:

- **Zero-Backend `SimGrid` Mode (Instant Demo):** Works out-of-the-box in both the WebSpatial React 2.0 app and the native PICO OS 6 APK with 4 spatial targets (`Workstation Mac`, `Console Deck`, `Room Lighting Node`, `Camera Uplink`), 60fps procedural displays, full RAM recharge math, cooldown rings, and Tier-3 hold-to-confirm safety gates.
- **Zero-Dependency Go `netdeck-bridge` (`:9477`):** Single static Go binary with `_netsight._tcp` mDNS discovery, ephemeral 6-digit pairing tokens, strict YAML allowlists, real-time `WS /ws/telemetry`, multipart MJPEG (`GET /stream/:deviceId.mjpeg`), OBS HTTP-FLV / RTSP camera relay, macOS live screencapture, and extensible Go `SignalAdapter` plugins.
- **Native PICO OS 6 Spatial Compose APK + WebSpatial 2.0 Client:** Shared multi-window spatial architecture, dual **Cyber-Optics (Amber/Cyan)** & **ctOS Minimal (White/Cyan)** Cloud Crystal themes, and strict anti-Midas-touch ergonomics.

---

## Architecture

```mermaid
flowchart LR
  subgraph SpatialClients["Spatial Clients (SimGrid Default or Live Bridge)"]
    AND["Native Android APK\nPICO OS 6 Spatial Compose\nOpticsDeck + VideoStreamWindow + Stage"]
    WEB["WebSpatial React 2.0\nCloud Crystal HUD + SVG Bezier Tether\nSimGrid 60fps Canvas / MJPEG"]
  end

  subgraph Bridge["netdeck-bridge (Go 1.24, Zero External Deps)"]
    PAIR["Ephemeral 6-Digit Pairing\nBearer Token + mDNS _netsight._tcp"]
    ACT["YAML Allowlist Engine\n12-RAM Budget + Tier-3 Confirm Token"]
    TEL["Telemetry Hub\nWS /ws/telemetry + Host Sensors"]
    STR["Stream Manager\nProcedural JPEG / MJPEG / FLV / RTSP"]
    ADP["OSS SignalAdapter Registry\nWebhook / Media / Display / spacepro / Custom"]
  end

  subgraph Targets["Physical Workspace Targets"]
    MAC["Workstation Mac\nmacOS Screen + Display + Lock"]
    CON["Console Deck\nMedia Play/Pause + Audio Routing"]
    IOT["Room Lighting Node\nHome Assistant / MQTT Webhook"]
    CAM["Camera Uplink\nRTSP / OBS FLV / Optical Feed"]
  end

  AND <-->|"HTTP REST + WS + MJPEG"| PAIR
  WEB <-->|"HTTP REST + WS + MJPEG"| PAIR
  PAIR --> ACT
  ACT --> TEL
  ACT --> ADP
  STR -->|"multipart/x-mixed-replace"| AND
  STR -->|"multipart/x-mixed-replace"| WEB
  ADP --> MAC
  ADP --> CON
  ADP --> IOT
  STR -.->|"--flv-url / --rtsp-url"| CAM
```

---

## PICO Space Pro & PICO OS 6 Engineering Notes

NetSight MR is engineered specifically for **PICO Space Pro** (`B3110` Snapdragon XR2+ / SM8850P + Luna co-processor, `<10ms` VST passthrough, 40 PPD clarity) running **PICO OS 6** (Android 16) and **WebSpatial M138**:

- **Multi-Window + Full Space Stage (`NetSightApp.kt`):** Ships three coordinated spatial containers (`DefaultWindowContainer` `NetSightOpticsDeck`, detached `WindowContainer` `NetSightVideoStream`, and Full Space passthrough `Stage` `NetSightMRStage`) so the live video feed floats cleanly beside the physical device while the Signal Deck stays ergonomic.
- **AGSL RuntimeShaders (`OpticsShaders.kt`):** Custom `API 33+` / Android 16 AGSL tactical corner-bracket reticle, holographic scanline pulse, and glowing Bézier data tether with automatic Compose `Canvas` fallback on API 32.
- **Anti-Midas-Touch Gaze FSM & Restrained Audio (`GazeOpticsFsm.kt`, `TacticalSfxEngine.kt`):** Hysteresis FSM (`SCANNING -> ACQUIRING -> LOCKED -> DECK_OPEN -> EXECUTING -> COOLDOWN`) with `0.42s` snappy and `2.0s` authentic dwell presets. Synthetic `AudioTrack` / Web Audio cues stay **100% silent** during casual gaze hover and trigger only on deliberate lock commit, deck open, or action execution (plus a Mute toggle).
- **Multimodal Input Cascade (`SpatialTrackingController.kt`):** Gracefully prioritizes **6DoF Space Controller** ray + trigger → **Eye Tracking + Pinch** → **Head Ray** → **Pointer/Mouse**, with `WorldAnchor` persistence (`DeviceAnchorRepository`) and an extensible `SpatialDeviceDetectorHook` for on-device SpatialML / LiteRT object detection.
- **PICO Store / PXRC Binary Compliance:**
  - `arm64-v8a` ABI only (`useLegacyPackaging = false`).
  - **16 KB ELF page alignment** (`PT_LOAD` `p_align == 0x4000`) and `zipalign -c -P 16 4` verified on both Debug and Release APKs.
  - **`PXRC-Package-R1001` 3-layer 3D launcher icon** (`icon_3d_layer_0..2`, `icon_3d_sdf_0..2`, `1024×1024` opaque inscribed circle with `alpha == 255` everywhere).
  - Ergonomic Cloud Crystal glass (`>=60dp/px` hit targets, `>=16dp/px` spacing, `>=24dp/px` destructive hold-to-confirm separation, zero `autoFocus` keyboard traps, WebSpatial `baseplate_visibility: "hidden"`).

---

## Quick Start: SimGrid Zero-Backend Mode

Run the full interactive spatial HUD in seconds with **zero** backend configuration:

### WebSpatial React 2.0 Client

```bash
cd web
npm install
npm run dev
```

Open `http://127.0.0.1:5173/`:
1. Click or hover-dwell on **`Workstation Mac`**, **`Console Deck`**, **`Room Lighting Node`**, or **`Camera Uplink`**.
2. Watch the tactical reticle lock, **Bézier Data Tether** anchor, and **Live Device Screen Feed** + **Signal Action Deck** open.
3. Trigger Tier-1/Tier-2 actions (`Snapshot`, `Extract Telemetry`, `Route Audio`, `Trigger Dim`), watch the **12-RAM gauge** deplete and recharge at `+1.0 RAM/s`, and test **Hold-to-Confirm (1.2s)** on Tier-3 **`Isolate Node`**.
4. Switch between **Cyber-Optics (Amber/Cyan)** and **ctOS Minimal (White/Cyan)** using the theme pill.

### Native PICO OS 6 APK

Download `netsight-mr-v0.1.0-debug.apk` or `netsight-mr-v0.1.0-release.apk` from [GitHub Releases](https://github.com/Boulea7/netsight-mr/releases), or build locally:

```bash
cd android
./gradlew assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

The APK boots directly into **SimGrid Demo Mode** so evaluators on PICO Emulator or PICO Space Pro can experience gaze locking, `VideoStreamWindow`, and Tier-3 hold-to-confirm actions immediately.

---

## Live Bridge Mode (`netdeck-bridge`)

To connect NetSight MR to a real workstation, OBS stream, IP camera, or Home Assistant webhook:

### 1. Run `netdeck-bridge`

Demo simulation daemon (procedural 640×360 JPEG feeds + full WebSocket/REST protocol):

```bash
cd bridge
go run ./cmd/netdeck-bridge --demo --listen :9477
```

Live host mode with custom YAML allowlist (`config.example.yaml`) and optional screen/OBS/RTSP streams:

```bash
cp bridge/config.example.yaml bridge/config.yaml
# Edit bridge/config.yaml with your allowlisted actions
cd bridge
go run ./cmd/netdeck-bridge \
  --config ./config.yaml \
  --listen :9477 \
  --live-screen \
  --rtsp-url "rtsp://127.0.0.1:8554/camera" \
  --rtsp-device camera-uplink
```

Note the ephemeral **6-digit Pair Code** printed at startup.

### 2. Pair from Web or Android

- Open the **Bridge** rail tab in either the WebSpatial client or Android APK.
- Enter your bridge URL (e.g., `http://127.0.0.1:9477` via `adb reverse tcp:9477 tcp:9477`, or auto-discovered via `_netsight._tcp` mDNS on LAN).
- Click **Probe Health** → enter the 6-digit code (or click **1-Tap Demo Pair** in `--demo` mode) → **Pair & Link**.

See [`docs/PROTOCOL.md`](docs/PROTOCOL.md) for the complete REST, WebSocket, MJPEG, security allowlist, and `SignalAdapter` plugin specification.

---

## Verification & Make Targets

```bash
make test           # Go vet + race tests, Vitest + tsc, Android unit tests + lintDebug
make build          # Build netdeck-bridge, web production bundle, Debug + Release APKs + 16KB check
make demo           # Start netdeck-bridge --demo (:9477) alongside Vite dev server (:5173)
make lint-spatial   # Run PICO OS 6 Spatial UI linter across web/ and android/
make audit          # Verify zero secrets, serials, private IPs, or forbidden artifacts
```

---

## Repository Layout

```text
netsight-mr/
├── android/                  # Native Kotlin PICO OS 6 Spatial Compose 6.3.4 APK
│   ├── app/src/main/kotlin/  # AGSL shaders, Gaze FSM, WorldAnchor, Space Controller, Bridge client
│   └── vibelab.yaml          # PICO Vibe Lab spatial packaging metadata
├── bridge/                   # Zero-dependency Go 1.24 netdeck-bridge daemon
│   ├── cmd/netdeck-bridge/   # CLI entrypoint (--demo, --config, --flv-url, --rtsp-url, --live-screen)
│   ├── internal/             # actions, config (YAML allowlist), mdns, pairing, server (WS/REST), stream, telemetry
│   └── config.example.yaml   # Sample allowlist configuration
├── web/                      # WebSpatial React 2.0 + TypeScript + Vite Spatial HUD
│   ├── public/app.webmanifest
│   ├── scripts/capture-demo.mjs
│   └── src/                  # SpatialStage, BezierTether, SignalActionDeck, LiveDeviceFeed, SimGrid, BridgeClient
├── docs/PROTOCOL.md          # Wire protocol, security model & SignalAdapter extensibility spec
├── .github/workflows/ci.yml  # Automated Go, WebSpatial, Android 16KB ELF & zero-leak CI
├── Makefile                  # Unified test, build, demo, spatial-lint & audit commands
└── LICENSE                   # MIT License
```

---

## 中文说明

**NetSight MR** 是一款专为 **PICO Space Pro（PICO OS 6 原生 Spatial Compose & WebSpatial React 2.0）** 打造的开源混合现实设备透视分析器与信号指令台。将视线（或 6DoF Space Controller 手柄射线 / 指针）落在物理工作站、媒体主机、环境照明节点或网络摄像头上，战术 **Optics 准星** 即可完成防抖锁定，拉出动态发光的 **贝塞尔数据牵引线（Bézier Data Tether）**，在目标旁悬浮弹出实时视频/屏幕窗（`VideoStreamWindow`），并展开受 **12-RAM 恢复槽** 约束的分级 **信号指令台（Signal Action Deck）**。

### 核心特性

- **零后端 `SimGrid` 即开即用模式**：WebSpatial 网页端与原生 Android APK 均内置完整的 4 个空间目标（`Workstation Mac`、`Console Deck`、`Room Lighting Node`、`Camera Uplink`），包含 60fps 程序化设备画面、12-RAM 消耗与 `1.0 RAM/s` 自动恢复、冷却进度环，以及 Tier-3 破坏性操作长按 1.2 秒确认环。
- **零外部依赖 Go `netdeck-bridge` 守护进程（默认 `:9477`）**：单文件静态 Go 二进制，内置 `_netsight._tcp` mDNS 局域网广播、一次性 6 位数字配对码（兑换 scoped Bearer Token）、严格 YAML 白名单指令引擎、`WS /ws/telemetry` 实时遥测推送、`GET /stream/:deviceId.mjpeg` 多边界 MJPEG 视频流（支持 `--demo` 原生绘制帧、`--live-screen` macOS 截屏、`--flv-url` OBS HTTP-FLV 与 `--rtsp-url` 摄像头 RTSP 中继），以及可扩展的 `SignalAdapter` 插件接口。
- **PICO Space Pro / PICO OS 6 深度适配**：
  - **真多窗口空间工作台**：`NetSightOpticsDeck`（Planar 主控台）、`NetSightVideoStream`（独立悬浮 `VideoStreamWindow`）与 `NetSightMRStage`（Full Space 混合现实舞台）。
  - **AGSL RuntimeShader 与防误触（Anti-Midas-Touch）**：Android 16 / API 33+ 自定义准星、扫描线与发光牵引线着色器；视线在 `SCANNING -> ACQUIRING -> LOCKED` 阶段保持 **100% 静音**，仅在确认锁定、展开面板或执行指令时触发合成音效。
  - **合规与人体工学**：仅打包 `arm64-v8a`、全部原生 `.so` 与 APK 通过 **16 KB ELF 页对齐**（`zipalign -c -P 16 4`）、符合 **`PXRC-Package-R1001`** 3 层 3D 图标规范（`1024×1024` 内切圆全像素不透明 `alpha == 255`），交互热区 `>=60dp/px`、间距 `>=16dp/px`、Tier-3 危险区隔离 `>=24dp/px`，并支持 **Cyber-Optics（琥珀/青）** 与 **ctOS Minimal（白/青）** 双主题实时切换。

### 快速体验（SimGrid 无后端模式）

```bash
# WebSpatial React 2.0 客户端
cd web && npm install && npm run dev

# 或直接联动启动 Go 演示桥接服务 + Web 客户端
make demo
```

```bash
# 本地编译或安装 PICO OS 6 原生 APK
cd android && ./gradlew assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

### 真实联机模式（`netdeck-bridge`）

1. 启动演示桥接或自定义 YAML 白名单桥接：
   ```bash
   cd bridge && go run ./cmd/netdeck-bridge --demo --listen :9477
   # 真实设备模式：go run ./cmd/netdeck-bridge --config ./config.yaml --listen :9477 --live-screen
   ```
2. 在 Web 或 Android 端的 **Bridge** 面板中填写桥接地址（或使用 `adb reverse tcp:9477 tcp:9477` / mDNS `_netsight._tcp` 自动发现），输入终端打印的 **6 位配对码**（`--demo` 模式支持一键填充配对），即可实时接收主机 CPU/GPU/温度遥测、MJPEG 画面与安全白名单指令控制。完整协议与扩展接口请参阅 [`docs/PROTOCOL.md`](docs/PROTOCOL.md)。

---

## License

Released under the [MIT License](LICENSE).
