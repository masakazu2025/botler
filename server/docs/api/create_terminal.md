# POST /api/terminals

[API リファレンス](README.md) の 1 つ。

## 概要

- 端末を登録する。端末は、業務アプリが動き、Agent が入っている機械。Agent の宛先（`agent_url`）と鍵（`token`）を端末ごとに持つ
- `db_path` の sqlite に置くので、Server を作り直しても残る

## リクエスト

`POST /api/terminals`

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `name` | string | 必須 | 空でない 100 文字まで。ほかの端末と重ならない |
| `agent_url` | string | 必須 | Agent の REST の URL（`http://` だけ）。例 `http://127.0.0.1:8750`。末尾の `/` は落とす |
| `token` | string | 必須 | Agent の `rest.token` と同じ。16 文字以上、空白なし |
| `app_settings_dir` | string | 任意・空可 | 業務アプリの設定ファイルがあるフォルダー（UNC パスも可）。キーマップを作る元 |

## レスポンス

`201` で次を返す。

| フィールド | 型 | 説明 |
|---|---|---|
| `terminal_id` | string | Server が振る（例 `t-1a2b3c4d5e6f`） |
| `name` | string | 登録した名前 |
| `agent_url` | string | 登録した Agent の URL |
| `app_settings_dir` | string | 登録した設定フォルダー |

## エラー

| ステータスコード | エラーコード | 条件 |
|---|---|---|
| 400 | `invalid_request` | 悪い入力 |
| 409 | `conflict` | `name` が重なる |

## 動作の詳細

- `token` は平文で入るので、DB のファイルは Server の機械の中だけに置く
- `token` は、登録・更新で受けるだけで、一覧・取得では返さない（返す必要がなく、見えるところを増やさないため）。忘れたら更新で付け直す
- 表に列を足したので、以前の `db_path` の sqlite はそのままでは使えない。作り直す（ファイルを消して起動し直す。端末は登録し直す）
- 保存の形（`keymap_json`）を変えたので、古い sqlite は作り直す

### キーマップ

シナリオにキー名（ボタン名）で書き、流すときにその端末のキーマップで VK 文字列に置き換えて押すための、キー名 → VK 文字列の対応。例：`編集` → `VK_F2`、`検索` → `VK_SHIFT+VK_F5`。

- 作るのは、端末の登録（POST）と更新（[PUT](update_terminal.md)。どの項目を変えるときも作り直す）のときだけ。流すたびには作らない。端末に付けて DB に保存する。設定ファイルを直したら、更新（`app_settings_dir` を同じ値で送ってよい）で取り込み直す
- 設定の読み取りはアプリごとに差し替えられる（service は `KeymapReader` を受け取り、`main.py` が mockapp 用の `MockappKeymapReader` を渡す）
- mockapp 用：`<app_settings_dir>\footer.csv` を読む。ファイルがなければ既定の内容。形式と不正な行の扱いは `mockapp/README.md` の「footer.csv（フッターのボタン）」のとおり。キー名は `button` 列で、`F2` → `VK_F2`、`Shift+F5` → `VK_SHIFT+VK_F5` にする
- 画面をまたいで同じボタン名に違うキーが割り当てられていれば、その名前は重なり（`conflict` が真、`key` は `null`）。同じキーなら重なりではない
- 名前ごとのキーマップとは別に、画面ごとの割り当て（画面, キー名 → VK 文字列）も持つ（`screen_keymap`）。mockapp では `footer.csv` の `screen` 列が画面。画面の順は `footer.csv` の画面の順（list・new・edit・settings）で、画面の中は行の順。重なりの名前も、`screen` を指定すれば押せる
- `app_settings_dir` が空なら、キーマップは空。読めない（フォルダーがない・権限がない・UTF-8 でないなど）ときも、登録・更新は成功させ、キーマップは空にして、理由を `keymap_error` に保存する

## 呼び出し順序

Agent より先に端末を登録する（[receive_results](receive_results.md)）。登録した `token` を Agent の `rest.token` に合わせる（[Agent の設定との組み合わせ](README.md#agent-の設定との組み合わせ)）。

## 制限事項

- 業務アプリの設定から読むのは、mockapp の footer.csv 用（`mockapp_keymap.py`）だけ。ほかのアプリは読み取りを足す（#39）
