# start_job

[API リファレンス](README.md) の 1 つ。

## 概要

- 時間のかかる処理を非同期に起動する。同時実行できる job は 3 つまで（設定で変更可）。

## リクエスト

`POST /commands` の `tool` に `start_job` を入れ、`arguments` に次のパラメータを入れて送る。

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `kind` | string | 必須 | `exec_command` のみ |
| `args` | object | 必須 | kind ごとの引数。`exec_command` なら exec_command と同じ。ただし `timeout_sec` は 0（タイムアウトなし）か 1〜3600（デフォルト 600）、`max_output_bytes` は 1〜1048576（0 は拒否）。上限とデフォルトは設定で変更可 |

## レスポンス

```json
{
  "job_id": 1
}
```

`job_id` は 1 から始まる連番の整数。

## エラー

| エラーコード | 条件 |
|---|---|
| `invalid_argument` | 未知の kind・画面入力を使う kind・不正な `args` |
| `failed_precondition` | 同時実行数の上限に達している |
| `internal` | プロセスを起動できない |

## 動作の詳細

- 起動方法は [exec_command](exec_command.md) と同じ（Job Object・stdin は NUL・コンソールなし・UTF-8 に変換）。子プロセスは goroutine で監視する
- 許可する kind の一覧は [`agent/src/orch/jobs.go`](../../src/orch/jobs.go) の `jobKinds` の 1 か所にある
- 同時実行数の数え方：job の本体のプロセスが終了したら（タイムアウト・stop_job による終了も含む）、すぐ数から外す。出力の残りはその後バックグラウンドで読み終える（孫プロセスがパイプを握っていても約 1 秒で打ち切る）
- Agent が終了すると、job はプロセスツリーごと終了する。job 用の Job Object に `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` を付けていて、Agent のプロセスが終了するとハンドルが閉じるため
- job が自分で終了したときも、出力を読み終えた後にハンドルを閉じるので、残っている子プロセス（`start` で起動したもの）は終了する
- exec_command の Job Object には `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` を付けない（`start` で起動した GUI アプリがコマンド終了後も残れるように）

### 使い方の注意

- `start` は付けない。非同期に戻るのは start_job 自体なので、`notepad` のように直接書く
- 直接書いたアプリが job の本体になり、閉じるまで同時実行数を 1 つ使う
- `timeout_sec` を省くと 600 秒で終了する。開いたままにするなら `0` を指定する
- `start` を付けると本体の cmd がすぐ終了し、job の後処理でアプリも終了する
- 使い分け：Agent が終了しても残したいアプリは、[exec_command](exec_command.md) に `start` を付けて起動する。監視して後で止めたいものは、start_job に `start` を付けずに起動する

## 呼び出し順序

job の最初に呼ぶ。流れの全体は [API リファレンス](README.md#呼び出し順序)。

## 制限事項

（#N）はどの仮説で分かったか。解消したら、その行を消す。

- Agent が強制終了されたときに、job が終了するかは試していない。stdin を閉じて終了させた場合だけ試した（#18。現在は stdin を閉じても Agent は終了しない）
- 終了した job の出力は、本体の終了から約 1 秒以内に出た分まで。孫プロセスが後から出力した分は受け取らない（#18）
