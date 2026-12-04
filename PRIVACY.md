<!--
NetSight MR 隐私政策（仓内源文件，T10）。
发布前必须替换以下占位符（对应待办 U6，由用户提供运营主体与联系邮箱）：
  <effective-date>   生效日期（建议与首次商店提交日期一致）
  <operator-entity>  运营主体全称，必须与 PICO 开发者平台组织认证主体完全一致
  <contact-email>    可稳定收信的联系邮箱
托管要求：CN 渠道填简体中文版 URL（大陆可稳定访问、主体一致），Global 渠道填 English URL；
另需准备用户协议 URL（商店表单必填）。本文件与 docs/compliance/netsight.md 草案同源，
条款以仓库当前代码事实为准；桥端安全加固（T01/T13/T14）合并后需同步修订对应表述。
-->

# NetSight MR 隐私政策

生效日期：`<effective-date>`
运营主体：`<operator-entity>`（与 PICO 开发者平台组织认证主体一致）
联系邮箱：`<contact-email>`

NetSight MR（以下简称“本应用”）是一款在 PICO 头显的混合现实环境中，帮助您查看和管理**您自己的局域网设备、摄像头视频画面与电脑运行状态**的工具软件。本应用由三部分组成：PICO 头显 Android 应用（包名 `dev.netsight.mr`）、您在自己电脑上自行运行的桌面桥接程序 netdeck-bridge（以下简称“桥接程序”），以及可选的 Web 客户端。

我们的设计原则是：**不运营云端服务、不注册账号、不内置广告或数据分析 SDK、不使用头显相机和麦克风；眼动与手部数据只在头显内存中用于交互，不离开设备。** 请您在使用前仔细阅读本政策。

## 一、我们处理的信息、目的、方式与范围

我们仅处理实现您主动使用的功能所必需的信息，具体如下：

1. **头显交互传感器数据（敏感个人信息）**：包括头部姿态、眼动/注视射线、手部关节与捏合强度、控制器扳机与按键状态。这些数据由 PICO 系统通过 PICO Spatial SDK 在您的头显本地读取，仅保存在应用内存中，用于射线指向、界面选择和“按住确认”交互；我们不序列化、不写日志、不传输这些原始数据，应用关闭或停止交互后即清除。眼动与手部追踪属于敏感个人信息，仅在 PICO 系统向您展示权限授权并取得您的单独同意后读取；您可以随时在 PICO 系统设置中撤回授权，撤回后可改用手柄操作。
2. **空间锚点记录**：您在混合现实中放置的设备面板锚点，包含世界/视口坐标、自定义标签和随机 UUID。该记录保存在头显应用私有存储（`netsight_device_anchors`，Android 私有 SharedPreferences）中，并仅将派生的坐标与标签同步到您自己运行的桥接程序（`anchors.json`），用于在固定位置还原面板。您可以在应用内删除锚点，或通过桥接程序接口删除，也可以卸载应用清除。
3. **桥接连接凭据与会话令牌**：您填写的桥接基础地址、配对后获得的会话令牌、令牌 ID 与过期时间，保存在头显的 AndroidX EncryptedSharedPreferences 中（AES256-GCM 加密、Android Keystore 主密钥），且应用设置 `allowBackup="false"` 不参与系统备份。这些信息仅用于头显与您的桥接程序之间的身份鉴权。解除配对、清除应用数据或卸载应用即删除。
4. **局域网设备清单**：设备名称、主机名、IP 地址、MAC 地址、OUI 厂商、型号、开放端口、mDNS 服务属性（如投屏设备型号）等。这些信息由您的头显局域网雷达和桥接程序在您的局域网内发现，用于设备列表与状态展示。头显侧仅在内存与界面中使用；桥接程序侧将快照写入您电脑上的 `~/.config/netsight-bridge/discovered.json`（目录权限 0700、文件权限 0600），下次扫描时更新。您可以随时删除该文件或整个状态目录。
5. **电脑主机遥测信息**：主机名、型号、操作系统、CPU/负载、内存、GPU、温度、当前前台应用名称、正在播放的媒体标题、播放状态、音量与静音状态、显示器亮度与显示器列表、运行时长。这些数据由桥接程序采集，通过**已鉴权**的连接发送到您的头显用于看板显示；桥接程序不持久化这些遥测数据，仅在配对会话期间存在于内存。
6. **您主动配置的设备凭据（仅桥接程序侧）**：当您添加 Home Assistant、Matter、米家（Mi Home）、ONVIF 摄像头、LG webOS、三星 Tizen、Chromecast、AirPlay、SSH/ADB/Wake-on-LAN 等设备或集线器时，桥接程序会保存相应的 URL、长期令牌、32 位 MiIO 令牌、摄像头用户名/密码/RTSP 地址、电视客户端密钥/令牌/MAC、SSH/ADB/WOL 主机用户名与 MAC 等，存储于 `~/.config/netsight-bridge/credentials.json`（文件权限 0600，原子写入）。桥接程序的集线器查询接口对密钥做脱敏返回。SSH 连接使用您本机的 `SSH_AUTH_SOCK` 代理与 `known_hosts`，不保存 SSH 密码。您删除对应集线器或状态目录后这些凭据即删除。
7. **视频与画面帧**：本应用**从不调用头显相机**。您看到的视频来自您局域网内的 RTSP/RTSPS/HLS/MJPEG/WHEP/ONVIF 视频源，或桥接程序采集的您电脑屏幕画面（仅视频、含光标、15fps、MJPEG 内存管道；或使用系统截图生成临时 JPEG 并立即删除）。视频帧仅在内存中解码并经鉴权连接转发到您的头显，我们不录制、不保存任何视频或图片。
8. **偏好设置与 Web 客户端数据**：语言、透明度等开关保存在头显私有 SharedPreferences（`computer_panel`）。若您使用 Web 客户端，其浏览器存储仅保存桥接地址、桥接令牌与会话键（`netsight_bridge_url`、`netsight_bridge_token`、`netsight_host_session_v1`），清除浏览器数据即可删除。
9. **配对码与日志**：6 位本地配对码用于头显与桥接程序的配对，配对失败有频率限制；配对码会打印在您电脑上桥接程序的标准输出日志中。本应用与桥接程序均不包含 HTTP 请求日志中间件，我们不收集您的使用日志、崩溃日志或性能数据（代码中不存在任何统计、崩溃上报或遥测 SDK）。
10. **头显网络诊断（您主动发起）**：应用内“头显网络诊断”功能会读取 Android 系统公开的 Wi-Fi 关联与链路信息（协商速率、频段、信道、多链路各条链路状态），并向 PICO 国区商店与 PICO 互联下载服务发起 HTTPS 可达性校验和一个 1 MiB 样本下载以测量实际下载速度。诊断结果仅显示在您的头显上并可在返回后重看；该功能不记录 Wi-Fi 名称、IP 地址或应用流量内容，不需要电脑、位置权限或登录。

## 二、权限说明

- `android.permission.INTERNET`：用于头显与您的桥接程序通信、局域网设备发现和视频流播放，以及上述网络诊断的 HTTPS 请求。该权限为安装时授予的普通权限，不弹出运行时授权窗口；无网络或桥接不可达时，相关网络功能显示错误，本地锚点与设置仍可用。
- `android.permission.ACCESS_NETWORK_STATE`：用于感知网络连接状态（视频播放库 Media3 亦会合并声明该权限），以选择播放与重试策略；不用于其他目的。
- `android.permission.ACCESS_WIFI_STATE`：用于“头显网络诊断”读取系统公开的 Wi-Fi 关联与链路速率信息；该权限为安装时授予的普通权限，不读取位置，也不扫描或连接未知网络。
- PICO 手部追踪（`com.picovr.permission.HAND_TRACKING`）与眼动追踪（`com.picovr.permission.EYE_TRACKING`）：在您使用手势/注视交互时由 PICO 系统弹出授权；授权后相关数据仅在本机内存用于交互。拒绝授权后，您可以使用 PICO 手柄完成全部操作。
- 头部追踪为 PICO 头显基础能力（应用声明 `android.hardware.vr.headtracking` 且 `required="false"`），用于空间定位与窗口布局；不支持该特性的设备也可安装本应用。
- 本应用**不申请**相机、麦克风、位置、通讯录、电话、存储、蓝牙、通知等权限；不读取您的联系人或文件；不使用广告标识符（OAID）。

## 三、数据是否离开设备、流向何处

- 头显中的数据仅发送到**您主动配对的桥接程序地址**：默认是您通过 `adb reverse tcp:9477 tcp:9477` 或 `ssh -N -R 9477:127.0.0.1:9477` 在自己电脑上建立的反向隧道入口 `127.0.0.1:9477`；也可以是您手动填写的局域网或 HTTPS 地址。通信携带会话令牌以及设备清单、锚点坐标和您确认执行的动作数据。
- 桥接程序收到数据后，仅向**您自己局域网内的设备和您显式添加的集线器**发起连接（智能家居、摄像头、电视、电脑主机等）。
- 网络诊断功能仅访问 PICO 官方商店与互联下载服务的公开端点，用于可达性与下载速度检测。
- 数据不会发送给开发者，也不存在开发者运营的云端接收端；本应用运行时代码中没有任何作者控制的网络端点。
- 唯一的跨应用数据传递是：当您使用“联动 GazeDrop”功能时，本应用通过 `gazedrop://` 隐式链接把局域网主机名/地址/端口传给同一头显上您自行安装的 GazeDrop XR 应用；该应用的数据处理适用其自身隐私政策。
- 本项目源代码托管于公开 GitHub 仓库（`Boulea7/netsight-mr`），仓库仅包含源代码、构建脚本与发布素材，不包含任何用户数据；项目自带泄漏扫描脚本，禁止提交内网 IP、序列号、令牌、私钥与媒体文件。

## 四、第三方 SDK 与数据共享

我们不会向任何第三方出售、出租或共享您的个人信息。应用依赖的第三方组件如下（均为构建期依赖或本地运行库，除 PICO 系统服务外不产生数据上报）：

| 组件 | 版本 | 许可 / 提供方 | 用途 |
|---|---|---|---|
| PICO Spatial SDK（`com.pico.spatial:bom` 及 core/foundation/ui/sense/tracking 等） | 6.3.4 | PICO/字节跳动专有许可，经 ByteDance Volcengine Maven 分发 | PICO 空间界面、追踪与 MR 能力；传感器数据由 PICO OS 中介，本应用不转发 |
| AndroidX（core-ktx、appcompat、security-crypto、media3、coroutines、serialization-json 等） | 见仓库版本目录（core-ktx 1.13.0、appcompat 1.6.1、security-crypto 1.1.0-alpha06、media3 1.5.1、coroutines 1.9.0、serialization-json 1.7.3） | Apache License 2.0 | 基础组件、加密存储、视频播放、异步与序列化 |
| OkHttp | 4.12.0 | Apache License 2.0 | HTTP/WebSocket 客户端 |
| Lucide 图标 | 随仓库版本 | ISC（含 Feather MIT 声明） | 界面图标 |
| Go 依赖 `golang.org/x/crypto`、`golang.org/x/sys` | 见 `bridge/go.mod` | BSD-3-Clause | 桥接程序 SSH 与系统调用；WebSocket、mDNS、SSDP、ONVIF、Cast、miIO 等协议为项目内手写实现 |
| React、`@webspatial/core-sdk`、`@webspatial/react-sdk` | React 19 / WebSpatial SDK 2.0.0 | MIT | 可选 Web 客户端 |

构建过程会访问 Google Maven、Maven Central、Gradle 插件门户与 PICO 的 Volcengine Maven 仓库以下载依赖；这些访问仅发生在构建时，与您的使用数据无关。本应用不集成广告、统计、崩溃上报、推送或用户画像 SDK；从 XR SDK 获取的数据不会用于营销、广告或用户画像。PICO 平台自身的账号、商店等服务适用 PICO 的隐私政策；本应用不调用 PICO 账号登录或 PICO 支付。

## 五、存储位置与保存期限

- **头显端**：加密凭据存于应用私有加密偏好；锚点与偏好存于应用私有 SharedPreferences。保存至您主动删除、解除配对、清除应用数据或卸载应用为止。
- **电脑端**：桥接程序状态目录默认为 `~/.config/netsight-bridge`（可用 `--state-dir` 或 `NETSIGHT_STATE_DIR` 更改），目录权限 0700、JSON 文件权限 0600。设备凭据、锚点、会话与设备快照分别保存在 `credentials.json`、`anchors.json`、`sessions.json`、`discovered.json` 中；会话令牌设有过期时间。您删除对应数据或整个目录即彻底删除。
- **内存数据**：眼动/手部/头部原始数据、主机遥测、视频帧、网络诊断结果仅存在于内存，会话结束或应用关闭后清除；电脑屏幕临时截图立即删除。
- **开发者侧**：我们不运营服务器、不持有您的任何个人数据，因此不存在开发者服务器上的留存期限；公开代码仓库与 GitHub Release 中不含用户数据。

## 六、您的权利（查询、更正、删除、撤回授权、注销）

- **查询与更正**：您可以在应用界面查看已保存的锚点与连接状态；桥接程序状态目录中的 JSON 文件可由您直接查看；设备名称、标签等可在应用/桥接功能中修改。
- **删除**：在应用内删除单个锚点；通过桥接程序接口删除锚点（`DELETE /api/v1/anchors/:id`）或集线器（`DELETE /api/v1/hubs/:kind`）；删除 `~/.config/netsight-bridge` 下的对应文件或整个目录；在头显系统设置中清除本应用数据或卸载应用，可删除全部头显侧数据；清除浏览器存储可删除 Web 客户端数据。
- **撤回同意**：在 PICO 系统设置中关闭本应用的手部/眼动权限；在应用内解除与桥接程序的配对（删除会话令牌）；停止运行桥接程序。撤回同意不影响撤回前基于同意已进行处理的效力。
- **账号注销**：本应用没有注册账号体系，不涉及账号注销；本地配对会话可随时删除。
- **个性化推荐**：本应用不提供个性化推荐、不进行用户画像、不投放广告，因此没有推荐关闭开关。
- **行使权利或投诉**：您可以通过 `<contact-email>` 联系运营主体，我们将在核实您的身份后依法及时处理。您也可以通过 PICO 头显内“设置 - 通用 - 问题反馈 - 投诉举报”、PICO 客服邮箱 `service@picoxr.com` 或客服电话 `400-1006-822`（09:00–21:00）反映问题，或向有关监管部门投诉。

## 七、未成年人保护

本应用是面向一般用户的工具类软件，不面向不满 14 周岁的儿童，不主动收集儿童个人信息，也不含面向儿童的内容或设计。若您是未成年人，请在监护人指导下使用；若我们发现在未取得监护人同意的情况下收集了儿童个人信息，将依法及时删除。

## 八、政策更新

当本政策涉及的处理目的、方式、范围发生变更时，我们会更新本政策并在应用内以显著方式（如弹窗或提示）告知您。政策链接保持稳定可访问；历史版本可通过 `<contact-email>` 索取。

## 九、法律依据

本政策依据《中华人民共和国个人信息保护法》《中华人民共和国数据安全法》《中华人民共和国网络安全法》《App 违法违规收集使用个人信息行为认定方法》《儿童个人信息网络保护规定》《移动互联网应用程序信息服务管理规定》等法律法规，遵循合法、正当、必要和诚信原则。

## 十、联系我们

运营主体：`<operator-entity>`
联系邮箱：`<contact-email>`

---

# NetSight MR Privacy Policy

Effective date: `<effective-date>`
Operator: `<operator-entity>` (must match the entity certified in the PICO Developer Organization)
Contact email: `<contact-email>`

NetSight MR ("the App") is a tool that runs on PICO headsets in mixed reality and lets you view and manage **your own local-area-network devices, camera video streams, and your computer's status**. The product consists of a PICO Android app (package name `dev.netsight.mr`), a desktop companion daemon called netdeck-bridge that you run on your own computer (macOS/Linux/Windows), and an optional web client.

Our design principle is simple: **we do not operate a cloud service, we do not create accounts, we include no advertising or analytics SDKs, and we never use the headset camera or microphone. Eye and hand tracking data is processed only in the headset's memory for interaction and never leaves the device.** Please read this policy carefully.

## 1. Information we process, purposes, methods, and scope

We process only the information strictly needed for the features you actively use:

1. **Headset interaction sensor data (sensitive personal data)**: head pose, eye gaze ray, hand joints and pinch strength, and controller trigger/button state. This data is read locally on the headset by PICO OS through the PICO Spatial SDK and is held only in in-memory state for ray targeting, selection, and a deliberate "hold to confirm" interaction gate. We do not serialize, log, or transmit the raw data; it is cleared when the app closes or interaction stops. Eye and hand tracking are sensitive personal data and are read only after the PICO system shows its permission prompt and you give separate consent. You can withdraw consent at any time in PICO system settings; after withdrawal you can use the controllers for every operation.
2. **Spatial anchor records**: for device panels you place in the room, we store world/viewport coordinates, your custom labels, and random UUIDs. Records are kept in the app's private SharedPreferences (`netsight_device_anchors`) on the headset; only derived coordinates and labels are synced to the bridge you run yourself (`anchors.json`) so panels can be restored at fixed positions. You can delete anchors in the app or through the bridge API, or uninstall the app.
3. **Bridge connection credentials and session tokens**: the bridge base URL you enter, the session token, token ID and expiry returned after pairing are stored in AndroidX EncryptedSharedPreferences (AES256-GCM with the Android Keystore master key), and the app sets `allowBackup="false"` so they are not included in system backups. They are used solely to authenticate the headset to your bridge. Unpairing, clearing app data, or uninstalling deletes them.
4. **LAN device inventory**: device names, hostnames, IP addresses, MAC addresses, OUI vendors, models, open ports, and mDNS TXT attributes (for example cast-device model names). These are discovered on your local network by the headset's LAN radar and the bridge and are shown in the device list. On the headset they remain in memory and the UI; the bridge writes a snapshot to `~/.config/netsight-bridge/discovered.json` (directory mode `0700`, file mode `0600`) and refreshes it on each scan. You can delete that file or the whole state directory at any time.
5. **Host telemetry**: hostname, model, operating system, CPU/load, RAM, GPU, temperature, the name of the active foreground application, the title of the currently playing media track, playback state, volume/mute, display brightness and monitor list, and uptime. The bridge collects these and sends them over an **authenticated** connection to the headset dashboard. The bridge does not persist telemetry; it exists only in memory during a paired session.
6. **Device credentials you configure (bridge side only)**: when you add hubs or devices such as Home Assistant, Matter, Mi Home, ONVIF cameras, LG webOS, Samsung Tizen, Chromecast, AirPlay, SSH/ADB/Wake-on-LAN hosts, the bridge stores URLs, long-lived tokens, 32-hex MiIO tokens, ONVIF camera usernames/passwords/RTSP URLs, TV client keys/tokens/MAC addresses, and SSH/ADB/WOL host usernames/MAC addresses in `~/.config/netsight-bridge/credentials.json` (file mode `0600`, atomic writes). Hub secrets are redacted in the hub query response by design. SSH uses your local `SSH_AUTH_SOCK` agent and `known_hosts`; no SSH passwords are stored. Deleting a hub or the state directory removes these credentials.
7. **Video and frame data**: the App **never uses the headset camera**. Video comes from RTSP/RTSPS/HLS/MJPEG/WHEP/ONVIF sources on your LAN or from the screen of your own computer captured by the bridge (video-only, including cursor, 15 fps, MJPEG in-memory pipe; or a system screenshot written to a temporary `netsight-screen-*.jpg` and deleted immediately). Frames are decoded in memory and relayed over authenticated connections; we do not record or store any video or image.
8. **Preferences and web client data**: language and transparency toggles are stored in the headset's private SharedPreferences (`computer_panel`). If you use the web client, its browser storage holds only the bridge URL, bridge token, and a session key (`netsight_bridge_url`, `netsight_bridge_token`, `netsight_host_session_v1`); clearing browser data removes them.
9. **Pairing codes and logs**: a 6-digit local pairing code pairs the headset with the bridge, with rate limiting after failed attempts; the code is printed to the bridge's standard-output log on your computer. Neither the App nor the bridge includes an HTTP request-logging middleware, and we collect no usage logs, crash logs, or performance data (there is no analytics, crash-reporting, or telemetry SDK in the code).
10. **On-headset network diagnostics (started by you)**: the in-app "Headset network diagnostics" feature reads Android's public Wi-Fi association and link information (negotiated link rate, band, channel, and per-link state for multi-link operation) and performs HTTPS reachability checks against the PICO China store and PICO Connect download service plus a 1 MiB sample download to measure real download speed. Results are shown only on your headset and can be reviewed after returning; the feature does not log Wi-Fi names, IP addresses, or application traffic content, and needs no computer, location permission, or sign-in.

## 2. Permissions

- `android.permission.INTERNET` is declared in the app manifest and is used for communication with your bridge, LAN discovery, video streaming, and the HTTPS requests of the network diagnostics. It is an install-time normal permission with no runtime prompt; if the network or bridge is unavailable, network features show an error while saved anchors and settings remain usable.
- `android.permission.ACCESS_NETWORK_STATE` lets the app and the Media3 player library observe network connectivity for playback and retry strategy.
- `android.permission.ACCESS_WIFI_STATE` is used by the network diagnostics to read the system's public Wi-Fi association and link-rate information; it is an install-time normal permission, does not access location, and does not scan for or join unknown networks.
- PICO hand tracking (`com.picovr.permission.HAND_TRACKING`) and eye tracking (`com.picovr.permission.EYE_TRACKING`) are PICO runtime permissions requested through the PICO system when you use gesture or gaze interaction. Granted data is used only on-device in memory. If you deny them, the PICO controllers provide full operation.
- Head tracking is a baseline PICO capability (the app declares `android.hardware.vr.headtracking` with `required="false"`) used for spatial placement; devices without the feature can still install the app.
- The App does **not** request camera, microphone, location, contacts, phone, storage, Bluetooth, or notification permissions; it does not access your contacts or files; and it uses no advertising identifier (OAID).

## 3. Does data leave the device, and to whom?

- Data from the headset is sent only to the bridge address you pair with: by default the loopback entry `127.0.0.1:9477` reached through the reverse tunnel you create yourself with `adb reverse tcp:9477 tcp:9477` or `ssh -N -R 9477:127.0.0.1:9477` on your computer; alternatively an LAN or HTTPS address you enter manually. Requests carry the session token plus device inventory, anchor coordinates, and action data you confirm.
- The bridge then connects only to devices on **your own LAN** and to hubs you explicitly added (smart-home platforms, cameras, TVs, and host computers).
- The network diagnostics contact only the public PICO store and Connect download endpoints for reachability and speed testing.
- No data is sent to the developer, and there is no developer-operated cloud endpoint; the runtime code contains no author-controlled network service.
- The only handoff to another app is the optional GazeDrop integration: the App launches an implicit `gazedrop://` deep link carrying the LAN host/name/port to the separately installed GazeDrop XR app on the same headset; that app's data handling is governed by its own privacy policy.
- The source code is public on GitHub (`Boulea7/netsight-mr`) and contains only source, build scripts, and release media — never user data; the project ships a leak scanner that rejects committed private IPs, PICO serials, tokens, private keys, and binary/media artifacts.

## 4. Third-party SDKs and sharing

We do not sell, rent, or share your personal information with any third party. Components used (build-time dependencies or local libraries; none perform data reporting) are:

| Component | Version | License / provider | Purpose |
|---|---|---|---|
| PICO Spatial SDK (`com.pico.spatial:bom` with core/foundation/ui/sense/tracking) | 6.3.4 | Proprietary PICO/ByteDance license, distributed via the ByteDance Volcengine Maven repository | PICO spatial UI, tracking, and MR capabilities; sensor data is mediated by PICO OS and is not forwarded by the App |
| AndroidX (core-ktx, appcompat, security-crypto, media3, coroutines, serialization-json) | See version catalog (core-ktx 1.13.0, appcompat 1.6.1, security-crypto 1.1.0-alpha06, media3 1.5.1, coroutines 1.9.0, serialization-json 1.7.3) | Apache License 2.0 | Base components, encrypted storage, video playback, concurrency, serialization |
| OkHttp | 4.12.0 | Apache License 2.0 | HTTP/WebSocket client |
| Lucide icons | As vendored | ISC (with Feather MIT notice) | Interface icons |
| Go modules `golang.org/x/crypto`, `golang.org/x/sys` | See `bridge/go.mod` | BSD-3-Clause | Bridge SSH and system calls; WebSocket, mDNS, SSDP, ONVIF, Cast, and miIO protocols are hand-written in-repo |
| React, `@webspatial/core-sdk`, `@webspatial/react-sdk` | React 19 / WebSpatial SDK 2.0.0 | MIT | Optional web client |

Builds access Google Maven, Maven Central, the Gradle Plugin Portal, and PICO's Volcengine Maven repository to resolve dependencies; this happens at build time and is unrelated to your usage data. The App integrates no advertising, analytics, crash-reporting, push, or profiling SDK. Data collected from XR SDKs is not used for marketing, advertising, or user profiling. PICO's own account and store services are governed by PICO's privacy policy; the App does not use PICO login or PICO payments.

## 5. Storage locations and retention

- **Headset**: encrypted credentials are in app-private encrypted preferences; anchors and toggles are in app-private SharedPreferences. They remain until you delete them, unpair, clear app data, or uninstall.
- **Computer**: the bridge state directory defaults to `~/.config/netsight-bridge` (overridable with `--state-dir` or `NETSIGHT_STATE_DIR`), with directory mode `0700` and JSON file mode `0600`. Credentials, anchors, sessions, and the device snapshot are stored in `credentials.json`, `anchors.json`, `sessions.json`, and `discovered.json`; session tokens carry expiry times. Deleting the relevant files or the whole directory removes the data.
- **In memory**: raw eye/hand/head data, host telemetry, video frames, and diagnostic results exist only in memory and are cleared when the session ends or the app closes; temporary screen screenshots are deleted immediately.
- **Developer side**: we operate no server and hold no personal data, so there is no developer-side retention period; the public repository and GitHub Releases contain no user data.

## 6. Your rights (access, correction, deletion, consent withdrawal, account)

- **Access and correction**: view saved anchors and connection state in the App; inspect the bridge JSON files directly; edit device names and labels through the App/bridge features.
- **Deletion**: delete individual anchors in the App; delete anchors (`DELETE /api/v1/anchors/:id`) or hubs (`DELETE /api/v1/hubs/:kind`) through the bridge API; remove files under `~/.config/netsight-bridge` or the entire directory; clear app data or uninstall the App to remove all headset-side data; clear browser storage for the web client.
- **Withdrawing consent**: disable hand/eye permissions for the App in PICO system settings; unpair from the bridge in the App (removing the session token); stop the bridge. Withdrawal does not affect processing already carried out based on consent.
- **Account cancellation**: the App has no registration or account system; local pairing sessions can be deleted at any time.
- **Personalized recommendations**: the App provides no personalized recommendations, profiling, or advertising, so no recommendation toggle is required.
- **Requests and complaints**: contact the operator at `<contact-email>`; we will verify your identity and respond as required by applicable law. You may also use PICO's in-headset feedback channel (Settings - General - Feedback - Report), email `service@picoxr.com`, or phone `400-1006-822` (09:00–21:00), or complain to the competent data-protection authority.

## 7. Children's privacy

The App is a general-purpose tool not directed at children under 14 and does not knowingly collect children's personal information or contain child-oriented content. Minors should use it under guardian guidance; if we learn that children's personal information was collected without verifiable guardian consent, we will delete it promptly.

## 8. Policy updates

If the purposes, methods, or scope of processing change, we will update this policy and notify you prominently in the App (for example via a dialog or notice). The policy URL is kept stable and accessible; previous versions are available on request at `<contact-email>`.

## 9. Governing compliance

This policy follows applicable privacy and data-protection laws and regulations, including the PRC Personal Information Protection Law, Data Security Law, Cybersecurity Law, the Method for Determining Illegal Collection and Use of Personal Information by Apps, the Provisions on the Protection of Children's Personal Information Online, and the Provisions on the Administration of Mobile Internet Application Information Services, under the principles of lawfulness, fairness, necessity, and good faith. For users outside mainland China, this policy also satisfies the minimum privacy requirements of the PICO non-mainland-China content guidelines: scope, purpose, method, storage location, and exercise of data-subject rights are stated above, consent can be withdrawn at any time at no cost, and XR SDK data is not used for marketing, advertising, or profiling.

## 10. Contact

Operator: `<operator-entity>`
Contact email: `<contact-email>`
