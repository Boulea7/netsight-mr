# NetSight MR

[简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [English](README.md) · 日本語 · [Русский](README.ru.md)

PICO Space Pro で手持ちの機器の状態を確認し、カメラ映像を独立したウィンドウに表示できます。実機のそばにラベルを固定することもできます。画面表示は英語と簡体字中国語に対応しています。

[v0.2.0 をダウンロード](https://github.com/Boulea7/netsight-mr/releases/tag/v0.2.0) · [1080p の紹介動画](https://github.com/Boulea7/netsight-mr/releases/download/v0.2.0/netsight-mr-v0.2.0-showcase.mp4) · [MIT](LICENSE)

<!-- MEDIA_SLOT:HERO_PREVIEW_START -->
![実機プレビュー · PICO Space Pro](docs/media/preview.webp)
<!-- MEDIA_SLOT:HERO_PREVIEW_END -->

## カメラ映像を初めて表示する

> 自分で管理する信頼できる LAN でのみ使用してください。アプリは LAN 内のサービスを自動検出します。ブリッジは標準で HTTP を使うため、インターネットには公開しないでください。

1. PICO OS 6 のヘッドセットにリリース版 APK をインストールします。同じ LAN 上の Mac または Linux マシンで、OS と CPU に合う `netdeck-bridge` を起動し、端末を開いたままにします。自分のカメラで、アクセス許可と映像ソースの設定を済ませておきます。
2. ウィザードのステップ 1 でブリッジのアドレスを確認し、端末に表示された有効な 6 桁のコードを入力します。**Pair & Connect** を選び、**Bridge Live** と表示されるまで待ちます。
3. ステップ 2 でカメラの接続先ハブを確認します。ペアリングが必要な場合は、先にハブを認証します。カメラを選んで **3D VIDEO WINDOW** を開き、レンズの前で物を動かして映像が更新されるか確認します。
4. ラベルを固定する場合は、ステップ 3 で **PIN TO REALITY** を選びます。フルスペースで機器を見ながら指をつまみ、顔の向きを変えてもラベルが機器のそばに残るか確認します。

| 設定ウィザード | 機器パネル |
| :---: | :---: |
| ![設定ウィザード](docs/media/onboarding-stage0.png) | ![機器パネル](docs/media/optics-hud.png) |

## 接続状態の見方

接続済みの表示から分かるのは、クライアントがブリッジと通信できることです。機器の設定が済んでいても映像が出ない場合は、まずカメラ純正のアプリで映像を確認し、選択した機器と映像ソースを見直してください。

| クライアント | 映像と操作 |
| --- | --- |
| [PICO OS 6 · Spatial Compose](android/) | 独立したウィンドウで RTSP、HLS、利用可能な MJPEG を再生できます。空間アンカーと Kiroshi Dark、ctOS Frost の両テーマに対応しています。 |
| [WebSpatial · React](web/) | ブラウザーに機器のカードを表示します。再生にはブリッジからの HLS、WHEP または MJPEG 配信とブラウザー側の対応が必要です。 |

Web 版を試すにはリポジトリのルートで次のコマンドを実行し、<http://127.0.0.1:5173/> を開いて自分のブリッジに接続します。ブリッジは Web 開発サーバーとは別に起動してください。

```sh
cd web
npm ci
npm run dev
```

映像を見るだけなら機器の制御操作は不要です。スクリーンショットやログを共有する前に、アドレス、ペアリングコード、機器名、私的な映像を隠してください。

## 開発と参考資料

[貢献と検証](CONTRIBUTING.md) · [通信プロトコル](docs/PROTOCOL.md) · [コンテスト応募資料](docs/CONTEST_SUBMISSION_KIT.md) · [Agent Skill](skills/netsight/SKILL.md) · [pico-space-pro-kit](https://github.com/Boulea7/pico-space-pro-kit)

デザインの着想を得た Geekerwan の PICO Space Pro レビュー [BV1KJkvzvEfP · 07:20–07:46](https://www.bilibili.com/video/BV1KJkvzvEfP)
