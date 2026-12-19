# Agent のアーキテクチャ

## 制約

部品全体にかかる制約。エンドポイントごとの制約は [api/](api/) の各ページにある。

- Agent は Go 1.10 で、標準ライブラリだけを使う（[ADR-0001](adr/0001-go110.md)）
- UIA を入れない。撮る・押すの最小限の仕様にする（[ADR-0002](adr/0002-no-uia.md)）
- 1 回のコマンドに最大 1000 秒ほどかかりうる。排他ロックの待ち時間も含む。呼び出し側が先にタイムアウトする場合は考慮していない（#8・#18）
- 画面入力を使う tool を同時に送ったのは 4 つまで。5 つ以上は試していない（#18）
- 結果受信エンドポイントの応答が遅い間、送信が終わるまで画像をメモリに保持し続ける。送信のタイムアウトは 30 秒（#28）
- 別の PC から LAN 越しに送信することは試していない。同じ PC の LAN 側 IP から送っただけ（#28）
- 大量のコマンドを同時に送る負荷は試していない（#28）

## 構造

import の向きを確かめる単位（パッケージ・フォルダー）まで、ツリーで書く。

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

## import の向き

import してよい向き（矢印の先を import する）：

```text
main  -> config, orch, rest, tools, win
rest  -> config, orch, tools
orch  -> config, tools
tools -> win
config, win -> （何も import しない）
fake  -> tools        （orch・rest のテストからだけ import される）
```

linter（`.github/scripts/agent-layers.sh`）で、CI が確かめている。決まりは [layers.txt](../layers.txt) にある。
