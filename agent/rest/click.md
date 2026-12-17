# click

[REST API 仕様](README.md) の tool の 1 つ。

指定座標にカーソルを移動して左クリックする。

## 引数

| 引数 | 型 | 内容 |
|---|---|---|
| `x`・`y` | integer・必須 | スクリーン座標（物理ピクセル） |

## 戻り値（data）

`{}`（返す値はない）

## エラー

- `invalid_argument`：座標が整数でない・仮想スクリーンの範囲外・モニターの間の隙間・未知のキー
- `internal`

## 動作の詳細

- `SetCursorPos` でカーソルを移動し、`SendInput` で左ボタンのダウン・アップを送る
- 座標は仮想スクリーン（`GetSystemMetrics` の `SM_XVIRTUALSCREEN`・`SM_YVIRTUALSCREEN`・`SM_CXVIRTUALSCREEN`・`SM_CYVIRTUALSCREEN`）の範囲内でなければならない。範囲外はクリックせず `invalid_argument`。マルチモニターで負の座標になっても、範囲内なら受け付ける
- 仮想スクリーンは全モニターを囲む長方形なので、大きさや位置の違うモニターの間に隙間ができる。範囲内でも、どのモニターの上でもない座標は `MonitorFromPoint`（`MONITOR_DEFAULTTONULL`）で見分け、クリックせず `invalid_argument`
- 座標は物理ピクセル。起動時にプロセスを DPI 対応にしている
