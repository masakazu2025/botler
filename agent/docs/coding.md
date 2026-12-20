# Agent のコーディングの決まり

Agent（`agent/`）のコードとテストを書く人に向けた決まり。層の分け方は [architecture.md](architecture.md) にある。

## 指針

細則にない場面では、指針に沿って決める。

1. 書き方は [Effective Go](https://go.dev/doc/effective_go) と [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) に従う。このページとぶつかるときは、このページに従う
2. Agent は、どんな失敗でも止まらない。人のいない PC で動くので、落ちると Server からも立ち上げ直せないため。失敗はエラーとして Server に返し、エラーコードは [API リファレンス](api/README.md)の表にあるものだけを使う

## 細則

- 待ち時間・回数・上限の値を新しく作ったら、`botler.json` の項目にし、[config.md](config.md) の表と [botler.example.json](../examples/botler.example.json) に足す。遅い PC でも、ビルドし直さずに現場で直せるようにするため。Windows の API が決めている値は除く
- Windows の API に構造体を渡すときは、32 ビットと 64 ビットで大きさと渡し方を確かめるテストを書く（例：[src/win/input_windows_test.go](../src/win/input_windows_test.go) の `TestInputSize`）。誤っても CI は通り、32 ビットの実機でだけ壊れるため
- 不具合を直したら、その不具合で落ちるテストを同じ PR に足す

## 合格ライン

リリースの前に確かめる（[ADR-0004](adr/0004-coding-baseline.md)）。

- `config`・`orch`・`rest`・`tools` のテストのカバレッジが、それぞれ 60% 以上。`win`・`fake`・`main` は数えない。`bash .github/scripts/go110.sh` が出す `coverage:` の行で見る
