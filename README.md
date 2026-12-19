# NetSight MR

[简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · English · [日本語](README.ja.md) · [Русский](README.ru.md)

On PICO Space Pro, you can check your devices, open a camera feed in a floating window and pin a label beside the physical device. The interface is available in English and Simplified Chinese.

[Download v0.2.0](https://github.com/Boulea7/netsight-mr/releases/tag/v0.2.0) · [1080p walkthrough](https://github.com/Boulea7/netsight-mr/releases/download/v0.2.0/netsight-mr-v0.2.0-showcase.mp4) · [MIT](LICENSE)

<!-- MEDIA_SLOT:HERO_PREVIEW_START -->
![Headset preview · PICO Space Pro](docs/media/preview.webp)
<!-- MEDIA_SLOT:HERO_PREVIEW_END -->

## View your first camera

> Use a trusted local network you administer. The app automatically discovers local services. The bridge uses HTTP by default. Keep it off the public internet.

1. Install the release APK on a PICO OS 6 headset. On a Mac or Linux computer on the same network, run the `netdeck-bridge` binary for your OS and processor. Keep its terminal open. Use a camera you own with an authorized video source already configured.
2. In step 1 of the wizard, check the bridge address and enter the current six-digit code from its terminal. Select **Pair & Connect** and wait for **Bridge Live**.
3. In step 2, check the camera’s protocol hub. If it still requires pairing, authorize the hub first. Select the camera and open **3D VIDEO WINDOW**. Move an object in front of the lens and check that the picture changes with it.
4. Optionally choose **PIN TO REALITY** in step 3. In Full Space, look at the device and pinch. Turn your head to check that the label stays beside it.

| Setup wizard | Device panel |
| :---: | :---: |
| ![Setup wizard](docs/media/onboarding-stage0.png) | ![Device panel](docs/media/optics-hud.png) |

## What the connection status tells you

A live bridge confirms communication with the client. Even a configured device may have no video source. If the window stays blank, check the feed in the camera’s own app, then verify the selected device and source.

| Client | Video and interaction |
| --- | --- |
| [PICO OS 6 · Spatial Compose](android/) | Plays RTSP, HLS or available MJPEG feeds in a separate window. Supports spatial anchors and the Kiroshi Dark and ctOS Frost themes. |
| [WebSpatial · React](web/) | Shows device cards in a browser. Playback depends on the HLS, WHEP or MJPEG feed available from the bridge and browser support. |

To try the web client, run the following from the repository root, open <http://127.0.0.1:5173/> and connect to your bridge. The web development server leaves bridge startup to you.

```sh
cd web
npm ci
npm run dev
```

Viewing a feed requires no device control commands. Redact addresses, pairing codes, device names and private footage before sharing screenshots or logs.

## Development and references

[Contributing and verification](CONTRIBUTING.md) · [Wire protocol](docs/PROTOCOL.md) · [Contest materials](docs/CONTEST_SUBMISSION_KIT.md) · [Agent Skill](skills/netsight/SKILL.md) · [pico-space-pro-kit](https://github.com/Boulea7/pico-space-pro-kit)

The design draws on Geekerwan’s PICO Space Pro review [BV1KJkvzvEfP · 07:20–07:46](https://www.bilibili.com/video/BV1KJkvzvEfP)
