# NetSight MR v0.3.2 发布备料清单与 Release 草稿（T29）

- 日期：2026-12-04（E 区第 2 轮）
- 状态：**备料完成，未执行任何外部写操作**（未推送、未建 Release、未传资产、未改 tag）。所有发布动作需用户授权（U2/U3/U5/U9）。
- 产物性质：本清单校验和对应 **E 分区分支 `claude/ns-xr-E`（基线 `adb0135` + E 提交 T09–T31）的流水线验证构建**，用于证明构建/测试/打包链路可用。正式 v0.3.2 Release 必须在 A–F 集成树（合并 A/B/C/D 已提交任务、补齐 A 的 T18/T19、并入 F 的 T06/T32/T33 证据与素材）上**全新重建并重算校验和**（见第 6 节）。
- 版本命名说明：待办 T29 写作「v0.3.0」是侦察期规划标签（当时 Android 为 versionCode 2/0.2.0）；PR 头基线已含 0.3.1（Wi-Fi 7 链路）与 0.3.2（Wi-Fi 关联/默认网络诊断）增量，`android/app/build.gradle.kts` 为 `versionCode=5, versionName="0.3.2"`，T11/T12 已对齐 `android/vibelab.yaml`。故本批备料与 release notes 采用 **v0.3.2**（`docs/release-notes-v0.3.2.zh.md` / `.en.md`）；若 U3 命名/版本决策要求改用其他版本号，重建时统一改 `build.gradle.kts`、`vibelab.yaml`、`web/package.json`（本轮已对齐 0.3.2）与 `Makefile VERSION`（本轮默认已改 `v0.3.2`）。

## 1. 构建环境（本机复跑）

```bash
export JAVA_HOME=$HOME/.local/share/mise/installs/java/temurin-21
export ANDROID_HOME=$HOME/Library/Android/sdk
export TMPDIR=/tmp/nse-tmp          # 短临时目录，避免 Go 测试长路径
# Go 1.27.4（bridge/go.mod 声明 go 1.26）；Node via mise；Pillow 13 仅 T28 素材生成用
```

## 2. 全量测试与构建结果（2026-12-04，E 工作树）

| 门禁 | 命令 | 结果 |
| --- | --- | --- |
| Go vet + race | `cd bridge && go vet ./... && go test -race -count=1 ./...` | 退出 0；10 个含测试包全 `ok`（actions/adapters/config/discovery/mdns/pairing/server/store/stream/telemetry），`wsclient` 无测试文件 |
| Web 单测 | `cd web && npm test -- --run`（node_modules 为指向主检出的符号链接） | 6 个测试文件 **32/32 通过**（含 ComputerPanel 12、App 5、client 4、events 3、fsm 4、ram 4） |
| Web 类型 | `npm run typecheck`（tsc --noEmit） | 退出 0，0 错 |
| Web 构建 | `npm run build`（vite 6.4.6） | 成功，125 模块；`dist/assets/index-*.js 252.34 kB`（gzip 80.41 kB）、`spatial-*.js 145.30 kB`、CSS 7.71 kB |
| Android 测试/lint/双 APK | `cd android && ./gradlew :app:testDebugUnitTest :app:lintDebug :app:assembleDebug :app:assembleRelease --offline --max-workers=2 --no-daemon` | BUILD SUCCESSFUL；**34 个 JVM 测试 / 8 类 / 0 失败 0 错误**（GazeOpticsFsm 3、HoldToBreachAndSpatial 6、RamBudgetEngine 2、HeadsetNetworkCheck 7、HostMonitor 8、HostSample 3、NetDeckProtocolAndMjpeg 3、WifiMloReadings 2）；lintDebug 报告生成 |
| Android 干净 release | `./gradlew :app:clean :app:assembleRelease --offline --max-workers=2 --no-daemon` | BUILD SUCCESSFUL；产出 `app-release-unsigned.apk`（默认无签名，符合 T11 契约） |
| 对齐/签名 | `zipalign -c -P 16 4`（build-tools 37.0.0）对 debug 与 unsigned release 均通过；`apksigner verify` | debug APK：v2 签名 true（Android debug 证书，可侧载）；release-unsigned：`apksigner verify` 退出 1（未签名，预期） |
| 仓内审计 | `zero_leak_audit.py`（214 文件）、`i18n_check.py`+9 单测、`asset_audit.py`+11 单测 | 全绿 |
| 清单检查 | `python3 -I /Users/ln/Developer/Personal/vibelab-starter/tools/vibelab_check.py android` | **PASS 20 · WARN 0 · FAIL 3**；3 FAIL 均为 T33 真机详情图缺失 |

已知跨分区红项（集成分支合并 A–D 后应清零，非 E 分支缺陷）：`ip_word_audit.py` 在 E 树报 121 处旧品牌词（D 的 T08 改名在 D 分支）；`entry_guard.py` 报 39 项旧栈路径（D 的 T07 删除在 D 分支）；`i18n_check.py` 映射需按 `docs/iterate/contracts/E-T31-i18n-key-table.md` 并入 B/C 新增 49 key；A 的 T18/T19 未提交。

## 3. 产物与 SHA-256 清单（E 分支验证构建，本地 `release/`，已 gitignore）

`release/SHA256SUMS.txt` 由 `cd release && shasum -a 256 * > SHA256SUMS.txt` 生成，`shasum -a 256 -c` 全部 OK。下表为完整值（字节数为磁盘大小）：

| 文件 | 字节 | SHA-256 |
| --- | ---: | --- |
| `netdeck-bridge-darwin-arm64` | 8,821,970 | `823cb421de882d748566b9a8c9066dbb05ea6742eb2271a1dd7687310da5597f` |
| `netdeck-bridge-linux-amd64` | 9,232,544 | `1f3ef1ed369320adf0b690a29aaaa05b0ea632a456d5f73678d345cb04652069` |
| `netdeck-bridge-linux-arm64` | 8,519,840 | `8ff2fcf37d9c01e5ca76185794f948f833573c22bec9ed01e295d9249790805c` |
| `netdeck-bridge-v0.3.2-darwin-arm64.tar.gz` | 3,621,210 | `d97a5c54736f26fc98b2a19237f4e3fd46daaaa8417dbb63cff8e12286f4643c` |
| `netdeck-bridge-v0.3.2-linux-amd64.tar.gz` | 3,850,144 | `9bd6230a44323b248edfb82a7a6300c022afec229abf2f152fed7b792135e549` |
| `netdeck-bridge-v0.3.2-linux-arm64.tar.gz` | 3,461,975 | `f25fa57c30316d0d012f9cf7896127b076b1ff73ed21cd0231efe89de35e9959` |
| `netdeck-bridge-v0.3.2-windows-amd64.exe` | 9,558,528 | `794e959857fa7950d9224dfca185cf613c86196d9b64b1fd228c3849c8029111` |
| `netsight-mr-v0.3.2-debug.apk` | 45,771,164 | `3a4dd18834758a061c68a54f8a2e389433ccebfa6f65b0fd0d9243a3f6ca1ca2` |
| `netsight-mr-v0.3.2-release-unsigned.apk` | 36,784,494 | `815eaa087be266ed396dbd8020992c2b1a4a63b7943371e413b397e18663d256` |

构建参数与 `Makefile release-artifacts`（VERSION 已默认 `v0.3.2`）一致：桥 `CGO_ENABLED=0 -trimpath -ldflags="-s -w"`，Windows 加 `-buildvcs=false`；APK 经 Gradle 8.13/AGP 8.13/JDK21 离线构建。平台类型已用 `file` 核对（Mach-O arm64 / ELF x86-64 与 arm64 static stripped / PE32+ x86-64）；darwin 二进制 `--version` 输出 `netdeck-bridge 0.2.0`（E 基线常量，T19 集成对齐后应为 0.3.2）。

复算方式：

```bash
cd <worktree>/release && shasum -a 256 -c SHA256SUMS.txt
# 或在集成树重新构建后生成新清单：
make release-artifacts VERSION=v0.3.2 OUT_DIR=<out>   # 注意 Makefile 内 Gradle 调用需按本机规则加 --offline --max-workers=2
```

## 4. GitHub Release 草稿（待授权后由用户/集成代理执行）

以下命令**本轮不执行**（`gh release create` 是外部写操作，需 U2/U3/U9 明确授权；仓库 `https://github.com/Boulea7/netsight-mr` 为公开仓）。建议先在集成树完成第 6 节重建，再用 `--draft` 创建草稿：

```bash
# 1) 推送集成分支/标签需单独授权（本轮所有提交仅在本地 worktree）
git -C <integrate-worktree> push origin claude/ns-xr-iterate   # 需授权

# 2) 创建 v0.3.2 草稿 Release（标题命名待 U3：NetSight MR v0.3.2 或确认后的原创名）
gh release create v0.3.2 --repo Boulea7/netsight-mr --draft \
  --title "NetSight MR v0.3.2 — paired-computer metrics panel" \
  --notes-file docs/release-notes-v0.3.2.en.md \
  release/netsight-mr-v0.3.2-release-signed.apk \
  release/netsight-mr-v0.3.2-debug.apk \
  release/netdeck-bridge-v0.3.2-windows-amd64.exe \
  release/netdeck-bridge-v0.3.2-linux-amd64.tar.gz \
  release/netdeck-bridge-v0.3.2-linux-arm64.tar.gz \
  release/netdeck-bridge-v0.3.2-darwin-arm64.tar.gz \
  release/SHA256SUMS.txt
# 中文说明可作为 Release body 的第二部分或附 docs/release-notes-v0.3.2.zh.md
```

签名 APK 说明：默认 `assembleRelease` 为 unsigned；正式上架/Release 资产需用户用自有 keystore（U5，`keystore.properties` 不入库）或 Vibe Lab 云签名产出 `app-release.apk` 后替换上表 unsigned 条目并重算校验和。本机侧载回归可用 `-Pvibelab.localDebugSigning=true` 的 debug 签名包（即表中 debug APK 同类产物）。

### 4.1 T09 媒体资产替换清单（U2，需明确授权）

- [ ] 把打码 `docs/media/preview.webp`（E 分支提交 `b9a2f4d` 已含；本地 redact 分支 `claude/redact-preview-frame1` 提交 `472115a` 为同源修复）随集成分支合入 PR #1/main。
- [ ] 用私有笔记中已备好的**干净重编码视频**替换 v0.2 Release 附件 `netsight-mr-v0.2.0-showcase.mp4`（前两帧含真实人名/设备名）；替换前按 T33 脱敏清单复校编码（H.264、1080p/1440p、30fps、≤3 分钟、≤500 MiB）与 OCR。命令形态（授权后）：`gh release upload v0.2.0 <clean-video.mp4> --clobber --repo Boulea7/netsight-mr`（`--clobber` 覆盖同名附件属不可逆外部操作，需单独确认）。
- [ ] 决定是否改写 Git 历史/强推/重打 `v0.2.0` tag（影响已发布下载链接与 fork/缓存）——U2 单独选择；本轮按指令未做。历史中的旧 `preview.webp`、旧 PNG、旧 banner blob 仍可从历史恢复，属已知残留。
- [ ] v0.2 Release 标题/描述中的旧品牌词是否随 U3 改名重发或由 v0.3.2 Release 覆盖说明，待 U3。

### 4.2 商店提交衔接（U9）

- 素材：`android/assets/store/` 4 张 ready 图 + T33 的 3–7 张真机详情图与视频；字段包 `docs/STORE_SUBMISSION_PACK.md`；清单门禁 `python3 .github/scripts/asset_audit.py --require-complete`（T33 入库后应退出 0）。
- 隐私 URL 与主体/邮箱回填 `PRIVACY.md` 占位（U6）后，重新构建含最终文案的 APK。

## 5. 提交前门禁总表（集成树必须全绿）

```bash
make test            # Go -race 全包 + Web vitest/tsc + Android testDebugUnitTest/lint
make build           # bridge + web + Android debug/release
make audit           # zero_leak + ip_word + entry_guard + i18n-check + asset-audit
python3 -I /Users/ln/Developer/Personal/vibelab-starter/tools/vibelab_check.py android
```

集成树额外核对：

1. D 的 T07/T08 合入后 `entry_guard.py` 与 `ip_word_audit.py` 退出 0（旧栈删除、旧词清零；合规证据文档允许名单保持）。
2. 按 `docs/iterate/contracts/E-T31-i18n-key-table.md` 把 B +23 / C +26 新 key 并入 `docs/I18N_KEYS.md` JSON，`i18n_check.py` 与 9+ 单测在合并树绿。
3. A 的 T18（Windows ACL）与 T19（`ServiceVersion` 对齐 0.3.2 或集成约定版本）完成；桥 `--version` 与 Android versionName 一致。
4. T11 后续可选项：开启 R8/minify 与 PICO SDK/序列化 keep 规则后重跑 Android 单测与双 APK（当前 release `isMinifyEnabled=false`，`proguard-rules.pro` 已被引用）。
5. F 的 T06/T32/T33/T34 证据与 `docs/DEVICE_ACCEPTANCE.md`、`acceptance/INDEX.md` 就位；PR #1 Verification 段更新草稿（`docs/pr1-triage.md` 已有 triage）；PR 评论回复与合并需用户授权。
6. 从集成树执行第 3 节构建，生成正式 `SHA256SUMS.txt`，替换本草稿表中的 E 分支校验和。

## 6. 本轮 T29 提交内容

- `Makefile`：`VERSION` 默认 `v0.2.0` → `v0.3.2`（与 Gradle/vibelab 对齐）。
- `.gitignore`：忽略 `/release/` 本地产物目录。
- `web/package.json` / `web/package-lock.json`：根版本 `0.2.0`/`0.1.0` 漂移统一为 `0.3.2`（仅元数据；`npm run typecheck`/`build` 在改前已绿，版本字段不参与构建）。
- 新增 `docs/release-notes-v0.3.2.zh.md`、`docs/release-notes-v0.3.2.en.md`、本清单。
- `.github/scripts/zero_leak_audit.py`：修复 linked worktree（`.git` 为文件）下回退到不尊重 `.gitignore` 的文件遍历问题，改为优先 `git -C <root> ls-files`，git 不可用时才遍历并跳过 `release/` 等产物目录。
- 本地 `release/` 产物与 `SHA256SUMS.txt` 不入库（gitignore）。
