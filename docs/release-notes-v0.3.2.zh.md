# NetSight MR v0.3.2 发布说明（草稿） / Release Notes Draft

- 文档：T29 备料（E 区，2026-12-04）。**本文件是草稿，未创建任何 GitHub Release、未上传资产、未推送分支**；发布与附件替换需用户授权（U2/U3/U9）。
- 版本对齐：Android `versionName=0.3.2`（`versionCode=5`，基线提交 `adb0135` 已含 0.3.1/0.3.2 头显网络诊断增量）；Web `package.json` 0.3.2；`android/vibelab.yaml` `version.name="0.3.2"`。桥 `ServiceVersion` 在 E 工作树基线仍为 `0.2.0`，A 区 T19 的 0.3.x 常量对齐在 `claude/ns-xr-A` 分支提交序列中（T18/T19 尚待 A 区完成），**正式发布包必须从 A–F 集成后的集成分支重建并重算校验和**（见 `docs/release-v0.3.2-checklist.md`）。
- 范围口径：本说明按 `NETSIGHT_BACKLOG.md` 的 T 编号覆盖六个分区的 v0.3.2 计划变更；每条标注落地位置。E 区已提交 T09、T10、T11、T12、T26、T27、T28、T30、T31（分支 `claude/ns-xr-E`，均在本地）；A/B/C/D 区第 1 轮已在各自 worktree 提交（A：T01、T13–T17；B：T02、T04、T05、T20、T21；C：T03、T04、T05、T22–T24；D：T07、T08、T25）；F 区真机验收 T06/T32/T33/T34 待用户预约 PICO 窗口（U7）。

## 产品形态 / Product

NetSight MR 在 PICO Space Pro 的共享空间中显示**您自己电脑**的处理器、内存与可用 GPU 读数：打开应用即恢复已有配对，每 5 秒读取一次；断线时保留上次读数与时间，缺测传感器明确显示「暂无读数」，不伪造 0 或 100。配套无界面 Go 桥 `netdeck-bridge`（Windows/macOS/Linux）与同构 React Web 面板；另含头显自身网络诊断（Wi-Fi 关联/多链路、PICO 官方端点 1 MiB 可达性样本）。界面中英双语。

## 安全与配对生命周期 / Security & pairing lifecycle

- **T01（A）**：桥新增 `POST /api/v1/pair/revoke` 接 `RevokeToken`；重复认领按 client_name+平台作废旧会话；auto-pair 畸形 JSON 返回 400 且 `host_only` 默认 true（修复 fail-open 全 scope）。
- **T02（B）/ T03（C）**：客户端状态机分流 401（失效→清除→重配）与 403 `insufficient_scope`（保留会话，进入「版本/权限不匹配」态）；解析 pair 响应 scopes，缺 `host:read` 标记 legacy 宽权限；解除配对前 best-effort 调用 revoke，失败不阻塞本地清除；存储做 origin 校验；轮询加代际标记。
- **T13（A）**：`?token=` 查询参数仅限无法设头的 WS/MJPEG 端点并改为短期一次性 ticket；`/api/v1/host` 等业务 API 拒绝 query token；所有 JSON 响应加 `X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`；公开 health 去掉 `hostname`/`bridge_id`。
- **T14（A）**：默认监听环回 `127.0.0.1:9477`；用 `flag.Visit` 区分 `-listen` 显式设置与配置文件/默认值；显式 LAN 监听打印醒目警告；CORS 改为配置白名单；mDNS 仅在非环回监听时广播；启动日志配对码掩码。
- **T17（A）**：失败计数按源 IP 分桶并保留较小全局上限；配对码到期自动轮换/可本地查看；显式固定码 TTL 行为补测试；日志掩码。
- **T18（A）**：Windows 凭据/会话文件用限定当前用户的 DACL 或 DPAPI 保护（`store_windows.go`/`store_other.go` 构建标签）；macOS 测试与 Windows 交叉编译通过；Windows 真机 ACL 截图复核并入 T06。
- **T11（E）**：release 块默认不挂签名，`assembleRelease` 产出 unsigned APK（Vibe Lab 云签或维护者自有 keystore）；`-Pvibelab.localDebugSigning=true` 仅用 Android debug 证书出本机侧载包；`keystore.properties`/`*.jks`/`*.keystore` 与 `*.apk` 已忽略；显式 v2/v3 签名说明与 `apksigner verify` 步骤见提交与清单。

## 数据真实性与采样 / Honest telemetry

- **T15（A）**：CPU/内存采样 `Available=false` 时省略键或写 null，不再把 0/100 写入 device node、`/api/v1/devices` 与 WS 帧；Linux 缺 `MemAvailable` 返回零值且不计算 100%。
- **T16（A）**：`Collector.mu` 只保护缓存读写与 TTL；CPU 区间状态独立锁/singleflight；`system_profiler` 等子进程采样移到锁外；`lastSample` 完成时盖戳；新增并发采样测试与基准。

## 客户端体验 / Client UX（Android B · Web C）

- **T04（B/C）**：Android `BackHandler` 按页面/会话分发（History→Home；Settings→来源页；有会话 Pair→Settings/Home；仅 Home 与无会话 Pair 允许退出）；Web 补 Settings/Pair 的 Escape 回退。头显手柄 Y/B 逐级返回的真机留证并入 T06。
- **T05（B/C）**：无 scheme 输入按主机类型补 scheme（环回补 http、其余 https）；主 CTA 前探 `/api/v1/health`，失败显示「未检测到头显到电脑的通道」并给三条可复制路径（adb reverse / SSH 反向 / LAN）；首跑「如何连接」帮助与三步说明；`network_security_config.xml` 与文案同步。
- **T20/T21（B）**：字阶与 tabular 数值、深墨绿主色与双端 token 对齐、统一带轨道细进度、历史行高 44–48dp、本地化表头、`HH:mm:ss`、错误 `liveRegion=Assertive`、输入框边框与强对比、可见 hover、indeterminate 配对进度；连接页单一主 CTA + chevron 次级、取消回 Home、空状态三步、nav 通用地标、Globe 语言钮、窄窗图标化、地址 host:port 脱敏、「液态玻璃」开关语义修正、破坏性操作分组与间距。
- **T22/T23/T24（C）**：stale 测试 waitFor/多轮 flush 与变异验证、403 组件用例、历史 key 唯一、i18n 表头、switch `aria-labelledby`、60px 命中、forced-colors 进度轮廓；排版窄断点 `text-wrap:balance` 与字阶 token、统一仪表、紧凑历史、细滚动条、sticky 缝隙修复；断线 alert 卡（`role="alert"`、具体下一步、卡内重试）、IA 与玻璃语义、地址脱敏、破坏性分组。
- **T31（E 表与脚本；B/C 按表扩 key）**：`docs/I18N_KEYS.md` 对齐三端 42 个基线 key（含复合占位约定），`.github/scripts/i18n_check.py` 断言 key 集合/占位符/映射覆盖，9 个单测；B/C 第 1 轮新增 49 key 的集成并入队列与契约见 `docs/iterate/contracts/E-T31-i18n-key-table.md`。

## 路线收敛与原创命名 / Route B & original naming（D）

- **T07（D，默认路线 B，U1 已按工作流决策采用）**：删除不可达旧 HUD（`NetSightHudScreen`/`NetSightViewModel`/`OnboardingWizardView` 等）与旧 Web 壳（`App.tsx`/旧 components/engine/i18n/styles），入口直接挂载 `ComputerPanel`；E 区 T27 的 `entry_guard.py` 在 CI 守护「打包入口必须是 ComputerPanel」。历史由 Git 保留，提交可回退；归档分支如需可在集成阶段创建 `archive/legacy-hud`。
- **T08（D/B/C/E 按映射）**：按看板仓 `docs/IP_RENAME_MAP.md` 把第三方派生品牌词一次性替换为候选原创名 **Cyber Optics / 赛博光学** 与 **Metro Frost / 都市霜白**（另有 **OptiScan / 光鉴** 候选）；词表扫描 `.github/scripts/ip_word_audit.py` 已入 CI。**最终命名待用户确认（U3）**；E 区 README/docs/vibelab/素材口径已按当前产品名 NetSight MR 与候选名注释处理，提交说明标注待确认。
- **T25（D）**：旧 `NetDeckBridgeClient` 媒体/WS URL 与 Web 旧 `bridge/client.ts` 的长期 query token 路径随路线 B 删除关闭；路线 C 才需要 T13 ticket 改造。

## 合规、文档、素材与发布工程 / Compliance, docs, assets, release engineering（E）

- **T09（E 仓内可逆部分）**：打码 `docs/media/preview.webp`（50 帧，Vision OCR 人名/设备名 0 命中）入库；移除烤入旧品牌像素的 `optics-hud.png`、`onboarding-stage0.png` 与两张旧 banner；处置台账 `docs/MEDIA_PRIVACY_HANDOFF.md`。**未改写历史、未强推、未改 tag、未碰已发布 Release**；v0.2 Release 演示视频替换与历史召回属 U2。
- **T10（E）**：新增中英双语 `PRIVACY.md`（中文十节 + 英文全文），README 增加隐私章节；运营主体 `<operator-entity>` 与联系邮箱 `<contact-email>` 为占位，待 U6 提供并托管大陆可稳定访问的隐私 URL。
- **T12（E）**：`android/vibelab.yaml` 修复为恰好 1 个合法预设 tag、description 首行参赛前缀、`ai_tool` ≤10 字符预设、补 landscape/detail/videos/商店字段；以 `android/` 为工程根复跑检查器：T28 后 **PASS 20 · WARN 0 · FAIL 3**（3 个 FAIL 仅 T33 真机详情图缺失）。
- **T26（E）**：README 首屏收敛为当前入口真实截图、Quick Start/构建/Windows 段移出折叠、写明 5s/10s 轮询与隧道命令、`-discovery=false` 语义；`docs/PROTOCOL.md` 补 `--discovery`、`/api/v1/host`、`host:read`、`/api/v1/pair/revoke` 与 403 scope 语义；`skills/netsight/SKILL.md` 与 `docs/CONTEST_SUBMISSION_KIT.md` 口径对齐。
- **T27（E）**：CI 四作业加固；新增 `ip_word_audit.py`（第三方词表）、`entry_guard.py`（路线 B 入口守卫）、`test_count_reconcile.py`（Web/Android 测试计数与关键用例对账）；Windows 目标补 `-ldflags="-s -w"` 与 telemetry compile-only 步骤；PR #1 30 条 inline + 3 条 issue triage 产出 `docs/pr1-triage.md`（回复草稿未发送，外部回复需授权）。
- **T28（E）**：重建商店素材 `android/assets/store/`（2560×1440 宽海报、1024 方海报、视频封面、1024 JPG 图标，均由 OCR 干净的当前面板画面与 R1001 图标合成，<0.25 MiB）；`docs/STORE_ASSETS_MANIFEST.md` 来源 SHA 台账；`asset_audit.py` + 11 单测；R1001 六层图标核对无缺口（make_icon 留白 20.7% PASS）。3 张真机详情图与视频归 T33（真机待验）。
- **T30（E）**：`docs/STORE_SUBMISSION_PACK.md` 中英商店描述/关键词/IARC 底稿/审核备注/复现环境 + CN/Global 账号、组织认证、分发协议、软著/App 备案、隐私 URL 办理清单（全部标注本人执行 U4/U6/U9）。
- **T29（E）**：本发布备料——全量测试与四平台桥构建、Android 双 APK、SHA256 清单、双语 release notes 与 Release 草稿/资产替换清单。

## 验证结果（E 工作树，2026-12-04）/ Verification

- Go：`go vet ./...` 与 `TMPDIR=/tmp/nse-tmp go test -race -count=1 ./...` 全绿（10 个含测试包 ok，含 server/pairing/store/telemetry）。
- Web：`npm test -- --run` 6 文件 **32/32 通过**；`npm run typecheck`（tsc --noEmit）0 错；`npm run build` 成功（125 模块）。
- Android：`:app:testDebugUnitTest :app:lintDebug :app:assembleDebug :app:assembleRelease --offline --max-workers=2` 结果见 `docs/release-v0.3.2-checklist.md`（T29 当次日志）。
- 仓内门禁：`zero_leak_audit.py` 221 文件通过；`i18n_check.py` + 9 单测通过；`asset_audit.py` + 11 单测通过；`vibelab_check.py android` PASS 20/WARN 0/FAIL 3（仅 T33 素材）。
- 跨分区预期红项（集成后清零）：E 分支不含 D 的 T07/T08 提交，故 E 树上 `entry_guard.py` 报旧栈路径、`ip_word_audit.py` 报旧词 121 处；合并 D 分支后应清零。E 分支 `i18n_check` 映射仅覆盖 E 基线 42 key，合并 B/C 新增 49 key 后须按 `E-T31-i18n-key-table.md` 扩表。

## 真机待验 / Device verification pending

T06（head 修复版 PICO Space Pro 走查：首跑配对中文、Home 三指标/GPU 缺测、12 条采样、设置两态、Y/B 返回、gaze hover、头显↔Windows 直连）、T32（PXRC 帧率/热稳/45 分钟 soak/冷启动/系统键/手眼权限）、T33（商店截图与 ≤3 分钟视频拍摄脱敏）均需用户预约设备窗口（U7，建议 12-18 前）；在拿到 head 真机证据前，不得把无头回放/旧构建截图表述为 head 真机证据（评审 B6）。

## 用户决策门 / User gates

U2 媒体泄露历史改写与 Release 资产替换授权；U3 原创命名确认与 v0.2 Release 标题处置；U4 雇主 COI 核查与参赛/推送授权；U5 正式 keystore 持有；U6 运营主体/邮箱/隐私 URL/开发者账号与资质；U7 真机窗口；U9 商店控制台终局提交。

## 校验和 / Checksums

E 分支 T29 流水线验证产物的 SHA-256 见 `docs/release-v0.3.2-checklist.md` 与本地 `release/SHA256SUMS.txt`（`release/` 已 gitignore，不入库）。正式 v0.3.2 Release 资产须在集成树上重新构建后生成新清单。
