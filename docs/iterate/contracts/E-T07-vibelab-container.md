# 跨区契约 E-T07：Vibe Lab 容器 id 与 AndroidManifest 窗口容器对齐

- 日期：2026-12-04
- 提出方：E 区（T12 `android/vibelab.yaml` 清单契约）
- 对接方：D 区（T07 路线 B 旧栈删除/归档；`android/app/src/main/AndroidManifest.xml` 归 D）与集成代理

## 接缝说明

`android/vibelab.yaml` 的 `spatial.containers[0].id` 当前为 `NetSightOpticsDeck`，与 `android/app/src/main/AndroidManifest.xml` 中 `LaunchActivity` 的 meta-data `pico.spatial.windowcontainer.id = NetSightOpticsDeck` 一致；该 planar 窗口即当前唯一入口 `NetSightApp.kt` → `PicoTheme { ComputerPanel() }` 承载的窗口（id 名称是旧 HUD 时代遗留）。

T07 按路线 B 删除/归档旧 HUD 与旧 Web 壳时：

1. 若 D 把窗口容器 id 改为面板语义名（例如 `ComputerPanelWindow`），必须**同时**修改 `AndroidManifest.xml` 的 `pico.spatial.windowcontainer.id` 与 E 区 `android/vibelab.yaml` 的 `spatial.containers[0].id`（E 区在 T12 已留注释锚点）；
2. 若保留 `NetSightOpticsDeck` 作为容器 id（仅删旧 HUD 内容、ComputerPanel 继续挂同一 Activity/窗口），则 E 区清单无需改动；
3. 无论哪种选择，`spatial.containers` 只描述当前可达入口，不得再列已删除的 `NetSightVideoStream` / `NetSightMRStage` 容器（这些 id 若仍在 Manifest/代码中由 D 区随 T07 处置）。

校验方式：`python3 -I <vibelab-starter>/tools/vibelab_check.py android` 的 `spatial.containers` 结构检查（id 非空、form ∈ planar|stage）；集成阶段另做 Manifest meta-data 与 vibelab.yaml id 一致性 grep 核对。
