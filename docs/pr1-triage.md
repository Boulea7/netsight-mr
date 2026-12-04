# PR #1 讨论线程 Triage 与回复草稿（T27）

- 日期：2026-12-04
- 分区：E（CI/审计/文档）；数据来源：`gh` 只读查询 `Boulea7/netsight-mr` PR #1（2026-12-04 本机已登录账号），原始 JSON 存于本机临时目录 `/tmp/ns-e-t27/`（不在仓内）
- 范围：42 条 inline review comments（按保存 JSON 核对作者分布：chatgpt-codex-connector 1 条、sourcery-ai 7 条、cubic-dev-ai 34 条）+ 3 条 issue 评论（sourcery-ai、coderabbitai、chatgpt-codex-connector 各 1）。待办文档记的「30 条 inline / 3 条 issue」是侦察日 `c0b3339` 快照；本次按当前线程实拉为 42/3，下表序号与 `/tmp/ns-e-t27/inline-comments.json` 的数组顺序、comment id 一一对应。
- **未执行任何 GitHub 写操作**：未回复、未 resolve、未改 PR。回复草稿见第 3 节，发送需用户授权（第四节 U4）。

## 0. 基线核对（重要）

- GitHub PR #1 头仍是 `c0b3339cde3754e792aab252f9dd496b7291354d`（`feat/paired-computer-panel` → `main`，OPEN/MERGEABLE，标题 `feat(panel): show read-only status for a paired computer`；本地 `feat/paired-computer-panel` 跟踪 `origin/feat/paired-computer-panel` 显示 ahead 3）。
- 已用 git 对象核对：`c0b3339` 是迭代基线 `adb0135` 的祖先，`c0b3339..adb0135` 恰好 3 个未推送提交——`03fb32c`（检查头显自身网络）、`58ee7bd`（Wi-Fi 7 链路细节）、`adb0135`（无默认路由时展示 Wi-Fi 关联）。更早的 `4130f06`（跨重试保留读数）、`205e745`（Windows 样本文档）已包含在 PR 头 `c0b3339` 内，不属于未推送差异。本 triage 的「已提交」状态同时核对了各分区 worktree 的迭代分支（2026-12-04 T27 提交前最新 tip）：
  - A `claude/ns-xr-A`（worktree `_wt/netsight/A`）：`cc46436` T01、`2adc745` T13、`6e48438` T14、`4a435d2` T15、`475180c` T16、`7315f74` T17
  - B `claude/ns-xr-B`（`_wt/netsight/B`）：`58fd040` T02、`bcc4354` T04、`c0c9ee1` T05、`b1f3303` T08(B 区)、`49658df` T20（含 `ComputerPanelStateTest`/`PanelNavigationTest`/`PanelTokensTest`/`SecureBridgeTokenStoreTest`）
  - C `claude/ns-xr-C`（`_wt/netsight/C`）：`7397fca` T03、`df88c7b` T04、`5fa84bc` T05、`59faa11` T22、`e745109` T23、`92d7dd0` T24（含平台名友好映射 `darwin→macOS` 等与 403 组件用例）
  - D `claude/ns-xr-D`（`_wt/netsight/D`）：`4b0e883` T07（路线 B 删除 41 个文件、不可达旧 HUD/旧 Web 壳，入口收敛为 ComputerPanel，新增 `LegacySharedContractTest`）、`c7c86ce` T08（D 区改名）、`79295ec` T25
  - 归档分支 `archive/legacy-hud` 指向基线 `adb0135`，保留 T07 删除前的完整旧栈（路线 B 的历史保留手段）；集成分支 `claude/ns-xr-iterate` 的 worktree 在 `_wt/netsight/integrate`，当前仍在基线 `adb0135`，等待编排合并
  - E `claude/ns-xr-E`（本分支）：T09 `b9a2f4d`、T10 `13daea4`、T11 `b419bbd`、T12 `9b46cf6`、T26 `8e29e39`、T27 为本提交（CI 三脚本 + ci.yml/Makefile + 本文档）
- 集成顺序按待办第三节：A 契约 → B/C 客户端 → D 路线/改名 → E 签名/清单/文档/CI → 全量门禁 → F 真机。评论的最终「已修复」以集成后全量门禁与逐条复核为准。

## 1. Inline 评论逐条 triage

状态图例：**E-已提交**（E 区本轮提交）｜**A/B/C/D-已提交**（对应分区分支已有任务提交，集成时复核）｜**待对应分区**（任务已排但该分区尚未提交）｜**转 F/后续**（真机或 P2）。

| # | GitHub comment id | 来源 | 位置 | 问题摘要 | 映射任务 | 状态 |
|---:|---|---|---|---|---|---|
| 1 | 4782444461 | codex | `android/.../network/HostMonitor.kt:86` | 重新配对后 `legacyOrigin` 缓存未重置，旧端点选择残留 | T02（代际标记/换电脑暂停旧 poller） | B-已提交 `58fd040`，集成复核 |
| 2 | 4782476286 | sourcery | `HostMonitor.kt:76` | 旧伴侣忽略 `host_only` 签发宽 scope，客户端静默落盘 | T02（解析 scopes、宽 scope 标记/拒绝） | B-已提交 `58fd040` |
| 3 | 4782476302 | sourcery | `web/src/bridge/host.ts:100` | Web 同样接受旧伴侣的非空宽 scope token | T03（pair 响应校验 scopes） | C-已提交 `7397fca` |
| 4 | 4782476317 | sourcery | `web/src/ComputerPanel.tsx:237` | 解除配对只清本地，桥端 token 仍有效至过期 | T03（forget 前 revoke）/ T01 路由 | C-已提交 `7397fca` + A-已提交 `cc46436` |
| 5 | 4782476332 | sourcery | `web/src/bridge/host.ts:131` | 伴侣升级后 Web poller 的 `legacy=true` 生命周期不复位 | T03/T22（多轮 flush、stale 守卫） | C-已提交 `7397fca`/`59faa11` |
| 6 | 4782476344 | sourcery | `bridge/internal/pairing/pairing.go:205` | 认领响应丢失后重试产生多个存活会话 | T01（重复认领按 client_name+平台作废旧会话） | A-已提交 `cc46436`（含 lifecycle 测试） |
| 7 | 4782476360 | sourcery | `android/.../ui/ComputerPanel.kt:83` | 伴侣回滚无 `/host` 时，有效 host-only 会话被误清 | T02（404/403 分流、保留会话） | B-已提交 `58fd040` |
| 8 | 4782476375 | sourcery | `docs/PROTOCOL.md:56` | scope 表漏 `host:read` | T26 | **E-已提交 `8e29e39`**（表与契约节补齐） |
| 9 | 4782477988 | cubic | `android/.../platform/LaunchActivity.kt:5` | 去掉返回处理后头显 Y/B 返回失效 | T04（Compose BackHandler 分发）；LaunchActivity/Manifest 归 D | B-已提交 `bcc4354`，B T20 分支含 `PanelNavigationTest`（5 个用例覆盖 History→Home 等分发）；D 集成核对 Manifest `enableOnBackInvokedCallback`（基线已为 true）；手柄终验转 T06 |
| 10 | 4782478001 | cubic | `AndroidManifest.xml:9` | 称删除了 PICO 空间/眼动/手追权限声明 | T07/D  Manifest 处置；手眼权限是否需显式声明归 T32 真机确认 | D-已提交 `4b0e883`；权限结论转 F/T32 |
| 11 | 4782478012 | cubic | `AndroidManifest.xml:6` | 缺 `CHANGE_WIFI_MULTICAST_STATE` 影响 mDNS 接收（代码有 MulticastLock） | D Manifest 一致性；合规草案 2.2 已记该不一致 | D-已提交 T07 序列，集成核对；或补声明/移除锁 |
| 12 | 4782478024 | cubic | `HostMonitor.kt:84` | `legacyOrigin` 跨配对残留（同 #1） | T02/T05 | B-已提交 `58fd040`/`c0c9ee1` |
| 13 | 4782478036 | cubic | `web/src/main.tsx:5` | 不引入 tokens.css/app.css 丢失 `--xr-background` 等变量 | T07 路线 B 删除旧 Web 壳 | D-已提交 `4b0e883`（旧壳删除，问题随删除关闭） |
| 14 | 4782478048 | cubic | `README.md:17` | 整个旧 README 被包进折叠块、首屏是旧叙事 | T26（首屏只放当前入口、旧文移出/归档） | **E-已提交 `8e29e39`**（README 重写，旧长文留 Git 历史） |
| 15 | 4782478061 | cubic | `NetSightApp.kt:11` | 旧 `NetSightController/HudScreen/VideoScreen` 无调用点仍编译打包 | T07 入口守卫 + 删除旧栈 | D-已提交 `4b0e883`；CI 入口守卫脚本归 E/T27 后续增强（本轮词表/审计先行） |
| 16 | 4782478076 | cubic | `HostMonitor.kt:55` | 裸环回地址被补 `https://`，环回明文被策略拦 | T05（无 scheme 按主机类型补：环回 http、其余 https） | B-已提交 `c0c9ee1`（表驱动 scheme 测试） |
| 17 | 4782478109 | cubic | `ComputerPanel.kt:81` | 读端点 403 未按 scope 不匹配处理 | T02 | B-已提交 `58fd040`（HostScopeMismatch 类型） |
| 18 | 4782478123 | cubic | `web/src/ComputerPanel.tsx:56` | 平台显示 `darwin/arm64` 而非友好机型/系统名 | T24（地址/主机信息脱敏与友好显示） | C-已提交 `92d7dd0`：`ComputerPanel.tsx:96` 新增 `{ darwin: 'macOS', windows: 'Windows', linux: 'Linux' }` 友好映射并补测试；arm64 架构后缀的展示口径集成时复核 |
| 19 | 4782478135 | cubic | `res/values-zh-rCN/strings.xml:3` | 简中启动器标签丢本地化后缀 | T08（D 区 strings 改名/对齐） | D-已提交 `c7c86ce`，集成核对 `app_name` 中英一致 |
| 20 | 4782478153 | cubic | `docs/PROTOCOL.md:57` | auto-pair 规则未写全 loopback+Origin 双校验 | T26 | **E-已提交 `8e29e39`** |
| 21 | 4782478164 | cubic | `network/NetDeckBridgeClient.kt:123` | 旧客户端认领请求未带/未处理响应 scopes | T25/T07（旧 query-token 路径与旧客户端随路线 B 处置） | D-已提交 `79295ec`/`4b0e883` |
| 22 | 4782478174 | cubic | `ComputerPanel.test.tsx:104` | 只测 401，缺 403 用例 | T03/T22（补 Web 403 组件用例） | C-已提交 `7397fca`/`59faa11` |
| 23 | 4782478181 | cubic | `bridge/server.go:215` | auto 畸形 body 被忽略导致 host_only fail-open 宽 scope | T01（畸形 400、host_only 指针缺省 true） | A-已提交 `cc46436`（`pair_revoke_test.go` 同批契约测试） |
| 24 | 4782478189 | cubic | `docs/PROTOCOL.md:56` | scope 表漏新 host scope（同 #8） | T26 | **E-已提交 `8e29e39`** |
| 25 | 4782478196 | cubic | `README.md:3` | 文档称 5 秒轮询，客户端实现间隔需核对 | T26 文档口径；T02/T03 代码间隔 | E 文档已写 5s 成功/10s 失败（`8e29e39`，与 PROTOCOL 一致）；B/C 集成时核对常量 |
| 26 | 4783649542 | cubic | `web/src/styles/computer.css:99` | 输入框去边框后浅底几乎不可见 | T22（1px 边框+聚焦环） | C-已提交 `59faa11` |
| 27 | 4783649562 | cubic | `ComputerPanel.kt:190` | 未配对时工具栏出现「连接设置」层级混乱 | T21（单一主 CTA、设置按会话门控/改名） | 待 B（T21 未提交） |
| 28 | 4783649590 | cubic | `ui/ToolbarSurface.kt:97` | 描边居中导致圆角路径裁切问题 | T35（仅路线 C）；路线 B 旧 HUD 删除 | D-已提交 `4b0e883`（文件随旧栈删除/归档） |
| 29 | 4783649603 | cubic | `web/src/ComputerPanel.tsx:287` | 开关 `aria-label` 覆盖可见文本 | T22（改 `aria-labelledby`） | C-已提交 `59faa11` |
| 30 | 4783649621 | cubic | `ComputerPanel.kt:192` | 打开设置快捷入口保留旧 pairingError | T21/T20（打开 Settings 清 pairingError） | 待 B（T21/T20 未提交） |
| 31 | 4788158115 | cubic | `.github/workflows/ci.yml:36` | 编译 Windows telemetry 测试二进制但从不运行 | T27（如实改名 compile-only 或加 windows-latest） | **E-本提交**：拆出独立 compile-only 步骤并如实命名；Windows 运行时回归归 T06/T32 |
| 32 | 4788158130 | cubic | `telemetry/telemetry.go:208` | 缺测 CPU/RAM 仍写 0 | T15（缺测省略/null，不伪造） | A-已提交 `4a435d2` |
| 33 | 4788158138 | cubic | `telemetry/compute_windows.go:23` | Windows >64 逻辑处理器总是报错/误算（处理器组） | T15/T16（Windows 采样正确性） | A T15/T16 序列已提交，集成后在 Windows 伴侣机 T06 复核 |
| 34 | 4788158151 | cubic | `telemetry/compute_nonwindows.go:91` | Linux 缺 `MemAvailable` 时 RAM 报 100% | T15 | A-已提交 `4a435d2` |
| 35 | 4788158214 | cubic | `bridge/cmd/.../main.go:40` | 新 `-discovery` 标志未入 PROTOCOL | T26 | **E-已提交 `8e29e39`**（标志表 + 一致性脚本） |
| 36 | 4788158236 | cubic | `telemetry/cpu_times_test.go:23` | reset 测试只减 idle 计数，内核/其他时间未重置 | T16（并发/采样测试加固） | A-已提交 `475180c`（锁收窄与并发测试），集成复核 |
| 37 | 4788158248 | cubic | `web/src/styles/computer.css:74` | 历史进度条仅靠背景色，forced-colors 不可见 | T22（forced-colors 加 outline/CanvasText） | C-已提交 `59faa11` |
| 38 | 4788158268 | cubic | `telemetry/compute_windows.go:33` | Windows 恒返回 `load1m=0` 且 available=true | T15（不伪造负载） | A-已提交 `4a435d2`，Windows 真机读数 T06 复核 |
| 39 | 4788158278 | cubic | `web/src/ComputerPanel.tsx:89` | 历史行 key 用数组 index，新样本前插导致复用错行 | T22（时间戳唯一 key） | C-已提交 `59faa11` |
| 40 | 4788158303 | cubic | `web/src/ComputerPanel.tsx:88` | 表头硬编码 CPU/GPU，未走 i18n | T22/T31（i18n key 表） | C-已提交 `59faa11`（面板文案）；E 的 T31 key 对照表待本轮之后 |
| 41 | 4788158319 | cubic | `Makefile:59` | Windows 发布二进制缺 `-s -w` | T27（Windows 目标补 strip） | **E-T27 本提交**：Makefile `release-artifacts` Windows 行与 CI Windows 构建均补 `-ldflags="-s -w"`；本机用该命令交叉编译验证通过（PE32+ x86-64，9.1 MB） |
| 42 | 4789824521 | cubic | `ComputerPanel.test.tsx:51` | stale 响应检查可能不经过竞态即通过（变异有效性） | T22/T03（waitFor/多轮 flush + 删守卫变异验证） | C-已提交 `59faa11`（测试加固），集成时跑变异复核 |

汇总：42 条中，E 区直接关闭/修复 8 条次（#8、#14、#20、#24、#25 文档口径、#31、#35、#41）；A 区 T01/T13/T14/T15/T16/T17 覆盖 #6、#23、#32、#34、#36、#38 及 #33；B 区 T02/T04/T05/T08/T20 覆盖 #1、#2、#7、#9、#12、#16、#17、#19（部分 D）；C 区 T03/T22/T23/T24 覆盖 #3、#4、#5、#18、#22、#26、#29、#37、#39、#40、#42；D 区 T07/T08/T25 覆盖 #10、#11、#13、#15、#21、#28 等旧栈条目。仍待对应分区后续提交：#27/#30（B T21 设置页 IA/清错误，B tip 目前到 T20）；#10/#11 的权限真机结论转 F/T32；所有「已提交」条目在集成全量门禁后逐条 resolve。

### 1.1 T27 处置四分类（对应任务卡 DoD「每条评论标注 已修/本批修/不做/转 issue」）

- **已修（迭代分支已有任务提交，集成后复核 resolve）**：#1–#7、#9、#10（删除侧）、#12、#13、#15（删除侧）、#16–#19、#21–#24、#26、#28、#29、#32–#40、#42，以及 I1。
- **本批修（E T27 提交直接关闭）**：#8、#20、#24、#35（T26 文档契约，`8e29e39`）；#14、#25（T26 README 重写与轮询口径）；#31（Windows telemetry 步骤如实拆为 compile-only 并本机验证 `go test -c` 产出 PE 测试二进制）；#41（CI 与 Makefile Windows 目标均补 `-s -w` 并本机交叉编译验证）。
- **不做 / 随路线决策关闭**：#13、#15、#28 所指旧栈文件按用户已默认的路线 B 由 D T07 删除（`4b0e883`，旧栈保留在 `archive/legacy-hud` 分支），不再按路线 C 修旧 HUD 描边/样式；I2 为机器人说明，无代码动作。
- **转后续任务 / 转 issue 窗口**：#10、#11 → F/T32 真机权限与 Manifest 一致性结论；#18 已由 C T24 提交，集成复核；#27、#30 → B T21（未提交）；#33、#38 的 Windows 真实读数与 >64 核处理器组路径 → T06/T32 Windows 伴侣机；#40 的三端 key 对照表 → E T31（本轮 6 任务上限后未做）；PR 评论发布/resolve 本身 → U4 用户授权后执行。

### 1.2 T27 新增 CI 门禁与本地验证证据

| 交付物 | 文件 | 验证（2026-12-04，E worktree） |
|---|---|---|
| 第三方品牌词扫描闸门 | `.github/scripts/ip_word_audit.py`（新，可执行） | 植入 `Kiroshi`/`ctOS` 样本退出 1 并定位行；加 `--allow` 后退出 0；E 区自有路径（`docs/pr1-triage.md`、`.github/**`、`Makefile`）扫描退出 0；全 E 树扫描 121 命中/26 文件，全部位于 A/B/C/D 属主的旧基线文件（其改名/删除已在各自分支提交），集成后应归零 |
| 打包入口守卫（T07 接缝） | `.github/scripts/entry_guard.py`（新，可执行） | 对 D worktree（T07 后状态）退出 0（两个入口均挂 ComputerPanel、37 个旧路径保持删除）；对 E 基线树退出 1 并逐条列出残留符号与旧文件 |
| 测试计数/403 覆盖对账 | `.github/scripts/test_count_reconcile.py`（新，可执行）+ ci.yml Web/Android 两步 | E 树真实 Vitest JSON：6 文件 32 用例全过，`--min-web 32` 通过；真实 Android JUnit XML：8 类 34 用例 0 失败，`--min-android 25 --require-android-class HostMonitor` 通过；`insufficient_scope` 与 `ComputerPanel` 标记在 E 基线按预期失败（分别由 C T03/T24、B T02/T04/T20 补齐）；集成态合成夹具（57 Web/27 Android + 全部标记）退出 0；无参数退出 2 |
| CI 工作流加固 | `.github/workflows/ci.yml` | Ruby YAML 解析通过，jobs=bridge,web,android,audit；Web 步骤产出 JSON 报告并对账；Android 步骤解析 JUnit XML；audit 作业接入词表/入口守卫/条件 OCR 闸门；Windows 构建补 `-s -w`；Windows telemetry 测试拆为独立 compile-only 步骤 |
| Makefile 对齐 | `Makefile` | `make -n audit/audit-ip/entry-guard` 展开正确；Windows release 行补 `-ldflags="-s -w"` 后本机交叉编译成功（PE32+ x86-64）；`audit` 链 = audit-ip + entry-guard + zero-leak |
| 密钥泄漏审计 | `.github/scripts/zero_leak_audit.py` | 全 E 树 199 文件检查通过，退出 0 |
| PR triage | `docs/pr1-triage.md`（本文件） | 本文档在 1.2 表格中引用词表样本名以记录闸门验证，已作为审计证据记录加入 `ip_word_audit.py` 默认 allowlist（与 `docs/MEDIA_PRIVACY_HANDOFF.md` 同例）；不含任何 GitHub 写操作 |

注：上述新闸门在 E 分区分支的完整树上为红是预期状态——E 分支只含 E 区提交，A/B/C/D 的 T07/T08/T03/T04/T20/T24 等修复尚未合入 `claude/ns-xr-iterate`；编排按 A→B/C→D→E 合并后，CI 全量门禁应以本文件 1.1 的状态逐条复核。

## 2. Issue 评论 triage（3 条）

| # | comment id | 来源 | 内容要点 | 处置 |
|---:|---|---|---|---|
| I1 | 7373478868 | sourcery-ai | Reviewer's Guide：建议给配对请求结构加 `host_only`、新增 `/api/v1/host` 与 host-only 配对并保留 telemetry 会话访问、列出客户端用法改动点 | 已被 T01/T02/T03/T05 完整落地（A `cc46436`、B `58fd040`、C `7397fca`）；E T26 文档契约对齐。集成后可回复链接到迭代提交 |
| I2 | 7373479658 | coderabbitai | 机器人说明：仓库星标 <10 不自动评审，附触发 review 复选框 | 无需代码动作；如用户需要可在 PR 上手动触发 CodeRabbit（外部写操作，需授权） |
| I3 | 7373482840 | chatgpt-codex-connector | Codex 评审摘要：在 `c0b3339` 上 review completed、`has_any_findings:false` | 该摘要针对 PR 头旧 SHA；本轮 42 条 inline 主要来自 cubic/sourcery 后续批次，按本表处置即可 |

## 3. 回复草稿（未发送；授权后由用户或集成代理发布）

按评论簇准备的统一回复口径（每条 inline 可引用对应任务提交 SHA；发布前把 `<merge-sha>` 换成集成提交）：

- **安全状态机簇（#2/#3/#4/#6/#7/#17/#22/#23 及 I1）**：
  > 已在迭代分支修复：桥接新增 `POST /api/v1/pair/revoke` 与配对生命周期收口（重复认领按 client_name+平台作废旧会话、畸形 auto body 返回 400、`host_only` 缺省 true 只授 `host:read`）；Android/Web 面板改为仅 401 清会话重配，403 `insufficient_scope` 进入独立的版本/权限不匹配态并保留会话，pair 响应校验 scopes、旧宽 scope 标记；解除配对前 best-effort 调 revoke。对应任务 T01/T02/T03，测试含 revoke 失效、403 保留会话、宽 scope 拒绝用例。集成提交 `<merge-sha>`。
- **首跑链路簇（#16/#20 及 T05）**：
  > 无 scheme 输入按主机类型补 scheme（环回主机名补 http、其余 https），表驱动测试双端覆盖；auto-pair 文档与实现均为 loopback + Origin 双校验；首跑探活失败给出三条可复制通道（adb reverse / ssh -R / LAN）。T05，提交 B `c0c9ee1`、C `5fa84bc`。
- **返回导航簇（#9）**：
  > Android `ComputerPanel` 新增 Compose `BackHandler` 按页面/会话分发（History→Home、Settings→来源页、有会话 Pair→Settings/Home），Web 补 Escape 同构回退；Manifest `enableOnBackInvokedCallback=true` 已核对。头显手柄 Y/B 逐级返回留证并入 T06 真机验收。T04，B `bcc4354`、C `df88c7b`。
- **文档簇（#8/#14/#20/#24/#25/#35）**：
  > README 已重写为当前 ComputerPanel 入口叙事（旧长文保留在 Git 历史）；PROTOCOL 补齐 `host:read`、`--discovery`、revoke/ticket、401/403 错误体、health 字段收敛与 v0.3 默认环回；文档标志与 `main.go` 定义脚本核对一致、本地链接检查通过。T26，E `8e29e39`。
- **遥测不伪造簇（#32/#33/#34/#36/#38）**：
  > 缺测 CPU/内存改为省略/null 而非 0/100；Linux 缺 `MemAvailable` 不再算 100%；Windows 处理器组与负载采样修正；采样锁收窄并补并发/基准测试。T15/T16，A `4a435d2`/`475180c`；Windows 真实读数与 >64 核路径在 T06 Windows 伴侣机复核。
- **CI/构建簇（#31/#41）**：
  > CI Windows 交叉编译与 Makefile release 目标均补 `-ldflags="-s -w"`（本机交叉编译验证）；Windows telemetry 测试编译拆为独立步骤并如实标注 compile-only（`go test -c` 已验证产出 PE 测试二进制；运行时回归在 T06/T32 Windows 窗口）；T11 后 release 默认产物为 `app-release-unsigned.apk`，CI 对齐该路径，本地侧载用 `-Pvibelab.localDebugSigning=true`。T27 另新增三道门禁：第三方品牌词扫描（植入样本验证能红）、T07 路线 B 入口守卫（ComputerPanel 双端入口 + 37 个旧路径回归锁，对删除后分支验证通过）、测试计数对账（Vitest JSON 断言 Web ≥32 且含 403 insufficient_scope 组件用例；JUnit XML 断言 Android ≥25 且含 HostMonitor/ComputerPanel 套件）；媒体 OCR 闸门已接线 F 的脚本，缺失时 notice 跳过。T27/T11，E 本批提交。
- **Web/Android 视觉与 IA 簇（#26/#27/#29/#30/#37/#39/#40/#42 等）**：
  > Web 已修输入框边框/聚焦、switch `aria-labelledby`、forced-colors 进度条、历史行时间戳 key、i18n 表头与 stale 守卫变异测试（T22 `59faa11`、T23 `e745109`）；Android 设置页 IA/清错误与主 CTA 门控在 T21 提交后回复；gaze hover 与手柄终验归 T06。
- **旧栈/品牌簇（#10–#15、#19、#21、#28 及 T08）**：
  > 按用户已默认的路线 B，不可达旧 HUD 与旧 Web 壳在 D 分区分支删除/归档（T07 `4b0e883`），第三方派生品牌词按 `docs/IP_RENAME_MAP.md` 候选名全量替换（T08 `c7c86ce` 等），旧 query-token 媒体路径随 T25 处置；候选命名待用户最终确认（U3）。Manifest 手/眼权限显式声明结论以 T32 真机/官方文档为准。

## 4. 后续与授权

- 本文件与回复草稿仅在本地 E 分支；**在 PR 上发布评论、resolve 线程、推送分支均属外部写操作，需用户明确授权**（待办 U4）。
- 集成阶段合并 A→B/C→D→E 后，应重跑 `gh api repos/Boulea7/netsight-mr/pulls/1/comments` 与本表现状逐条核对，再决定 resolve；PR 描述的 Verification 更新草稿归 F/T34。
- 本轮 E 分支新增三道 CI 门禁：`ip_word_audit.py`（第三方词表，集成 D/T08 改名后全仓应 0 命中；默认 allowlist 仅含脚本自身与两份引用词表作为证据的审计记录 `docs/MEDIA_PRIVACY_HANDOFF.md`、`docs/pr1-triage.md`）、`entry_guard.py`（T07 路线 B 入口/旧路径回归锁，已对 D 分支验证通过）、`test_count_reconcile.py`（Web ≥32 含 `insufficient_scope` 403 组件用例、Android ≥25 含 HostMonitor/ComputerPanel 类，消费 Vitest JSON 与 JUnit XML）；OCR 视觉闸门以条件步骤接线 F 的 `acceptance/scripts/ocr_media_audit.py`，脚本未合入前 CI 发 notice 跳过而非假绿。
- 本文件与回复草稿是 T27 的全部外部线程产出；T27 不包含任何 GitHub 写操作。
