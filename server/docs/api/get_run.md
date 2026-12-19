# GET /api/runs/<run_id>

[API リファレンス](README.md) の 1 つ。

## 概要

- run の状態と、STEP ごとの結果を返す

## リクエスト

`GET /api/runs/<run_id>`

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `run_id` | string | 必須 | パスに入れる run の ID |

## レスポンス

| フィールド | 型 | 説明 |
|---|---|---|
| `terminal_id` | string | 流した端末 |
| `state` | string | run の状態。`running`・`succeeded`・`failed` |
| STEP ごとの `state` | string | `pending`・`running`・`succeeded`・`failed`・`skipped` |
| STEP ごとの `text` | string | STEP の結果の文字（`click_button` の `text` は [create_run](create_run.md) を参照） |
| STEP ごとの `error` | string | STEP のエラー |

## エラー

| ステータスコード | エラーコード | 条件 |
|---|---|---|
| 404 | `not_found` | 知らない `run_id` |

## 呼び出し順序

[POST /api/runs](create_run.md) で `run_id` を受けてから呼ぶ。

## 制限事項

なし
