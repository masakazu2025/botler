# Agent

Windows の画面操作とコマンド実行を、LAN 内の Server から REST API で受け付けるエージェント。結果は Server に POST で返す。

* アーキテクチャ（構造・層の決まり）：[docs/architecture.md](docs/architecture.md)

* API の仕様：[docs/api/](docs/api/)

* 設定：[docs/config.md](docs/config.md)

* 判断の記録：[docs/adr/](docs/adr/)

## 技術スタック

| 種類 | 使うもの | 決まり |
|---|---|---|
| 言語 | Go 1.10 | 1.10 より新しい Go を使わない（[ADR-0001](docs/adr/0001-go110.md)） |
| ライブラリ | 標準ライブラリ | 標準ライブラリのほかのパッケージを使わない（[ADR-0001](docs/adr/0001-go110.md)） |
| ビルドの対象 | Windows（`GOOS=windows`・`GOARCH=386`） | XP で動く実行ファイルにする（[ADR-0001](docs/adr/0001-go110.md)） |

- 依存の全部：なし（標準ライブラリだけ。Go 1.10 にはモジュールがないので `go.mod` もない）

## 制約

部品全体にかかる制約。使う人から見える振る舞いの制約は [docs/LIMITS.md](../docs/LIMITS.md)、エンドポイントごとの制約は [docs/api/](docs/api/) の各ページにある。

- UIA を入れない。撮る・押すの最小限の仕様にする（[ADR-0002](docs/adr/0002-no-uia.md)）
- 1 回のコマンドに最大 1000 秒ほどかかりうる。排他ロックの待ち時間も含む。呼び出し側が先にタイムアウトする場合は考慮していない（#8・#18）
- 画面入力を使う tool を同時に送ったのは 4 つまで。5 つ以上は試していない（#18）
- 結果受信エンドポイントの応答が遅い間、送信が終わるまで画像をメモリに保持し続ける。送信のタイムアウトは 30 秒（#28）
- 別の PC から LAN 越しに送信することは試していない。同じ PC の LAN 側 IP から送っただけ（#28）
- 大量のコマンドを同時に送る負荷は試していない（#28）

## ビルド

Go 1.10 で、Windows 向けに作る（リポジトリの根で）。

```
cd agent
set GOOS=windows
set GOARCH=386
go build -o botler-agent.exe .
```

## テスト

```sh
GO110=<Go 1.10 の go のパス> bash .github/scripts/go110.sh
```
