# NetSight MR

NetSight 在 PICO Space Pro 的共享空间显示已配对电脑的处理器、内存和可用的 GPU 读数。打开应用即可恢复已有配对。窗口每五秒读一次；断线时保留上次更新时间，缺失的传感器显示「暂无读数」。

首次使用，在电脑上运行 NetSight 伴侣。已有 USB 或无线本机通道时，选择「连接此电脑」。已配置 HTTPS 的远程伴侣可选「使用配对码」，输入伴侣地址和电脑显示的六位码。可在「连接设置」更换电脑或解除配对。

要检查头显自身的连接，在配对页或已连接的电脑首页选择「头显网络诊断」，再点「开始检测」。应用沿 Android 分配的默认网络解析 PICO 国区商店、校验 HTTPS 业务应答，并从 PICO 互联下载服务读取 1 MiB。结果分别列出系统报告的 VPN 或网络、Wi-Fi 协商接收速率，以及含建连时间的短下载速度。返回后可重看本次结果。检测不需要电脑、位置权限或登录，不记录网络名称、地址和应用流量。[PICO 国区商店](https://store.picoxr.com/cn/) · [PICO 互联下载](https://www.picoxr.com/cn/software/pico-connect)

0.3.1 单列 Android 报告的接收速率。使用 Wi-Fi 7 多链路时，向下可看系统公开的各条链路、信道、状态和收发速率；缺测保留「未报告」，系统上报 0 时显示 0。Wi-Fi 7 标志本身不能确认已启用多链路。比较实际下载表现请看 1 MiB 文件样本。[Android WifiInfo](https://developer.android.com/reference/android/net/wifi/WifiInfo) · [Android MloLink](https://developer.android.com/reference/android/net/wifi/MloLink)

0.3.2 分别检查 Wi-Fi 无线关联与本应用的默认网络。息屏或系统限制访问时，已关联的接入点仍可能提供无线读数，诊断页会继续显示系统公开的分链。当前 UID 没有可用默认网络时，DNS、HTTPS 和下载均不发起。[Android 默认网络](https://developer.android.com/reference/android/net/ConnectivityManager#getActiveNetwork()) · [Wi-Fi 关联信息](https://developer.android.com/reference/android/net/wifi/WifiManager#getConnectionInfo())

在「系统状态」打开「最近采样」，可按时间比较本次连接最近 12 次读取的 CPU、内存和 GPU。百分比保留伴侣提供的一位小数，内存容量以 GiB 显示。断线期间显示「未收到采样」，恢复后继续记录。两端仅在当前会话内存中保留这些读数。[应用图标来源](docs/APP_ICON.md)

![最近采样按一位小数显示 CPU 和内存，GPU 一栏显示暂无读数](docs/media/windows-samples-decimal.webp)

桌面浏览器在 348 × 440 窗口回放 Windows 伴侣的三次实际采样。CPU 原始值依次为 7.4%、4.8% 和 4.6%，内存均为 59.4%。表中时间为浏览器收到回放样本的本地时间。

Windows 用户可在 `bridge` 目录运行 `go build -o netdeck-bridge.exe ./cmd/netdeck-bridge` 构建当前版本。若只查看这台电脑的指标，可运行 `.\netdeck-bridge.exe -listen 127.0.0.1:9477 -discovery=false -mdns=false`，再通过已有的头显连接通道配对。内存可立即读取。CPU 利用率需要两个采样点，首次会显示缺测。多处理器组的 Windows 主机也会显示 CPU 缺测。

The native PICO and WebSpatial clients open directly to the paired computer. Both read system metrics, mark stale samples during a disconnection, and offer an English language switch in the header. New companion builds grant the panel only `host:read` access through `GET /api/v1/host`. Older v0.2 companions can still supply the host portion of their existing authenticated status response.

## 隐私与数据 / Privacy & Data

NetSight MR 不运营云端服务、不注册账号、不内置广告或数据分析 SDK，也不使用头显相机与麦克风；眼动和手部数据只在头显内存中用于交互。配对令牌保存在 Android EncryptedSharedPreferences（AES256-GCM），桥接状态目录为 `0700`、凭据文件为 `0600`；数据只在您的头显、您自己的电脑与局域网设备之间流动。完整中英双语隐私政策见 [PRIVACY.md](PRIVACY.md)。其中运营主体与联系邮箱为待用户提供的占位项（对应发布事项 U6），托管为大陆可稳定访问的隐私 URL 后填入 PICO 商店表单。

NetSight MR operates no cloud service, accounts, advertising or analytics SDKs, and never uses the headset camera or microphone; eye and hand data stays in headset memory for interaction only. Pairing tokens live in Android EncryptedSharedPreferences (AES256-GCM), the bridge state directory is mode `0700` and credential files are mode `0600`; data flows only between your headset, your own computer and your LAN devices. The full bilingual privacy policy is in [PRIVACY.md](PRIVACY.md). The operator entity and contact email there are placeholders to be supplied by the maintainer (release item U6); the hosted, stably accessible privacy URL is then entered in the PICO store forms.

<details>
<summary>v0.2.0 已发布版本、旧版截图和 Web 客户端历史资料 · Earlier release</summary>


**Kiroshi Optics × ctOS Mixed Reality LAN Scanner, Multi-Protocol Smart Home CyberDeck & Hardware RTSP/CCTV Floating Windows for PICO Space Pro**  
**面向 PICO Space Pro（PICO OS 6 原生 Spatial Compose 6.3.4 & WebSpatial React 2.0）的赛博 Kiroshi 光学视野 × ctOS 实景多协议设备透视中控与硬件解码悬浮监控台**

[![License: MIT](https://img.shields.io/badge/License-MIT-0ea5e9.svg)](LICENSE)
[![Release](https://img.shields.io/badge/Version-v0.2.0%20Live%20Multi--Protocol-00f0ff.svg)](#real-protocol-matrix)
[![PICO OS 6](https://img.shields.io/badge/PICO%20OS%206-Spatial%20Compose%206.3.4-f59e0b.svg)](#pico-space-pro-engineering-and-security)
[![WebSpatial 2.0](https://img.shields.io/badge/WebSpatial-React%202.0-38bdf8.svg)](#quick-start-and-wireless-space-pro-auto-pair)
[![Go Bridge](https://img.shields.io/badge/netdeck--bridge-Go%201.26%20Live%20LAN-10b981.svg)](docs/PROTOCOL.md)
[![16KB ELF](https://img.shields.io/badge/Android%20ABI-arm64--v8a%20%7C%2016KB%20ELF-8b5cf6.svg)](#pico-space-pro-engineering-and-security)
[![PICO Space Program 2026](https://img.shields.io/badge/PICO%20Space%20Program-2026%20Ready-ec4899.svg)](docs/CONTEST_SUBMISSION_KIT.md)

**[English](#english) · [简体中文](#简体中文) · [Wire Protocol (`docs/PROTOCOL.md`)](docs/PROTOCOL.md) · [AI Agent Skill (`skills/netsight/SKILL.md`)](skills/netsight/SKILL.md) · [Contest Submission Kit (`docs/CONTEST_SUBMISSION_KIT.md`)](docs/CONTEST_SUBMISSION_KIT.md)**

---

## Live On-Headset Preview Media / 真机实景预览

> **Captured live on retail PICO Space Pro (`B3110`, PICO OS 6 Spatial Compose 6.3.4)**  
> Real hardware spatial captures and an animated `<1 MB` WebP preview are embedded below; the full `1920×1080` H.264 showcase reel (`netsight-mr-v0.2.0-showcase.mp4`), signed Release/Debug 16 KB APKs, and cross-compiled `netdeck-bridge` binaries are attached to [**GitHub Release `v0.2.0`**](https://github.com/Boulea7/netsight-mr/releases/tag/v0.2.0).

<!-- MEDIA_SLOT:HERO_PREVIEW_START -->
<p align="center">
  <img src="docs/media/preview.webp" alt="Archived NetSight MR legacy HUD capture on PICO Space Pro with personal device names redacted" width="100%" />
</p>

> The animated preview above is the archived v0.2 legacy HUD capture with personal device names redacted in every frame (frame extraction plus OCR re-check, see [`docs/MEDIA_PRIVACY_HANDOFF.md`](docs/MEDIA_PRIVACY_HANDOFF.md)). The static legacy HUD screenshots and showcase banners that had the old third-party-derived theme word baked into their pixels were removed from the tree in the media-privacy cleanup; current-entry ComputerPanel captures replace them in the store asset pass (T28). The preview still depicts the archived legacy HUD and will be replaced by current-panel media in the README narrative pass (T26).

🎬 **Full 1080p H.264 VR Showcase Video (v0.2.0 Release asset; replacement pending authorized clean re-encode)**: [`netsight-mr-v0.2.0-showcase.mp4`](https://github.com/Boulea7/netsight-mr/releases/download/v0.2.0/netsight-mr-v0.2.0-showcase.mp4)
<!-- MEDIA_SLOT:HERO_PREVIEW_END -->

---

## English

### Zero-Toy Live Reality Interface — Kiroshi Optics 2077 × Watch Dogs ctOS

**NetSight MR v0.2.0** transforms **PICO Space Pro** (`B3110` Snapdragon 8 Elite / SM8850P, `<10 ms` VST passthrough, 40+ PPD optical clarity) into an authentic mixed-reality network profiler, real-time video visor, and physical-device command deck.

Every fake demo scaffold, procedural placeholder image, and hardcoded mock device has been purged. Put on the headset and NetSight scans your **actual local network** in seconds:

- **Live Multi-Engine LAN Radar:** Combines on-device Android `NsdManager` discovery with the companion Go `netdeck-bridge` (`:9477`) running concurrent mDNS/DNS-SD, SSDP/UPnP, ONVIF WS-Discovery, OS ARP/OUI vendor fingerprinting, and bounded 14-port TCP probing.
- **Kiroshi Dark × ctOS Frost Spatial Optics:** Custom API 33+ AGSL `RuntimeShader` contracting 4-corner reticle, holographic scanline pulse, and glowing Bézier Cyber-Tether connecting physical targets to detached 3D windows — switchable live between **Kiroshi Dark (Amber/Cyan)** and **ctOS Frost (White/Cyan)** Cloud Crystal themes.
- **Qualcomm Hardware-Decoded Floating Video (`NetSightVideoStream`):** Detached 3D floating Media3 ExoPlayer `TextureView` windows decoding live **RTSP/RTSPS**, **HLS**, **WebRTC (WHEP)**, **OBS HTTP-FLV**, **Home Assistant camera proxy**, and **live macOS AVFoundation screen capture** — zero fake frames, ever.
- **12 Real Protocol Adapters & 1.5s Hold-to-Breach Guard:** Control **Home Assistant**, **Matter**, **Mi Home (`miIO`)**, **ONVIF/RTSP**, **LG webOS**, **Samsung Tizen**, **Chromecast (CastV2)**, **AirPlay**, **Mac/Linux displays (DDC/CI) & CoreAudio**, **SSH**, **ADB**, and **Wake-on-LAN** behind a regenerating **12-RAM tactical budget** and mandatory **1.5s Hold-to-Breach** pinch/trigger confirmation on Tier-3 destructive actions.
- **Native Ecosystem Handoff:** 1-tap `gazedrop://beam` deep-link handoff straight to **GazeDrop XR**, wireless Space Pro loopback auto-pair via **`spacepro netdeck`**, and full Simplified Chinese (`zh-CN`, default on Chinese locales) + English (`中/EN`) localization.

---

### Inspired by Geekerwan `BV1KJkvzvEfP` — Built to Surpass a 4K Concept Demo

On December 2, 2026, Geekerwan's viral PICO Space Pro launch review ([`BV1KJkvzvEfP`](https://www.bilibili.com/video/BV1KJkvzvEfP), `07:20–07:46`) electrified developers by showing a Cyberpunk 2077 / Watch Dogs CyberDeck prototype: gazing at a real camera for 2 seconds to float a third-person live feed and tactical HUD in mixed reality.

**NetSight MR v0.2.0** takes that iconic moment and turns it into a **complete, open-source, multi-protocol production stack** anyone can run in their own home or studio:

| Capability | Geekerwan `BV1KJkvzvEfP` Concept CyberDeck | **NetSight MR v0.2.0 (Open-Source Production)** |
| :--- | :--- | :--- |
| **LAN Discovery** | Single-room scripted target showcase | **5-engine live LAN radar**: mDNS (10+ services) + SSDP/UPnP + ONVIF WS-Discovery + ARP/OUI + 14-port TCP probe + on-device Android `NsdManager` |
| **Protocol Breadth** | Focused camera/device proof-of-concept | **16+ real protocols / 12 Go adapters**: Home Assistant, Matter, Mi Home `miIO`, ONVIF PTZ, RTSP/HLS/WHEP, LG webOS, Samsung Tizen, CastV2, AirPlay, Mac Screen + DDC/CI, SSH, ADB, WOL |
| **Video Decoding** | Single camera feed overlay | **Detached 3D `NetSightVideoStream`** using Qualcomm HW-accelerated Media3 ExoPlayer (`RTSP → HLS → MJPEG`) + WebSpatial native `RTCPeerConnection` **WHEP WebRTC** + live macOS AVFoundation capture |
| **Truthful Onboarding** | Hardcoded developer setup | **4-Stage Guided Onboarding Wizard** with honest `LIVE_READY` / `PAIRING_REQUIRED` / `CONFIGURED` badges and zero fake placeholders |
| **Wireless Auto-Pair** | Manual local wiring | **1-tap Loopback Auto-Pair (`POST /api/v1/pair/auto`)** over wireless `adb reverse` / `spacepro-sshd` `ssh -R`, plus rate-limited 6-digit LAN pairing (`POST /api/v1/pair/claim`) |
| **Security & Safety** | Concept prototype | **12-RAM tactical budget**, strict YAML allowlist, `0600` local store + Android `AES256-GCM` `EncryptedSharedPreferences`, **1.5s Hold-to-Breach** pinch/trigger gate for Tier-3 locks/reboots/power-off |
| **Spatial Persistence** | Session-bound HUD | Full Space **`WorldTrackingManager` persistent 3D anchors** synced across sessions via `/api/v1/anchors` |
| **Optics & Ergonomics** | Single aesthetic theme | Dual **Kiroshi Dark (Amber/Cyan)** ↔ **ctOS Frost (White/Cyan)**, API 33+ AGSL shaders, `0.42s` snappy / `2.0s` authentic dwell, zero-hover-buzz HyperSense haptics, Y/B `OnBackInvokedCallback` |
| **Multi-Client & Interop** | Single headset prototype | **Native PICO OS 6 Spatial Compose APK + WebSpatial React 2.0 client** + 1-tap `gazedrop://beam` GazeDrop XR handoff + `spacepro netdeck` CLI/MCP + AI Agent Skill |
| **Localization & License** | Closed demo | **MIT License**, complete **Simplified Chinese (`zh-CN`) + English** bilingual UI & docs, extensible Go `Adapter` & Kotlin `SignalAdapter` plugin hooks |

---

### System Architecture

```mermaid
flowchart LR
  subgraph SpacePro["PICO Space Pro (PICO OS 6 / Android 16)"]
    DECK["NetSightOpticsDeck (Planar 1280x760dp)\nKiroshi AGSL HUD + 4-Stage Wizard + Action Deck"]
    VID["NetSightVideoStream (Planar 720x460dp)\nMedia3 ExoPlayer HW RTSP/HLS + MJPEG"]
    STAGE["NetSightMRStage (Full Space Mixed)\nWorldTrackingManager 3D Anchors + Eye/Hand/6DoF"]
    NSD["On-Device NsdManager LAN Radar\n+ EncryptedSharedPreferences (AES256-GCM)"]
  end

  subgraph WebClient["WebSpatial React 2.0 Client"]
    WEB["Cloud Crystal HUD + SVG Bezier Tether\nRTCPeerConnection WHEP + MJPEG + i18n"]
  end

  subgraph Bridge["netdeck-bridge v0.2.0 (Go, :9477, _netsight._tcp)"]
    PAIR["Pairing & 0600 Store\nLoopback Auto-Pair + 6-Digit LAN Claim"]
    SCAN["5-Engine LAN Scanner\nmDNS + SSDP + ONVIF WS-Disc + ARP/OUI + TCP"]
    ACT["Action Engine & 12-RAM Guard\nTier 1/2/3 + 1.5s Hold-to-Breach + WS Hub"]
    STR["Real Stream & WHEP Manager\nRTSP/ONVIF/FLV/HA Proxy + macOS AVFoundation"]
    ADP["12 Real Protocol Adapters\nHA / Matter / miIO / ONVIF / TV / Host / Compute"]
  end

  subgraph RealLAN["Real Physical LAN Targets"]
    HOME["Smart Home\nHome Assistant + Matter (:5580) + Mi Home (miIO)"]
    CAM["IP Cameras & Streams\nONVIF Profile S/T + RTSP/HLS/WHEP + OBS FLV"]
    MEDIA["Smart TVs & Audio\nLG webOS + Samsung Tizen + CastV2 + AirPlay"]
    COMP["Workstations & Compute\nmacOS Screen + DDC/CI + SSH + ADB + WOL"]
  end

  DECK <-->|"127.0.0.1:9477 (adb reverse / ssh -R)\nor LAN REST + WS /ws/telemetry"| PAIR
  WEB <-->|"HTTP REST + WS /ws/telemetry"| PAIR
  NSD -.->|"Stage 0 Instant Radar"| DECK
  STAGE <-->|"POST /api/v1/anchors"| PAIR
  PAIR --> SCAN
  PAIR --> ACT
  ACT --> ADP
  STR -->|"RTSP / HLS / MJPEG / Snapshot"| VID
  STR -->|"WHEP SDP / MJPEG"| WEB
  ADP --> HOME
  ADP --> CAM
  ADP --> MEDIA
  ADP --> COMP
  DECK -.->|"gazedrop://beam"| GD["GazeDrop XR"]
```

---

### Real Protocol Matrix

Every protocol below is implemented with **real network framing** in `bridge/internal/discovery/` and `bridge/internal/adapters/` — zero simulated stubs:

| Category | Protocol | Transport / Port | Real Capabilities Implemented | Pairing / Auth Model |
| :--- | :--- | :--- | :--- | :--- |
| **Discovery** | **mDNS / DNS-SD** | UDP `5353` multicast | Advertises `_netsight._tcp`; scans 10+ LAN services (`_home-assistant._tcp`, `_matter._tcp`, `_matterc._udp`, `_miio._udp`, `_airplay._tcp`, `_googlecast._tcp`, `_rtsp._tcp`, `_ssh._tcp`, `_adb-tls-connect._tcp`, `_hap._tcp`) + on-device Android `NsdManager` (`_gazedrop._tcp`) | Zero-config (`LIVE_READY` / `PAIRING_REQUIRED`) |
| **Discovery** | **SSDP / UPnP** | UDP `239.255.255.250:1900` | `M-SEARCH` multicast discovery + HTTP `LOCATION` XML parsing (`friendlyName`, `manufacturer`, `modelName`, `UDN`) | Zero-config |
| **Discovery** | **ARP + OUI + TCP Probe** | OS ARP + 14 TCP ports | Normalizes MACs, resolves hardware vendor OUI, runs bounded quick-probe on ports `22, 80, 443, 554, 3000, 3001, 5555, 6466, 8001, 8002, 8009, 8123, 8554, 5900` | Zero-config |
| **Cameras & Video** | **ONVIF Profile S / T** | UDP `3702` + SOAP 1.2 HTTP | WS-Discovery `NetworkVideoTransmitter`, unauthenticated `GetSystemDateAndTime` clock-skew sync, clock-skew-safe WS-Security `PasswordDigest`, `GetCapabilities`, `GetProfiles`, `GetStreamUri`, `GetSnapshotUri`, PTZ `ContinuousMove` & `Stop` | Camera username/password (`POST /api/v1/hubs/onvif`, stored `0600`) |
| **Cameras & Video** | **RTSP / RTSPS & HLS** | TCP `554` / `8554` / HTTP(S) | Direct Qualcomm HW decode in Space Pro `Media3 ExoPlayer` (`NetSightVideoStream`) + ffmpeg/direct MJPEG relay & JPEG snapshots on bridge | URL or ONVIF-discovered credentials |
| **Cameras & Video** | **WebRTC (WHEP)** | `POST /api/v1/devices/:id/whep` | Standard `application/sdp` offer → answer negotiation via Home Assistant `camera/webrtc_offer`; native `RTCPeerConnection` playback in WebSpatial | Bridge Bearer token + paired Home Assistant |
| **Cameras & Video** | **OBS HTTP-FLV & MJPEG** | HTTP `multipart/x-mixed-replace` | Low-latency OBS/camera relay via `--flv-url` / `--rtsp-url` / YAML `stream_source`; honest `404`/`503` JSON when no video source exists | Bridge Bearer token (`stream:read`) |
| **Smart Home** | **Home Assistant** | HTTP REST + `/api/websocket` (`:8123`) | Live `state_changed` event streaming, Area Registry mapping, `light`/`switch`/`climate`/`media_player`/`lock`/`scene`/`camera` service calls, camera proxy + WebRTC, auto-detects `ha_xiaomi_home` & HA Matter entities | Long-Lived Access Token (`POST /api/v1/hubs/home-assistant`) |
| **Smart Home** | **Matter** | WebSocket (`ws://<host>:5580/ws`) | Direct `python-matter-server` / `matter.js` protocol (`start_listening`, `read_attribute`, `device_command` OnOff / LevelControl / DoorLock) + HA Matter passthrough | Local Matter Server WS URL (`POST /api/v1/hubs/matter`) |
| **Smart Home** | **Mi Home (`miIO`)** | UDP `54321` binary | Native `0x2131` hello handshake + MD5/AES-128-CBC encrypted JSON-RPC (`miIO.info`, `get_properties`, `set_properties`, `action`) + HA `ha_xiaomi_home` bridge | 32-hex device token (`POST /api/v1/hubs/miio`) |
| **Smart TV & Audio** | **LG webOS** | SSAP WebSocket (`:3000` / `:3001`) | On-TV prompt pairing with persisted `client_key`; status, toast notification, mute toggle, set volume, launch app, Tier-3 power off | On-TV confirmation (`POST /api/v1/hubs/tv`) |
| **Smart TV & Audio** | **Samsung Tizen** | REST + WS/WSS (`:8001` / `:8002`) | `/api/v2/` device info + remote channel pairing token; volume up/down, mute, play/pause, home, Tier-3 power | On-TV confirmation (`POST /api/v1/hubs/tv`) |
| **Smart TV & Audio** | **Chromecast / CastV2** | TLS `:8009` Protobuf | Native length-prefixed `CastMessage` Protobuf wire protocol (works with Chromecast, Nest, Samsung Q990H soundbars, etc.): status, volume, mute, play/pause/stop | Local LAN (`LIVE_READY` / `POST /api/v1/hubs/tv`) |
| **Smart TV & Audio** | **AirPlay / AirPlay 2** | HTTP / RTSP (`:7000`) | Live `/info` plist/XML capability probing & playback controls; truthfully reports HomeKit/HAP pairing requirements when locked | Auto-probed (`LIVE_READY` / `PAIRING_REQUIRED`) |
| **Workstation** | **Mac / Linux Host + DDC/CI** | Local OS / AVFoundation | Live CPU, load, RAM, GPU, thermal, active app/track, CoreAudio volume/mute, Music/MPRIS playback, AVFoundation / `screencapture` live feed, external monitor DDC/CI luminance (`m1ddc`/`ddcutil`), Tier-3 display lock | Built-in `local-host` (`LIVE_READY`) |
| **Compute** | **SSH** | TCP `22` (`golang.org/x/crypto/ssh`) | Authenticated exclusively via local `SSH_AUTH_SOCK` agent + `known_hosts` (zero stored passwords/keys): `sysinfo`, `docker_ps`, controlled commands | Local SSH Agent (`POST /api/v1/hubs/compute`) |
| **Compute** | **ADB** | TCP `5555` / USB | Local `adb` device diagnostics (`info`), wake keyevent (`keyevent`), Tier-3 confirmed `reboot` | Authorized ADB host (`POST /api/v1/hubs/compute`) |
| **Compute** | **Wake-on-LAN (WOL)** | UDP `9` broadcast | Standard 102-byte magic packet (`6×0xFF` + `16×MAC`) to wake sleeping workstations and NAS hosts | Target MAC address (`POST /api/v1/hubs/compute`) |

---

### Truthful 4-Stage Guided Onboarding

NetSight MR never invents fake rooms or fake statuses. Every discovered device displays an honest readiness badge — **`LIVE_READY`** (immediately inspectable/controllable), **`PAIRING_REQUIRED`** (real LAN device detected, awaiting user credentials/TV prompt), or **`CONFIGURED`** (paired protocol hub target):

1. **Stage 0 — Instant LAN Radar (`0–3s`):** On Space Pro launch, Android `NsdManager` scans local mDNS services immediately while auto-probing `http://127.0.0.1:9477/api/v1/health` (wireless/USB reverse tunnel) and `_netsight._tcp` on LAN.
2. **Stage 1 — 1-Tap Bridge Auto-Pair or 6-Digit LAN Claim:**
   - **Loopback (`127.0.0.1` / `::1`):** Unlocks 1-tap `POST /api/v1/pair/auto` with zero typing; session tokens persist in Android `EncryptedSharedPreferences` (`AES256-GCM`) and bridge `~/.config/netsight-bridge/sessions.json` (`0600`), with automatic `1s..15s` exponential-backoff WebSocket reconnect.
   - **Remote LAN:** Strictly rejects `/api/v1/pair/auto` (`403 loopback_required`) and requires the ephemeral 6-digit pair code printed by `netdeck-bridge` (`POST /api/v1/pair/claim`, rate-limited).
3. **Stage 2 — Protocol Hub Pairing:** Pair Home Assistant, Matter Server (`:5580`), Mi Home `miIO`, ONVIF/RTSP cameras, Smart TVs (`webos`/`tizen`/`chromecast`/`airplay`), or SSH/ADB/WOL compute hosts in the guided wizard (secrets stored `0600` on bridge, never returned on `GET /api/v1/hubs`).
4. **Stage 3 — Pin to Reality:** Enter `NetSightMRStage` (Full Space VST passthrough) to pin any real device to its physical 3D location using PICO `WorldTrackingManager`, automatically synced across sessions via `/api/v1/anchors`.

---

### Quick Start & Wireless Space Pro Auto-Pair

#### Option A — 1-Command AI Agent Turnkey Setup (Zero Technical Background Required)

Hand [`skills/netsight/SKILL.md`](skills/netsight/SKILL.md) to **Claude Code**, **Codex**, **Antigravity**, or **Cursor**, or paste:

```text
Read skills/netsight/SKILL.md in this repo, build and launch netdeck-bridge (:9477) in live LAN discovery mode, set up the wireless PICO Space Pro reverse tunnel, build and install the NetSight MR APK, and show me all discovered LAN devices ready to pair.
```

#### Option B — Wireless PICO Space Pro Auto-Pair (Recommended with `spacepro` CLI)

If you use [`pico-space-pro-kit`](https://github.com/Boulea7/pico-space-pro-kit):

```bash
# 1. Bring up the wireless Space Pro bridge (preserves TCP wireless ADB + ssh -R parity)
spacepro wireless up

# 2. Build netdeck-bridge once (Go 1.26+)
cd bridge && go build -trimpath -ldflags="-s -w" -o bin/netdeck-bridge ./cmd/netdeck-bridge && cd ..

# 3. Launch netdeck-bridge (:9477) in live LAN discovery mode & forward 9477 to Space Pro loopback
spacepro netdeck run --detach
spacepro netdeck tunnel --port 9477

# 4. Build, verify 16KB ELF alignment, install, and launch on Space Pro
cd android && ./gradlew :app:assembleRelease --no-daemon
adb install -r app/build/outputs/apk/release/app-release.apk
adb shell am start -n dev.netsight.mr/.platform.LaunchActivity
```

NetSight MR detects `http://127.0.0.1:9477` immediately and pairs with **1 pinch** via `POST /api/v1/pair/auto`!

#### Option C — Direct Manual Launch (Go Bridge + WebSpatial + Android)

```bash
# 1. Start live multi-protocol Go bridge (:9477)
cd bridge
go run ./cmd/netdeck-bridge --listen :9477
# Optional flags:
#   --config ./config.example.yaml     # static YAML allowlist overrides
#   --state-dir ~/.config/netsight-bridge
#   --capture-input "Capture screen 0:none"
#   --flv-url "http://127.0.0.1:13342/test.flv" --flv-device local-host
#   --rtsp-url "rtsp://203.0.113.20:554/stream1" --rtsp-device camera-rtsp
#   --scan-interval 60s --telemetry-interval 1s

# 2. Forward :9477 to PICO Space Pro (choose wireless ssh -R or ADB reverse)
adb reverse tcp:9477 tcp:9477
# or over spacepro-sshd: ssh -N -R 9477:127.0.0.1:9477 spacepro

# 3. Start WebSpatial React 2.0 HUD (http://127.0.0.1:5173/)
cd ../web && npm ci && npm run dev
```

---

### PICO Space Pro Engineering & Security

- **Three Coordinated Spatial Containers (`android/vibelab.yaml`):**
  1. `NetSightOpticsDeck` (`Form.Planar`, `1280×760dp`): Kiroshi Optics HUD, 4-Stage Onboarding Wizard, Signal Action Deck, contracting AGSL reticle & Bézier Cyber-Tether.
  2. `NetSightVideoStream` (`Form.Planar`, `720×460dp`): Detached 3D floating Qualcomm hardware-decoded Media3 ExoPlayer (`RTSP → HLS → MJPEG` fallback).
  3. `NetSightMRStage` (`Stage`, `StageStyle.Mixed`): Full Space VST passthrough with `WorldTrackingManager`, `HMDTrackingProvider`, `EyeTrackingProvider`, `HandTrackingProvider`, and `ControllerTrackingProvider`.
- **Anti-Midas-Touch Ergonomics & Hardware Polish:**
  - Hysteresis gaze FSM (`0.42s` snappy / `2.0s` authentic dwell) with **zero hover-buzz** — `LocalHandControllerHaptic` triggers strictly on lock commit, breach confirm, and anchor pin.
  - **1.5s Hold-to-Breach** (`hold_ms: 1500`) single-use confirmation token (`POST /api/v1/actions/confirm`) + `>=24dp` destructive separation for Tier-3 actions (door locks, workstation lock, TV power off, ADB reboot).
  - `OnBackInvokedCallback` intercepts 6DoF controller **Left-Y / Right-B** Back to dismiss gates/decks/video windows without terminating the app.
- **PICO Store / PXRC Packaging & Zero-Leak Hygiene:**
  - `arm64-v8a` only, `useLegacyPackaging = false`, **16 KB ELF page alignment** (`PT_LOAD p_align == 0x4000`, `zipalign -c -P 16 4` verified in CI on both Debug and Release APKs).
  - **`PXRC-Package-R1001`** 3-layer `1024×1024` spatial icons (`icon_3d_layer_0..2.png` + `icon_3d_sdf_0..2.png`, opaque inscribed circle `alpha == 255`).
  - Bridge secrets saved strictly with `0700`/`0600` permissions in `~/.config/netsight-bridge/`; shell handler executes allowlisted binaries directly via `exec.CommandContext` (never `sh -c`, blocks shells, `rm`, `sudo`, and metacharacters).

---

### Verification & Repository Layout

```bash
# Run full automated test suites locally
cd bridge && go vet ./... && go test -v -race -count=1 ./...
cd web    && npm run typecheck && npm test && npm run build
cd android && ./gradlew :app:testDebugUnitTest :app:lintDebug :app:assembleDebug :app:assembleRelease --no-daemon

# Zero-leak security & repo hygiene audit
python3 .github/scripts/zero_leak_audit.py
```

```text
netsight-mr/
├── android/                  # Native Kotlin PICO OS 6 Spatial Compose 6.3.4 APK (v0.2.0)
│   ├── app/src/main/kotlin/  # AGSL Optics, Media3 HW Video, 4-Stage Wizard, NsdManager, WorldAnchors, i18n
│   ├── app/src/main/res/     # PXRC-Package-R1001 3-layer 1024x1024 icons + values-zh-rCN / values strings
│   └── vibelab.yaml          # Official pico-release-cli spatial packaging metadata
├── bridge/                   # Go netdeck-bridge v0.2.0 live multi-protocol daemon (:9477)
│   ├── cmd/netdeck-bridge/   # Live LAN CLI entrypoint (--listen, --config, --state-dir, --flv-url, --rtsp-url)
│   ├── internal/discovery/   # 5-engine LAN scanner: mDNS, SSDP/UPnP, ONVIF WS-Disc, ARP/OUI, TCP quick-probe
│   ├── internal/adapters/    # 12 real protocol adapters (HA, Matter, miIO, ONVIF, webOS, Tizen, CastV2, AirPlay, Host, SSH, ADB, WOL)
│   ├── internal/stream/      # Real RTSP/ONVIF/FLV/HA proxy, macOS AVFoundation capture, WHEP WebRTC SDP
│   ├── internal/store/       # chmod 0600 persistent credentials, spatial anchors & sessions
│   └── config.example.yaml   # Optional static YAML allowlist overrides
├── web/                      # WebSpatial React 2.0 + TypeScript + Vite Spatial HUD (WHEP WebRTC + MJPEG + i18n)
├── docs/PROTOCOL.md          # Complete v0.2.0 REST, WebSocket, WHEP, Protocol Hub & Anchor RFC specification
├── skills/netsight/SKILL.md  # Turnkey AI Agent skill for 1-command install, LAN scan, hub pairing & deployment
├── .github/workflows/ci.yml  # Automated Go (-race), WebSpatial, Android (lint + 16KB ELF + R1001) & Zero-Leak CI
└── LICENSE                   # MIT License
```

---

## 简体中文

### 零玩具真实多协议 MR 视野 —— 赛博 Kiroshi 光学 HUD × 看门狗 ctOS

**NetSight MR v0.2.0** 将 **PICO Space Pro**（`B3110` 骁龙 8 至尊版 / SM8850P、`<10 ms` VST 彩色透视、40+ PPD 锐利度）打造为真正可日常使用的**混合现实局域网设备透视分析器、硬件解码悬浮监控台与多协议物理设备指令舱**。

v0.2.0 彻底移除了所有假数据模拟网格、程序绘制假画面与硬编码占位节点。戴上头显，NetSight 会在数秒内扫描你的**真实物理局域网**：

- **五引擎实时局域网雷达**：端侧 Android `NsdManager` 与宿主机 Go `netdeck-bridge`（`:9477`）协同运行 mDNS/DNS-SD、SSDP/UPnP、ONVIF WS-Discovery、系统 ARP/OUI 厂商指纹识别及 14 端口有界 TCP 快速探测。
- **Kiroshi Dark × ctOS Frost 双视觉光学主题**：Android 16 / API 33+ 自定义 AGSL `RuntimeShader` 收缩四角虹膜准星、全息扫描线脉冲与发光贝塞尔数据牵引线（Bézier Cyber-Tether），支持 **Kiroshi 暗夜（琥珀/青）** 与 **ctOS 极简霜白（白/青）** 一键切换。
- **高通硬件解码 3D 悬浮视频窗（`NetSightVideoStream`）**：独立悬浮的 `Media3 ExoPlayer`（`TextureView`）硬件解码真实 **RTSP/RTSPS 监控**、**HLS**、**WebRTC（WHEP）**、**OBS HTTP-FLV**、**Home Assistant 摄像头代理**与 **macOS AVFoundation 实时屏幕画面**——绝不伪造任何一帧画面。
- **12 套真实协议适配器 + 1.5 秒长按突破（Hold-to-Breach）安全阀**：原生控制 **Home Assistant**、**Matter**、**米家（`miIO`）**、**ONVIF/RTSP**、**LG webOS**、**三星 Tizen**、**Chromecast（CastV2）**、**AirPlay**、**Mac/Linux 显示器（DDC/CI）与 CoreAudio**、**SSH**、**ADB** 与 **Wake-on-LAN**；所有指令均受 **12-RAM 战术能量恢复槽**、YAML 白名单与 Tier-3 高危操作 **1.5 秒捏合/扳机长按确认环**保护。
- **原生空间生态联动**：支持一键 `gazedrop://beam` 深链移交至 **GazeDrop XR**、通过 `spacepro netdeck` 实现无线 Space Pro 零输入环回自动配对，以及完整简体中文默认界面与英文（`中/EN`）无缝切换。

---

### 致敬极客湾 `BV1KJkvzvEfP` —— 从 4K 概念演示跃迁为开源生产级全屋中控

2026 年 12 月 2 日，极客湾 PICO Space Pro 首发评测（[`BV1KJkvzvEfP`](https://www.bilibili.com/video/BV1KJkvzvEfP) `07:20–07:46`）展示了令人震撼的赛博朋克 2077 / 看门狗 CyberDeck 空间视野——凝视摄像头 2 秒即可凌空拉出第三人称实时监控画面与设备 HUD。

**NetSight MR v0.2.0** 将这一灵感完整工程化，并在 10 个维度全面超越概念演示：

| 维度 | 极客湾 `BV1KJkvzvEfP` 概念 CyberDeck | **NetSight MR v0.2.0（开源生产级全栈）** |
| :--- | :--- | :--- |
| **设备发现** | 单房间预设演示目标 | **五引擎实时局域网扫描**：mDNS（10+ 服务）+ SSDP/UPnP + ONVIF WS-Discovery + ARP/OUI + 14 端口 TCP 探测 + 端侧 Android `NsdManager` |
| **协议覆盖** | 单摄像头/演示控制 | **16+ 真实协议 / 12 套 Go 适配器**：Home Assistant、Matter、米家 `miIO`、ONVIF 云台、RTSP/HLS/WHEP、LG webOS、三星 Tizen、CastV2、AirPlay、Mac 屏幕+DDC/CI、SSH、ADB、WOL |
| **视频管线** | 单路监控叠加 | **独立 3D 悬浮窗 `NetSightVideoStream`**：高通硬件解码 Media3 ExoPlayer（`RTSP → HLS → MJPEG`）+ Web 端原生 **WHEP WebRTC** + macOS AVFoundation 实屏采集 |
| **引导与诚实状态** | 开发者硬编码 | **诚实 4 阶段引导向导**：如实标注 `LIVE_READY`（实时就绪）/ `PAIRING_REQUIRED`（待配对）/ `CONFIGURED`（已配置），零虚假占位 |
| **无线自动配对** | 手动本地对接 | **无线环回一键自动配对（`POST /api/v1/pair/auto`）**（仅限 `127.0.0.1`/`::1`），局域网远程强制 6 位动态配对码防爆破 |
| **安全与防误触** | 概念原型 | **12-RAM 恢复槽** + 严格 YAML 白名单 + 宿主机 `0600` 凭据库 + Android `AES256-GCM` 加密存储 + Tier-3 高危动作 **1.5 秒长按确认环** |
| **空间持久化** | 会话级临时窗口 | Full Space **`WorldTrackingManager` 真实 3D 世界锚点**，通过 `/api/v1/anchors` 跨重启自动还原全屋设备坐标 |
| **视觉与人体工学** | 单主题 HUD | **Kiroshi 暗夜 ↔ ctOS 霜白**双主题、API 33+ AGSL 着色器、`0.42s` 疾速 / `2.0s` 拟真凝视预设、零悬停震动 HyperSense 触觉、Y/B 返回键拦截 |
| **多端与 Agent 生态** | 单头显原型 | **原生 PICO OS 6 APK + WebSpatial React 2.0** + `gazedrop://beam` 一键联动 GazeDrop XR + `spacepro netdeck` CLI/MCP + AI Agent 专属技能 |
| **开源与本地化** | 演示工程 | **MIT 开源**，完整**简体中文默认 + 英文双语**，开放 Go `Adapter` 与 Kotlin `SignalAdapter` / `SpatialDeviceDetectorHook` 插件接口 |

---

### 诚实 4 阶段引导流程

1. **Stage 0 — 秒级局域网雷达（`0–3s`）**：启动即通过头显原生 `NsdManager` 扫描局域网服务，同时自动探测 `http://127.0.0.1:9477/api/v1/health` 与 `_netsight._tcp`。
2. **Stage 1 — 无线环回一键配对 / 局域网 6 位配对码**：经无线 `adb reverse` 或 `spacepro-sshd` `ssh -R` 隧道访问 `127.0.0.1:9477` 时直接解锁一键自动配对（无需输码）；跨机局域网直连则强制验证 6 位临时配对码，Token 持久化至 `EncryptedSharedPreferences` 并支持 `1s..15s` 指数退避断线重连。
3. **Stage 2 — 多协议中枢接入**：按需在向导卡中配置 Home Assistant、Matter Server（`:5580`）、米家 `miIO`、ONVIF/RTSP 摄像头、智能电视（webOS / Tizen / Chromecast / AirPlay）或 SSH/ADB/WOL 算力主机；凭据全部以 `0600` 权限存在本地，接口永不明文回显。
4. **Stage 3 — 锚定到真实物理空间**：切入 `NetSightMRStage` 全空间透视模式，将任意设备通过 `WorldTrackingManager` 钉选到房间真实 3D 坐标，并与桥接器 `/api/v1/anchors` 实时同步。

---

### 快速上手（支持零门槛 AI Agent 一键托管）

#### 方式一：发给任意 AI Agent 一键自动部署

项目内置了完整的 AI Agent 技能说明书 [`skills/netsight/SKILL.md`](skills/netsight/SKILL.md)，直接把下面这句话发给你的 **Claude Code / Codex / Antigravity / Cursor**：

```text
请读取本仓库的 skills/netsight/SKILL.md，帮我编译并启动 live 模式的 netdeck-bridge (:9477)，打通 PICO Space Pro 无线反向隧道，编译安装 NetSight MR APK 并列出局域网中发现的真实设备与待配对中枢。
```

#### 方式二：无线 Space Pro 自动配对与手动编译

```bash
# 1. 启动无线 Space Pro 隧道与桥接守护进程（搭配 pico-space-pro-kit）
spacepro wireless up
cd bridge && go build -trimpath -ldflags="-s -w" -o bin/netdeck-bridge ./cmd/netdeck-bridge && cd ..
spacepro netdeck run --detach
spacepro netdeck tunnel --port 9477

# 2. 或直接手动运行 Go 桥接器 + 反向端口转发
cd bridge && go run ./cmd/netdeck-bridge --listen :9477
adb reverse tcp:9477 tcp:9477   # 或 ssh -N -R 9477:127.0.0.1:9477 spacepro

# 3. 编译并安装 PICO OS 6 原生 Release APK（已通过 arm64-v8a 与 16KB ELF 校验）
cd android && ./gradlew :app:assembleRelease --no-daemon
adb install -r app/build/outputs/apk/release/app-release.apk
adb shell am start -n dev.netsight.mr/.platform.LaunchActivity

# 4. 可选：启动 WebSpatial React 2.0 空间网页端
cd web && npm ci && npm run dev
```

完整接口规范、WebSocket 协议信封、WHEP 信令、多协议中枢配置与插件扩展接口请参阅 [`docs/PROTOCOL.md`](docs/PROTOCOL.md)。

---

## License

Released under the [MIT License](LICENSE).

</details>
