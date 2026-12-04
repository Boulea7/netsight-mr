# E-T31 契约：三端面板文案 key 表与一致性脚本

- 日期：2026-12-04（E 区第 2 轮）
- 任务：T31（`NETSIGHT_BACKLOG.md` 第二节）
- E 区交付（本分支 `claude/ns-xr-E`，提交以 `T31:` 开头）：
  - `docs/I18N_KEYS.md`：42 个规范 key 的三端对照表 + 机器可读 JSON 映射块（脚本唯一数据源）+ 约定 + 集成待并入队列。
  - `.github/scripts/i18n_check.py`：纯标准库一致性门禁（Android `values/host_panel.xml` 英文、`values-zh-rCN/host_panel.xml` 中文、Web `web/src/ComputerPanel.tsx` 的 `strings.zh/en`）。
  - `.github/scripts/test_i18n_check.py`：9 个 unittest（解析、占位符、覆盖、变异夹具、真实工作树绿灯）。
  - `.github/workflows/ci.yml` audit 作业新增两步；`Makefile` 新增 `i18n-check` 目标并纳入 `make audit`。
- 验证（E 工作树）：`python3 .github/scripts/i18n_check.py` 退出 0；`python3 -m unittest discover -s .github/scripts -p 'test_i18n_check.py'` 9/9 通过；变异（给英文 XML 加一个未映射 key）脚本退出 1 并同时报 locale 缺 key 与映射未覆盖。

## 需要集成阶段 / B、C 区做的事（不在 E 分区文件范围内）

T31 任务卡约定「E（表与脚本）；B、C 改各自文案」。B/C 第 1 轮已在各自分支完成字符串新增且**未改动 E 基线既有文案值**（已逐值 diff 核对）：

1. **B 分支 `claude/ns-xr-B`（提交 T02/T04/T05/T20/T21）**：`android/app/src/main/res/values/host_panel.xml` 与 `values-zh-rCN/host_panel.xml` 从 42 key 增至 65 key，新增 23 个：
   `panel_channel_checking`、`panel_channel_missing`、`panel_channel_ready`、`panel_col_cpu`、`panel_col_gpu`、`panel_col_ram`、`panel_col_time`、`panel_error_scope`、`panel_forgetting`、`panel_help_adb_cmd`、`panel_help_adb_label`、`panel_help_intro`、`panel_help_ssh_cmd`、`panel_help_ssh_label`、`panel_help_tunnel_cmd`、`panel_help_tunnel_label`、`panel_how_to_connect`、`panel_language_short`、`panel_liquid_glass`、`panel_nav_landmark`、`panel_step_1`、`panel_step_2`、`panel_step_3`。
2. **C 分支 `claude/ns-xr-C`（提交 T03/T04/T05/T22/T23/T24）**：`web/src/ComputerPanel.tsx` 的 `strings.zh/en` 从 42 key 增至 68 key，新增 26 个：
   `addressHint`、`addressInvalid`、`addressMasked`、`channelHint`、`channelMissing`、`codeHint`、`codeIncomplete`、`commandAdb`、`commandSsh`、`commandTunnel`、`copied`、`copy`、`ctaNeedFields`、`glass`、`howToConnect`、`languageSwitch`、`navLabel`、`offlineNext`、`repair`、`scopeBody`、`scopeForm`、`scopeTitle`、`settings`、`step1`、`step2`、`step3`。
   另：C 已把历史表头硬编码 `'CPU'/'GPU'` 改为 `t.cpu/t.gpu`，与本表 `cpu`/`gpu` 行一致。
3. **集成动作**：A–D 分支合并到集成分支后，把上述 49 个新 key 按 `docs/I18N_KEYS.md` 第 4 节 JSON 的同一 schema 补成 mapping entries（B 的 `panel_*` 与 C 的 camelCase 多为同义成对，例如 `panel_how_to_connect`↔`howToConnect`、`panel_step_1..3`↔`step1..3`、`panel_help_adb_cmd`↔`commandAdb` 等；`panel_col_*`↔`received/cpu/ram/gpu` 表头语义），同步补第 3 节表格行；然后在合并树上跑 `python3 .github/scripts/i18n_check.py` 与该脚本 unittest，必须全绿。若合并后出现文案措辞漂移，以 `docs/I18N_KEYS.md` 表格的中英对齐目标为准，由 B/C 属主改各自源文件（E 不直接改 B/C 文件）。
4. **英文断行/字号**：T31 验收中的「英文单独调字号/断行截图」由 C 区 T23 的窄断点字阶与 320/348/360px 无头截图承担，真机 gaze/窄窗终验并入 F 区 T06。

## 不做的事

- 不修改 `android/app/src/main/res/values*/host_panel.xml`（B 区文件）与 `web/src/ComputerPanel.tsx`（C 区文件）；E 工作树保持 E 分支基线内容。
- 不把 F 区 `acceptance/scripts/ocr_media_audit.py` 纳入本任务（T27 已在 CI 预留缺失 skip 提示）。
