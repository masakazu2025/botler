# GET /api/terminals/<terminal_id>

[API リファレンス](README.md) の 1 つ。

## 概要

- 端末を 1 台返す。一覧と違い、キーマップも返す

## リクエスト

`GET /api/terminals/<terminal_id>`

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `terminal_id` | string | 必須 | パスに入れる端末の ID |

## レスポンス

端末の項目（[create_terminal](create_terminal.md) のレスポンスと同じ）に加えて、次を返す。`token` は返さない。

| フィールド | 型 | 説明 |
|---|---|---|
| `keymap` | array | `[{"name", "key"（VK 文字列か null）, "conflict"}]`。キーマップは [create_terminal](create_terminal.md) の「キーマップ」を参照 |
| `keymap_error` | string か null | キーマップを読めなかったときの理由 |
| `screen_keymap` | array | `[{"screen", "name", "key"（VK 文字列）}]`。画面の順・画面の中は行の順 |

## エラー

| ステータスコード | エラーコード | 条件 |
|---|---|---|
| 404 | `not_found` | 知らない ID |

## 呼び出し順序

なし

## 制限事項

なし
