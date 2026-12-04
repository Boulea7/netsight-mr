# NetSight MR — 商店提交字段包与账号资质流程清单（T30）

- 日期：2026-12-04（E 区第 2 轮）
- 分区：E（备料）；所有账号注册、认证、协议签署、控制台提交、发布均为**用户本人操作**（第四节 U4/U6/U9），Agent 只产出可直接粘贴的字段与清单，不代登录、不代提交。
- 交叉一致：本文件字段与 `android/vibelab.yaml`（T12 契约）、`PRIVACY.md`（T10 双语隐私政策，主体/邮箱为占位符）、`docs/I18N_KEYS.md`（T31 文案 key）、`docs/release-notes-v0.3.2.*`（T29）、`docs/STORE_ASSETS_MANIFEST.md`（T28 素材）保持一致；如最终命名经 U3 确认变更，需同步替换本文件、`vibelab.yaml` 与 release notes。
- 适用渠道：PICO 中国区商店（Vibe Lab / PICO Space Program 参赛通道）与 PICO 全球商店；字段以提交时控制台表单为准，本文给出可粘贴初稿与核对项。

---

## 1. 应用身份字段（与 `android/vibelab.yaml` / Gradle 一致）

| 字段 | 值 | 状态 / 备注 |
| --- | --- | --- |
| 应用名称（中文） | `NetSight MR` | 现用名；T08 原创改名候选待 U3 用户确认，确认后全仓与商店同步 |
| App name (EN) | `NetSight MR` | 同上 |
| 包名 / applicationId | `dev.netsight.mr` | 与 `android/app/build.gradle.kts` 一致，上架后不可更改 |
| 版本名 versionName | `0.3.2` | versionCode `5`；T29 构建清单以此为准 |
| 目标平台 | PICO Space Pro（PICO OS 6，Spatial Compose BOM 6.3.4） | minSdk 32（Android 12L）、target/compileSdk 35 |
| ABI | `arm64-v8a`（仅） | APK 已过 16 KB ELF 对齐校验 |
| 分类 / Category | 工具 / 效率（Productivity） | Vibe Lab 预设 tag：`vibelab_server_vibe_app_tag_productivity`（恰好 1 个官方预设键） |
| 价格 | 免费（Free） | 无内购、无订阅、无广告 |
| 版权 / Copyright | `© 2026 NetSight MR contributors`（MIT License） | 开源仓库 `https://github.com/Boulea7/netsight-mr`；如以组织主体上架，版权行改为认证主体全称（与 U6 一致） |
| 运营主体 | `<operator-entity>`（待用户提供，须与开发者认证主体一致） | U6 |
| 联系邮箱 | `<contact-email>`（待用户提供，可稳定收信） | U6；同时替换 `PRIVACY.md` 两处占位 |
| 隐私政策 URL | `<privacy-url>`（待托管，大陆可稳定访问、中英双语、主体一致） | U6；可先把 `PRIVACY.md` 托管到公开仓库 Pages 或自有站点 |
| 仓库 / 演示 | `https://github.com/Boulea7/netsight-mr`（公开，MIT） | 审核备注中的复现环境见第 5 节 |

---

## 2. 商店文案（可直接粘贴）

### 2.1 中文短描述（表单短标语，约 40 字）

```text
在 PICO 空间小窗里查看配对电脑的处理器、内存与 GPU 读数，支持最近 12 次采样与中英双语。
```

### 2.2 English short description (≈ 90 chars)

```text
See your paired computer's CPU, memory and GPU readings in a quiet PICO spatial window, with 12 recent samples and EN/中文 UI.
```

### 2.3 中文完整描述（商店详情正文，无 Markdown 依赖）

```text
【PICO Space Program 参赛作品】

NetSight MR 是一个只读的配对电脑指标小窗：在 PICO Space Pro 的共享空间中，以浅色森林绿面板显示您自己电脑的处理器、内存和可用 GPU 读数。打开应用即恢复已有配对，每 5 秒读取一次；断线时保留上次读数与更新时间，缺失的传感器明确显示「暂无读数」，绝不伪造 0 或 100。

主要功能：
• 首页系统状态：CPU、内存、GPU 三项指标，百分比保留伴侣提供的一位小数，内存以 GiB 显示；
• 最近采样：保留本次连接最近 12 次记录，最新在上方，时间统一 HH:mm:ss，含带轨道的细进度条；
• 连接方式：USB adb 反向转发、SSH 反向隧道或同一局域网直连；主 CTA 自动探测通道，首跑提供三条可复制路径与三步说明；
• 配对安全：配对令牌存于 Android EncryptedSharedPreferences（AES256-GCM）；新伴侣仅授予 host:read 只读权限；解除配对会先通知桥接撤销会话；401 与 403 权限不匹配分别处理，不会误清配对；
• 头显网络诊断：沿 Android 默认网络检查 PICO 国区商店与 PICO 互联下载服务，报告系统 VPN/网络、Wi-Fi 关联与多链路信息、1 MiB 下载速度；不需要电脑、位置或登录；
• 中英双语界面，支持减少透明度/高对比/强制颜色等无障碍设置，按钮命中尺寸不小于 56dp，支持手柄与系统返回逐级导航。

隐私与数据：NetSight MR 不运营云端服务、不注册账号、不含广告或数据分析 SDK，不使用头显相机与麦克风；数据只在您的头显、您自己的电脑与局域网之间流动。完整中英双语隐私政策见仓库 PRIVACY.md 与商店隐私 URL。

使用方法：在电脑上运行开源的 NetSight 伴侣桥接程序 netdeck-bridge（默认仅监听 127.0.0.1:9477），通过 USB/SSH/LAN 任一通道与头显连接，在应用中选择「连接此电脑」或「使用配对码」输入伴侣地址与六位码即可。Windows、macOS、Linux 均提供构建说明与跨平台二进制。
```

### 2.4 English full description (store body)

```text
[PICO Space Program entry]

NetSight MR is a read-only paired-computer monitor for PICO Space Pro: a calm, light sage/forest-green spatial panel shows your own computer's CPU, memory and available GPU readings. The app restores an existing pairing on launch and refreshes every five seconds. During a disconnection it keeps the last readings and their timestamp; sensors that report no data show "No data" instead of fabricated 0 or 100 values.

Highlights:
- System status: CPU, memory and GPU with one-decimal percentages as reported by the companion, memory in GiB;
- Recent samples: the latest 12 records from the current connection, newest first, HH:mm:ss timestamps and thin tracked progress bars;
- Connection paths: USB adb reverse, an SSH reverse tunnel, or direct LAN; the primary action probes the channel and the first-run help gives three copyable paths and a three-step guide;
- Pairing security: tokens live in Android EncryptedSharedPreferences (AES256-GCM); new companions grant the panel only host:read; unpairing asks the bridge to revoke the session; 401 and 403 scope mismatch are handled separately without wiping a valid pairing;
- Headset network diagnostic: checks the PICO store and PICO Connect download endpoints over Android's default network, reports system VPN/network, Wi-Fi association and multi-link details, and a 1 MiB download sample; no computer, location permission or login required;
- Bilingual Chinese/English UI, reduced-transparency / high-contrast / forced-colors support, >=56 dp touch targets, and stepwise controller/system back navigation.

Privacy: NetSight MR operates no cloud service, accounts, advertising or analytics SDKs, and never uses the headset camera or microphone. Data flows only between your headset, your own computer and your LAN. The full bilingual privacy policy is in PRIVACY.md in the public repository and at the store privacy URL.

Getting started: run the open-source NetSight companion bridge (netdeck-bridge) on your computer (loopback 127.0.0.1:9477 by default), connect the headset over USB, SSH or LAN, then choose "Connect this computer" or "Use a pairing code" with the companion address and the six-digit code. Build instructions and cross-platform binaries are provided for Windows, macOS and Linux.
```

### 2.5 关键词 / Keywords

- 中文关键词（按表单上限裁剪，建议顺序）：`电脑监控`、`系统指标`、`CPU`、`内存`、`GPU`、`局域网`、`PICO`、`空间小窗`、`远程配对`、`性能监视`
- English keywords (store field, comma-separated): `pc monitor,cpu,memory,gpu,system metrics,lan,companion,spatial panel,pico,performance`
- Vibe Lab 自定义标签（网页表单每个 ≤10 字符、最多 10 个；与官方预设 tag 不冲突）：`电脑监控`、`系统状态`、`CPU监控`、`PICO`、`局域网`、`只读工具`、`双语`、`开源`
- 注意：关键词与描述中不得使用第三方派生品牌词或他人商标；T08 候选原创名（待 U3）确认前不写入商店字段。

---

## 3. IARC 分级与内容问卷答复底稿

NetSight MR 无 violence、sexual content、drugs、gambling、user-generated content、social/chat、ads、in-app purchase；网络通信仅指向用户自行运行的伴侣桥接与 PICO 官方商店/下载端点；不收集个人数据。建议按问卷如实选择后获得 **IARC Everyone / 全年龄（对应中国区适龄提示以平台问卷结果为准）**。

| IARC 问卷问题方向 | 建议答复 | 依据 |
| --- | --- | --- |
| 是否包含暴力/血腥/恐怖内容 | 否 | 面板为数据界面，无游戏内容 |
| 是否包含色情/裸露/暗示 | 否 | 无 |
| 是否包含毒品/烟酒 | 否 | 无 |
| 是否包含赌博或真实货币博弈 | 否 | 无内购、无付费 |
| 是否允许用户生成内容或用户间通信 | 否 | 无账号、无聊天、无 UGC；配对仅在用户自有设备间 |
| 是否包含广告 | 否 | 无广告 SDK |
| 是否共享位置/个人信息 | 否 | 不申请位置权限；网络诊断不记录网络名称/地址/流量内容（见 PRIVACY.md） |
| 是否有不受控的互联网访问 | 部分/是（按问卷措辞） | 应用可连接用户填写的伴侣地址与 PICO 官方端点；所有目标由用户/系统指定，无内置浏览器 |
| 数据收集声明 | 不收集个人数据 | 配对令牌仅存设备加密存储；桥接状态目录在用户电脑本地 |

提交时以 IARC 问卷实际选项为准逐项核对；分级证书由平台生成。

---

## 4. 审核备注（Review Notes，可粘贴）

```text
NetSight MR is a read-only companion panel. There is no account and no demo backend.
To reproduce the review environment:

1. On a Windows/macOS/Linux PC with Go 1.26+ (or use the T29 release binary
   netdeck-bridge-*), run in the bridge/ directory:
     go run ./cmd/netdeck-bridge -listen 127.0.0.1:9477 -discovery=false -mdns=false
   The console prints the current six-digit pairing code (the code is shown in
   the bridge log on the companion PC).
2. Connect the PICO headset to the same PC by one of:
   - USB: adb reverse tcp:9477 tcp:9477 (recommended);
   - SSH reverse tunnel: ssh -N -R 9477:127.0.0.1:9477 <pc-alias>;
   - same LAN: run the bridge with an explicit LAN listen address and enter
     the PC address in the app's "Use a pairing code" screen.
3. In the app choose "Connect this computer" (USB/loopback channel) or
   "Use a pairing code", enter the address and the six-digit code. The Home
   panel shows CPU/memory and GPU when the companion reports them; the latest
   12 samples are under "Recent samples".
4. The "Headset network diagnostic" entry on the pairing/Home screen runs
   without the companion and checks the PICO store and PICO Connect download
   endpoints.

Test coverage: Go bridge `go test -race ./...` all packages pass; Web Vitest
32+ tests and tsc pass; Android `:app:testDebugUnitTest` and lint pass;
vibelab_check structural contract PASS. Real-headset evidence is tracked in
acceptance/ (T06/T32/T33) and will be linked in the PR verification section.
Privacy policy: <privacy-url> (bilingual; operator <operator-entity>,
contact <contact-email>).
```

中文审核备注要点同上文：无账号、无 Demo 后端；按 4 步复现；配对码在电脑伴侣控制台查看；如审核机无 Go 环境，使用 T29 产出的四平台桥接二进制与 `netsight-mr-0.3.2-debug.apk`（侧载）或 Vibe Lab 云签名 release 包。

---

## 5. 可复现演示环境（审核与验收共用）

| 组件 | 版本/命令 | 说明 |
| --- | --- | --- |
| 桥接（macOS arm64） | `release/netdeck-bridge-darwin-arm64`（T29 产物）或 `cd bridge && go build -o /tmp/ndb ./cmd/netdeck-bridge` | 默认环回 `127.0.0.1:9477` |
| 桥接（Windows） | `netdeck-bridge-0.3.2-windows-amd64.exe` | Windows 真实读数回归并入 T06 |
| Android 包 | `netsight-mr-0.3.2-debug.apk`（本机侧载）；`netsight-mr-0.3.2-release-unsigned.apk`（Vibe Lab 云签名/自有 keystore 后上架） | T11 签名开关：`-Pvibelab.localDebugSigning=true` 仅用于本机 debug 签名包 |
| Web 面板（可选桌面复核） | `cd web && npm ci && npm run dev`（或 `npm run build` 后预览 `dist/`） | 与 Android 同构文案与状态机 |
| 通道 | `adb reverse tcp:9477 tcp:9477` / SSH 反向 / LAN | 三条路径与首跑帮助文案一致（T05） |
| 配对码 | 桥接启动日志六位码；失败限流后按提示换新码 | T17 分源限流/轮换在 A 分支，集成后生效 |

---

## 6. 账号、资质与外部办理清单（全部「本人执行」）

> 状态图例：`[ ]` 待办（需用户操作或提供输入）；`[~]` Agent 已备料待用户确认；`[x]` 仓内已完成。

### 6.1 参赛与合规前置（U4，截止 2026-12-19 09:00 Space Program 提交）

- [ ] **雇主利益冲突（COI）/外部参赛合规核查**：用户按本人雇主制度完成申报或确认无需申报；Agent 不代判断。
- [ ] 确认参赛赛道（CN Space Program / Global Devpost 赛道）与报名账号；报名与提交为外部写操作，需用户逐项授权（U4）。
- [~] 参赛标题前缀已在 `android/vibelab.yaml` description 首行使用 `【PICO Space Program 参赛作品】`；官方表单若要求不同前缀措辞，提交前按表单原文调整。

### 6.2 PICO 开发者账号与认证（U6/U9）

- [ ] 注册 PICO 开发者平台账号（CN 与 Global 可分别注册；入口以 PICO 官方当前页面为准，如 `https://developer.picoxr.com/`），准备常用邮箱与手机号。
- [ ] 选择账号类型：个人开发者（身份证 + 实名）或组织开发者（营业执照、法人信息、对公账户/认证费用按平台规则）。**上架主体必须与 `PRIVACY.md` 的 `<operator-entity>`、商店版权行、隐私 URL 备案主体一致**；若用组织主体，先确定主体再回填占位。
- [ ] 完成实名认证 / 组织认证，等待审核（预留数个工作日）。
- [ ] 签署 PICO 开发者协议 / 分发协议（CN 与 Global 条款可能不同，分别确认）。
- [ ] 开通 Vibe Lab / 云签名（如选用）或准备自有 release keystore（U5：强密码、离线备份；Agent 只改 Gradle 开关，不生成/不接触真实 keystore）。

### 6.3 资质与合规材料（U6，按平台书面口径决定办理项）

- [ ] 向 PICO 平台书面确认：工具类应用在 CN 商店是否需要**软件著作权登记证书**、**App 备案**（工信部 App 备案）或其他资质；按答复决定办理。
- [ ] 如需软著：准备源代码说明（可由仓库 README/PROTOCOL 与构建说明整理）、操作说明书、主体证明；办理周期通常较长，应立即启动。
- [ ] 如需 App 备案：通过主体所在云服务商/分发渠道提交备案，包名 `dev.netsight.mr`、版本 `0.3.2`、签名证书指纹与上架包一致。
- [ ] 提供运营主体全称与联系邮箱，替换 `PRIVACY.md` 中 `<operator-entity>` / `<contact-email>`（中英各两处）。
- [ ] 托管隐私政策 URL：要求大陆可稳定访问、HTTPS、中英双语、主体一致；可将 `PRIVACY.md` 发布到公开仓库 GitHub Pages 或自有站点；把最终 URL 填入商店表单与 `vibelab.yaml` 注释/提交记录。
- [ ] 确认数据合规口径：本应用不收集个人数据、仅局域网/USB 通信；如平台问卷要求数据安全自评估，按 `PRIVACY.md` 第 3–6 节数据流填写。

### 6.4 商店建应用与提交（U9，控制台本人操作）

- [ ] 在开发者控制台创建应用：名称 `NetSight MR`（或 U3 确认后的原创名）、包名 `dev.netsight.mr`、分类工具/效率、免费。
- [ ] 填写第 2 节文案与关键词；上传 T28 素材：1024×1024 图标（已有 R1001 三层图标）、2560×1440 宽海报 JPG（≤2 MB 表单线）、4–7 张 2560×1440 真机详情图（T33 拍摄、T28 入库，当前待 F 区）、1024×1024 方海报、≤3 分钟演示视频与 2560×1440 封面。
- [ ] 上传 APK/AAB：Vibe Lab 云签名产物或自有 keystore 签名的 `app-release.apk`（T11 契约；默认 `assembleRelease` 为 unsigned）。
- [ ] 完成 IARC 问卷（第 3 节底稿）与分级证书确认。
- [ ] 粘贴第 4 节审核备注与隐私 URL；填写测试渠道/邀请（如需）。
- [ ] 提交审核；记录审核单号与反馈；被拒项按分区回流修复（A–E），真机问题归 F/T06。
- [ ] 发布窗口与灰度策略由用户决定；Release 草稿与资产替换清单见 `docs/release-v0.3.2-checklist.md`（T29），GitHub 发布/Release 附件替换/标题改名均需 U2/U3 授权。

---

## 7. 提交前 Agent 侧自检命令（备料验收）

```bash
# 清单契约
python3 -I /Users/ln/Developer/Personal/vibelab-starter/tools/vibelab_check.py <E-worktree>/android
# 仓内门禁
python3 .github/scripts/zero_leak_audit.py
python3 .github/scripts/ip_word_audit.py
python3 .github/scripts/entry_guard.py
python3 .github/scripts/i18n_check.py
# 构建与测试
cd bridge && go vet ./... && go test -race -count=1 ./...
cd web && npm test && npx tsc --noEmit && npm run build
cd android && ./gradlew :app:testDebugUnitTest :app:lintDebug :app:assembleDebug :app:assembleRelease --offline --max-workers=2 --no-daemon
python3 .github/scripts/asset_audit.py   # T28 素材规格门禁
```

> 注：`ip_word_audit` 与 `entry_guard` 在 E 分区分支上会报告 D 区 T07/T08 尚未合入的旧栈/旧词；集成分支合并 A–D 后应清零。`i18n_check` 在合并 B/C 新 key 后需按 `docs/iterate/contracts/E-T31-i18n-key-table.md` 扩展映射。
