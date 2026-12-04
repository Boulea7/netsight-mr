# C 区第一轮交接（Web 新面板）— 2026-12-04

- 工作树：`/Users/ln/Developer/Personal/_wt/netsight/C`，分支 `claude/ns-xr-C`，基线 `adb0135`。
- 本轮 6 个提交（均只改 `web/` 下 C 区文件，无 Co-Authored-By 尾注，未推送）：
  - `7397fca` T03 Web 安全状态机（401 清除回 Pair；403 insufficient_scope 保留会话的版本/权限不匹配态；pair scopes 校验；`POST /api/v1/pair/revoke` best-effort；sessionStorage+内存态迁移校验；`web/src/bridge/__tests__/host.test.ts` 新增 17 例）。
  - `df88c7b` T04 Web Escape 逐级返回（History→Home、Settings→来源页、有会话 Pair→Settings；输入框内不拦截），5 个组件测试。
  - `5fa84bc` T05 首跑链路（`computerOrigin` 方案表：裸环回→http、裸远程→https、显式 http 仅环回；配对前 1.8s 探 `/api/v1/health`；通道缺失卡 + 三条可复制隧道命令 + 三步引导；「连接设置」改中性「设置」）。
  - `59faa11` T22 测试加固与细节（样本唯一 id key、表头 i18n、switch `aria-labelledby`、60px 命中、输入边框、forced-colors、bundle 旧路径 grep 为 0；stale 守卫删守卫变异验证变红后恢复）。
  - `e745109` T23 字阶/token、窄断点（580/360）、统一 `.panel-progress` 连续细进度（历史假条改真 `<progress>`）、历史行 46px、细滚动条、sticky 顶缝修复。
  - `92d7dd0` T24 IA 与 alert 卡（主 CTA+chevron 次级配对码、nav 通用标签、Globe+EN/中 语言钮、断线 alert 卡含具体下一步与卡内重试、液态玻璃开关 checked=玻璃语义、Settings 地址掩码 `maskHostAddress`、破坏性操作独立 danger-zone 降级样式）。
- 测试：`web/` 下 `npm test`（vitest run）7 文件 71/71 通过（基线 6 文件 32）；`npx tsc --noEmit` 0 错；`npm run build` 成功。
- 跨区契约对齐：
  - T01（A 区已提交 `cc46436`，契约见 A 工作树 `docs/iterate/contracts/A-T01.md`）：C 端 `revokeHostSession` 以 `Authorization: Bearer <token>` POST `/api/v1/pair/revoke`，不发 body token；任何失败都不阻塞本地清除。403 体 `error=="insufficient_scope"`（含 `required_scope`/`session_scopes`）按独立不匹配态处理。集成顺序 A 先合；A 未合时 revoke 404/网络错误被吞，不影响本地解除。
  - T05 三条隧道命令文案与 `docs/PROTOCOL.md`、`README.md` 现有命令一致（`spacepro netdeck tunnel --port 9477`、`adb reverse tcp:9477 tcp:9477`、`ssh -N -R 9477:127.0.0.1:9477 spacepro`）；T26（E）更新文档时请保持同一字符串。
  - T31（E 拥有 key 对照表/脚本）：C 区文案仍为 `web/src/ComputerPanel.tsx` 内联 `strings.zh/en`；已加测试断言两语言 key 集合完全一致，本轮新增 key（settings/navLabel/glass/scope*/howToConnect/channel*/step*/command*/copy/copied/languageSwitch/offlineNext/addressMasked/repair 等）均中英成对。E 的 `docs/I18N_KEYS.md`/`scripts/i18n_check.py` 可直接以该 key 集合为 C 端基准；B 区 `host_panel.xml` 需与这些 key 对齐。
  - T08：C 区五个任务文件经 IP 词表（含异体字）扫描 0 命中，无需改名。
- 截图证据（无头 Chromium + 构建产物 + mock 夹具，夹具主机名为虚构 `Fixture Office PC`，无真实 PII）：`/tmp/netsight-c-shots/t24-pair-zh-{320,360,940}.png`、`t24-help-360.png`、`t24-pair-en-940.png`、`t23-home-zh-{940,360}.png`、`t23-history-zh-{940,360}.png`、`t24-settings-zh-940.png`、`t24-offline-alert-940.png`；脚本 `/tmp/netsight-c-shots/shot.mjs`；11 张均 0 pageerror。`/tmp` 可能被清理，F 区 T33 真机/无头截图战役可重新生成。
- 仍待：T31 的 C 区按 E 对照表做最终 key 对齐（当前 parity 已保证）；T04/T05 的头显真机部分（手柄 Y/B 返回、隧道 E2E、gaze hover）归 F/T06，本轮只完成 Web 侧与 JVM/Web 测试。
