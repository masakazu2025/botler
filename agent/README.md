# Agent

Windows の画面操作とコマンド実行を、LAN 内の Server から REST API で受け付けるエージェント。結果は Server に POST で返す。

- アーキテクチャ（制約・構造・層の決まり）：[docs/architecture.md](docs/architecture.md)
- API の仕様：[docs/api/](docs/api/)
- 設定：[docs/config.md](docs/config.md)
- 判断の記録：[docs/adr/](docs/adr/)
- 使う人から見える制約：[docs/LIMITS.md](../docs/LIMITS.md)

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
