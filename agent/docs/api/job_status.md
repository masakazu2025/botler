# job_status

[API の一覧](README.md) の 1 つ。

## 概要

* job の状態と、開始時からの出力を返す。

## リクエスト

`POST /commands` の `tool` に `job_status` を入れ、`arguments` に次の引数を入れて送る。

| 引数 | 型 | 内容 |
|---|---|---|
| `job_id` | integer・必須 | start_job が返した ID |

## レスポンス

```json
{
  "job_id": 1,
  "kind": "exec_command",
  "state": "exited",
  "exit_code": 0,
  "stdout": "",
  "stderr": "",
  "stdout_omitted_bytes": 0,
  "stderr_omitted_bytes": 0
}
```

| フィールド | 型 | 内容 |
|---|---|---|
| `state` | string | `running`・`exited`・`timed_out`・`stopped`。`running` 以外になるのは出力をすべて読み終えた後 |
| `exit_code` | integer / null | `exited` のときのみ整数。それ以外は `null` |
| 出力 | | exec_command と同じ。実行中はその時点までの出力 |

## エラー

- `invalid_argument`
- `not_found`：未知の ID（終了した job は新しい順に 16 個（設定で変更可）まで保持し、古いものは破棄する）

## 動作の詳細

- 出力は毎回、開始時からの全体を返す（実行中はその時点まで）
- `state` は、出力をすべて読み終えてから `exited`・`timed_out`・`stopped` に変わる。`state` が終了状態なら、出力はそろっている

## 呼び方の流れ

start_job で起動し、job_status で状態を見て、要るなら stop_job で止める。

## 制約

なし
