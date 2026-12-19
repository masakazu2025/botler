# POST /results

[API リファレンス](README.md) の 1 つ。

## 概要

- Agent の結果を受ける

## リクエスト

`POST /results`

ヘッダーは `Authorization: Bearer <token>`（chunked も受ける）。本文は JSON 1 つのエンベロープ。形は Agent の [REST API 仕様](../../../agent/docs/api/README.md)。

| フィールド | 型 | 必須 | 説明 |
|---|---|---|---|
| `type` | string | 必須 | `result` か `started`。`started` は Agent が起動した知らせ |
| `sent_at` | string | 必須 | 送信時刻 |
| `agent.version` | string | 必須 | Agent のバージョン |
| `body` | object | `result` のとき必須 | `type` ごとのペイロード |

## レスポンス

| ステータスコード | `state` | 説明 |
|---|---|---|
| 200 | `accepted` | 待っている STEP の結果として受けた。`type` が `started` のときも `accepted` |
| 200 | `unknown` | 待っている STEP がない id（知らない run など）。どれかの端末の `token` のとき |

## エラー

| ステータスコード | エラーコード | 条件 |
|---|---|---|
| 400 | `invalid_request` | 悪い入力 |
| 401 | `unauthorized` | `token` が、結果の id（`<run_id>-NN…`）を待っている run の端末の `token` と同じでない |

## 動作の詳細

- `type` が `started` のものは、結果の待ち合わせには回さず、ログに端末名を出して 200 `accepted` を返す

## 呼び出し順序

なし

## 制限事項

- Agent から届いた画像（screenshot の `data.png`）は click_button だけが使う。ほかの STEP では使わない（#40・#39）
- Agent の起動の知らせ（`type: started`）は、端末を登録する前に届くと 401 になり、Agent は 3 回送って捨てる。Agent より先に端末を登録する（#97）
- STEP の結果を待ちきれずに失敗にしたあとで届いた結果は、知らない id として警告を出すだけ。Agent 側ではその STEP が実行され終わっている場合がある（#40）
