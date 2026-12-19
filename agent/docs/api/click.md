# click

[API リファレンス](README.md) の 1 つ。

## 概要

- 指定座標にカーソルを移動して左クリックする。

## リクエスト

`POST /commands` の `tool` に `click` を入れ、`arguments` に次のパラメータを入れて送る。

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `x`・`y` | integer | 必須 | スクリーン座標（物理ピクセル） |

## レスポンス

`{}`（返す値はない）

## エラー

| エラーコード | 条件 |
|---|---|
| `invalid_argument` | 座標が整数でない・仮想スクリーンの範囲外・モニターの間の隙間・未知のキー |
| `internal` | Agent 内部か OS API の呼び出しでのエラー（SendInput・画面キャプチャ・プロセス起動など） |

## 動作の詳細

- `SetCursorPos` でカーソルを移動し、`SendInput` で左ボタンのダウン・アップを送る
- 座標は仮想スクリーン（`GetSystemMetrics` の `SM_XVIRTUALSCREEN`・`SM_YVIRTUALSCREEN`・`SM_CXVIRTUALSCREEN`・`SM_CYVIRTUALSCREEN`）の範囲内でなければならない。範囲外はクリックせず `invalid_argument`。マルチモニターで負の座標になっても、範囲内なら受け付ける
- 仮想スクリーンは全モニターを囲む長方形なので、大きさや位置の違うモニターの間に隙間ができる。範囲内でも、どのモニターの上でもない座標は `MonitorFromPoint`（`MONITOR_DEFAULTTONULL`）で見分け、クリックせず `invalid_argument`
- 座標は物理ピクセル。起動時にプロセスを DPI 対応にしている

## 呼び出し順序

なし

## 制限事項

なし
