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
  - `rest` の値が下表の条件に合わない（`rest` の省略できる項目の最小値も含む）
- 例：[botler.example.json](../examples/botler.example.json)（全部のデフォルト値を書いたサンプル。コピーして `botler.json` にし、変えたいところだけ残す。ほかは消してよい）、[botler.rest.example.json](../botler.rest.example.json)（`rest` の書き方）

| キー | 型 | デフォルト値 | 説明 |
|---|---|---|---|
| `exec_command.default_timeout_sec` | integer | 30 | exec_command の `timeout_sec` を省いたときの秒数（1〜上限） |
| `exec_command.max_timeout_sec` | integer | 600 | `timeout_sec` の上限（1 以上） |
| `exec_command.default_max_output_bytes` | integer | 65536 | `max_output_bytes` を省いたときの値（0〜上限。0 は上限なし） |
| `exec_command.max_max_output_bytes` | integer | 1073741824 | `max_output_bytes` の上限（1 以上） |
| `exec_command.after_kill_wait_sec` | integer | 3 | 時間切れで止めたあと、プロセスが終わるのを待つ秒数（1 以上）。過ぎたら待たずに結果を返す |
| `jobs.max_running` | integer | 3 | 同時に動かせる job の数（1 以上） |
| `jobs.max_finished` | integer | 16 | 終わった job を覚えておく数（1 以上） |
| `jobs.default_timeout_sec` | integer | 600 | start_job の `timeout_sec` を省いたときの秒数（1〜上限） |
| `jobs.max_timeout_sec` | integer | 3600 | start_job の `timeout_sec` の上限（1 以上） |
| `jobs.default_max_output_bytes` | integer | 65536 | start_job の `max_output_bytes` を省いたときの値（1〜上限） |
| `jobs.max_max_output_bytes` | integer | 1048576 | start_job の `max_output_bytes` の上限（1 以上） |
| `jobs.after_kill_wait_sec` | integer | 3 | job を時間切れで止めたあと、終わるのを待つ秒数（1 以上） |
| `jobs.stop_wait_sec` | integer | 5 | stop_job が、job の後始末が終わるのを待つ秒数（1 以上）。過ぎたら `running` のまま返し、job_status で見る |
| `input.click_wait_ms` | integer | 30 | click で、カーソルを動かしたあと・ボタンの上げ下げのあとに待つミリ秒（0 以上） |
| `input.key_wait_ms` | integer | 20 | press_key で、キーの上げ下げのあとに待つミリ秒（0 以上） |
| `input.foreground_tries` | integer | 10 | focus_window で、前面になったかを見る回数（1 以上）。1 回の focus_window で最大 2 回分見る |
| `input.foreground_try_wait_ms` | integer | 50 | focus_window で、前面になったかを見る間隔のミリ秒（0 以上） |
| `screenshot.dir` | string | `"shots"` | 画像の保存先。相対なら exe のフォルダーから、絶対（例 `D:\\pics`。JSON では `\` を 2 つ書く）ならそのまま |
| `rest.listen` | string | 必須 | 待ち受けアドレス。IP アドレス:ポート（ホスト名は不可） |
| `rest.token` | string | 必須 | Bearer トークン。16 文字以上、空白なし。受信・送信の両方で使う。Server はこのトークンで Agent を識別する |
| `rest.allow` | string の配列 | 必須 | 接続を許可するクライアントの IP アドレスか CIDR の配列。空配列は不可 |
| `rest.result_url` | string | 必須 | 結果の送信先 URL。`http://` のみ |
| `rest.send_attempts` | integer | 3 | 結果・起動通知を送る回数（最初の 1 回を含む。1 以上） |
| `rest.send_retry_wait_sec` | integer の配列 | `[2, 10]` | 送り直しの前の待ち（秒）。i 回目の送り直しは i 番目の値、足りなければ最後の値。1 つ以上で、各 1 以上 |
| `rest.send_timeout_sec` | integer | 30 | 送信 1 回のタイムアウトの秒数（1 以上）。送信が終わるまで画像をメモリに持つ |
| `rest.max_body_bytes` | integer | 1048576 | `POST /commands` の本文の上限バイト数（1 以上） |
| `rest.max_id_len` | integer | 128 | コマンド ID の最大の文字数（1 以上） |
| `rest.read_header_timeout_sec` | integer | 10 | HTTP サーバーが、リクエストのヘッダーを読む時間の上限（秒。1 以上） |
| `rest.read_timeout_sec` | integer | 30 | リクエスト全体を読む時間の上限（秒。1 以上） |
| `rest.write_timeout_sec` | integer | 60 | 応答を書く時間の上限（秒。1 以上） |
| `rest.idle_timeout_sec` | integer | 60 | 接続を使い回すとき、次のリクエストを待つ時間の上限（秒。1 以上） |

- 入れ子のキーは `<親>.<子>` と書く
- `rest` の `listen`・`token`・`allow`・`result_url` の 4 項目は必須（なければ理由を stderr に出して終了する。ポートは開かない）。それ以外は省略でき、省略した項目はデフォルト値になる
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
