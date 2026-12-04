# T12 验证记录：`android/vibelab.yaml` 清单契约修复

- 日期：2026-12-04
- 分区：E；提交：T12（分支 `claude/ns-xr-E`）
- 检查器：`/Users/ln/Developer/Personal/vibelab-starter/tools/vibelab_check.py` v1.2.3（规则 `vibelab_rules.json` schema 1.0.0，证据基准 2026-12-04，Python 3.13 标准库，`python3 -I` 运行）
- 正确工程根：**`android/`**（含 `settings.gradle.kts`、`gradlew`、`app/`）。待办第五节第 9 条记录的「PASS 2 / WARN 4 / FAIL 5」是把仓库根（NetSight 单仓根，无 Gradle 结构）传给检查器所致；对 `android/` 重跑后结构类项全部 PASS。

## 1. 修复前基线（T12 改动前，对 `android/`）

汇总 **PASS 13 · WARN 4 · FAIL 4**，4 个 FAIL 全部在 `vibelab.yaml` 清单：

1. `app.tags` 含非官方预设键 `vibelab_server_vibe_app_tag_utilities`（复数；官方键为 `..._tag_utility` / `..._tag_productivity` 等 11 个）。
2. `app.tags` 去重后 2 个键；CLI 0.1.16 契约要求恰好 1 个预设键。
3. `app.landscape` 缺失（Vibe Lab 必填 2560×1440 宽海报）。
4. `app.detail_images` 缺失（必填 1–7 张 2560×1440 详情图）。

WARN：release 无条件挂载 debug 签名（T11 已修为开关）；`ai_tool: Antigravity` 11 字符超网页表单 ≤10；`app.description` 首行无参赛前缀；`build.apk_path` 产物不存在（构建前）。
PASS 项含：仓库结构（恰好 1 个 application 模块 `app`）、Wrapper 8.13、AGP 8.13.2、SDK 35/35/min32、Java 目标 11、ABI 仅 arm64-v8a、`useLegacyPackaging=false`、包名 `dev.netsight.mr`、图标 `mipmap-xxxhdpi/ic_spatial_launcher.png` 1024² 627 KiB、方海报 `assets/banner-square-1024x1024.png` 规格、占位符扫描、AI 字段非空。

## 2. T12 改动

- `tags` 改为恰好 1 个合法预设键 `vibelab_server_vibe_app_tag_productivity`（工具/效率看板最贴切；与 focusspace-xr 等同队仓一致）。
- `app.description` 首行加 `【PICO Space Program 参赛作品】` 前缀，正文更新为当前 ComputerPanel 入口的真实能力（host:read、12 次采样、一位小数、网络诊断、中英双语、隐私边界），667 字符 ≤1000，无白名单外 Markdown 语法。
- `ai_tool` 改为官方预设 `Claude Code`（本 iterate 分支的真实生产工具链，与同队五个仓 manifest 约定一致）；`ai_model` 按同队口径写 `Claude（haiku/sonnet/opus 多代理混合）`；提交前由用户在 T30/U9 按最终工具链确认。
- 补 `app.landscape: assets/store/landscape-2560x1440.jpg` 与 `app.detail_images` 三张计划路径（home/history/settings），`videos: []` 保留；路径相对 Gradle 根 `android/`，素材由 T28/T33 真机拍摄产出后入库。
- `version.name` 由 `V0.2.0` 对齐 Gradle `versionName=0.3.2`（versionCode 5，基线 adb0135 已是该值）；`version.notes` 更新为本版真实变更（549 字符）。桥 `ServiceVersion` 常量对齐归 A 区 T19/集成。
- `build.apk_path` 改为 T11 新默认契约 `app/build/outputs/apk/release/app-release-unsigned.apk`。
- `features` 保留 `hand_tracking / mixed_reality / controller_support`（均为合法枚举；真机验证归 T06/T32）；`spatial.containers` 保留 `NetSightOpticsDeck/planar` 并加注释，与 `AndroidManifest.xml` 的 `pico.spatial.windowcontainer.id` 一致；T07 路线 B 若改容器 id，D 与 E 须同步，契约见 `docs/iterate/contracts/E-T07-vibelab-container.md`。

## 3. 修复后验证（T11 构建产物存在时）

命令：

```bash
export JAVA_HOME=$HOME/.local/share/mise/installs/java/temurin-21
export ANDROID_HOME=$HOME/Library/Android/sdk
python3 -I /Users/ln/Developer/Personal/vibelab-starter/tools/vibelab_check.py \
  /Users/ln/Developer/Personal/_wt/netsight/E/android
```

结果：**PASS 18 · WARN 1 · FAIL 4**，退出码 1（仅因素材文件尚未入库）。

- 清单 Schema/枚举/长度聚合项 **PASS**；参赛前缀 PASS；占位符 PASS；AI 字段 PASS；禁用项扫描 PASS（条件签名 1 处，无 mavenLocal/keystore 字段/Node 步骤）。
- APK 自动探测到 T11 默认构建的 `app-release-unsigned.apk`（35.08 MiB）：体积 PASS、`zipalign -c -P 16` PASS、唯一 `.so`（`libandroidx.graphics.path.so`）ELF `PT_LOAD p_align` 最小 0x4000 PASS、ABI 仅 `arm64-v8a` PASS、APK 时效 PASS。
- 独立契约脚本（用检查器自带 YAML 解析器）19 项断言全部 PASS（tags 数量/枚举、文本长度、前缀、AI 预设、features 枚举、媒体字段数量、apk_path、ABI/SDK、containers 结构）。
- 剩余 **4 FAIL + 1 WARN 全部是 T28/T33 素材缺口**，不是清单契约问题：
  - FAIL `app.landscape` 文件不存在 `assets/store/landscape-2560x1440.jpg`；
  - FAIL `app.detail_images[1..3]` 三个 `assets/store/detail-*-2560x1440.jpg` 不存在；
  - WARN 未发现 1024×1024 赛事方海报（T09 已移除烤入旧品牌像素的 `android/assets/banner-square-1024x1024.png`，待 T28 重建）。
  - 这些素材按任务分工必须来自 T33 真机截图/录屏与 T28 制作，本轮（E 区第一轮、上限 6 任务）不生产；T28 完成后重跑本检查器应清零。

## 4. 复跑入口

```bash
# 静态契约（无 APK 也可）
python3 -I /Users/ln/Developer/Personal/vibelab-starter/tools/vibelab_check.py <E-worktree>/android
# 带 APK 全项（先在 android/ 下跑 T11 的默认 assembleRelease）
cd <E-worktree>/android && \
  JAVA_HOME=$HOME/.local/share/mise/installs/java/temurin-21 \
  ANDROID_HOME=$HOME/Library/Android/sdk \
  ./gradlew :app:assembleRelease --offline --max-workers=2 --no-daemon
```
