# Agent

MCP（stdio、JSON-RPC 2.0、1 行 1 メッセージ）で `click`・`press_key`・`focus_window`・`run_steps` を受け、Windows の入力を `SendInput` で送る。Go 1.10・標準ライブラリだけ。

## tool

- `click`：`x`, `y`（画面の座標・物理ピクセル）へ動かして左クリック
- `press_key`：`key` を 1 回に 1 キー押して離す。書き方は 2 つだけ
  - `VK_XX`：Windows の仮想キー名（winuser.h の `VK_` 定数のうちキーボードのもの。例 `VK_F11`、`VK_RETURN`）。公式にはない `VK_A`〜`VK_Z`・`VK_0`〜`VK_9` も受ける
  - 16 進：`0x01`〜`0xFE`（例 `0x7A`）
  - 大文字・小文字は区別しない。`Tab`、`Ctrl`、`A`、10 進の `65` などは断る
  - `+` でつなぐと組み合わせになる。最後が押して離すキー、それより前は押しっぱなしにするキー（押す順に押し、逆順に離す）。例 `VK_CONTROL+VK_A`、`0x11+0x41`、`VK_SHIFT+0x41`
  - 文字を打つのではなくキーを押すので、`VK_T` は小文字の t になる。大文字は `VK_SHIFT+VK_T`
- `focus_window`：`title`（ウィンドウのタイトルの一部。大文字・小文字は区別しない）を含む、見えているトップレベルのウィンドウを前面に出す。続けて送る `click`・`press_key` をそのウィンドウに届けるのに使う
  - 最小化されていれば元に戻す
  - 一致が 0 件なら「見つからない」、2 件以上なら取り違えを防ぐため前面に出さず、一致したタイトルの一覧を返す（どちらも isError）
  - 前面化を断られたときは ALT を押して離してから出し直す。それでも前面に来なければ「前面に出せなかった」を返す
  - 成功すると、前面に出したウィンドウのタイトルを返す
- `run_steps`：`steps`（手順の配列、1〜100 個）を前から順に実行する。手順はキーを 1 つだけ持つオブジェクトで、`{"click": {"x": 100, "y": 200}}`・`{"press_key": "VK_CONTROL+VK_A"}`・`{"focus_window": "メモ帳"}`・`{"wait_ms": 200}`（0〜10000）のどれか
  - 手順の間に勝手な待ちは入れない。待つのは `wait_ms` を書いたときだけ
  - 実行の前に全体の形を確かめ、おかしければ一つも実行せずに、何番目の何がおかしいかを返す（isError）
  - 途中で失敗したらそこで止め、何番目の手順（中身つき）がなぜ失敗したかと、済んだ手順の数を返す（isError）。focus_window の 0 件・2 件以上の一致も失敗として止める
  - 成功は手順をすべて送ったことだけを表す。キーが効いたかどうかは表さない

キーの呼び名と VK の対応表は呼ぶ側が持つ。Agent は VK だけを知っている。

## ビルド

Go 1.10 で、Windows 向けに作る（リポジトリの根で）。

```
cd agent
set GOOS=windows
set GOARCH=386
go build -o botler-agent.exe .
```

確かめは `GO110=<Go 1.10 の go のパス> bash .github/scripts/go110.sh`。

## Claude Code への登録

```
claude mcp add botler -- C:\path\to\botler-agent.exe
```
