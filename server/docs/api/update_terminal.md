# PUT /api/terminals/<terminal_id>

[API リファレンス](README.md) の 1 つ。

## 概要

- 端末の `name`・`agent_url`・`token`・`app_settings_dir` のうち、渡した項目だけ変える

## リクエスト

`PUT /api/terminals/<terminal_id>`

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `terminal_id` | string | 必須 | パスに入れる端末の ID |
| `name`・`agent_url`・`token`・`app_settings_dir` | string | 任意（1 つは要る） | 渡した項目だけ変える。形は [create_terminal](create_terminal.md) と同じ |

## レスポンス

`200` で更新後の端末を返す（[create_terminal](create_terminal.md) のレスポンスと同じ）。

## エラー

| ステータスコード | エラーコード | 条件 |
|---|---|---|
| 400 | `invalid_request` | 悪い入力 |
| 404 | `not_found` | 知らない ID |
| 409 | `conflict` | `name` が重なる |

## 動作の詳細

- どの項目を変えるときも、キーマップを作り直す（[create_terminal](create_terminal.md) の「キーマップ」）

## 呼び出し順序

なし

## 制限事項

- キーマップは端末の登録と更新のときにだけ作る。設定ファイルを直したら、端末を更新しないと古いままで押す（#39）
