# Agent（直す人向け）

Agent のコードの構成とビルドの仕方。使い方（設定・起動）・API 仕様・制約は [docs/agent/](../docs/agent/README.md) にある。

## パッケージの構成

| パッケージ | 役目 |
| --- | --- |
| main | 起動。設定を読み、二重起動を防ぎ、REST の API を立ち上げる |
| config | `botler.json` の読み込みと検証 |
| win | Windows に触る所（画面の撮影・`SendInput`・子プロセス） |
| tools | 各 tool の引数の検証と判断 |
| orch | tool の振り分け・排他ロック・job の管理 |
| rest | REST のハンドラー（受けた JSON の検証・結果の POST） |
| fake | テスト用の偽物（テストからだけ import する） |

import してよい向き（矢印の先を import する）：

```text
main  -> config, orch, rest, tools, win
rest  -> config, orch, tools
orch  -> config, tools
tools -> win
config, win -> （何も import しない）
fake  -> tools        （orch・rest のテストからだけ import される）
```

正は [layers.txt](layers.txt)。CI（`.github/scripts/agent-layers.sh`）が `go list` と突き合わせる。

## ビルド

Go 1.10 で、Windows 向けに作る（リポジトリの根で）。

```
cd agent
set GOOS=windows
set GOARCH=386
go build -o botler-agent.exe .
```

確かめは `GO110=<Go 1.10 の go のパス> bash .github/scripts/go110.sh`。
