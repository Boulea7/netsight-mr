# NetSight MR — ns-xr iterate 集成轮（A–E 五分区合并）/ Integration round: zones A–E merged

> 本文是集成分支 `claude/ns-xr-iterate`（基于 PR #1 头 `adb0135`）的双语 PR 说明草稿，供用户审阅后决定是否推送、开 PR 或更新 PR #1。本轮所有提交均在本地，**未推送、未加远程、未建标签、未发布 Release、未做任何外部写操作**。
>
> This is the bilingual PR description draft for the integration branch `claude/ns-xr-iterate` (on top of PR #1 head `adb0135`). All commits are local: **nothing was pushed, no remote/tag/release was created, and no external write was performed**.

## 1. 一句话 / Summary

把并行开发的 A（Go 桥安全与遥测）、B（Android 电脑面板）、C（Web 电脑面板）、D（路线 B 删除旧 HUD/旧 Web 壳 + IP 原创化 + query-token 收口）、E（文档/隐私/签名开关/Vibe Lab 清单/商店素材/CI 门禁/i18n 表/发布备料）五个分区按契约顺序合并到集成分支，解决全部跨区接缝，跑通 Go / Web / Android 全量单元测试与 Python 审计门禁，产出 15 张测试夹具渲染截图与本说明。

Merged the five parallel zones — A (Go bridge security & telemetry), B (Android computer panel), C (Web computer panel), D (route-B legacy HUD/Web-shell removal + IP originalisation + query-token closure), E (docs/privacy/signing switch/Vibe Lab manifest/store assets/CI gates/i18n table/release prep) — in contract order, resolved every cross-zone seam, ran the full Go/Web/Android unit suites and Python audit gates green, and produced 15 fixture-rendered screenshots plus this document.

## 2. 合并过程与冲突处理 / Merge process & conflict handling

- 合并顺序与命令（均为 `git -C <worktree> merge --no-ff <branch>`，合并提交主题 `merge zone Z`）：
  `claude/ns-xr-A` → `76cf560 merge zone A`；`claude/ns-xr-B` → `702aacf merge zone B`；`claude/ns-xr-C` → `e23650b merge zone C`；`claude/ns-xr-D` → `2e1cdbe merge zone D`；`claude/ns-xr-E` → `e702b8a merge zone E`。
- **五个合并均无文本冲突**：分区文件范围在待办表第三节互不重叠，跨区接口全部由 `docs/iterate/contracts/` 契约预先固定。合并后无冲突标记残留（全仓扫描 `<<<<<<<`/`>>>>>>>` 为 0）。
- 真正的集成工作是契约交接尾项，已按「一个契约一个提交」在集成分支补齐（主题均为 `contract: ...`）：
  1. `8e8a490 contract: finish T08 rename seam (METRO_FROST, Cyber Optics fixture)` — 落实 B-T08 §5 / D-T08 §2 的跨区改名尾项：`NetSightThemeMode.CTOS_MINIMAL` → `METRO_FROST`（旧 HUD 消费方已由 D/T07 删除，新 id 与 Web `AestheticTheme 'metro-frost'` 对齐）；webOS 适配器测试夹具 `"Kiroshi Link"` → `"Cyber Optics Link"`；`ip_word_audit.py` 增加 `docs/iterate/contracts/` 证据目录前缀 allowlist 与本 PR 说明路径。
  2. `533d9da contract: expand T31 i18n mapping to merged B70/C68 panel keys` — 落实 E-T31 第 3 节 / B-T31 第 4 节 / C-T31 第 5 节的集成动作：`docs/I18N_KEYS.md` 机器映射从 42 条扩到 **76 条 entry**，恰好覆盖 Android `host_panel.xml` 70/70（英/中）与 Web `ComputerPanel.tsx` 68/68（zh/en）每个 key 一次；`panel_settings` 改指中性 `settings`，旧 Web 死键 `options` 以 `android:null` 保留覆盖；`panel_col_*` 表头别名、Android 独有键、命令常量、复合 scope/channel 行按契约建模。
  3. `2c7f482 contract: align protocol docs with A-T17/T18/T19 integration facts` — A-T19：`docs/PROTOCOL.md` 协议头/mDNS TXT/health 示例版本 `0.2.0` → 代码事实 `0.3.2`（与桥 `ServiceVersion`、Android `versionName` 对齐，`version_test.go` 锁死），SKILL 当前版本锚点同步；A-T18：PROTOCOL 增加 State directory privacy 段（POSIX 0700/0600、Windows 受保护 DACL、云盘同步警告），README 隐私段补中英双语同句；A-T17：PROTOCOL 补按源 IP 限流桶（12 次/60s/源、全局 60 背顶、429 语义）、临时码 600s TTL 与到期轮换、固定 `--pair-code` 不过期、环回 `GET /api/v1/pair/code`；flag 帮助与 ticket TTL 示例（60s）按代码常量更正。
  4. `6a6ab75 docs(iterate): add merged-panel fixture screenshots and shot pipeline` — 15 张夹具截图 + 可复跑脚本 `scripts/iterate_panel_shots.mjs` + `docs/iterate/shots/README.md`；并把 D-T07 §3.3 指出的失效 `web` 脚本 `capture:demo`（指向已删除的 `web/scripts/capture-demo.mjs`）替换为 `shots:fixtures`。
- 契约原文已全部归档到 `docs/iterate/contracts/`（20 个文件，含 D 区未随分支提交的 D-T07/D-T08/D-T25/D-T08-rescan 与 C-handoff-round1），作为本集成轮的接口事实来源。

All five merges were text-conflict-free because zone file scopes were disjoint and cross-zone seams were fixed upfront in `docs/iterate/contracts/`; no conflict markers remain. The real integration work was the contract handoff tails, landed as four `contract:`/docs commits listed above (T08 rename seam, T31 mapping expansion, A-T17/T18/T19 doc alignment, screenshot pipeline + stale script fix). All 20 contract records are archived under `docs/iterate/contracts/`.

## 3. 各分区交付内容 / What each zone delivered

- **A — Go 桥后端安全与遥测（8 任务，提交 `cc46436`…`5d8c907`）**：`POST /api/v1/pair/revoke` 自撤销路由与 403 `insufficient_scope` 错误体；auto-pair 畸形 JSON 400、`host_only` 缺省 true（修 fail-open）；同身份重复认领作废旧会话；业务 API 拒绝 `?token=` 长令牌，WS/MJPEG/snapshot 改短期一次性 ticket（60s、单次）；全响应安全头 `X-Content-Type-Options: nosniff` / `Referrer-Policy: no-referrer`；health 去除 `hostname`/`bridge_id`；默认监听环回 `127.0.0.1:9477`、flag>config>默认优先级、CORS 精确来源白名单、mDNS 环回门控、日志配对码掩码；失败限流按源 IP 分桶 + 全局背顶、临时码到期前自动轮换、固定 `--pair-code` 不受 TTL 拦截、新增环回 `GET /api/v1/pair/code`；CPU/内存缺测如实 `null` + `available` 标志（不再伪造 0/100，含 Linux MemInfo 解析）；采样锁收窄 + 并发 miss 合并；Windows 状态目录受保护 DACL（纯 Go ACL 编码 + `SetNamedSecurityInfo`）；`ServiceVersion=0.3.2` 对齐。
- **B — Android 电脑面板（13 提交）**：安全状态机（仅 401 清会话回配对；403 scope 不匹配保留会话的专用告警态；scopes 校验与 LegacyWide 兼容；解除前 best-effort revoke）；Compose `BackHandler` 页面/会话分发；首跑 scheme 表（环回补 http、远程默认 https）、health 探活、通道缺失卡与三条可复制隧道命令；信息架构（单一主 CTA + chevron 次级配对码、中性「设置」、Globe 语言钮、≤360dp 头部图标化、地址掩码、液态玻璃开关语义、破坏性操作降级）；字阶/颜色 token/统一细进度/紧凑历史；T31 内联校验与 70 key 中英 parity 守卫（`PanelI18nParityTest`）。
- **C — Web 电脑面板（7 提交）**：与 B 同构的安全状态机与 `host.ts` 会话存储加固（sessionStorage+内存、迁移校验）；Escape 逐级返回；首跑链路与隧道命令；T22 测试加固与变异守卫；T23 字阶/窄断点（580/360）/统一仪表/紧凑历史；T24 IA、alert 卡（`role="alert"` + 卡内重试 + 具体下一步）、玻璃语义、地址掩码、danger zone；T31 五个内联校验 key 与英文窄窗断行。
- **D — IP 原创化与旧栈处置（3 提交）**：按默认路线 B 删除 37 个不可达旧栈文件（Android 旧 HUD/向导/舞台/视频窗/ViewModel/i18n/主题/Shader/core FSM/RAM 引擎/空间追踪/音效/信号插件及专属测试；Web 旧 `App.tsx`、9 个旧组件、旧 i18n/样式/引擎/演示脚本与测试），入口收敛为 `ComputerPanel()`（`entry_guard.py` 守卫生效）；旧栈完整保留在本地归档分支 `archive/legacy-hud`（指向 `adb0135`，未推送）；T08 本区改名（`LanRadarDiscovery` 注释、Web `AestheticTheme` 联合 `'metro-frost'`）；T25 保留的共享客户端去除 `?token=` 长期令牌拼装并加 URL 安全测试。
- **E — 文档/合规/发布工程（10 提交）**：新增中英双语 `PRIVACY.md` 与 README 隐私章节；T11 release 签名改为 `-Pvibelab.localDebugSigning=true` 条件启用 debug、默认 `assembleRelease` 产出 unsigned，`.gitignore` 忽略 keystore（**仓内无任何真实 keystore/密码**）；`android/vibelab.yaml` 契约修复（合法 tags、参赛前缀、字段长度、商店素材路径、容器 id 与 Manifest 一致）；T26 README 收敛为当前面板入口、PROTOCOL/SKILL/KIT 对齐 v0.3 契约；T27 CI 审计加固与 `docs/pr1-triage.md`（PR #1 评论 triage）；T28 重建 4 张商店素材 + `asset_audit.py` 契约门禁；T29 v0.3.2 双语 release notes、SHA256 清单与 Release 草稿（**未发布**）；T30 中英商店提交字段包与账号资质清单；T31 `docs/I18N_KEYS.md` + `i18n_check.py` + 9 单测并接入 CI/Makefile；T09 替换打码 README 预览、移除烤入旧品牌像素的旧 PNG/横幅，产出 `docs/MEDIA_PRIVACY_HANDOFF.md`。

Zone summaries: A hardened the Go bridge (revoke, scope errors, one-time tickets, security headers, loopback default, CORS allowlist, per-source rate limits + code rotation, truthful null metrics, lock narrowing, Windows DACL, version 0.3.2). B and C built the parity Android/Web ComputerPanel with the same auth state machine, back navigation, first-run channel guidance, IA/typography/polish and T31 inline validation. D executed route B (deleted 37 unreachable legacy files; archived on local `archive/legacy-hud`; renamed its own IP-derived identifiers; removed long-lived query tokens). E delivered bilingual PRIVACY, the conditional signing switch (no keystore in repo), Vibe Lab manifest fixes, docs realignment, CI audit gates (zero-leak/IP-word/entry/i18n/asset), store asset rebuild with contract gate, v0.3.2 release notes/draft, store submission pack and the three-end i18n table/script.

## 4. 对应用户诉求 / User needs addressed

| 用户/评审诉求 | 本轮落点 |
| --- | --- |
| 「装到的和宣传的不是一个产品」、两代 UI 分裂（评审第 5 节、T07/U1） | 路线 B 收敛为唯一入口 ComputerPanel；旧 HUD/旧 Web 壳删除但归档分支与 Git 历史可回退；README/参赛 KIT/Release notes/商店素材全部改为当前面板口径；`entry_guard.py` 防回潮 |
| 合并评审阻断 B1（403 误判过期清会话）、B2（不校验 scopes）、B3（解除无撤销） | A-T01 服务端契约 + B-T02/C-T03 双端状态机与测试；401 才清会话，403 `insufficient_scope` 保留会话显示版本/权限不匹配；解除前 best-effort revoke |
| B4 系统返回在子页面直接退出 | Android Compose `BackHandler` 与 Web Escape 按同一页面/会话层级分发，均有测试 |
| B5 首跑链路不一致、技术串暴露、零设备引导缺失 | B/C T05 同一 `computerOrigin` scheme 表、health 探活、通道缺失卡 + 三条隧道命令 + 三步引导；中性「设置」改名 |
| 安全暴露面（默认全网卡、CORS `*`、码进日志、query token、health 泄露主机名、Windows 无 ACL、全局限流桶） | A-T13/T14/T17/T18 全部落地并有 `-race` 测试与交叉编译；D-T25 客户端去 query token |
| IP 合规 P0（Kiroshi/ctOS/岐路司等 163 行/31 文件） | D-T07 删除绝大多数命中文件；B/D/A/E 按 `docs/IP_RENAME_MAP.md` 默认候选改名（Cyber Optics/赛博光学、Metro Frost/都市霜白、Agent 胶囊节点）；集成分支 `ip_word_audit.py` 产品树 0 命中（仅契约/合规证据文档在 allowlist） |
| 媒体隐私泄露（真实人名设备名首帧、烤入旧品牌像素素材） | T09 仓内可逆部分已做：README 预览换打码/当前面板画面、移除旧 PNG 与宽横幅、新增 PRIVACY 与媒体交接文档、新增 IP 词与素材审计门禁；历史改写/强推/tag/已发布 Release 替换属 U2，本轮不做 |
| 发布工程不达标准（硬编码 debug 签名、无 keystore 管理、vibelab 契约 FAIL、缺商店字段） | T11 签名开关 + gitignore（不生成/不引用真实 keystore）；T12 清单修复；T30 字段包；T28 素材门禁；T29 备料 |
| 面板 UX 粗糙（字阶/窄窗/仪表/断线提示/IA/地址裸露/玻璃语义/破坏性操作） | B T20/T21 与 C T22–T24 双端对齐打磨，73 JVM + 62 Web 测试与 15 张夹具截图为证 |
| 三端文案漂移（T31） | `docs/I18N_KEYS.md` 76 条映射 + `i18n_check.py` 门禁接入 CI/Makefile，合并树 70/70、68/68 全对齐 |

## 5. 测试结果 / Test results（2026-12-04，集成分支本机复跑）

| 套件 / Suite | 命令 / Command | 结果 / Result |
| --- | --- | --- |
| Go 桥 | `cd bridge && go vet ./... && TMPDIR=/tmp/ns-int-tmp go test -race -count=1 ./...` | `vet` 干净；11 个含测试包全部 `ok`（含 server/pairing/store/telemetry/adapters 等），0 失败 |
| Web | `cd web && npm test`（vitest run） | 4 个测试文件 **62/62 通过**（ComputerPanel 37、host 17、client 4、ram 4）；旧 App/engine 测试随 T07 删除 |
| Web 类型/构建 | `npm run build`（`tsc --noEmit && vite build`） | 0 类型错误；构建成功（index JS 264 KB / gzip 84 KB） |
| Web 计数对账 | `.github/scripts/test_count_reconcile.py --web-json … --min-web 32 --require-web-test insufficient_scope` | PASS（62 tests；403 scope 用例标记命中） |
| Android | `cd android && JAVA_HOME=…temurin-21 ANDROID_HOME=…/Android/sdk ./gradlew :app:testDebugUnitTest :app:lintDebug --offline --max-workers=2` | BUILD SUCCESSFUL；13 个 JUnit 类 **73/73 通过，0 failures/0 errors**；`lintDebug` 无 error（33 条既有 Warning） |
| Android 计数对账 | `test_count_reconcile.py --android-glob … --min-android 25 --require-android-class HostMonitor --require-android-class ComputerPanel` | PASS（73 tests；HostMonitorTest、ComputerPanelStateTest 标记命中） |
| Android 打包 | `./gradlew :app:assembleDebug :app:assembleRelease --offline --max-workers=2` | Debug 与默认 unsigned Release APK 构建成功（T11 开关默认不签名） |
| Python 门禁 | `make audit`（zero-leak + ip-word + entry-guard + i18n-check + asset-audit） | 退出 0：zero-leak 248 文件通过；ip-word 产品树 0 命中；entry guard 通过；i18n 70/70+68/68、76 映射；asset 4 READY / 3 PENDING(T33) |
| 脚本单测 | `python3 -m unittest discover -s .github/scripts -p 'test_*.py'` | **20/20 通过**（i18n 9 + asset 11） |
| 截图渲染 | `node scripts/iterate_panel_shots.mjs`（无头 Chromium + 生产构建 + 夹具） | 15/15 捕获成功，**0 pageerror**；320/360/940 宽度无横向溢出 |

说明：各分区分支自报的测试数（B 76、C 74、D 26 等）是各自基于 `adb0135` 且含旧栈测试的数字；合并后旧栈及其专属测试按 T07 路线 B 删除，存活测试迁入 `LegacySharedContractTest` 等，故集成分支总数为 Go 全量 + Web 62 + Android 73，均为合并树真实结果。合并未造成任何测试失败；集成阶段修复的是契约尾项（改名后编译/门禁对齐、映射覆盖、文档版本），未改动分区已绿的产品逻辑。

Note: zone-branch counts (B 76, C 74, D 26) included legacy-stack tests on the `adb0135` base; after route-B deletion those tests were removed with their classes (surviving ones moved to `LegacySharedContractTest`). The merged-tree totals above are the authoritative numbers. No merge-caused test failures remained; integration fixes were contract tails (rename compile/gate alignment, mapping coverage, doc versions).

## 6. 截图清单 / Screenshots

目录 `docs/iterate/shots/`（仅测试夹具渲染，虚构数据 `Fixture Office PC` / `pc.example`，无真实账号数据；清单与复跑见该目录 `README.md` 与 `shot-manifest.json`）：

- 配对首屏：`panel-pair-zh-360.png`、`panel-pair-zh-940.png`、`panel-pair-en-940.png`
- T31 内联校验：`panel-hints-invalid-zh-320.png`、`panel-hints-valid-zh-940.png`、`panel-hints-en-360.png`
- 帮助/隧道：`panel-help-zh-360.png`
- 已连接 Home：`panel-home-zh-940.png`、`panel-home-zh-360.png`、`panel-home-en-940.png`
- 最近采样：`panel-history-zh-940.png`、`panel-history-zh-360.png`（脚本按 5s 轮询注入轮换样本，表内累积 3 行）
- 设置：`panel-settings-zh-940.png`
- 异常态：`panel-offline-zh-940.png`（断线 alert 卡）、`panel-scope-mismatch-zh-940.png`（403 权限不匹配卡）

这些是无头浏览器对 **Web 面板生产构建** 的渲染，用于排版/状态机回归；**不是 PICO 真机截图**。Android 原生面板的同构画面与 320/348/360dp 真机观感、gaze hover、控制器 Y/B 返回留证归 F 区 T06/T33。

## 7. 已知限制与真机待验项 / Known limitations & device-pending items

1. **F 区（本轮按任务范围不做）**：PICO Space Pro 真机候选包走查（首跑配对、Home 三指标/GPU 缺测、12 次采样、设置两态、控制器 Y/B 逐级返回、gaze hover）、Windows 伴侣机真实读数回归（T15/T06）、Windows 状态目录 DACL 的 `icacls` 读回截图（T18 契约第 4 节已备好测试与步骤）、PXRC 性能/热稳/45 分钟 soak（T32）、4–7 张 2560×1440 真机详情图与 ≤3 分钟视频（T33；`asset_audit` 3 个 `detail-*` 槽位 PENDING）、`acceptance/scripts/ocr_media_audit.py` 视觉 OCR 闸门（CI 已接线，脚本随 F 区出现）。
2. **命名待用户确认（U3）**：本轮按看板仓 `docs/IP_RENAME_MAP.md` 默认候选执行 `Cyber Optics/赛博光学`、`Metro Frost/都市霜白`（NetSight 行；映射中 `OptiScan/光鉴` 属 GazeDrop，NetSight 无对应命中）。若用户改选备选名，集成分支仅需再改少量标识符/文案（D-T08 契约第 3 节已列快速再改面）。所有相关提交说明均标注「候选名待用户确认」。
3. **媒体泄露处置只做仓内可逆部分（T09/U2）**：未改写 Git 历史、未强推、未改 tag、未替换已发布 v0.2 Release 资产或演示视频；这些不可逆/外部操作需用户明确授权。历史提交与 `archive/legacy-hud` 本地分支仍含旧词（后者是刻意保留的回退归档，未推送）。
4. **签名与账号（U5/U6/U9）**：仓内只有签名开关与 `.gitignore`，没有 keystore/密码；正式 keystore、运营主体/联系邮箱（`PRIVACY.md` 占位）、PICO 开发者账号/认证/隐私 URL 托管、商店控制台提交均由用户本人完成。
5. **参赛合规（U4）**：雇主利益冲突核查、赛道与 2026-12-19 截止报名决策由用户完成；`docs/STORE_SUBMISSION_PACK.md` 与 `android/vibelab.yaml` 已备料，`ai_model` 等字段按同队口径填写，提交前请用户复核。
6. **版本编号**：本轮代码事实统一为 `0.3.2`（Android versionCode 5、桥 ServiceVersion、release notes、vibelab、PROTOCOL 示例）。若用户/发布决策要求干净的 `0.3.0` 发布线，需在同一提交协调三处版本字面量（A-T19 契约第 1 节已说明）。
7. **截图证据边界**：`docs/iterate/shots/` 为夹具渲染，不得作为真机/商店素材；README 现有 `docs/media/paired-computer-headset.webp` 等为更早的脱敏真机/回放素材，其与当前 head 的字节对应关系仍需 F 区 T06 用新候选包重新留证（评审 B6）。
8. **未执行的外部动作**：未推送分支、未开/更新 PR、未发 Release、未运行 adb、未安装设备、未做网络/权限变更。
9. **契约中明确留给后续的可选收口（不影响本轮门禁）**：D-T07 §3 提到的共享客户端进一步删除尚未做——B 的 `ComputerPanel` 仍引用 `NetDeckBridgeClient.DEFAULT_LOOPBACK_URL`、C 的 `host.ts`/测试仍复用 `web/src/bridge/client.ts` 的存储辅助，故两个共享客户端按契约保留且 T25 已完成去 query-token 化与 URL 安全测试；待 B/C 把环回常量与存储迁入面板自有模块后可整体删除。`headset_network.xml` 的 57 个 `net_*` key 目前由 Android `PanelI18nParityTest` 守护中英 parity 与引用解析，尚未纳入 `i18n_check.py`（其范围为本轮的 `host_panel.xml` + Web strings），是 E-T31/B-T31 记录的后续扩展项。

## 8. 风险 / Risks

- **大规模删除的回归面**：D/T07 删除约 1.69 万行旧栈代码；风险由三层控制——删除前入口引用图核对（`entry_guard.py` 断言入口只挂 ComputerPanel 且 37 个旧路径保持删除）、合并树全量测试（Go race / Web 62 / Android 73）与双 APK 构建、以及本地 `archive/legacy-hud` 分支与完整 Git 历史可回退。旧栈不再打进入口可达闭包（Web 生产 bundle grep 不到旧品牌/动作路径；Android 测试与 lint 全绿）。
- **跨区契约漂移**：并行期契约文件是事实来源；集成已用脚本门禁（i18n/ip/entry/asset/zero-leak/count-reconcile）把接缝固化为可重复检查，CI 的 audit 作业与本说明第 5 节命令一致。
- **合规命名非法律结论**：改名按工程映射执行，是否满足赛事/商店商标要求需用户结合规则与法务判断（IP_RENAME_MAP 自身声明非法律意见）。
- **测试环境差异**：本机（darwin/arm64、JDK21、Android SDK 35、Go 1.27、Node 26）全绿；CI（ubuntu、Node 22、Gradle）配置已由 E/T27 对齐且各分区曾在同配置验证，但集成分支尚未在远端 CI 实际运行（未推送）；Windows 专属路径（DACL、Windows 遥测）仅做了交叉编译与字节级/编译测试，真实行为待 Windows 窗口。
- **工作树依赖**：`web/node_modules` 为从主检出目录 `/Users/ln/Developer/Personal/netsight-mr/web/node_modules` 建立的符号链接（按编排规则未重新安装）；在干净克隆上复跑需 `cd web && npm ci`（`package-lock.json` 已随仓）。

## 9. 复现入口 / Reproduction

```bash
git -C /Users/ln/Developer/Personal/_wt/netsight/integrate log --oneline --merges adb0135..HEAD
make test          # 等价于 test-bridge / test-web / test-android（Android 请加 --offline --max-workers=2 与 JAVA_HOME/ANDROID_HOME）
make audit         # 全部 Python 门禁
python3 .github/scripts/i18n_check.py
cd web && npm run build && npm run preview -- --host 127.0.0.1 --port 4173 &
node scripts/iterate_panel_shots.mjs
```

契约说明：`docs/iterate/contracts/A-T01.md`、`A-T13.md`–`A-T19.md`、`B-T02.md`、`B-T08.md`、`B-T25.md`、`B-T31.md`、`C-T31.md`、`C-handoff-round1.md`、`D-T07.md`、`D-T08.md`（含 `D-T08-rescan.txt`）、`D-T25.md`、`E-T07-vibelab-container.md`、`E-T31-i18n-key-table.md`。

---

*本 PR 说明由集成代理在 worktree `_wt/netsight/integrate`（分支 `claude/ns-xr-iterate`）生成；所有测试数字为 2026-12-04 本机合并树复跑结果。提交不含 Co-Authored-By 或其他尾注；未包含任何密码、令牌、Cookie、密钥、私网 IP 或设备序列号。*
