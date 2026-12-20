# Agent のアーキテクチャ

## ディレクトリ構成

依存関係のルールを確かめる単位（パッケージ・フォルダー）まで、ツリーで書く。

```text
agent/
  src/          Go のコード（import のパスは `botler/agent/src/...`）
    main.go     起動。設定を読み、二重起動を防ぎ、REST の API を立ち上げる
    config/     `botler.json` の読み込みと検証
    win/        Windows に触る所（画面の撮影・`SendInput`・子プロセス）
    tools/      各 tool の処理の本体
    orch/       tool の実行制御（排他ロック・job）
    rest/       REST のハンドラー（受けた JSON の検証・結果の POST）
    fake/       テストダブル（偽の `Input`・`Shooter`。テストからだけ import する）
    layers.txt  import してよい向き（下の「依存関係のルール」）
  examples/     設定の例（`botler.example.json`・`botler.rest.example.json`。`config` のテストも読む）
  docs/         ドキュメント
```

## レイヤー構成

上の層が下の層を呼ぶ。`config` は `main`・`rest`・`orch` から読まれる。

- `main`：コンポーネントをつないで起動する
- `rest`：HTTP でコマンドを受けて `orch` に渡し、結果を Server に POST する
- `orch`：tool の実行制御。tool の排他ロックと、job の管理を受け持つ
- `tools`：各 tool の処理の本体。`win` の小さな操作を組み合わせて、1 つの tool の動きにする
- `win`：Windows の API の呼び出し（画面の撮影・`SendInput`・子プロセス）。画面のない CI ではテストできないので、API をただ呼ぶだけにし、処理は `tools` に寄せる
- `config`：`botler.json` の読み込みと検証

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

linter（`.github/scripts/agent-layers.sh`）で、CI が確かめている。ルールは [layers.txt](../src/layers.txt) にある。
