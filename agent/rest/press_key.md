# press_key

[REST API 仕様](README.md) の tool の 1 つ。

キーを押して離す（キーダウン→キーアップ）。

## 引数

| 引数 | 型 | 内容 |
|---|---|---|
| `key` | string・必須 | 仮想キーコード名（`VK_XX`）か 16 進（`0x01`〜`0xFE`）。`+` で連結すると修飾キーとの組み合わせ（例 `VK_CONTROL+VK_A`）。書式の詳細は [Agent の README](../README.md) |

## 戻り値（data）

`{}`（返す値はない）

## エラー

- `invalid_argument`（未知の VK 名など）・`internal`
