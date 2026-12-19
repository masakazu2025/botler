# botler

Windows の上で、人の代わりにクリックとキー入力を流す道具（bot + butler）。Agent が LAN の中の Server から REST でコマンドを受け、クリック・キー入力・画面の撮影・コマンドの実行をする。

## コンポーネント

| コンポーネント | 役割 | 実行環境 |
|---|---|---|
| Agent | Server から REST でコマンドを受け、画面を撮る・押すなどを実行し、結果を Server に送り返す | 業務アプリが動く Windows の端末 |
| Server | STEP の並び（シナリオ）を受け、Agent にコマンドを順に送る | Windows の PC |
| Web | STEP を並べて編集し、Server へ流して、STEP ごとの結果を見る画面 | ブラウザー |

## 動作環境

### Agent

- OS：Windows XP 以降（32 ビット版の exe。[ビルドの対象](agent/README.md#技術スタック)）
- 前提条件：ランタイムは要らない。Server と LAN でつながっている

### Server

[server/README.md](server/README.md) にある。

### Web

[web/README.md](web/README.md) にある。

## インストール

### Agent

1. 入手先：[GitHub Releases](https://github.com/masakazu2025/botler/releases) の、タグが `agent/v` で始まるリリースの `botler-agent.exe`。今は β版（pre-release）だけ。自分で作るときは [agent/README.md](agent/README.md#ビルド) の「ビルド」
2. `botler-agent.exe` と `botler.json` を同じフォルダーに置く。`botler.json` には `rest` の設定が必須
3. 設定：[agent/docs/config.md](agent/docs/config.md)

### Server

[server/README.md](server/README.md) にある。

### Web

[web/README.md](web/README.md) にある。

## 起動と停止

### Agent

- 起動：`botler-agent.exe` を起動する。リモートの端末ではバックグラウンドで動かす。stdin は使わない（閉じても終了しない）
- 停止：止める仕組みはない。プロセスを終わらせる（`taskkill /F /IM botler-agent.exe`）

### Server

[server/README.md](server/README.md) にある。

### Web

[web/README.md](web/README.md) にある。

## 制限事項

使う人から見える制限事項は [docs/LIMITS.md](docs/LIMITS.md) にある。
