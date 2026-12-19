# botler Server

STEP の並び（シナリオ）を受け、保存せずに裏で流し、Agent に命令を順に送る。流す先は、登録した端末（業務アプリが動き、Agent が入っている機械）。結果は Agent から `/results` に届き、`GET /api/runs/<run_id>` で見られる。端末は sqlite に残るが、run は今はメモリにだけ持つので、Server を止めると消える。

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
| `db_path` | 端末を置く sqlite のファイルのパス。なければ作る。相対パスは Server を起動した場所から。必須 |
| `step_timeout_s` | 1 STEP の結果を待つ秒。必須 |
| `click_button` | 省略可。STEP `click_button` の設定（下）。書かなかった項目は既定 |

### click_button の設定

どれも省略可。

| キー | 既定 | 中身 |
|---|---|---|
| `fonts` | Yu Gothic UI・Meiryo UI・Meiryo・Yu Gothic・BIZ UDGothic・MS UI Gothic・MS Gothic | フォントを決めるときの候補（Server の Windows に入っているフォント名） |
| `size_min`・`size_max` | 9・24 | 大きさの候補（物理ピクセル） |
| `threshold` | 0.62 | この点（0〜1）以上を「見つかった」とする |
| `decide_max_words` | 5 | フォントを決めるときに照らす言葉の数の上限 |
| `retry_interval_ms` | 200 | 見つからないとき、次に撮るまでの間 |
| `timeout_ms` | 10000 | STEP が `timeout_ms` を持たないときの、見つかるまで待つ上限 |

以前の設定にあった `agent_url`・`token` は、端末（下）に移した。設定に書いても無視する。

## 端末

端末は、業務アプリが動き、Agent が入っている機械。Agent の宛先（`agent_url`）と鍵（`token`）を端末ごとに持つ。`db_path` の sqlite に置くので、Server を作り直しても残る。token は平文で入るので、DB のファイルは Server の機械の中だけに置く。

| 項目 | 中身 |
|---|---|
| `terminal_id` | Server が振る（例 `t-1a2b3c4d5e6f`） |
| `name` | 必須。空でない 100 文字まで。ほかの端末と重ならない |
| `agent_url` | Agent の REST の URL（`http://` だけ）。例 `http://127.0.0.1:8750`。末尾の `/` は落とす |
| `token` | Agent の `rest.token` と同じ。16 文字以上、空白なし |
| `app_settings_dir` | 省略可・空可。業務アプリの設定ファイルがあるフォルダー（UNC パスも可）。キーマップを作る元 |

token は、登録・更新で受けるだけで、一覧・取得では返さない（返す必要がなく、見えるところを増やさないため）。忘れたら更新で付け直す。

表に列を足したので、以前の `db_path` の sqlite はそのままでは使えない。作り直す（ファイルを消して起動し直す。端末は登録し直す）。

### キーマップ

シナリオにキー名（ボタン名）で書き、流すときにその端末のキーマップで VK 文字列に置き換えて押すための、キー名 → VK 文字列の対応。例：`編集` → `VK_F2`、`検索` → `VK_SHIFT+VK_F5`。

- 作るのは、端末の登録（POST）と更新（PUT。どの項目を変えるときも作り直す）のときだけ。流すたびには作らない。端末に付けて DB に保存する。設定ファイルを直したら、更新（`app_settings_dir` を同じ値で送ってよい）で取り込み直す
- 設定の読み取りはアプリごとに差し替えられる（service は `KeymapReader` を受け取り、`main.py` が mockapp 用の `MockappKeymapReader` を渡す）
- mockapp 用：`<app_settings_dir>\footer.csv` を読む。ファイルがなければ既定の内容。形式と不正な行の扱いは `mockapp/README.md` の「footer.csv（フッターのボタン）」のとおり。キー名は `button` 列で、`F2` → `VK_F2`、`Shift+F5` → `VK_SHIFT+VK_F5` にする
- 画面をまたいで同じボタン名に違うキーが割り当てられていれば、その名前は重なり（`conflict` が真、`key` は `null`）。同じキーなら重なりではない
- 名前ごとのキーマップとは別に、画面ごとの割り当て（画面, キー名 → VK 文字列）も持つ（`screen_keymap`）。mockapp では `footer.csv` の `screen` 列が画面。画面の順は `footer.csv` の画面の順（list・new・edit・settings）で、画面の中は行の順。重なりの名前も、`screen` を指定すれば押せる
- 保存の形（`keymap_json`）を変えたので、古い sqlite は作り直す
- `app_settings_dir` が空なら、キーマップは空。読めない（フォルダーがない・権限がない・UTF-8 でないなど）ときも、登録・更新は成功させ、キーマップは空にして、理由を `keymap_error` に保存する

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

## API

- `POST /api/terminals`：`{"name", "agent_url", "token"}`（必須）と `app_settings_dir`（省略可）。`201` で `{"terminal_id", "name", "agent_url", "app_settings_dir"}`。name が重なると 409 `conflict`
- `GET /api/terminals`：`{"terminals": [...]}`（name 順）。`GET /api/terminals/<terminal_id>`：1 台。知らない ID は 404。どちらも token は返さない。1 台の取得だけ、`keymap`（`[{"name", "key"（VK 文字列か null）, "conflict"}]`）と `keymap_error`（文字列か null）、`screen_keymap`（`[{"screen", "name", "key"（VK 文字列）}]`。画面の順・画面の中は行の順）も返す
- `PUT /api/terminals/<terminal_id>`：`name`・`agent_url`・`token`・`app_settings_dir` のうち渡した項目だけ変える（1 つは要る）。`200` で更新後の端末。name が重なると 409、知らない ID は 404
- `DELETE /api/terminals/<terminal_id>`：`204`。知らない ID は 404。流している run は、始めたときの agent_url・token で続ける
- `POST /api/runs`：`{"terminal_id": "t-...", "steps": [{"tool": "click", "arguments": {"x": 1, "y": 2}}, ...]}`。tool は click・press_key・focus_window・wait（`ms` は 0〜60000。Server が待つ）・click_button。STEP は 1〜100 個。`terminal_id` は必須で、その端末の `agent_url`・`token` で Agent に送る（`click_button` の screenshot・click も同じ端末）。知らない `terminal_id` は 404。流し始めて `202 {"run_id": "..."}`
- STEP `press_key`：`arguments.key`（VK 文字列。例 `VK_F2`、`VK_SHIFT+VK_F5`）か `arguments.name`（キー名）のどちらか一方が必須（両方・どちらもなしは 400）。`name` は、受け付けるとき（202 を返す前）にその端末のキーマップで VK 文字列に置き換え、Agent には `key` で送る（run の STEP の `arguments` も `key` になる）。キーマップにない名前と、重なりの名前（`screen` なし）は 400 で、理由を message に書く（重なりは「`arguments.screen` で画面を指定する」と促す）。`arguments.screen`（文字列。省略可）は `name` と一緒にだけ送れる（`key` との組み合わせ・空文字・文字列でないものは 400）。付けると、その画面の割り当てで VK 文字列に置き換える（重なりの名前も押せる）。その画面がない・その画面にその名前がないときは 400。Agent には `screen`・`name` を落として `key` だけで送る
- STEP `click_button`：画面からボタン名の文字を見つけて、その真ん中を押す。Agent の `screenshot` で画面を撮り、ボタン名から描いたひな形を照らし、`click` で押す（Agent は変えない）。Windows の Server が文字を描くので、フォントは Server の機械に要る
  - `name`（必須）：ボタンの文字
  - `region`（省略可）：`{"x", "y", "width", "height"}`。メインの画面の左上を原点とする物理ピクセル（`click` と同じ）。ここだけを探す。省略すると撮った画面全体（逃げ道。広いほど遅く、同じ文字が別の所にあると取り違える）
  - `font`（省略可）：`{"family", "size"}`。指定なしなら探して決める。片方だけなら、もう片方を探す
  - `timeout_ms`（省略可、0〜600000）：見つかるまで撮り直し、過ぎたら STEP を失敗にして run を止める。0 は 1 回だけ。省略は設定の `click_button.timeout_ms`
  - フォントは、最初の `click_button` で候補（`fonts` × `size_min`〜`size_max`）を総当たりして 1 通りに決め、その run の間だけ覚えて、以後はそれだけで探す。決めるときは、その run の `click_button` の名前（先頭が今の名前）で票を取る。暗い配色は白黒を反して照らす
  - STEP の `text`：成功は `clicked (x, y)`・`score`・`shots`（撮った回数）・`found_ms`（見つけるまで）・`font`・`font_decide_ms`（決めた STEP だけ）。失敗は `not found`・最高点と位置・`shots`・`elapsed_ms`・`font`
- `GET /api/runs/<run_id>`：`terminal_id`・`state`（running・succeeded・failed）と、STEP ごとの `state`（pending・running・succeeded・failed・skipped）・`text`・`error`。知らない run_id は 404
- `POST /results`：Agent の結果を受けるエンドポイント（`Authorization: Bearer <token>`。chunked も受ける）。本文は JSON 1 つのエンベロープ（`type`・`sent_at`・`agent.version`・`body`。形は Agent の [REST API 仕様](../docs/agent/rest/README.md)）。token は、結果の id（`<run_id>-NN…`）を待っている run の端末の token と同じでなければ 401。待っている STEP がない id（知らない run など）は、どれかの端末の token なら 200 `unknown`。`type` が `started` のものは、Agent が起動した知らせで、結果の待ち合わせには回さず、ログに端末名を出して 200 `accepted`

悪い入力は 400 で `{"error": {"code": "...", "message": "..."}}`。STEP が失敗（Agent の結果の `ok` が偽・202 以外・つながらない・時間切れ。click_button は timeout_ms を過ぎても見つからない）すると、残りは skipped で run は failed になる。

## 確かめ

リポジトリの根で `bash .github/scripts/server.sh`（uv で ruff check・ruff format --check・pytest）。
