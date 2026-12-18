# Agent

Windows の画面操作とコマンド実行を、LAN 内の Server から REST API で受け付けるエージェント。結果は Server に POST で返す。入力は `SendInput` で送り、コマンドは子プロセスで実行する。Go 1.10・標準ライブラリのみ（XP で動く実行ファイルを作るため）。

- API 仕様と tool の一覧：[rest/README.md](rest/README.md)
- 制約とやらないこと：[LIMITS.md](LIMITS.md)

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

## 設定（botler.json）

上限・デフォルト値・保存先・接続先は、exe と同じフォルダーの `botler.json` で変えられる。書き換えて Agent を起動し直せば効く（ビルドし直さない）。

- Agent は同じログオンセッションで同時に 1 つだけ動く。2 つ目は理由を出して終わる（exit 1）
- `rest` の 4 項目は必須（なければ理由を stderr に出して終了する。ポートは開かない）。それ以外は省略でき、省略した項目は初期値になる
- 全部の初期値を書いたサンプルが [botler.example.json](botler.example.json)。コピーして `botler.json` にし、変えたいところだけ残すとよい（ほかは消してよい）。`rest` の書き方は [botler.rest.example.json](botler.rest.example.json)
- 悪い設定（壊れた JSON・知らないキー・型違い・意味のない値）のときは、起動せずに stderr に「どのキーがなぜ悪いか」を出して終了コード 1 で終わる。値が範囲外とは、0 以下、初期値が上限より大きい、など
- 起動時に 1 回だけ読む。動いている Agent には効かない

| キー | 初期値 | 意味 |
| --- | --- | --- |
| `exec_command.default_timeout_sec` | 30 | exec_command の `timeout_sec` を省いたときの秒数（1〜上限） |
| `exec_command.max_timeout_sec` | 600 | `timeout_sec` の上限（1 以上） |
| `exec_command.default_max_output_bytes` | 65536 | `max_output_bytes` を省いたときの値（0〜上限。0 は上限なし） |
| `exec_command.max_max_output_bytes` | 1073741824 | `max_output_bytes` の上限（1 以上） |
| `jobs.max_running` | 3 | 同時に動かせる job の数（1 以上） |
| `jobs.max_finished` | 16 | 終わった job を覚えておく数（1 以上） |
| `jobs.default_timeout_sec` | 600 | start_job の `timeout_sec` を省いたときの秒数（1〜上限） |
| `jobs.max_timeout_sec` | 3600 | start_job の `timeout_sec` の上限（1 以上） |
| `jobs.default_max_output_bytes` | 65536 | start_job の `max_output_bytes` を省いたときの値（1〜上限） |
| `jobs.max_max_output_bytes` | 1048576 | start_job の `max_output_bytes` の上限（1 以上） |
| `screenshot.dir` | `"shots"` | 画像の保存先。相対なら exe のフォルダーから、絶対（`D:\\pics` など。JSON では `\` を 2 つ書く）ならそのまま |
| `rest.listen` | なし（必須） | 待ち受けアドレス。IP アドレス:ポート（ホスト名は不可） |
| `rest.token` | なし（必須） | Bearer トークン。16 文字以上、空白なし。受信・送信の両方で使う。Server はこのトークンで Agent を識別する |
| `rest.allow` | なし（必須） | 接続を許可するクライアントの IP アドレスか CIDR の配列。空配列は不可 |
| `rest.result_url` | なし（必須） | 結果の送信先 URL。`http://` のみ |

例（job を 5 つまで、保存先を別のフォルダーにする）：

```json
{
  "jobs": {
    "max_running": 5
  },
  "screenshot": {
    "dir": "D:\\pics"
  }
}
```

内部の仕組みの定数（tool 名、状態名、時刻の書式など）は設定にしない。

## ビルド

Go 1.10 で、Windows 向けに作る（リポジトリの根で）。

```
cd agent
set GOOS=windows
set GOARCH=386
go build -o botler-agent.exe .
```

確かめは `GO110=<Go 1.10 の go のパス> bash .github/scripts/go110.sh`。

## 起動

`botler-agent.exe` を、`botler.json`（`rest` の設定つき）と同じフォルダーに置いて起動する。リモートの端末ではバックグラウンドで動かす。stdin は使わない（閉じても終了しない）。
