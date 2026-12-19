# 設定リファレンス

## botler-server.json

- パス：起動のときに引数で渡す（`uv run python -m botler_server botler-server.json`）。`botler-server.example.json` を写して使う
- 形式：JSON。文字コード：UTF-8
- 反映のタイミング：起動のときに読む
- 不正な設定値のとき：起動しない。何が悪いかを stderr に出して終わる
- 例：[botler-server.example.json](../botler-server.example.json)

| キー | 型 | デフォルト値 | 説明 |
|---|---|---|---|
| `listen` | string | 必須 | `host:port`。Agent から結果を受けるので、Agent から届くアドレスにする |
| `db_path` | string | 必須 | 端末を置く sqlite のファイルのパス。なければ作る。相対パスは Server を起動した場所から |
| `step_timeout_s` | number | 必須 | 1 STEP の結果を待つ秒 |
| `click_button` | object | 省略可 | STEP `click_button` の設定（下）。書かなかった項目は既定 |
| `click_button.fonts` | string の配列 | Yu Gothic UI・Meiryo UI・Meiryo・Yu Gothic・BIZ UDGothic・MS UI Gothic・MS Gothic | フォントを決めるときの候補（Server の Windows に入っているフォント名） |
| `click_button.size_min`・`click_button.size_max` | integer | 9・24 | 大きさの候補（物理ピクセル） |
| `click_button.threshold` | number | 0.62 | この点（0〜1）以上を「見つかった」とする |
| `click_button.decide_max_words` | integer | 5 | フォントを決めるときに照らす言葉の数の上限 |
| `click_button.retry_interval_ms` | integer | 200 | 見つからないとき、次に撮るまでの間 |
| `click_button.timeout_ms` | integer | 10000 | STEP が `timeout_ms` を持たないときの、見つかるまで待つ上限 |

- 入れ子のキーは `<親>.<子>` と書く
- `click_button` の中のキーは、どれも省略可
- 以前の設定にあった `agent_url`・`token` は、端末（[create_terminal](api/create_terminal.md)）に移した。設定に書いても無視する
