# NetSight MR

NetSight 在 PICO Space Pro 的共享空间显示已配对电脑的处理器、内存和可用的 GPU 读数。打开应用即可恢复已有配对。窗口每五秒读一次；断线时保留上次更新时间，缺失的传感器显示「暂无读数」。

首次使用，在电脑上运行 NetSight 伴侣桥接程序 `netdeck-bridge`。已有 USB 或无线本机通道时，选择「连接此电脑」。已配置 HTTPS 的远程伴侣可选「使用配对码」，输入伴侣地址和电脑显示的六位码。可在「连接设置」更换电脑或解除配对（解除配对会先通知桥接撤销会话）。

要检查头显自身的连接，在配对页或已连接的电脑首页选择「头显网络诊断」，再点「开始检测」。应用沿 Android 分配的默认网络解析 PICO 国区商店、校验 HTTPS 业务应答，并从 PICO 互联下载服务读取 1 MiB。结果分别列出系统报告的 VPN 或网络、Wi-Fi 协商接收速率，以及含建连时间的短下载速度。返回后可重看本次结果。检测不需要电脑、位置权限或登录，不记录网络名称、地址和应用流量。[PICO 国区商店](https://store.picoxr.com/cn/) · [PICO 互联下载](https://www.picoxr.com/cn/software/pico-connect)

0.3.1 单列 Android 报告的接收速率。使用 Wi-Fi 7 多链路时，向下可看系统公开的各条链路、信道、状态和收发速率；缺测保留「未报告」，系统上报 0 时显示 0。Wi-Fi 7 标志本身不能确认已启用多链路。比较实际下载表现请看 1 MiB 文件样本。[Android WifiInfo](https://developer.android.com/reference/android/net/wifi/WifiInfo) · [Android MloLink](https://developer.android.com/reference/android/net/wifi/MloLink)

0.3.2 分别检查 Wi-Fi 无线关联与本应用的默认网络。息屏或系统限制访问时，已关联的接入点仍可能提供无线读数，诊断页会继续显示系统公开的分链。当前 UID 没有可用默认网络时，DNS、HTTPS 和下载均不发起。[Android 默认网络](https://developer.android.com/reference/android/net/ConnectivityManager#getActiveNetwork()) · [Wi-Fi 关联信息](https://developer.android.com/reference/android/net/wifi/WifiManager#getConnectionInfo())

在「系统状态」打开「最近采样」，可按时间比较本次连接最近 12 次读取的 CPU、内存和 GPU。百分比保留伴侣提供的一位小数，内存容量以 GiB 显示。断线期间显示「未收到采样」，恢复后继续记录。两端仅在当前会话内存中保留这些读数。[应用图标来源](docs/APP_ICON.md)

![最近采样按一位小数显示 CPU 和内存，GPU 一栏显示暂无读数](docs/media/windows-samples-decimal.webp)

桌面浏览器在 348 × 440 窗口回放 Windows 伴侣的三次实际采样。CPU 原始值依次为 7.4%、4.8% 和 4.6%，内存均为 59.4%。表中时间为浏览器收到回放样本的本地时间。

Windows 用户可在 `bridge` 目录运行 `go build -o netdeck-bridge.exe ./cmd/netdeck-bridge` 构建当前版本。若只查看这台电脑的指标，可运行 `.\netdeck-bridge.exe -listen 127.0.0.1:9477 -discovery=false -mdns=false`，再通过已有的头显连接通道配对。内存可立即读取。CPU 利用率需要两个采样点，首次会显示缺测。多处理器组的 Windows 主机也会显示 CPU 缺测。

The native PICO and WebSpatial clients open directly to the paired computer panel. Both read system metrics, mark stale samples during a disconnection, keep the last readings on screen, and offer an English language switch in the header. New companion builds grant the panel only `host:read` access through `GET /api/v1/host`. Older v0.2 companions can still supply the host portion of their existing authenticated status response; sessions holding `telemetry:read` remain allowed to read `/api/v1/host`.

## 当前入口截图 / Current entry screenshots

| 连接页（透明/不透明两态之一）/ Connect screen | 系统状态条 / System status strip |
| :---: | :---: |
| ![NetSight ComputerPanel connect screen on PICO Space Pro](docs/media/paired-computer-headset.webp) | ![NetSight system status: CPU, RAM and GPU readings](docs/media/host-metrics-headset.webp) |
| 主 CTA「连接此电脑」走已有 USB/无线通道；次级「使用配对码」输入地址与六位码 | CPU/内存有读数、GPU 缺测时明确显示「暂无读数」，不伪造 0 或 100 |

更多读数回放见上方 `windows-samples-decimal.webp` 与 `docs/media/windows-recent-samples.webp`。T28 已用仓内脱敏的当前面板真实画面与 R1001 图标重建商店营销素材：2560×1440 宽海报 `android/assets/store/landscape-2560x1440.jpg`、1024×1024 方海报 `square-poster-1024x1024.jpg`、视频封面 `video-cover-2560x1440.jpg` 与 1024 JPG 商店图标 `icon-1024.jpg`；来源 SHA、规格、OCR 结论与复跑命令见 [docs/STORE_ASSETS_MANIFEST.md](docs/STORE_ASSETS_MANIFEST.md)，`asset_audit` 门禁与 vibelab 检查通过（PASS 20 / FAIL 3，剩余仅 T33 详情图）。4–7 张 2560×1440 **真机详情截图**与 ≤3 分钟演示视频仍由验收窗口（T06/T33）拍摄、脱敏并 OCR 双检后入库，清单中 `detail-home/history/settings` 三个槽位为 `pending-t33`，不得以渲染图冒充。仓内 `docs/media/` 现有图片均为脱敏后的当前面板与读数画面。

T28 rebuilt the store marketing assets from the repository's own OCR-clean current-panel captures and the R1001 icon (`android/assets/store/`: 2560×1440 landscape poster, 1024×1024 Square Program poster, video cover, 1024 JPG store icon); provenance hashes and audit evidence are in [docs/STORE_ASSETS_MANIFEST.md](docs/STORE_ASSETS_MANIFEST.md). The 4–7 real-headset 2560×1440 detail screenshots and the ≤3-minute video remain owned by the T06/T33 device window (`pending-t33` slots); rendered stand-ins must not be submitted as device captures.

## 隐私与数据 / Privacy & Data

NetSight MR 不运营云端服务、不注册账号、不内置广告或数据分析 SDK，也不使用头显相机与麦克风；眼动和手部数据只在头显内存中用于交互。配对令牌保存在 Android EncryptedSharedPreferences（AES256-GCM），桥接状态目录为 `0700`、凭据文件为 `0600`，Windows 上该目录由受保护 DACL 限制为仅运行桥接的当前 Windows 账户可访问；请勿把状态目录放入 OneDrive、Dropbox、iCloud 等云盘同步、共享或备份目录，以免配对令牌与凭据被同步到云端或其他账户。数据只在您的头显、您自己的电脑与局域网设备之间流动。完整中英双语隐私政策见 [PRIVACY.md](PRIVACY.md)。其中运营主体与联系邮箱为待维护者提供的占位项（发布事项 U6），托管为大陆可稳定访问的隐私 URL 后填入 PICO 商店表单。

NetSight MR operates no cloud service, accounts, advertising or analytics SDKs, and never uses the headset camera or microphone; eye and hand data stays in headset memory for interaction only. Pairing tokens live in Android EncryptedSharedPreferences (AES256-GCM), the bridge state directory is mode `0700` and credential files are mode `0600`; on Windows the directory is protected by a DACL granting full control only to the Windows account running the bridge. Do not place the state directory in a cloud-synced folder (OneDrive, Dropbox, iCloud Drive), a shared/network drive or a backup set that syncs to other accounts: sync agents run as the same user and could upload pairing tokens and credentials. Data flows only between your headset, your own computer and your LAN devices. The full bilingual privacy policy is in [PRIVACY.md](PRIVACY.md). The operator entity and contact email there are placeholders to be supplied by the maintainer (release item U6); the hosted, stably accessible privacy URL is then entered in the PICO store forms.

## 快速开始 / Quick Start

NetSight 的产品形态是「头显面板 + 您自己电脑上运行的桥接程序」。桥接是一个无界面的 Go HTTP/WebSocket 服务（`netdeck-bridge`），默认监听 `127.0.0.1:9477`（v0.3 起的安全默认；显式传 `-listen :9477` 或 `0.0.0.0:9477` 才监听所有网卡，此时启动日志会打印醒目警告）。

### 1. 构建并启动桥接 / Build and run the bridge

```bash
cd bridge
go build -trimpath -ldflags="-s -w" -o bin/netdeck-bridge ./cmd/netdeck-bridge
./bin/netdeck-bridge            # 默认 127.0.0.1:9477，启动日志打印六位配对码（日志中掩码显示）
```

只看本机电脑指标、不需要局域网设备发现时：

```bash
./bin/netdeck-bridge -listen 127.0.0.1:9477 -discovery=false -mdns=false
```

关键参数（完整表见 [docs/PROTOCOL.md](docs/PROTOCOL.md) 第 1 节，以 `./netdeck-bridge --help` 为准）：

| 参数 | 默认 | 语义 |
| :--- | :--- | :--- |
| `-listen` | `127.0.0.1:9477`（v0.3；旧版为 `:9477`） | 监听地址；未显式设置时尊重配置文件 `server.listen`，再回退环回默认 |
| `-discovery` | `true` | 启动时与后台周期扫描局域网设备；`-discovery=false` 关闭启动扫描与后台刷新（主机指标面板不需要） |
| `-mdns` | `true` | 广播 `_netsight._tcp`；仅在监听非环回地址时实际广播 |
| `-pair-code` | 随机临时码 | 显式指定六位配对码 |
| `-state-dir` | `~/.config/netsight-bridge` | 凭据/会话/锚点/快照目录（`0700`/`0600`），也可用 `NETSIGHT_STATE_DIR` |
| `-scan-interval` | `60s` | 后台发现刷新间隔，`0` 关闭周期重扫 |
| `-telemetry-interval` | `0`（桥接按内置节奏推送） | 遥测 WebSocket 推送间隔覆盖 |

### 2. 打通头显到电脑的通道 / Connect the headset to the PC

头显与电脑之间任选一条已有通道（首跑帮助页给出同样三条可复制路径）：

```bash
# 路径 A：USB adb 反向端口转发（推荐，稳定）
adb reverse tcp:9477 tcp:9477

# 路径 B：SSH 反向隧道（无线）
ssh -N -R 9477:127.0.0.1:9477 <your-computer-ssh-alias>

# 路径 C：同一局域网直连桥接的 LAN/HTTPS 地址（在面板「使用配对码」中填写）
```

环回隧道建立后，头显访问 `http://127.0.0.1:9477` 即可走环回一键自动配对（`POST /api/v1/pair/auto`，仅接受 loopback 对端与环回/空 Origin，畸形 JSON 返回 400，`host_only` 缺省为 `true` 即只授予 `host:read`）。局域网直连使用桥接启动日志中的六位码，经 `POST /api/v1/pair/claim` 认领（失败有按源 IP 分桶的限流）。

### 3. 头显面板 / Headset panel

在头显上打开 NetSight MR：主 CTA「连接此电脑」用于已有通道；或进「连接设置 → 使用配对码」填写桥接地址与六位码。配对成功后首页显示电脑三指标与最近采样。轮询节奏：成功响应后 **5 秒**发起下一次读取；临时失败后 **10 秒**重试；断线期间保留上次读数与更新时间，不清除会话。仅当收到 `401 unauthorized`（令牌失效）时才清除本地配对并回到配对页；收到 `403 insufficient_scope`（版本/权限不匹配）时保留会话并显示独立的「版本/权限不匹配」状态，提示升级伴侣桥接。解除配对时面板先 best-effort 调用 `POST /api/v1/pair/revoke` 撤销当前会话，再清除本地凭据；撤销失败不阻塞本地清除。

### 4. 构建头显应用与可选 Web 端 / Build the clients

```bash
# Android（需要 JDK 21 与 Android SDK 35；离线环境加 --offline --max-workers=2）
cd android
./gradlew :app:testDebugUnitTest :app:lintDebug :app:assembleDebug
./gradlew :app:assembleRelease                      # 默认产出 app-release-unsigned.apk（Vibe Lab 云端统一签名）
./gradlew :app:assembleRelease -Pvibelab.localDebugSigning=true
#   本地头显侧载：开关后产出 app/build/outputs/apk/release/app-release.apk（Android debug 证书）
adb install -r app/build/outputs/apk/release/app-release.apk
adb shell am start -n dev.netsight.mr/.platform.LaunchActivity

# 可选 Web 面板（React 19 + Vite）
cd web && npm ci && npm test && npx tsc --noEmit && npm run dev
```

正式发布签名（自有 keystore、v2/v3、R8）由维护者按商店提交字段包（T30 备料）与发布事项 U5 完成；keystore 与 `keystore.properties` 已被 `.gitignore` 忽略，仓内不包含任何密钥或密码。

## 构建与测试 / Build & Test

仓库根的 `Makefile` 封装了统一入口：

```bash
make test          # Go vet + -race 全量测试；Web vitest + tsc；Android testDebugUnitTest + lintDebug
make build         # 桥接四平台中的本机构建、Web dist、Android debug/release APK
make audit         # .github/scripts/zero_leak_audit.py 密钥/IP/序列号/违禁二进制扫描
make lint-spatial  # 可选：pico-space-pro-kit 的 spatial-lint（web/ 与 android/）
```

本轮迭代的测试基线（2026-12-04 集成分支 `claude/ns-xr-iterate` 合并 A–E 后本机复跑）：Go `go vet ./...` 干净、`go test -race -count=1 ./...` 全部包通过（11 个含测试包全 ok）；Web Vitest 4 个测试文件 62/62 通过（旧 HUD 的 App/engine 测试随 T07 路线 B 删除）、`tsc --noEmit` 0 错、`vite build` 成功，测试计数对账含 `insufficient_scope` 403 用例；Android `:app:testDebugUnitTest` 13 个测试类 73/73 通过（0 失败 0 错误）、`:app:lintDebug` 无 error（33 条既有 warning），计数对账含 HostMonitor/ComputerPanel 套件标记，Debug 与 unsigned Release APK 均构建成功；Python 门禁全绿：`zero_leak_audit.py` 248 文件、`ip_word_audit.py` 产品树 0 命中（契约证据目录走 allowlist）、`entry_guard.py`、`i18n_check.py`（Android 70/70、Web 68/68、76 条映射）及其 9 个单测、`asset_audit.py`（4 素材 READY / 3 个 T33 详情图 PENDING）及其 11 个单测，`.github/scripts` 全部 20 个 unittest 通过，`make audit` 退出 0；无头夹具截图 15 张 0 pageerror（`docs/iterate/shots/`）。`vibelab_check.py` 对 `android/` 工程根的结构/契约/APK 16KB 检查通过；T28 后宽海报与方海报素材项转 PASS（PASS 20 / WARN 0 / FAIL 3，剩余 3 项为 T33 真机详情图）。

## 文档与技能 / Documentation

- [docs/PROTOCOL.md](docs/PROTOCOL.md) — 桥接 CLI 参数、鉴权与 scope、配对/撤销/ticket、REST、WebSocket、协议适配器规范（v0.3 契约含 `/api/v1/pair/revoke`、`insufficient_scope` 错误体、一次性 `?ticket=`、安全头与 health 字段收敛）。
- [PRIVACY.md](PRIVACY.md) — 中英双语隐私政策（占位主体/邮箱待 U6 替换）。
- [docs/CONTEST_SUBMISSION_KIT.md](docs/CONTEST_SUBMISSION_KIT.md) — Vibe Lab / Space Program 参赛与商店材料清单（含 T09 媒体处置状态）。
- [docs/MEDIA_PRIVACY_HANDOFF.md](docs/MEDIA_PRIVACY_HANDOFF.md) — 媒体 OCR 审计证据与 U2/T27/T28 交接。
- [docs/APP_ICON.md](docs/APP_ICON.md) — PICO R1001 分层图标说明。
- [skills/netsight/SKILL.md](skills/netsight/SKILL.md) — 给 AI Agent 的一键部署/排障技能。
- [android/vibelab.yaml](android/vibelab.yaml) — Vibe Lab 清单（用 `python3 -I <vibelab-starter>/tools/vibelab_check.py android` 自检）。

## 安全模型要点 / Security at a glance

- 业务 API 除 health/pair 外均需 Bearer；v0.3 起业务 JSON API 不再接受 `?token=` 长期令牌，WS/MJPEG 仅接受 Bearer 或短期一次性 `?ticket=`。
- 响应带 `X-Content-Type-Options: nosniff` 与 `Referrer-Policy: no-referrer`；公开 health 不返回主机名/bridge_id；CORS 为配置白名单而非 `*`；默认仅环回监听，mDNS 仅在非环回时广播，启动日志配对码掩码。
- Android `network_security_config.xml` 全局禁明文，仅放行环回主机名；配对令牌走 EncryptedSharedPreferences；`allowBackup="false"`。
- 仓内 CI 含 Go `-race` 与四平台交叉编译、Web 测试/构建、Android 测试/lint/双 APK/16KB 对齐/ABI/图标闸门、Zero-Leak 与第三方词表/媒体视觉审计。

## 历史版本 / Legacy

v0.2.0 曾包含一套不可从启动入口到达的全功能深色战术 HUD 与旧 Web 壳（多窗口、AGSL 主题、向导等），并承载了第三方派生风格命名与旧宣传媒体。当前迭代按路线 B 诚实收敛为「只读配对电脑小窗 + LAN 雷达/桥接能力」为产品主体：旧栈在迭代分支中删除或归档（T07，提交可回退、Git 历史保留），旧媒体中含真实设备名的首帧已替换为逐帧打码版本（T09），第三方派生品牌词按 `docs/IP_RENAME_MAP.md` 候选名（Cyber Optics/赛博光学、Metro Frost/都市霜白等）在本区文档中先行替换，**最终命名待用户确认（U3）**。v0.2.0 的代码、README 旧版与 Release 资产仍可在 Git 历史与 [GitHub Release v0.2.0](https://github.com/Boulea7/netsight-mr/releases/tag/v0.2.0) 中追溯；已发布 Release 媒体的替换与历史改写属用户授权事项（U2），本仓不做不可逆操作。

## License

Released under the [MIT License](LICENSE).
