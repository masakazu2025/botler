# Agent

MCP（stdio、JSON-RPC 2.0、1 行 1 メッセージ）で `click` と `press_key` を受け、Windows の入力を `SendInput` で送る。Go 1.10・標準ライブラリだけ。

## tool

- `click`：`x`, `y`（画面の座標・物理ピクセル）へ動かして左クリック
- `press_key`：`key` を 1 回に 1 キー（例 `T`、`3`、`Tab`、`Enter`、`Ctrl+A`）。修飾キーは Ctrl・Shift・Alt・Win。文字を打つのではなくキーを押すので、`T` は小文字の t になる。大文字や記号は `Shift+T` のように修飾キーを付ける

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
