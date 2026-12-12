# Agent

MCP（stdio、JSON-RPC 2.0、1 行 1 メッセージ）で `click` と `press_key` を受け、Windows の入力を `SendInput` で送る。Go 1.10・標準ライブラリだけ。

## tool

- `click`：`x`, `y`（画面の座標・物理ピクセル）へ動かして左クリック
- `press_key`：`key` を 1 回に 1 キー（例 `T`、`3`、`Tab`、`Enter`、`Ctrl+A`）。修飾キーは Ctrl・Shift・Alt・Win。文字を打つのではなくキーを押すので、`T` は小文字の t になる。大文字や記号は `Shift+T` のように修飾キーを付ける

## keys.txt（キー表の追加・上書き）

exe と同じフォルダーに `keys.txt` を置くと、`press_key` のキー名を足したり直したりできる（ビルドし直し不要）。起動時に一度だけ読む。

```
# コメント
F1 = 0x70
f2 = 113      # 10 進でもよい
```

- 1 行に `名前 = 値`。値は 16 進（`0x70`）か 10 進で、0x01〜0xFE。名前は大文字小文字を区別しない
- 組み込みの表に足す・上書きするだけで、消すことはできない。修飾キー（Ctrl・Shift・Alt・Win）は対象外
- ファイルがなければ組み込みの表だけで動く。書き間違いの行はその行だけ飛ばし、行番号と理由を stderr に出す。起動時に読み込んだ件数と飛ばした件数も stderr に 1 行出す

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
