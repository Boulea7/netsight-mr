# NetSight 集成分支界面截图（测试夹具渲染） / Integrated panel screenshots (fixture renders)

- 生成日期 / Generated: 2026-12-04
- 分支 / Branch: `claude/ns-xr-iterate`（A–E 五区合并后 / after merging zones A–E）
- 生成方式 / Pipeline: `scripts/iterate_panel_shots.mjs`（headless Chromium + Playwright `playwright-core`，生产构建 `web/dist` 经 `vite preview`  served at `http://127.0.0.1:4173`；复跑命令见下）
- 数据性质 / Data: **全部为测试夹具虚构数据**——会话由 `sessionStorage` 注入（token 为 `fixture-session`、scope `host:read`），`/api/v1/host` 由脚本内路由返回虚构主机 `Fixture Office PC` / `Fixture Laptop 14` 与 `pc.example`、`untrusted.example` 文档域名；不含任何真实账号、设备名、IP、序列号或遥测。
- 证据边界 / Evidence boundary: 这些是**无头浏览器对 Web 面板生产构建的夹具渲染**，用于 T23/T24/T31 的窄窗排版、内联校验、状态机与中英 parity 回归；**不是** PICO 真机截图。真机/头显截图、gaze hover、控制器返回与商店详情图归分区 F（T06/T32/T33），不得用本目录图片冒充真机素材（见 `docs/STORE_ASSETS_MANIFEST.md` 的 `pending-t33` 槽位）。
- 质量记录 / Quality: 15 张捕获全部 `pageerror=none`；机器清单见 `shot-manifest.json`。320/360/940 宽度下无横向溢出（脚本以 `fullPage` 截图并人工目检）。

## 截图清单 / Shot list

| 文件 / File | 视口 / Viewport | 画面 / State |
| --- | --- | --- |
| `panel-pair-zh-360.png` | 360×820 | 未配对首屏（中文窄窗）：主 CTA「连接此电脑」+ 次级「使用配对码」、三步引导、如何连接；头部 ≤360dp 设置收纯图标 |
| `panel-pair-zh-940.png` | 940×780 | 未配对首屏（中文桌面宽） |
| `panel-pair-en-940.png` | 940×780 | 英文首屏（语言钮切到 English 后） |
| `panel-hints-invalid-zh-320.png` | 320×880 | 手动配对表单：非法 `http://untrusted.example` 地址与 3 位码的字段级内联错误、`3/6` 计数、CTA 禁用与 `ctaNeedFields` 说明 |
| `panel-hints-valid-zh-940.png` | 940×800 | 合法 `pc.example:9477` + 6 位码：常驻提示、`6/6`、CTA 可用 |
| `panel-hints-en-360.png` | 360×940 | 英文窄窗内联校验与 `{n}` 剩余位数文案、英文断行 |
| `panel-help-zh-360.png` | 360×1040 | 「如何连接」展开：三条隧道命令与三步引导 |
| `panel-home-zh-940.png` | 940×860 | 已连接 Home：虚构主机名/型号、已连接状态、CPU 7.4% / 内存 59.4%（18.9/31.8 GiB）/ GPU 12% 与连续细进度 |
| `panel-home-zh-360.png` | 360×940 | 窄窗 Home 三指标排布 |
| `panel-home-en-940.png` | 940×860 | 英文 Home（Processor/Memory/Graphics） |
| `panel-history-zh-940.png` | 940×980 | 最近采样表：脚本按 5s 轮询返回轮换夹具样本，累积 3 行（20:26:13/18/23），本地化表头与细进度 |
| `panel-history-zh-360.png` | 360×1000 | 窄窗最近采样表 |
| `panel-settings-zh-940.png` | 940×900 | 设置页：地址行（环回隧道地址）、液态玻璃开关（checked=玻璃语义）、完成/更换电脑、danger-zone 降级样式的解除配对 |
| `panel-offline-zh-940.png` | 940×820 | 连接中断 alert 卡（路由 abort）：具体下一步文案 + 卡内「重试」 |
| `panel-scope-mismatch-zh-940.png` | 940×860 | 403 `insufficient_scope` 版本/权限不匹配卡：会话保留、标题+正文+「重新配对」/「解除配对」 |

## 复跑 / Reproduce

```bash
# 1. 构建 Web 面板（需要 web/node_modules；worktree 缺依赖时从主检出目录 symlink）
cd web && npm run build
# 2. 起生产预览（127.0.0.1:4173）
npm run preview -- --host 127.0.0.1 --port 4173   # 或：npx vite preview --host 127.0.0.1 --port 4173
# 3. 另一个终端运行夹具截图脚本（自动查找 ~/Library/Caches/ms-playwright 下的 Chromium）
node scripts/iterate_panel_shots.mjs
# 可选：SHOT_BASE=http://127.0.0.1:4173 CHROME_EXE=/path/to/Chrome node scripts/iterate_panel_shots.mjs
```

脚本只访问本机预览服务与脚本内夹具路由；不连接真实桥接、不访问网络。
