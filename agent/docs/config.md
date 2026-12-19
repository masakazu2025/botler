# 設定リファレンス

## botler.json

- パス：exe と同じフォルダーの `botler.json`
- 形式：JSON。文字コード：UTF-8（先頭の BOM は読み飛ばす）
- 反映のタイミング：書き換えて Agent を起動し直せば効く（ビルドし直さない）。起動時に 1 回だけ読む。動いている Agent には効かない
- 無効な設定値のとき：起動せずに、stderr に「どのキーがなぜ無効か」を出して終了コード 1 で終わる
- 無効な設定値は、次のとおり
  - 壊れた JSON
  - 知らないキー
  - 型の違い
  - 範囲外の値（最小値より小さい・デフォルト値が上限より大きい・`screenshot.dir` が空）
  - `rest` の値が下表の条件に合わない
- 例：[botler.example.json](../botler.example.json)（全部のデフォルト値を書いたサンプル。コピーして `botler.json` にし、変えたいところだけ残す。ほかは消してよい）、[botler.rest.example.json](../botler.rest.example.json)（`rest` の書き方）

| キー | 型 | デフォルト値 | 説明 |
|---|---|---|---|
| `exec_command.default_timeout_sec` | integer | 30 | exec_command の `timeout_sec` を省いたときの秒数（1〜上限） |
| `exec_command.max_timeout_sec` | integer | 600 | `timeout_sec` の上限（1 以上） |
| `exec_command.default_max_output_bytes` | integer | 65536 | `max_output_bytes` を省いたときの値（0〜上限。0 は上限なし） |
| `exec_command.max_max_output_bytes` | integer | 1073741824 | `max_output_bytes` の上限（1 以上） |
| `jobs.max_running` | integer | 3 | 同時に動かせる job の数（1 以上） |
| `jobs.max_finished` | integer | 16 | 終わった job を覚えておく数（1 以上） |
| `jobs.default_timeout_sec` | integer | 600 | start_job の `timeout_sec` を省いたときの秒数（1〜上限） |
| `jobs.max_timeout_sec` | integer | 3600 | start_job の `timeout_sec` の上限（1 以上） |
| `jobs.default_max_output_bytes` | integer | 65536 | start_job の `max_output_bytes` を省いたときの値（1〜上限） |
| `jobs.max_max_output_bytes` | integer | 1048576 | start_job の `max_output_bytes` の上限（1 以上） |
| `screenshot.dir` | string | `"shots"` | 画像の保存先。相対なら exe のフォルダーから、絶対（例 `D:\\pics`。JSON では `\` を 2 つ書く）ならそのまま |
| `rest.listen` | string | 必須 | 待ち受けアドレス。IP アドレス:ポート（ホスト名は不可） |
| `rest.token` | string | 必須 | Bearer トークン。16 文字以上、空白なし。受信・送信の両方で使う。Server はこのトークンで Agent を識別する |
| `rest.allow` | string の配列 | 必須 | 接続を許可するクライアントの IP アドレスか CIDR の配列。空配列は不可 |
| `rest.result_url` | string | 必須 | 結果の送信先 URL。`http://` のみ |

- 入れ子のキーは `<親>.<子>` と書く
- `rest` の 4 項目は必須（なければ理由を stderr に出して終了する。ポートは開かない）。それ以外は省略でき、省略した項目はデフォルト値になる
- Agent は同じログオンセッションで同時に 1 つだけ動く。2 つ目は理由を出して終わる（exit 1）
- 内部の仕組みの定数（tool 名・状態名・時刻の書式など）は設定にしない

例（job を 5 つまで、保存先を別のフォルダーにする）：

```json
{
  "jobs": {
    "max_running": 5
  },
  "screenshot": {
    "dir": "D:\\pics"
  }
}
```
