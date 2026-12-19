# NetSight MR

简体中文 · [繁體中文](README.zh-TW.md) · [English](README.md) · [日本語](README.ja.md) · [Русский](README.ru.md)

在 PICO Space Pro 上查看自己的设备，把摄像头画面放进独立悬浮窗，或在设备旁放置空间标记。应用界面提供简体中文和英文。

[下载 v0.2.0](https://github.com/Boulea7/netsight-mr/releases/tag/v0.2.0) · [1080p 演示](https://github.com/Boulea7/netsight-mr/releases/download/v0.2.0/netsight-mr-v0.2.0-showcase.mp4) · [MIT](LICENSE)

<!-- MEDIA_SLOT:HERO_PREVIEW_START -->
![真机预览 · PICO Space Pro](docs/media/preview.webp)
<!-- MEDIA_SLOT:HERO_PREVIEW_END -->

## 第一次查看摄像头

> 只在自己管理的可信局域网内使用。应用会自动发现附近的网络服务。桥接器默认使用 HTTP，请勿将其开放到公网。

1. 在运行 PICO OS 6 的头显上安装发布版 APK。在同一网络的 Mac 或 Linux 主机上运行与系统和架构匹配的 `netdeck-bridge`，保留终端窗口。准备一台已授权并配置好视频源的自有摄像头。
2. 打开联机引导，在第 1 阶段核对桥接器地址，输入终端显示的有效六位配对码，选择 **配对并建立长连接**。看到 **伴侣桥实时在线** 后再继续。
3. 在第 2 阶段检查摄像头所属的协议中枢。若仍显示待配对，先完成该中枢的授权。选中摄像头，打开 **3D 悬浮监控窗**，在镜头前移动一件物品，确认画面同步变化。
4. 第 3 阶段可选 **钉入现实锚点**。在全空间模式下注视设备并捏合，移动视角检查标记是否留在设备旁。

| 联机引导 | 设备面板 |
| :---: | :---: |
| ![联机引导](docs/media/onboarding-stage0.png) | ![设备面板](docs/media/optics-hud.png) |

## 如何判断连接状态

已连接仅表示客户端能与桥接器通信。设备显示已配置也不能保证有视频。若窗口无画面，请先在摄像头原应用中检查视频，再核对所选设备和视频源。

| 客户端 | 视频与交互 |
| --- | --- |
| [PICO OS 6 · Spatial Compose](android/) | 独立窗口播放 RTSP、HLS 或可用的 MJPEG，支持空间锚点和 Kiroshi Dark、ctOS Frost 两种主题。 |
| [WebSpatial · React](web/) | 浏览器可查看设备卡片。视频取决于桥接器提供的 HLS、WHEP 或 MJPEG 和浏览器支持。 |

在项目根目录运行以下命令启动本地网页，打开 <http://127.0.0.1:5173/> 并连接自己的桥接器。网页开发服务器不会启动桥接器。

```sh
cd web
npm ci
npm run dev
```

查看视频无需执行设备控制操作。分享截图或日志前请遮盖地址、配对码、设备名称和私人画面。

## 开发与参考

[贡献与验证](CONTRIBUTING.md) · [通信协议](docs/PROTOCOL.md) · [参赛资料](docs/CONTEST_SUBMISSION_KIT.md) · [Agent Skill](skills/netsight/SKILL.md) · [pico-space-pro-kit](https://github.com/Boulea7/pico-space-pro-kit)

设计灵感来自极客湾的 PICO Space Pro 评测 [BV1KJkvzvEfP · 07:20–07:46](https://www.bilibili.com/video/BV1KJkvzvEfP)
