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
  fake/     テストダブル（偽の `Input`・`Shooter`。テストからだけ import する）
```

## レイヤー構成

- `main` はコンポーネントをつないで起動するだけ。処理を書かない
- `rest` は HTTP でコマンドを受けて `orch` に渡し、結果を Server に POST する。tool を動かすときは `orch` を呼ぶ
- `orch` は tool の振り分け・画面入力の排他ロック・job の管理をする
- `tools` は click・press_key・focus_window・screenshot・exec_command を 1 つにつき 1 ファイルで持ち、引数の検証と判断をする。排他ロックは扱わない
- start_job・job_status・stop_job は `orch` の `jobs.go` にある
- `win` は Windows に触る処理（画面の撮影・`SendInput`・子プロセス）だけを持つ
- `config` は `botler.json` を読み、検証する。デフォルト値は `config` の 1 か所に置く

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
