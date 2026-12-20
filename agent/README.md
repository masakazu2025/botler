# Agent

Windows の画面操作とコマンド実行を、LAN 内の Server から REST API で受け付けるエージェント。結果は Server に POST で返す。

- アーキテクチャ（ディレクトリ構成・レイヤー構成）：[docs/architecture.md](docs/architecture.md)
- コーディングの決まり（指針・細則・合格ライン）：[docs/coding.md](docs/coding.md)
- API リファレンス：[docs/api/](docs/api/README.md)
- 設定リファレンス：[docs/config.md](docs/config.md)
- ADR：[docs/adr/](docs/adr/)

## 技術スタック

| カテゴリ | 技術 | バージョン | 選定理由 |
|---|---|---|---|
| 言語 | Go | 1.10（1.10 より新しい Go を使わない） | [ADR-0003](docs/adr/0003-go110-reason.md) |
| ライブラリ | 標準ライブラリ | Go 1.10 に付属するもの（ほかのパッケージを使わない） | [ADR-0003](docs/adr/0003-go110-reason.md) |
| ビルドの対象 | Windows（`GOOS=windows`・`GOARCH=386`） | XP 以降 | [ADR-0003](docs/adr/0003-go110-reason.md) |

- 採用しない技術：UIA（[ADR-0002](docs/adr/0002-no-uia.md)）
- 依存関係：なし（標準ライブラリだけ。Go 1.10 にはモジュールがないので `go.mod` もない）

## 制限事項

コンポーネント全体にかかる制限事項。使う人から見える振る舞いの制限事項は [docs/LIMITS.md](../docs/LIMITS.md)、エンドポイントごとの制限事項は API リファレンスの各ページにある。

- 画面入力を使う tool（click・press_key・focus_window）が排他ロックを待つ時間に上限はない。前の tool が終わるまで待ち続ける（#8・#18）
- 画面入力を使う tool を同時に送ったのは 50 個まで。51 個以上は試していない（#18・#138）
- 結果の送信先 URL（`result_url`）の応答が遅い間、送信が終わるまで画像をメモリに保持し続ける。送信のタイムアウトは 30 秒（`rest.send_timeout_sec` で変えられる。#28）
- 別の PC から LAN 越しに送信することは試していない。同じ PC の LAN 側 IP から送っただけ（#28）
- 画面入力を使わないコマンドを同時に送ったのは 200 個まで（screenshot と exec_command を半分ずつ）。201 個以上は試していない（#138）
- 起動して最初に大量のコマンドを同時に送ると、受け付け（`202`）が返るまで 5〜9 秒かかる。2 回目からは 0.2 秒ほどで返る。動画を再生していた PC では、起動直後に 200 個を送ったうち 1 個が接続の段階で失敗した。原因は分かっていない（#138）
- screenshot を同時に受けると、画像の数だけメモリを使う。32 ビットのプロセスなので、使えるメモリは 2 GB まで。動画を再生中の画面では、screenshot を同時に 100 個受けたところで、メモリが足りなくなって Agent が落ちた。静かな画面では、同時に 100 個でメモリ（Private）が約 340 MB まで増え、使い終わったメモリが OS に戻るまで 6〜9 分かかった（#138）

## ビルド

Go 1.10 で、Windows 向けに作る。Go 1.10 にはモジュールがないので、`agent` を GOPATH の `src\botler\agent` に写し、Go のコードがある `src` でビルドする（リポジトリの根で）。

```
set GOPATH=<作業用のフォルダー>
xcopy /E /I agent %GOPATH%\src\botler\agent
cd /d %GOPATH%\src\botler\agent\src
set GOOS=windows
set GOARCH=386
set CGO_ENABLED=0
go build -ldflags "-X main.version=<バージョン>" -o botler-agent.exe .
```

- `-ldflags` は、結果の `agent.version` に載るバージョンを埋める。省くと `dev` になる

## リリース

GitHub Releases に、タグごとに exe を置く。β版のあいだは pre-release にする。

- タグ：`agent/v<バージョン>`（例：`agent/v0.1.0-beta.1`）。main のコミットに打つ
- バージョン：タグから `agent/v` を除いたもの（例：`0.1.0-beta.1`）

1. main のコミットにタグを打ち、push する
2. タグのコミットを別のフォルダーに出す（`git worktree add <フォルダー> agent/v<バージョン>`）。そのフォルダーで「ビルド」の手順を回し、`-ldflags` でバージョンを埋める
3. exe と設定の例を置いて、pre-release を作る

```
gh release create agent/v<バージョン> --prerelease --title "Agent <バージョン>" botler-agent.exe agent/examples/botler.example.json agent/examples/botler.rest.example.json
```

## テスト

```sh
GO110=<Go 1.10 の go のパス> bash .github/scripts/go110.sh
```
