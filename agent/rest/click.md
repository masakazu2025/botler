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

- `invalid_argument`
- `internal`

## 動作の詳細

- `SetCursorPos` でカーソルを移動し、`SendInput` で左ボタンのダウン・アップを送る
- 座標は物理ピクセル。起動時にプロセスを DPI 対応にしている
