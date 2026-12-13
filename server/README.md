# botler Server

STEP の並び（シナリオ）を受け、保存せずに裏で流し、Agent に命令を順に送る。結果は Agent から `/results` に届き、`GET /api/runs/<run_id>` で見られる。今は run をメモリにだけ持つので、Server を止めると消える。

## 入れ方と起動

Python 3.12 と [uv](https://docs.astral.sh/uv/)。依存は `server/pyproject.toml` に書き、`server/uv.lock` で固定する。`pip` は使わない。

```
cd server
uv sync
uv run python -m botler_server botler-server.json
```

Flask の開発用サーバー（threaded）で起動する。設定が悪いときは、何が悪いかを stderr に出して終わる。

## 設定（JSON）

`botler-server.example.json` を写して使う。

| キー | 中身 |
|---|---|
| `listen` | `host:port`。Agent から結果を受けるので、Agent から届くアドレスにする |
| `agent_url` | Agent の REST の URL（`http://` だけ）。例 `http://127.0.0.1:8750` |
| `token` | Agent の `rest.token` と同じ。16 文字以上、空白なし |
| `step_timeout_s` | 1 STEP の結果を待つ秒。必須 |

## Agent の設定との組み合わせ

同じ機械で動かす例。Server の `listen` を `127.0.0.1:9000` にしたとき、Agent の botler.json の `rest` 節はこうする。

```json
"rest": {
  "listen": "127.0.0.1:8750",
  "token": "Server の token と同じ文字列",
  "allow": ["127.0.0.1"],
  "result_url": "http://127.0.0.1:9000/results"
}
```

- Server の `agent_url` は Agent の `rest.listen` に合わせる（`http://127.0.0.1:8750`）
- Server の `token` は Agent の `rest.token` と同じ
- Agent の `allow` に Server の IP を入れる（同じ機械なら `127.0.0.1`）
- Agent の `result_url` は Server の `listen` に合わせ、末尾を `/results` にする

## API

- `POST /api/runs`：`{"steps": [{"tool": "click", "arguments": {"x": 1, "y": 2}}, ...]}`。tool は click・press_key・focus_window・wait（`ms` は 0〜60000。Server が待つ）。STEP は 1〜100 個。流し始めて `202 {"run_id": "..."}`
- `GET /api/runs/<run_id>`：`state`（running・succeeded・failed）と、STEP ごとの `state`（pending・running・succeeded・failed・skipped）・`text`・`error`。知らない run_id は 404
- `POST /results`：Agent の結果の受け口（`Authorization: Bearer <token>`、multipart・chunked）

悪い入力は 400 で `{"error": {"code": "...", "message": "..."}}`。STEP が失敗（Agent が `is_error`・202 以外・つながらない・時間切れ）すると、残りは skipped で run は failed になる。

## 確かめ

リポジトリの根で `bash .github/scripts/server.sh`（uv で ruff check・ruff format --check・pytest）。
