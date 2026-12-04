# NetSight 面板三端文案 Key 对照表（T31）

- 日期：2026-12-04（E 区第 2 轮）
- 分区：E（本表与一致性脚本的唯一 owner）；Android `host_panel.xml` 文案归 B 区，Web `ComputerPanel.tsx` 内联 strings 归 C 区，B/C 按本表在各自分支改字符串
- 对应任务：`docs/iterate/NETSIGHT_BACKLOG.md` T31（三端面板文案 key 对照表与一致性校验）；关联 T20/T21（B）、T22–T24（C）
- 校验脚本：`.github/scripts/i18n_check.py`（纯标准库；单元测试 `.github/scripts/test_i18n_check.py`），已接入 `.github/workflows/ci.yml` audit 作业与 `make audit`（`i18n-check` 目标）

## 1. 对齐范围

| 端 | 文件 | 语言机制 |
| --- | --- | --- |
| Android（英文默认） | `android/app/src/main/res/values/host_panel.xml` | Android 资源 `@string/panel_*`，默认 `values/` 为英文 |
| Android（简体中文） | `android/app/src/main/res/values-zh-rCN/host_panel.xml` | `values-zh-rCN` 为中文 |
| Web | `web/src/ComputerPanel.tsx` | 文件内 `const strings = { zh: {...}, en: {...} }`，`Language = keyof typeof strings` |

旧 `ui/i18n/NetSightI18n.kt` 随 T07 路线 B（D 区已提交删除旧 HUD/旧 Web 壳）处置，不在本表范围。`headset_network.xml`（头显网络诊断页）是独立页面资源，后续可按同一脚本模式纳入。

## 2. 运行校验

```bash
# 三端 key 集合 / 占位符 / 映射覆盖一致性
python3 .github/scripts/i18n_check.py
# 带 JSON 输出
python3 .github/scripts/i18n_check.py --json
# 脚本自身的单元测试（含变异夹具与真实工作树绿灯断言）
python3 -m unittest discover -s .github/scripts -p 'test_i18n_check.py' -v
```

退出码：`0` 一致；`1` 发现不一致（缺 key、占位符不匹配、映射未覆盖/重复、映射指向不存在的 key）；`2` 用法或 IO 错误。

## 3. Key 对照表（集成分支全量：70 个 Android key / 68 个 Web key）

命名差异是历史形成的：Android 用 `panel_` 前缀的资源名，Web 用 camelCase 短 key；下表 `id` 是集成时建议的规范语义 id。复合行说明两端拼装方式不同，不要求逐字同构。第 1–42 行为 E 区 T31 初版表；第 3.1 节为集成 A–E 合并后按 `docs/iterate/contracts/E-T31-i18n-key-table.md` 第 3 节队列并入的 B/C 新 key 与别名/平台独有条目。机器可读全量映射以第 4 节 JSON（76 条 entry）为准。

| 规范 id | Android key | Web key | 中文文案（对齐目标） | English copy (alignment target) | 备注 |
| --- | --- | --- | --- | --- | --- |
| `home` | `panel_home` | `home` | 我的电脑 | My computer |  |
| `connect` | `panel_connect` | `link` | 连接电脑 | Connect a computer |  |
| `local_hint` | `panel_local_hint` | `localHint` | 在电脑上打开 NetSight 伴侣，然后通过已有的 USB 或无线通道连接。 | Open the NetSight companion on your computer, then use its existing USB or wireless connection. |  |
| `local` | `panel_local` | `local` | 连接此电脑 | Connect this computer |  |
| `code_mode` | `panel_other` | `codeMode` | 使用配对码 | Use a pairing code |  |
| `remote_hint` | `panel_remote_hint` | `manualHint` | 输入电脑上 NetSight 伴侣的 HTTPS 地址，以及它显示的六位配对码。 | Enter the HTTPS address and six-digit code shown by the NetSight companion on your computer. |  |
| `address` | `panel_address` | `address` | 伴侣地址 | Companion address |  |
| `code` | `panel_code` | `code` | 六位配对码 | Six-digit code |  |
| `pair` | `panel_pair` | `pair` | 配对并连接 | Pair and connect |  |
| `use_local` | `panel_tunnel` | `useLocal` | 使用已连接的电脑 | Use the connected computer |  |
| `loading` | `panel_loading` | `waiting` | 正在连接… | Connecting… | 连接中/Connecting 状态文案 |
| `waiting_reading` | `panel_waiting` | `reading` | 正在读取电脑状态… | Reading computer status… |  |
| `error_network` | `panel_error_network` | `network` | 无法连接。请确认电脑上的伴侣正在运行，并检查连接通道。 | Cannot connect. Check that the companion is running and the connection is available. |  |
| `error_code` | `panel_error_code` | `invalidCode` | 配对码已失效或不正确。请查看电脑上的最新配对码。 | Check the current pairing code on your computer and try again. | 中文措辞两端略有差异，以本表 Android 文案为对齐目标 |
| `error_limit` | `panel_error_limit` | `limit` | 尝试次数较多，请稍后使用新的配对码重试。 | Too many attempts. Wait a moment and try again with a fresh code. |  |
| `error_expired` | `panel_error_expired` | `expired` | 配对已失效，请重新连接这台电脑。 | Your pairing has expired. Connect this computer again. |  |
| `error_address` | `panel_error_address` | `invalid` | 请输入完整的 HTTPS 地址。本机通道可使用 http://127.0.0.1:9477。 | Enter an HTTPS address. A local tunnel can use http://127.0.0.1:9477. | Android 含完整 scheme/环回示例；Web 为短提示，T05 后由 addressHint/codeHint 补内联校验 |
| `error_data` | `panel_error_data` | —（Android 独有） | 伴侣未返回可用的电脑状态。请检查伴侣版本后重试。 | The companion did not return computer readings. Check its version and retry. | Android 独有：伴侣返回不可用状态；Web 将同类失败归入 network/错误态 |
| `live` | `panel_live` | `live` | 已连接 | Connected |  |
| `offline` | `panel_offline` | `offline` | 连接中断 | Connection lost |  |
| `retry` | `panel_retry` | `retry` | 重试 | Retry |  |
| `last_updated` | `panel_last` | `updated` | 上次更新 %1$s | Last updated %1$s | 复合：Android 模板含 %1$s 时间；Web 用 updated 标签 + 独立 time 节点 |
| `cpu` | `panel_cpu` | `cpu` | 处理器 | Processor | Web 历史表头在 E 基线曾硬编码 'CPU'/'GPU'，C 区 T22 已改为 t.cpu/t.gpu |
| `ram` | `panel_ram` | `ram` | 内存 | Memory |  |
| `gpu` | `panel_gpu` | `gpu` | 图形处理器 | Graphics | 同 cpu 行 |
| `unavailable` | `panel_unavailable` | `unavailable` | 暂无读数 | No data |  |
| `ram_detail` | `panel_ram_detail` | `used` + `of`（复合） | 已用 %1$s GiB，共 %2$s GiB | %1$s GiB of %2$s GiB used | 复合：Android 模板「已用 %1$s GiB，共 %2$s GiB」；Web 用 used/of 两个标签在 JSX 中拼装 |
| `settings` | `panel_settings` | `settings` | 设置 | Settings | T05/T21 起两端统一为中性「设置/Settings」（B 提交 `ae7d7e0` 已改 XML 值）；旧 Web 死键 `options`（连接设置/Connection settings，无 JSX 引用）由 `legacy_options_deprecated` 条目以 `android: null` 覆盖，保留字典与 parity 测试 |
| `forget` | `panel_forget` | `forget` | 解除配对 | Unpair |  |
| `forget_ask` | `panel_forget_ask` | `confirm` | 要移除这台电脑的配对吗？ | Remove the pairing for this computer? |  |
| `done` | `panel_done` | `done` | 完成 | Done |  |
| `cancel` | `panel_cancel` | `cancel` | 取消 | Cancel |  |
| `overview` | `panel_overview` | `metrics` | 系统状态 | System status |  |
| `change` | `panel_change` | `change` | 更换电脑 | Change computer |  |
| `stale` | `panel_stale` | `stale` | 以下为上次读取的状态。 | Showing the last available readings. |  |
| `reduce_transparency` | `panel_reduce_transparency` | `reduced` | 减少透明度 | Reduce transparency |  |
| `system_display` | `panel_system_display` | `follows` | 已跟随设备设置 | Following device settings |  |
| `history` | `panel_history` | `history` | 最近采样 | Recent samples |  |
| `history_scope` | `panel_history_scope` | `historyScope` | 保留本次连接最近 12 次记录，最新的在上方。 | The latest 12 records from this connection, newest first. |  |
| `back_live` | `panel_back_live` | `backLive` | 返回系统状态 | Back to status |  |
| `received` | `panel_received` | `received` | 读取时间 | Time | 旧表头标签键；T20 后 Android 历史表头改用 `panel_col_time`（见 3.1 别名行），本键仍保留在 XML 中并继续映射 Web `received` |
| `missed` | `panel_missed` | `missed` | 未收到采样 | No sample received |  |

### 3.1 集成并入的 B/C 新 key（T31 集成扩展，2026-12-04）

下列行对应第 4 节 JSON 中第 43–76 条 entry。平台独有键以 `—（Android 独有）`/`—（Web 独有）` 表示；表头别名用 `web: null` 条目覆盖（脚本要求每个 Web key 仅被一条 entry 覆盖，而 `cpu/ram/gpu/received` 已由第 3 节主行映射）。

| 规范 id | Android key | Web key | 中文文案（对齐目标） | English copy (alignment target) | 备注 |
| --- | --- | --- | --- | --- | --- |
| `legacy_options_deprecated` | —（Android 无） | `options` | 连接设置 | Connection settings | C 侧旧键，当前无 JSX 引用；保留以维持 Web 中英 key 集合与测试，后续可由 C 区删除 |
| `error_scope` | `panel_error_scope` | `scopeTitle` + `scopeBody` + `scopeForm`（复合） | 权限不匹配单串（Android）/ 标题+正文+表单态（Web） | permission mismatch single string / title+body+form | B 用一条 `panel_error_scope` 覆盖 Home 告警卡与配对失败；C 拆三键；同源契约见 A-T01/B-T02 |
| `scope_repair` | —（Android 无） | `repair` | 重新配对 | Pair again | C  scope 卡内动作；Android 同卡用 `panel_retry` |
| `copy_buttons` | —（Android 无） | `copy` + `copied`（复合） | 复制 / 已复制 | Copy / Copied | Android 命令行用 `SelectionContainer` 直接可选，无复制按钮 |
| `address_masked` | —（Android 无） | `addressMasked` | 伴侣地址已隐藏 | Companion address hidden | Android 设置页以掩码文本展示地址，无独立 key |
| `offline_next` | —（Android 无） | `offlineNext` | 请在电脑上打开 NetSight 伴侣，并检查头显到电脑的通道（隧道或局域网）。 | Open the NetSight companion on the computer and check the headset-to-computer channel (tunnel or LAN). | Web 断线 alert 卡内具体下一步；Android 断线卡复用 `panel_error_network` |
| `language_switch_aria` | —（Android 无） | `languageSwitch` | English（中文界面按钮 aria） | 简体中文（英文界面按钮 aria） | 语言钮 aria-label；Android 按钮可见短标为 `panel_language_short`（`EN/中`） |
| `forgetting` | `panel_forgetting` | —（Web 独有无） | 正在解除配对… | Removing pairing… | Android 解除配对进行态 |
| `channel_checking` | `panel_channel_checking` | — | 正在检测到头显到电脑的通道… | Checking the channel to the computer… | Android 首跑通道检测态 |
| `channel_ready` | `panel_channel_ready` | — | 已检测到电脑通道 · 可一键配对 | Channel to the computer is ready · one-tap pairing available | Android 通道就绪态 |
| `channel_missing` | `panel_channel_missing` | `channelMissing` + `channelHint`（复合） | 未检测到头显到电脑的通道 + 指引长文 | No headset-to-computer channel detected + hint | B 把标题与指引合为一条；C 拆标题/正文 |
| `col_time_alias` | `panel_col_time` | —（别名 → `received`） | 时间 | Time | 紧凑表头；与 `panel_received`/Web `received` 同义 |
| `col_cpu_alias` | `panel_col_cpu` | —（别名 → `cpu`） | CPU | CPU | 紧凑表头短名 |
| `col_ram_alias` | `panel_col_ram` | —（别名 → `ram`） | 内存 | Memory | 紧凑表头短名 |
| `col_gpu_alias` | `panel_col_gpu` | —（别名 → `gpu`） | GPU | GPU | 紧凑表头短名 |
| `how_to_connect` | `panel_how_to_connect` | `howToConnect` | 如何连接 | How to connect |  |
| `help_intro` | `panel_help_intro` | — | 在电脑上执行以下任一命令。桥默认监听 9477 端口，命令会把该端口转发到头显的环回地址。 | Run one of these on the computer. The bridge listens on port 9477; the command forwards that port to the headset loopback. | Android 帮助区引言；Web 帮助组件无对应字典键 |
| `help_tunnel_label` | `panel_help_tunnel_label` | `commandTunnel` | 隧道工具（推荐）/ 隧道工具 | Tunnel tool (recommended) / Tunnel tool | 标签语义一致，平台微调 |
| `help_tunnel_cmd` | `panel_help_tunnel_cmd` | —（不可翻译常量） | `spacepro netdeck tunnel --port 9477` | 同左 | Web 同名命令内联在 `TUNNEL_COMMANDS`，不进 strings；跨端一致性由契约与测试钉住 |
| `help_adb_label` | `panel_help_adb_label` | `commandAdb` | ADB 反向 | ADB reverse |  |
| `help_adb_cmd` | `panel_help_adb_cmd` | —（不可翻译常量） | `adb reverse tcp:9477 tcp:9477` | 同左 | 四表面同一字符串 |
| `help_ssh_label` | `panel_help_ssh_label` | `commandSsh` | SSH 反向 | SSH reverse |  |
| `help_ssh_cmd` | `panel_help_ssh_cmd` | —（不可翻译常量） | `ssh -fN -R 9477:127.0.0.1:9477 spacepro` | 同左 | Android 展示后台变体 `-fN`；Web 可复制行用前台 `-N`（组件测试钉死）；均为有效形态，见 C-T31 契约第 4 节 |
| `language_short` | `panel_language_short` | —（Web 短标硬编码 `EN`/`中`） | EN/中 | EN/中 | Globe 图标 + 短标按钮 |
| `nav_landmark` | `panel_nav_landmark` | `navLabel` | 面板操作 | Panel actions | nav 地标 aria |
| `liquid_glass` | `panel_liquid_glass` | `glass` | 液态玻璃 | Liquid glass | 玻璃开关可见标签 |
| `step_1` | `panel_step_1` | `step1` | 两端三步引导（措辞平台微调，语义一致） | three-step guidance | 文案以第 6.2 节/C 表为 canonical；B 为更短句式，key 映射与中英 parity 由门禁覆盖 |
| `step_2` | `panel_step_2` | `step2` | 同上 | 同上 |  |
| `step_3` | `panel_step_3` | `step3` | 同上 | 同上 |  |
| `hint_address` | `panel_hint_address` | `addressHint` | 地址格式常驻提示 | address format hint | T31 新增 |
| `hint_address_invalid` | `panel_hint_address_invalid` | `addressInvalid` | 地址非法内联错误 | invalid address inline error |  |
| `hint_code` | `panel_hint_code` | `codeHint` | 六位码常驻提示 | code format hint |  |
| `hint_code_incomplete` | `panel_hint_code_incomplete` | `codeIncomplete` | 还需 `%1$d` 位 / `{n}` 位 | `%1$d` more / `{n}` more | 占位模板按端约定；脚本只校验同端中英占位一致 |
| `hint_cta_need_fields` | `panel_hint_cta_need_fields` | `ctaNeedFields` | 主 CTA 禁用原因 | CTA disabled reason |  |

## 4. 机器可读映射（脚本唯一数据源）

`i18n_check.py` 解析下面的 JSON 块并断言：两个 Android XML 的 key 集合与 `%n$s` 占位符一致；Web `zh/en` 字典 key 集合一致；每个 Android/Web key 都被且仅被一条 entry 覆盖；entry 引用的 key 在源文件中存在。新增/改名文案时必须同时更新源文件与本块。

```json
{
  "version": 1,
  "task": "T31",
  "entries": [
    {
      "id": "home",
      "android": "panel_home",
      "web": "home"
    },
    {
      "id": "connect",
      "android": "panel_connect",
      "web": "link"
    },
    {
      "id": "local_hint",
      "android": "panel_local_hint",
      "web": "localHint"
    },
    {
      "id": "local",
      "android": "panel_local",
      "web": "local"
    },
    {
      "id": "code_mode",
      "android": "panel_other",
      "web": "codeMode"
    },
    {
      "id": "remote_hint",
      "android": "panel_remote_hint",
      "web": "manualHint"
    },
    {
      "id": "address",
      "android": "panel_address",
      "web": "address"
    },
    {
      "id": "code",
      "android": "panel_code",
      "web": "code"
    },
    {
      "id": "pair",
      "android": "panel_pair",
      "web": "pair"
    },
    {
      "id": "use_local",
      "android": "panel_tunnel",
      "web": "useLocal"
    },
    {
      "id": "loading",
      "android": "panel_loading",
      "web": "waiting"
    },
    {
      "id": "waiting_reading",
      "android": "panel_waiting",
      "web": "reading"
    },
    {
      "id": "error_network",
      "android": "panel_error_network",
      "web": "network"
    },
    {
      "id": "error_code",
      "android": "panel_error_code",
      "web": "invalidCode"
    },
    {
      "id": "error_limit",
      "android": "panel_error_limit",
      "web": "limit"
    },
    {
      "id": "error_expired",
      "android": "panel_error_expired",
      "web": "expired"
    },
    {
      "id": "error_address",
      "android": "panel_error_address",
      "web": "invalid"
    },
    {
      "id": "error_data",
      "android": "panel_error_data",
      "web": null
    },
    {
      "id": "live",
      "android": "panel_live",
      "web": "live"
    },
    {
      "id": "offline",
      "android": "panel_offline",
      "web": "offline"
    },
    {
      "id": "retry",
      "android": "panel_retry",
      "web": "retry"
    },
    {
      "id": "last_updated",
      "android": "panel_last",
      "web": "updated"
    },
    {
      "id": "cpu",
      "android": "panel_cpu",
      "web": "cpu"
    },
    {
      "id": "ram",
      "android": "panel_ram",
      "web": "ram"
    },
    {
      "id": "gpu",
      "android": "panel_gpu",
      "web": "gpu"
    },
    {
      "id": "unavailable",
      "android": "panel_unavailable",
      "web": "unavailable"
    },
    {
      "id": "ram_detail",
      "android": "panel_ram_detail",
      "web": [
        "used",
        "of"
      ]
    },
    {
      "id": "settings",
      "android": "panel_settings",
      "web": "settings"
    },
    {
      "id": "forget",
      "android": "panel_forget",
      "web": "forget"
    },
    {
      "id": "forget_ask",
      "android": "panel_forget_ask",
      "web": "confirm"
    },
    {
      "id": "done",
      "android": "panel_done",
      "web": "done"
    },
    {
      "id": "cancel",
      "android": "panel_cancel",
      "web": "cancel"
    },
    {
      "id": "overview",
      "android": "panel_overview",
      "web": "metrics"
    },
    {
      "id": "change",
      "android": "panel_change",
      "web": "change"
    },
    {
      "id": "stale",
      "android": "panel_stale",
      "web": "stale"
    },
    {
      "id": "reduce_transparency",
      "android": "panel_reduce_transparency",
      "web": "reduced"
    },
    {
      "id": "system_display",
      "android": "panel_system_display",
      "web": "follows"
    },
    {
      "id": "history",
      "android": "panel_history",
      "web": "history"
    },
    {
      "id": "history_scope",
      "android": "panel_history_scope",
      "web": "historyScope"
    },
    {
      "id": "back_live",
      "android": "panel_back_live",
      "web": "backLive"
    },
    {
      "id": "received",
      "android": "panel_received",
      "web": "received"
    },
    {
      "id": "missed",
      "android": "panel_missed",
      "web": "missed"
    },
    {
      "id": "legacy_options_deprecated",
      "android": null,
      "web": "options"
    },
    {
      "id": "scope_repair",
      "android": null,
      "web": "repair"
    },
    {
      "id": "copy_buttons",
      "android": null,
      "web": [
        "copy",
        "copied"
      ]
    },
    {
      "id": "address_masked",
      "android": null,
      "web": "addressMasked"
    },
    {
      "id": "offline_next",
      "android": null,
      "web": "offlineNext"
    },
    {
      "id": "language_switch_aria",
      "android": null,
      "web": "languageSwitch"
    },
    {
      "id": "error_scope",
      "android": "panel_error_scope",
      "web": [
        "scopeTitle",
        "scopeBody",
        "scopeForm"
      ]
    },
    {
      "id": "forgetting",
      "android": "panel_forgetting",
      "web": null
    },
    {
      "id": "channel_checking",
      "android": "panel_channel_checking",
      "web": null
    },
    {
      "id": "channel_ready",
      "android": "panel_channel_ready",
      "web": null
    },
    {
      "id": "channel_missing",
      "android": "panel_channel_missing",
      "web": [
        "channelMissing",
        "channelHint"
      ]
    },
    {
      "id": "col_time_alias",
      "android": "panel_col_time",
      "web": null
    },
    {
      "id": "col_cpu_alias",
      "android": "panel_col_cpu",
      "web": null
    },
    {
      "id": "col_ram_alias",
      "android": "panel_col_ram",
      "web": null
    },
    {
      "id": "col_gpu_alias",
      "android": "panel_col_gpu",
      "web": null
    },
    {
      "id": "how_to_connect",
      "android": "panel_how_to_connect",
      "web": "howToConnect"
    },
    {
      "id": "help_intro",
      "android": "panel_help_intro",
      "web": null
    },
    {
      "id": "help_tunnel_label",
      "android": "panel_help_tunnel_label",
      "web": "commandTunnel"
    },
    {
      "id": "help_tunnel_cmd",
      "android": "panel_help_tunnel_cmd",
      "web": null
    },
    {
      "id": "help_adb_label",
      "android": "panel_help_adb_label",
      "web": "commandAdb"
    },
    {
      "id": "help_adb_cmd",
      "android": "panel_help_adb_cmd",
      "web": null
    },
    {
      "id": "help_ssh_label",
      "android": "panel_help_ssh_label",
      "web": "commandSsh"
    },
    {
      "id": "help_ssh_cmd",
      "android": "panel_help_ssh_cmd",
      "web": null
    },
    {
      "id": "language_short",
      "android": "panel_language_short",
      "web": null
    },
    {
      "id": "nav_landmark",
      "android": "panel_nav_landmark",
      "web": "navLabel"
    },
    {
      "id": "liquid_glass",
      "android": "panel_liquid_glass",
      "web": "glass"
    },
    {
      "id": "step_1",
      "android": "panel_step_1",
      "web": "step1"
    },
    {
      "id": "step_2",
      "android": "panel_step_2",
      "web": "step2"
    },
    {
      "id": "step_3",
      "android": "panel_step_3",
      "web": "step3"
    },
    {
      "id": "hint_address",
      "android": "panel_hint_address",
      "web": "addressHint"
    },
    {
      "id": "hint_address_invalid",
      "android": "panel_hint_address_invalid",
      "web": "addressInvalid"
    },
    {
      "id": "hint_code",
      "android": "panel_hint_code",
      "web": "codeHint"
    },
    {
      "id": "hint_code_incomplete",
      "android": "panel_hint_code_incomplete",
      "web": "codeIncomplete"
    },
    {
      "id": "hint_cta_need_fields",
      "android": "panel_hint_cta_need_fields",
      "web": "ctaNeedFields"
    }
  ]
}
```

## 5. 文案与断行约定

1. Android 模板占位符统一 `%1$s`、`%2$s`（位置参数）；Web 不使用占位符，时间/数值由 `Intl.DateTimeFormat`/`Intl.NumberFormat` 格式化后在 JSX 中拼装（见 `panel_last`/`panel_ram_detail` 两行）。
2. 英文文案按短按钮/窄窗调字号与断行：按钮命中尺寸不小于 56/60dp（Android）与 60px（Web）；H1 使用 `text-wrap: balance` 与窄断点字阶（C 区 T23 已在 C 分支落地，集成后以 320/348/360px 无头截图复核）。
3. 主按钮旁的地址格式与 6 位码内联校验提示由 B/C 的 T05/T21/T24 新增 key 承担（见第 6 节队列），不得只用长错误句。
4. 所有面向用户文案必须中英成对；新增 key 时两个 Android XML 与 Web `zh/en` 四个字典同步添加，否则本脚本变红。
5. 文案中不得出现第三方派生品牌词（词表见 `.github/scripts/ip_word_audit.py`）或真实人名/设备名/IP/序列号（见 `.github/scripts/zero_leak_audit.py`）。

## 6. 集成待并入队列（B/C 第 1 轮已在各自分支提交，合并后必须扩展本映射）

> **集成完成（2026-12-04，集成分支 `claude/ns-xr-iterate`）**：A–E 五区已按序 `--no-ff` 合并；第 6.1/6.2 节列出的 28 个 B key 与 26 个 C key 已全部按第 4 节同一 schema 补入映射（JSON 共 76 条 entry，覆盖 Android 70/70、Web 68/68），`python3 .github/scripts/i18n_check.py` 退出 0，`test_i18n_check.py` 9/9 通过。结构项处置：`panel_settings` 改指中性 `settings`，旧 Web 死键 `options` 以 `legacy_options_deprecated`（`android: null`）覆盖；`panel_col_*` 表头别名以 `web: null` 条目覆盖；`panel_error_scope` 复合映射 C 的 `scopeTitle/scopeBody/scopeForm`，`repair`/`copy`/`copied`/`addressMasked`/`offlineNext`/`languageSwitch` 列为 Web 独有；三条命令常量的 Android XML key 以 `web: null` 收录（Web 内联 `TUNNEL_COMMANDS`，跨端一致性由组件测试与契约钉住）。下文队列原文保留作为并入来源记录。

以下 key 在 E 基线尚不存在，故不在第 4 节 JSON 中；集成 A–D 分支后，由集成阶段（或 E 区下一轮）把它们按同一格式补入 JSON 与第 3 节表格，并让 `i18n_check.py` 在合并树上复跑绿灯。跨区接缝说明另见 `docs/iterate/contracts/E-T31-i18n-key-table.md`。

### 6.1 B 区 `host_panel.xml` 新增 23 key（T02/T04/T05/T20/T21）

- `panel_channel_checking` — EN: Checking the channel to the computer… / ZH: 正在检测到头显到电脑的通道…
- `panel_channel_missing` — EN: No channel from the headset to the computer was detected. Start the NetSight companion on the computer and set up one of the paths below. / ZH: 未检测到头显到电脑的通道。请在电脑上启动 NetSight 伴侣，并按下方任一方式建立连接。
- `panel_channel_ready` — EN: Channel to the computer is ready · one-tap pairing available / ZH: 已检测到电脑通道 · 可一键配对
- `panel_col_cpu` — EN: CPU / ZH: CPU
- `panel_col_gpu` — EN: GPU / ZH: GPU
- `panel_col_ram` — EN: Memory / ZH: 内存
- `panel_col_time` — EN: Time / ZH: 时间
- `panel_error_scope` — EN: The companion on this computer uses a different permission set. Update the NetSight companion on the computer to the latest version, then retry or pair again. / ZH: 电脑上的伴侣与本面板的权限要求不匹配。请把电脑上的 NetSight 伴侣更新到最新版本，然后重试或重新配对。
- `panel_forgetting` — EN: Removing pairing… / ZH: 正在解除配对…
- `panel_help_adb_cmd` — EN: adb reverse tcp:9477 tcp:9477 / ZH: adb reverse tcp:9477 tcp:9477
- `panel_help_adb_label` — EN: ADB reverse / ZH: ADB 反向
- `panel_help_intro` — EN: Run one of these on the computer. The bridge listens on port 9477; the command forwards that port to the headset loopback. / ZH: 在电脑上执行以下任一命令。桥默认监听 9477 端口，命令会把该端口转发到头显的环回地址。
- `panel_help_ssh_cmd` — EN: ssh -fN -R 9477:127.0.0.1:9477 spacepro / ZH: ssh -fN -R 9477:127.0.0.1:9477 spacepro
- `panel_help_ssh_label` — EN: SSH reverse / ZH: SSH 反向
- `panel_help_tunnel_cmd` — EN: spacepro netdeck tunnel --port 9477 / ZH: spacepro netdeck tunnel --port 9477
- `panel_help_tunnel_label` — EN: Tunnel tool (recommended) / ZH: 隧道工具（推荐）
- `panel_how_to_connect` — EN: How to connect / ZH: 如何连接
- `panel_language_short` — EN: EN/中 / ZH: EN/中
- `panel_liquid_glass` — EN: Liquid glass / ZH: 液态玻璃
- `panel_nav_landmark` — EN: Panel actions / ZH: 面板操作
- `panel_step_1` — EN: Start the NetSight companion on your computer. / ZH: 在电脑上启动 NetSight 伴侣。
- `panel_step_2` — EN: Connect the channel with USB, adb reverse or an SSH tunnel. / ZH: 通过 USB、adb 反向或 SSH 隧道建立连接通道。
- `panel_step_3` — EN: Tap “Connect this computer”, or use a six-digit pairing code over LAN. / ZH: 点击「连接此电脑」，或在局域网使用六位配对码。

### 6.2 C 区 `ComputerPanel.tsx` 新增 26 key（T03/T04/T05/T22/T23/T24）

- `addressHint` — ZH: 可填主机名或完整地址，例如 127.0.0.1:9477、pc.example:9477；远程主机默认使用 HTTPS。 / EN: Use a host name or full address, e.g. 127.0.0.1:9477 or pc.example:9477. Remote hosts use HTTPS by default.
- `addressInvalid` — ZH: 地址格式不正确：请输入主机名或完整地址（如 127.0.0.1:9477 或 https://pc.example:9477），不要带路径。 / EN: Invalid address: enter a host name or full address such as 127.0.0.1:9477 or https://pc.example:9477, without a path.
- `addressMasked` — ZH: 伴侣地址已隐藏 / EN: Companion address hidden
- `channelHint` — ZH: 请先在电脑上启动 NetSight 伴侣（默认端口 9477），再用下面任一种方式打通头显到电脑的通道，然后回到本页连接 127.0.0.1:9477。 / EN: Start the NetSight companion on the computer first (default port 9477), open a channel from the headset to the computer with one of the options below, then connect to 127.0.0.1:9477 on this page.
- `channelMissing` — ZH: 未检测到头显到电脑的通道 / EN: No headset-to-computer channel detected
- `codeHint` — ZH: 输入电脑上 NetSight 伴侣界面显示的 6 位数字配对码。 / EN: Enter the six-digit code shown in the NetSight companion on your computer.
- `codeIncomplete` — ZH: 配对码为 6 位数字，还需输入 {n} 位。 / EN: The code is six digits; {n} more to enter.
- `commandAdb` — ZH: ADB 反向 / EN: ADB reverse
- `commandSsh` — ZH: SSH 反向 / EN: SSH reverse
- `commandTunnel` — ZH: 隧道工具 / EN: Tunnel tool
- `copied` — ZH: 已复制 / EN: Copied
- `copy` — ZH: 复制 / EN: Copy
- `ctaNeedFields` — ZH: 填写有效的伴侣地址和 6 位配对码后，即可配对。 / EN: Enter a valid companion address and the six-digit code to enable pairing.
- `glass` — ZH: 液态玻璃 / EN: Liquid glass
- `howToConnect` — ZH: 如何连接 / EN: How to connect
- `languageSwitch` — ZH: English / EN: 简体中文
- `navLabel` — ZH: 面板操作 / EN: Panel actions
- `offlineNext` — ZH: 请在电脑上打开 NetSight 伴侣，并检查头显到电脑的通道（隧道或局域网）。 / EN: Open the NetSight companion on the computer and check the headset-to-computer channel (tunnel or LAN).
- `repair` — ZH: 重新配对 / EN: Pair again
- `scopeBody` — ZH: 这台电脑上的 NetSight 伴侣没有授予读取电脑指标所需的权限。会话已保留；请在电脑上更新 NetSight 伴侣后重新配对。 / EN: The NetSight companion on this computer did not grant the scope needed to read host metrics. Your session is kept. Update the NetSight companion on the computer, then pair again.
- `scopeForm` — ZH: 伴侣权限不匹配，请更新电脑上的 NetSight 伴侣后重试。 / EN: Companion scope mismatch. Update the NetSight companion on the computer and try again.
- `scopeTitle` — ZH: 版本或权限不匹配 / EN: Version or permission mismatch
- `settings` — ZH: 设置 / EN: Settings
- `step1` — ZH: 在电脑上打开 NetSight 伴侣，确认它正在运行。 / EN: Open the NetSight companion on the computer and make sure it is running.
- `step2` — ZH: 用 USB、无线隧道或同一局域网把电脑与头显连起来。 / EN: Connect the computer and headset over USB, a wireless tunnel, or the same LAN.
- `step3` — ZH: 在本页选择本机通道，或输入伴侣显示的六位配对码。 / EN: Choose the local channel on this page, or enter the six-digit code shown by the companion.

合并时还需核对：C 区历史表头已由硬编码 `'CPU'/'GPU'` 改为 `t.cpu/t.gpu`（与本表 `cpu`/`gpu` 行一致）；B 区未修改任何既有 `host_panel.xml` 文案值，只做新增，因此第 3 节对齐目标无需改写。
