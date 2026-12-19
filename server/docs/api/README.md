# Server の API リファレンス

Server は STEP の並び（シナリオ）を受け、保存せずに裏で流し、Agent に命令を順に送る。結果は Agent から `POST /results` に届き、`GET /api/runs/<run_id>` で見られる。

設定は [設定リファレンス](../config.md)を参照。

## 認証

- `POST /results` は `Authorization: Bearer <token>` で認証する。詳細は [receive_results](receive_results.md) を参照
- トークンが違うと `401` を返す

## 共通の形式

### リクエスト

- 本文は JSON（`POST /results` は chunked も受ける）

### レスポンス

- 本文は JSON（`DELETE` の `204` は本文がない）

### エラー

悪い入力は `400` で次の形を返す。

```json
{
  "error": {
    "code": "invalid_request",
    "message": "..."
  }
}
```

| ステータスコード | エラーコード | 条件 |
|---|---|---|
| 400 | `invalid_request` | 悪い入力 |
| 401 | `unauthorized` | `POST /results` のトークンが違う |
| 404 | `not_found` | 知らない ID |
| 409 | `conflict` | 端末の `name` が重なる |

## 共通の動作

- STEP が失敗（Agent の結果の `ok` が偽・202 以外・つながらない・時間切れ。click_button は `timeout_ms` を過ぎても見つからない）すると、残りは `skipped` で run は `failed` になる

## Agent の設定との組み合わせ

同じ機械で動かす例。Server の `listen` を `127.0.0.1:9000` にしたとき、Agent の botler.json の `rest` 節はこうする。

```json
"rest": {
  "listen": "127.0.0.1:8750",
  "token": "端末に登録した token と同じ文字列",
  "allow": ["127.0.0.1"],
  "result_url": "http://127.0.0.1:9000/results"
}
```

- 端末の `agent_url` は Agent の `rest.listen` に合わせる（`http://127.0.0.1:8750`）
- 端末の `token` は Agent の `rest.token` と同じ
- Agent の `allow` に Server の IP を入れる（同じ機械なら `127.0.0.1`）
- Agent の `result_url` は Server の `listen` に合わせ、末尾を `/results` にする

## 一覧

| エンドポイント | 概要 |
|---|---|
| [POST /api/terminals](create_terminal.md) | 端末を登録する |
| [GET /api/terminals](list_terminals.md) | 端末の一覧を返す |
| [GET /api/terminals/&lt;terminal_id&gt;](get_terminal.md) | 端末を 1 台返す |
| [PUT /api/terminals/&lt;terminal_id&gt;](update_terminal.md) | 端末の項目を変える |
| [DELETE /api/terminals/&lt;terminal_id&gt;](delete_terminal.md) | 端末を消す |
| [POST /api/runs](create_run.md) | シナリオを流し始める |
| [GET /api/runs/&lt;run_id&gt;](get_run.md) | run の状態と STEP の結果を返す |
| [POST /results](receive_results.md) | Agent の結果を受ける |
