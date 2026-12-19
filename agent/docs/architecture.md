# Agent のアーキテクチャ

## ディレクトリ構成

依存関係のルールを確かめる単位（パッケージ・フォルダー）まで、ツリーで書く。

```text
agent/
  main.go   起動。設定を読み、二重起動を防ぎ、REST の API を立ち上げる
  config/   `botler.json` の読み込みと検証
  win/      Windows に触る所（画面の撮影・`SendInput`・子プロセス）
  tools/    各 tool の引数の検証と判断
  orch/     tool の振り分け・排他ロック・job の管理
  rest/     REST のハンドラー（受けた JSON の検証・結果の POST）
  fake/     テスト用の偽物（テストからだけ import する）
```

## 依存関係のルール

import してよい向き（矢印の先を import する）：

```text
main  -> config, orch, rest, tools, win
rest  -> config, orch, tools
orch  -> config, tools
tools -> win
config, win -> （何も import しない）
fake  -> tools        （orch・rest のテストからだけ import される）
```

linter（`.github/scripts/agent-layers.sh`）で、CI が確かめている。ルールは [layers.txt](../layers.txt) にある。
