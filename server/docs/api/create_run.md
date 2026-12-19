# POST /api/runs

[API リファレンス](README.md) の 1 つ。

## 概要

- シナリオ（STEP の並び）を流し始める。`terminal_id` の端末の `agent_url`・`token` で Agent に送る（`click_button` の screenshot・click も同じ端末）

## リクエスト

`POST /api/runs`

```json
{
  "terminal_id": "t-...",
  "steps": [
    {
      "tool": "click",
      "arguments": {
        "x": 1,
        "y": 2
      }
    }
  ]
}
```

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `terminal_id` | string | 必須 | 流す先の端末 |
| `steps` | array | 必須 | STEP の並び。1〜100 個。各 STEP は `tool` と `arguments` を持つ。tool は `click`・`press_key`・`focus_window`・`wait`・`click_button` |

STEP `wait` の `arguments.ms` は 0〜60000。Server が待つ。

### STEP `press_key`

- `arguments.key`（VK 文字列。例 `VK_F2`、`VK_SHIFT+VK_F5`）か `arguments.name`（キー名）のどちらか一方が必須（両方・どちらもなしは 400）
- `name` は、受け付けるとき（202 を返す前）にその端末のキーマップで VK 文字列に置き換え、Agent には `key` で送る（run の STEP の `arguments` も `key` になる）
- キーマップにない名前と、重なりの名前（`screen` なし）は 400 で、理由を `message` に書く（重なりは「`arguments.screen` で画面を指定する」と促す）
- `arguments.screen`（文字列。省略可）は `name` と一緒にだけ送れる（`key` との組み合わせ・空文字・文字列でないものは 400）。付けると、その画面の割り当てで VK 文字列に置き換える（重なりの名前も押せる）。その画面がない・その画面にその名前がないときは 400。Agent には `screen`・`name` を落として `key` だけで送る
- キーマップは [create_terminal](create_terminal.md) の「キーマップ」を参照

### STEP `click_button`

画面からボタン名の文字を見つけて、その真ん中を押す。Agent の `screenshot` で画面を撮り、ボタン名から描いたひな形を照らし、`click` で押す（Agent は変えない）。Windows の Server が文字を描くので、フォントは Server の機械に要る。

| `arguments` | 型 | 必須 | 説明 |
|---|---|---|---|
| `name` | string | 必須 | ボタンの文字 |
| `region` | object | 任意 | `{"x", "y", "width", "height"}`。メインの画面の左上を原点とする物理ピクセル（`click` と同じ）。ここだけを探す。省略すると撮った画面全体（逃げ道。広いほど遅く、同じ文字が別の所にあると取り違える） |
| `font` | object | 任意 | `{"family", "size"}`。指定なしなら探して決める。片方だけなら、もう片方を探す |
| `timeout_ms` | integer | 任意 | 0〜600000。見つかるまで撮り直し、過ぎたら STEP を失敗にして run を止める。0 は 1 回だけ。省略は設定の `click_button.timeout_ms`（[設定リファレンス](../config.md)） |

- フォントは、最初の `click_button` で候補（`fonts` × `size_min`〜`size_max`）を総当たりして 1 通りに決め、その run の間だけ覚えて、以後はそれだけで探す。決めるときは、その run の `click_button` の名前（先頭が今の名前）で票を取る。暗い配色は白黒を反して照らす
- STEP の `text`：成功は `clicked (x, y)`・`score`・`shots`（撮った回数）・`found_ms`（見つけるまで）・`font`・`font_decide_ms`（決めた STEP だけ）。失敗は `not found`・最高点と位置・`shots`・`elapsed_ms`・`font`

## レスポンス

`202` で流し始めて、次を返す。

| フィールド | 型 | 説明 |
|---|---|---|
| `run_id` | string | run の ID。[get_run](get_run.md) で結果を取りに来る |

## エラー

| ステータスコード | エラーコード | 条件 |
|---|---|---|
| 400 | `invalid_request` | 悪い入力（STEP の数・`terminal_id` が必須・`press_key` の `key`・`name`・`screen` など） |
| 404 | `not_found` | 知らない `terminal_id` |

## 動作の詳細

- STEP が失敗すると、残りは `skipped` で run は `failed` になる（[共通の動作](README.md#共通の動作)）

## 呼び出し順序

[POST /api/terminals](create_terminal.md) で端末を登録してから呼び、[GET /api/runs/&lt;run_id&gt;](get_run.md) で結果を取りに来る。

## 制限事項

- tool は click・press_key・focus_window・wait・click_button だけ（#40・#39）
- STEP `focus_window` は `title` だけを受ける。Agent の `pid`・`process` では絞れない（#97）
- `click_button`：フォントを決める間は 1 回で数秒かかる（全画面で 3〜14 秒。`region` で絞ると短い）。決めるあいだは `timeout_ms` を見ない（#39）
- `click_button`：フォントの決め方は、その run の click_button の名前の票の多数決。名前が 1 つだけだと外すことがある（画面にほかの場所に似た字があるとき）。そのときは `font` を指定する（#39）
- `click_button`：`region` は整数の物理ピクセルだけ。割合は使えない（#39）
- `click_button`：同じ run の中でフォントを 1 通りしか持たない。画面ごとにフォントが違うアプリは、`font` で指定する（#39）
- `click_button`：見つける処理は click を知らない独立したモジュール（`button_finder.py`）だが、find の STEP・変数は作っていない（#39）
