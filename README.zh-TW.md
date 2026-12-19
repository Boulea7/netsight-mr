# NetSight MR

[简体中文](README.zh-CN.md) · 繁體中文 · [English](README.md) · [日本語](README.ja.md) · [Русский](README.ru.md)

在 PICO Space Pro 上查看自己的裝置，將攝影機畫面放進獨立浮動視窗，或在裝置旁加上空間標記。介面提供簡體中文和英文。

[下載 v0.2.0](https://github.com/Boulea7/netsight-mr/releases/tag/v0.2.0) · [1080p 示範影片](https://github.com/Boulea7/netsight-mr/releases/download/v0.2.0/netsight-mr-v0.2.0-showcase.mp4) · [MIT](LICENSE)

<!-- MEDIA_SLOT:HERO_PREVIEW_START -->
![實機預覽 · PICO Space Pro](docs/media/preview.webp)
<!-- MEDIA_SLOT:HERO_PREVIEW_END -->

## 第一次查看攝影機畫面

> 請只在自己管理且信任的區域網路內使用。應用程式會自動尋找附近的網路服務。橋接程式預設使用 HTTP，請勿對外網開放。

1. 在執行 PICO OS 6 的頭戴裝置上安裝正式版 APK。在同一網路的 Mac 或 Linux 主機上執行符合系統與處理器架構的 `netdeck-bridge`，保留終端機視窗。請先備妥已授權且已設定影像來源的自有攝影機。
2. 開啟連線精靈，在第 1 階段核對橋接位址，輸入終端機顯示的有效六位數配對碼，選取 **Pair & Connect**，等候 **Bridge Live** 出現。
3. 在第 2 階段檢查攝影機所屬的中樞。若仍需配對，請先完成該中樞的授權。選取攝影機，開啟 **3D VIDEO WINDOW**，在鏡頭前移動物品，確認畫面跟著變化。
4. 第 3 階段可選取 **PIN TO REALITY**。在全空間模式下注視裝置並捏合手指，轉頭確認標記是否留在裝置旁。

| 連線精靈 | 裝置面板 |
| :---: | :---: |
| ![連線精靈](docs/media/onboarding-stage0.png) | ![裝置面板](docs/media/optics-hud.png) |

## 如何判讀連線狀態

連線成功只代表用戶端能與橋接程式通訊。即使裝置已設定，仍可能沒有影像。若視窗沒有畫面，請先在攝影機原廠應用程式確認影像，再核對所選裝置與影像來源。

| 用戶端 | 影像與互動 |
| --- | --- |
| [PICO OS 6 · Spatial Compose](android/) | 獨立視窗可播放 RTSP、HLS 或可用的 MJPEG，支援空間錨點及 Kiroshi Dark、ctOS Frost 兩種主題。 |
| [WebSpatial · React](web/) | 瀏覽器可顯示裝置卡片。影像播放取決於橋接程式提供的 HLS、WHEP 或 MJPEG 以及瀏覽器支援情況。 |

在專案根目錄執行以下指令，開啟 <http://127.0.0.1:5173/> 並連接自己的橋接程式。網頁開發伺服器不會啟動橋接程式。

```sh
cd web
npm ci
npm run dev
```

查看影像無須操作裝置的控制功能。分享截圖或紀錄前，請遮住位址、配對碼、裝置名稱及私人影像。

## 開發與參考資料

[貢獻與驗證](CONTRIBUTING.md) · [通訊協定](docs/PROTOCOL.md) · [參賽資料](docs/CONTEST_SUBMISSION_KIT.md) · [Agent Skill](skills/netsight/SKILL.md) · [pico-space-pro-kit](https://github.com/Boulea7/pico-space-pro-kit)

設計靈感來自極客灣的 PICO Space Pro 評測 [BV1KJkvzvEfP · 07:20–07:46](https://www.bilibili.com/video/BV1KJkvzvEfP)
