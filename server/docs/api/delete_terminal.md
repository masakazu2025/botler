# DELETE /api/terminals/<terminal_id>

[API リファレンス](README.md) の 1 つ。

## 概要

- 端末を消す

## リクエスト

`DELETE /api/terminals/<terminal_id>`

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `terminal_id` | string | 必須 | パスに入れる端末の ID |

## レスポンス

`204`（返す本文はない）

## エラー

| ステータスコード | エラーコード | 条件 |
|---|---|---|
| 404 | `not_found` | 知らない ID |

## 動作の詳細

- 流している run は、始めたときの `agent_url`・`token` で続ける

## 呼び出し順序

なし

## 制限事項

なし
