# NetSight MR 商店素材清单与来源台账（T28）

- 日期：2026-12-04（E 区第 2 轮）
- 分区：E（素材工程、图标契约、校验门禁）；4–7 张 2560×1440 **真机详情截图**与 ≤3 分钟演示视频由 F 区 T33 在 PICO Space Pro + Windows 验收窗口拍摄/脱敏，产出后按本清单路径入库并把对应条目 `status` 改为 `ready`、补 `sha256`。
- 门禁：`.github/scripts/asset_audit.py`（纯标准库；测试 `.github/scripts/test_asset_audit.py`），已接入 CI audit 作业与 `make asset-audit`。默认模式允许 T33 待办条目（PENDING）；发布前用 `--require-complete` 强制全部入库。
- 规格基准：`/Users/ln/Developer/Personal/vibelab-starter/tools/vibelab_rules.json`（2026-12-04 基线）与 `docs/APP_ICON.md`、`docs/MEDIA_PRIVACY_HANDOFF.md`。

## 1. 本轮入库的设计素材（E 可在无真机条件下完成的部分）

以下 4 张为**由仓内已脱敏的当前面板真实画面与 R1001 图标合成的商店营销图**，不是 T33 要求的真机详情截图；合成脚本 `scripts/make_store_assets.py` 可复跑（Pillow；CJK 字体自动查找 PingFang/Hiragino/STHeiti/Noto Sans SC，可用 `--font-cjk` 指定）。构图色板取自 `web/src/styles/computer.css`（深森林绿 `#355a45`/`#39705a`、墨色 `#202522`、鼠尾草渐变）。

| 产物（仓内路径） | 规格 | 体积 | SHA-256（前 12 / 全量见 JSON） | 来源 |
| --- | --- | --- | --- | --- |
| `android/assets/store/icon-1024.jpg` | 1024×1024 JPG | 140 KiB | `eb8b984a9800…` | 直接由 `android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png`（SHA-256 `5670c65f…89abe`，与 `docs/APP_ICON.md` 记录的 v0.1 原始扁平 artwork 一致；alpha 全不透明）转码，供网页表单仅收 JPG 的图标位 |
| `android/assets/store/landscape-2560x1440.jpg` | 2560×1440 JPG | 207 KiB | `42d2d1193ceb…` | 合成：图标 + `docs/media/paired-computer-headset.webp`（SHA `b63f0c9b…742`，当前连接页真实画面）+ `docs/media/host-metrics-headset.webp`（SHA `05dac35a…cec1`，系统状态三指标）+ 脚本渲染的中英营销文案与特性胶囊 |
| `android/assets/store/square-poster-1024x1024.jpg` | 1024×1024 JPG（Space Program 方海报，规则要求 JPG） | 86 KiB | `df41ace53794…` | 合成：同一图标 + `host-metrics-headset.webp` + 脚本渲染文案 |
| `android/assets/store/video-cover-2560x1440.jpg` | 2560×1440 JPG | 114 KiB | `02507340dd36…` | 合成：`paired-computer-headset.webp` 连接页主卡 + 标题；作为 T33 视频封面候选，最终可替换为视频首帧/拍摄封面 |

全部产物远低于硬上限（宽海报/封面/详情 ≤5 MiB、图标 ≤4 MiB）与表单线（宽海报/方海报目标 ≤2 MiB，实测均 <0.25 MiB）。

## 2. 待 F/T33 入库的真机素材（不得用渲染图或旧截图冒充）

`android/vibelab.yaml` 已按 T12 填好计划路径；以下 3 个详情槽位为最小集，T33 建议补到 4–7 张（如增加 `detail-history-*` 之外的 back/hover/network 诊断场景，文件名按 `detail-<scene>-2560x1440.jpg` 并在本 JSON 增条目）：

| 计划路径 | 画面（shotlist 见 F 区 `acceptance/shotlist.md`，T33 产出） | 状态 |
| --- | --- | --- |
| `android/assets/store/detail-home-2560x1440.jpg` | PICO 真机 Home：三指标 + GPU 缺测态 | pending-t33 |
| `android/assets/store/detail-history-2560x1440.jpg` | 真机最近采样 12 条表 | pending-t33 |
| `android/assets/store/detail-settings-2560x1440.jpg` | 真机设置/透明玻璃两态 + 地址脱敏 | pending-t33 |
| `android/assets/store/video-*.mp4` + 封面 | ≤3 分钟故事线视频（打开→恢复配对→三指标→最近采样→断线保留→重试恢复） | pending-t33；封面已有设计候选 `video-cover-2560x1440.jpg` |

入库前每张/每段必须过 F 区 `acceptance/scripts/ocr_media_audit.py`（T27 已在 CI 预留接线，脚本缺失时显式 skip 不假绿）+ 人工双检：无真实人名/个人设备名、序列号、IP 地址、第三方派生品牌词（词表见 `.github/scripts/ip_word_audit.py`）、无烤入旧品牌像素；导出流水线与脱敏清单归 T33。

## 3. 图标契约核对结果（PXRC-Package-R1001）

- 六个 1024×1024 分层 PNG（`drawable/icon_3d_layer_0/1/2.png`、`icon_3d_sdf_0/1/2.png`）与 `mipmap-xxxhdpi/ic_spatial_launcher.png`、`ic_launcher.png` 均在仓；`mipmap-anydpi-v26/ic_spatial_launcher.xml` 自适应图标（background=`icon_3d_layer_0`、foreground/monochrome=`netsight_launcher_foreground`）与 `values/drawables_3d.xml` 的 `icon_3d_list`/`icon_sdf_list`（2→1→0 前到后）引用均可解析；`AndroidManifest.xml` 的 `android:icon`/`android:roundIcon` 与 `icon.3d.list`/`icon.sdf.list` meta-data 一致。
- 用团队 starter 的 `tools/make_icon.py --check --root android` 复核：`icon_3d_layer_0.png` 内切圆 alpha==255 处处成立；layer_1 卡片盒 618×618、前标 bbox 362×362，四边留白 20.7%（≥12% PASS）。结论：**分层图标无资源缺口**，启动器/商店沿用高质量 3D 分层图标；面板内单色品牌 mark 由 B/C 区面板专属资源承担（`res/drawable/panel_*.xml` 已在仓）。
- Web 安装图标 `web/public/icons/app-192.png`、`app-512.png`、`app-maskable-512.png` 与 `app.webmanifest`/`favicon.svg` 齐备（由同一扁平 artwork 下采样，见 `docs/APP_ICON.md`）。
- 密度桶说明：工程 `minSdk=32`，自适应图标 `mipmap-anydpi-v26` 对所有目标设备生效，密度 PNG 仅为历史/商店主图用途；`mipmap-xxxhdpi/ic_spatial_launcher.png` 保留 1024² 主图（同时是 vibelab `app.icon` 与 CI R1001 闸门引用），不降级为 192px，避免破坏商店图标契约。

## 4. 本轮 OCR / 审计证据

- 对 4 张新 JPG 用 macOS Vision（`VNRecognizeTextRequest`，`zh-Hans`+`en-US`，`.accurate`，语言校正开）OCR：识别文本仅为脚本写入的中英营销文案与源截图中已在 T09 复查过的当前面板文案（NetSight/连接电脑/连接此电脑/使用配对码/取消/系统状态/处理器/内存/图形处理器/43%/62%/0% 等）；**人名、个人设备名、序列号、IP、第三方品牌词 0 命中**；`icon-1024.jpg` 为纯抽象图形，OCR 无文本。OCR 日志在本机临时目录（不入仓）。
- `python3 .github/scripts/asset_audit.py` 默认模式通过（4 ready + 3 pending）；`python3 -m unittest discover -s .github/scripts -p 'test_asset_audit.py'` 全部通过；变异测试（尺寸不符/超表单体积/SHA 不符/未声明 vibelab 路径）均正确变红。
- 团队检查器 `python3 -I /Users/ln/Developer/Personal/vibelab-starter/tools/vibelab_check.py android` 复跑：`app.landscape` 与方海报项由 FAIL/WARN 转 PASS；剩余 3 个 FAIL 仅为 T33 详情图缺失（见第 2 节）。

## 5. 机器可读清单（asset_audit.py 数据源）

```json
{
  "version": 1,
  "task": "T28",
  "generated": "2026-12-04",
  "assets": [
    {
      "id": "store-icon-jpg",
      "path": "android/assets/store/icon-1024.jpg",
      "role": "store_icon",
      "status": "ready",
      "width": 1024,
      "height": 1024,
      "format": "jpeg",
      "max_bytes": 4194304,
      "sha256": "eb8b984a9800c7361d307b1789e1f96027e999246309dd141923a79641adc31c",
      "sources": ["android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png"],
      "note": "JPG derivative of the opaque 1024 R1001 flat artwork for the web store icon form"
    },
    {
      "id": "landscape-wide",
      "path": "android/assets/store/landscape-2560x1440.jpg",
      "role": "landscape_wide",
      "status": "ready",
      "width": 2560,
      "height": 1440,
      "format": "jpeg",
      "max_bytes": 5242880,
      "form_max_bytes": 2097152,
      "sha256": "42d2d1193ceb68fc5514d8c4945bc9fde48fedb1902b0892520326f99799eefc",
      "sources": [
        "android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png",
        "docs/media/paired-computer-headset.webp",
        "docs/media/host-metrics-headset.webp"
      ],
      "note": "Designed marketing composite from OCR-clean current-panel captures; not a device detail screenshot"
    },
    {
      "id": "square-poster-contest",
      "path": "android/assets/store/square-poster-1024x1024.jpg",
      "role": "square_poster_contest",
      "status": "ready",
      "width": 1024,
      "height": 1024,
      "format": "jpeg",
      "max_bytes": 5242880,
      "form_max_bytes": 2097152,
      "sha256": "df41ace537949e8c7aeeb57e7fb7de0be5f6b4f7b4fdff54d836851c4e5fb5be",
      "sources": [
        "android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png",
        "docs/media/host-metrics-headset.webp"
      ],
      "note": "Space Program 1024x1024 JPG poster"
    },
    {
      "id": "video-cover-candidate",
      "path": "android/assets/store/video-cover-2560x1440.jpg",
      "role": "video_cover",
      "status": "ready",
      "width": 2560,
      "height": 1440,
      "format": "jpeg",
      "max_bytes": 5242880,
      "sha256": "02507340dd367d55cf5ea29b991946bfab628027f6d32c15d4f1b6a05c943f9b",
      "sources": [
        "android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png",
        "docs/media/paired-computer-headset.webp"
      ],
      "note": "Designed cover candidate; T33 may replace with a frame from the real-device video"
    },
    {
      "id": "detail-home",
      "path": "android/assets/store/detail-home-2560x1440.jpg",
      "role": "detail_image",
      "status": "pending-t33",
      "width": 2560,
      "height": 1440,
      "format": "jpeg",
      "max_bytes": 5242880,
      "note": "Real PICO capture of Home with three metrics and GPU missing state; F/T33"
    },
    {
      "id": "detail-history",
      "path": "android/assets/store/detail-history-2560x1440.jpg",
      "role": "detail_image",
      "status": "pending-t33",
      "width": 2560,
      "height": 1440,
      "format": "jpeg",
      "max_bytes": 5242880,
      "note": "Real PICO capture of the latest-12 history table; F/T33"
    },
    {
      "id": "detail-settings",
      "path": "android/assets/store/detail-settings-2560x1440.jpg",
      "role": "detail_image",
      "status": "pending-t33",
      "width": 2560,
      "height": 1440,
      "format": "jpeg",
      "max_bytes": 5242880,
      "note": "Real PICO capture of Settings with glass toggle and masked address; F/T33"
    }
  ],
  "icon_contract": {
    "spec": "PXRC-Package-R1001",
    "files": [
      {"path": "android/app/src/main/res/mipmap-xxxhdpi/ic_spatial_launcher.png", "width": 1024, "height": 1024, "max_bytes": 4194304},
      {"path": "android/app/src/main/res/mipmap-xxxhdpi/ic_launcher.png", "width": 1024, "height": 1024, "max_bytes": 4194304},
      {"path": "android/app/src/main/res/drawable/icon_3d_layer_0.png", "width": 1024, "height": 1024, "max_bytes": 5242880},
      {"path": "android/app/src/main/res/drawable/icon_3d_layer_1.png", "width": 1024, "height": 1024, "max_bytes": 5242880},
      {"path": "android/app/src/main/res/drawable/icon_3d_layer_2.png", "width": 1024, "height": 1024, "max_bytes": 5242880},
      {"path": "android/app/src/main/res/drawable/icon_3d_sdf_0.png", "width": 1024, "height": 1024, "max_bytes": 5242880},
      {"path": "android/app/src/main/res/drawable/icon_3d_sdf_1.png", "width": 1024, "height": 1024, "max_bytes": 5242880},
      {"path": "android/app/src/main/res/drawable/icon_3d_sdf_2.png", "width": 1024, "height": 1024, "max_bytes": 5242880}
    ]
  }
}
```
