# NetSight 媒体隐私与 IP 像素处置交接（T09）

- 日期：2026-12-04
- 分区：E（文档 · 合规 · 素材 · 发布工程 · CI）
- 分支/worktree：`claude/ns-xr-E`（`/Users/ln/Developer/Personal/_wt/netsight/E`），基线 `adb0135`
- 对应任务：`NETSIGHT_BACKLOG.md` T09（公开媒体隐私泄露处置）；关联 T08（品牌词改名）、T26（README/技能叙事回归）、T27（CI 视觉/词表闸门）、T28（成套商店素材）、F 区 T33（真机素材拍摄与 OCR 脚本）、用户决策 U2/U3
- 边界：本轮只做仓内可逆部分。**未改写 Git 历史、未强推、未改 tag、未触碰 GitHub Release 资产、未做任何外部写操作。** 被删除的二进制仍可从 Git 历史与基线提交恢复。

## 1. 审计方法（可复跑）

1. 用 `ffmpeg` 对动画 WebP 全量抽帧（基线 `docs/media/preview.webp` 51 帧、本地打码分支版本 50 帧；另抽首帧/中帧人工目视）。
2. 用 macOS 原生 Vision 框架（`VNRecognizeTextRequest`，`zh-Hans` + `en-US`，`.accurate`，语言校正开）对全部帧与全部静态图片做 OCR；OCR 工具为临时目录中的 Swift 脚本（不在仓内），等价能力应由 F 区 `acceptance/scripts/ocr_media_audit.py` 固化并由 T27 接入 CI。
3. 对 OCR 文本按「真实人名/个人设备名形态」「第三方派生品牌词（Kiroshi/岐路司/歧路司/ctOS/2077 等，词表见看板仓 `docs/IP_RENAME_MAP.md` 第 1 节）」两类信号检索，并对关键帧人工复核。
4. 用 `sips`/`file`/`ffprobe` 核对尺寸、格式、帧数与体积。

## 2. 仓内媒体复查结果（处置前基线）

| 资产（仓内相对路径） | 规格 | OCR/PII 复查 | 旧品牌像素 | 本轮处置 |
|---|---|---|---|---|
| `docs/media/preview.webp`（基线 blob `733192` 字节，960×540，51 帧） | 动画 WebP | **首帧含未打码真实人名与个人设备名**（「<中文人名>的 MacBook Pro」「<人名>的 Mac Studio」「Mac mini」等，OCR 可稳定读出）；与待办 T09/B6 侦察结论一致 | 多帧含旧主题名（主题按钮、侧栏「义眼扫描」等） | **已替换**为本地 redact 分支 `claude/redact-preview-frame1` 提交 `472115a` 中的打码版本（blob `0ea84c9b9bec83da366bc850deffef4376fa0bc7`，840474 字节，50 帧）。替换后对 E 工作树内新文件全帧 OCR：人名/个人设备名信号 0 命中 |
| `docs/media/optics-hud.png` | 1920×1080 PNG | 设备名区域为模糊条，OCR 未读出个人名；含通用房间名与型号 `Q990H` | **命中**：底部主题按钮旧异体品牌名、侧栏「义眼扫描」等烤入像素 | **已从当前树移除**（`git rm`；历史可恢复）。该图是不可达旧 HUD 的宣传截图，T07 路线 B 下旧栈删除/归档，新素材由 T28/T33 重建 |
| `docs/media/onboarding-stage0.png` | 1920×1080 PNG | 无个人名 | **命中**：标题「岐路司四步真实联机向导」、主题按钮旧品牌名 | **已移除**，同上 |
| `android/assets/banner-wide-2560x1440.png` | 2560×1440 PNG，3.39 MiB | 无个人名（名称区为模糊条） | **命中**：顶部「歧路司光学雷达 × 多协议智能家居」标题与整幅旧 HUD | **已移除**；T28 重建为 2560×1440 JPG（表单 ≤2 MB、审核 ≤5 MB） |
| `android/assets/banner-square-1024x1024.png` | 1024×1024 PNG，约 0.99 MiB | 无个人名 | **命中**：「歧路司光学雷达 × 多协议智能家居」 | **已移除**；T28 重建 1024×1024 方海报（≤2/5 MB） |
| `docs/media/paired-computer-headset.webp` | 1400×924 WebP | 仅当前面板连接页文案（NetSight/连接设置/连接此电脑/使用配对码/取消），无 PII | 无 | 保留（当前入口真实画面） |
| `docs/media/paired-computer-opaque.webp` | 1400×924 WebP | 同上（透明/不透明两态之一） | 无 | 保留 |
| `docs/media/host-metrics-headset.webp` | 1404×347 WebP | 系统状态：处理器 43%、内存 62%、图形处理器 0% | 无 | 保留 |
| `docs/media/windows-recent-samples.webp` | 1330×388 WebP | 最近采样时间表与 CPU/内存/GPU 读数，无设备名 | 无 | 保留 |
| `docs/media/windows-samples-decimal.webp` | 348×440 WebP | 最近采样一位小数读数（README 首屏引用） | 无 | 保留 |

补充：`android/app/src/main/res/mipmap-**` 与 `drawable/icon_3d_*` 启动器/分层图标为抽象品牌资产，不在本轮 OCR 全量范围；其规格与分层缺口由 T28 按 `docs/APP_ICON.md` 与 PXRC R1001 核对。

## 3. 文档引用同步

- `README.md` 媒体槽（`MEDIA_SLOT:HERO_PREVIEW`）：`preview.webp` 的 alt 改为中性描述并注明已逐帧打码；删除指向已移除 `optics-hud.png`/`onboarding-stage0.png` 的两列旧截图表格；v0.2 Release 演示视频链接保留（外部资产本轮不动），但标注「待授权替换为干净重编码」。
- `docs/CONTEST_SUBMISSION_KIT.md` 第 4 节素材清单：两张旧 banner 与旧静态截图的 `[x]` 改为 `[ ]` 并写明移除原因与 T28 重建规格；preview 条目改为 `[~]` 并记录 blob 哈希与 OCR 结论；Release MP4 条目指向本交接第 4 节。
- README 顶部新面板叙述（1–21 行）与首屏 `windows-samples-decimal.webp` 引用不涉及泄露。README 折叠历史区（`<details>` 23–381 行）仍含大量旧品牌词与 `B3110` 设备前缀字样，属 T26 叙事回归与 T08 E 区改名范围，本轮不逐行改写（T26 提交统一处理）。

## 4. 仍需用户/后续任务完成的事项（本轮不做）

1. **U2 授权的外部处置（用户本人执行或明确授权后由集成代理执行）**：
   - 把本分支（或 redact 分支 `claude/redact-preview-frame1` 的 `472115a`）的打码 `docs/media/preview.webp` 修复推送并合入 PR #1/main；当前 E 分支提交仅在本地。
   - 用私有笔记中已备好的干净重编码视频替换 v0.2 Release 演示附件 `netsight-mr-v0.2.0-showcase.mp4`（前两帧含真实人名设备名）；替换前按 T33 脱敏清单复校编码参数与规格。
   - 决定是否改写 Git 历史、强推、重打 `v0.2.0` tag（影响已发布下载链接与 fork/缓存）；本轮按指令不做。历史与 tag 中的旧 `preview.webp`、旧 PNG、banner blob 仍存在，属已知残留。
2. **T27（E，本轮若完成则接线）**：扩展 `.github/scripts/zero_leak_audit.py` 或新增 `.github/scripts/ip_word_audit.py` 做第三方词表扫描；新增二进制视觉闸门，调用 F 区 `acceptance/scripts/ocr_media_audit.py`（约定 CLI：`ocr_media_audit.py <文件或目录>... --lexicon <词表文件> --json`，退出码 0=无 PII/品牌命中、1=命中、2=用法错误；抽帧策略对动画/视频按固定间隔 + 首帧全检）。F 脚本未合入前 CI 步骤应在脚本缺失时显式 skip 并打印提示，不得假绿。
3. **T28/T33（E 素材 + F 真机）**：生产 4–7 张 2560×1440 当前 ComputerPanel 真机详情截图、2560×1440 宽海报 JPG（≤2 MB）、1024×1024 方海报（≤2 MB）、商店视频封面；全部过 OCR + 人工双检（人名/设备名/序列号/IP/旧品牌词 0 命中）后入库 `android/assets/store/` 与 `docs/media/`，并回填 `android/vibelab.yaml` 的 `app.landscape`/`app.detail_images` 路径（T12 已先填计划路径）。
4. **T08 E 区改名**：README 折叠历史区、`docs/CONTEST_SUBMISSION_KIT.md`、`docs/PROTOCOL.md`、`skills/netsight/SKILL.md`、`android/vibelab.yaml` 中的旧品牌词按看板仓 `docs/IP_RENAME_MAP.md` 映射替换为候选原创名（Cyber Optics/赛博光学、Metro Frost/都市霜白、OptiScan/光鉴）；命名待用户确认（U3），提交说明需标注。

## 5. 本轮验证

- `python3 .github/scripts/zero_leak_audit.py` 通过（见 T09 提交记录/汇报）。
- 替换后的 `docs/media/preview.webp` 全帧 OCR 无个人设备名信号；仓内保留的 5 张新面板/读数 WebP 与 1 张首屏读数图 OCR 无 PII、无旧品牌词。
- 仓内 Markdown/YAML 中对已删除四个资产的引用已全部更新（`grep` 复核 0 个指向已删除路径的引用）。
