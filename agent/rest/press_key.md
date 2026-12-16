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

## key の書式

- `VK_XX`：Windows の仮想キーコード名（winuser.h の `VK_` 定数のうちキーボードのもの。例 `VK_F11`・`VK_RETURN`）。公式にはない `VK_A`〜`VK_Z`・`VK_0`〜`VK_9` も受け付ける
- 16 進：`0x01`〜`0xFE`（例 `0x7A`）
- 大文字・小文字は区別しない。`Tab`・`Ctrl`・`A`・10 進の `65` などは `invalid_argument`
- `+` で連結すると組み合わせになる。最後のキーを押して離し、それより前は修飾キーとして押したままにする（押した順に押し、逆順に離す）。例 `VK_CONTROL+VK_A`・`0x11+0x41`・`VK_SHIFT+0x41`

## 動作の詳細

- `SendInput` で仮想キーコードを送る。スキャンコードは付けない
- 文字入力ではなくキー操作なので、`VK_T` は小文字の t になる。大文字は `VK_SHIFT+VK_T`
- キー名と VK の対応表は呼び出し側が持つ。Agent は VK だけを扱う
