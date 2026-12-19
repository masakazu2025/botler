# job_status

[API リファレンス](README.md) の 1 つ。

## 概要

- job の状態と、開始時からの出力を返す。

## リクエスト

`POST /commands` の `tool` に `job_status` を入れ、`arguments` に次のパラメータを入れて送る。

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `job_id` | integer | 必須 | start_job が返した ID |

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

| フィールド | 型 | 説明 |
|---|---|---|
| `state` | string | `running`・`exited`・`timed_out`・`stopped`。`running` 以外になるのは出力をすべて読み終えた後 |
| `exit_code` | integer / null | `exited` のときのみ整数。それ以外は `null` |
| 出力 | | exec_command と同じ。実行中はその時点までの出力 |

## エラー

| エラーコード | 条件 |
|---|---|
| `invalid_argument` | 引数が不正（欠落・型の不一致・範囲外・未知の値） |
| `not_found` | 未知の ID（終了した job は新しい順に 16 個（設定で変更可）まで保持し、古いものは破棄する） |

## 動作の詳細

- 出力は毎回、開始時からの全体を返す（実行中はその時点まで）
- `state` は、出力をすべて読み終えてから `exited`・`timed_out`・`stopped` に変わる。`state` が終了状態なら、出力はそろっている

## 呼び出し順序

start_job のあと、job が終わるまで繰り返し呼ぶ。流れの全体は [API リファレンス](README.md#呼び出し順序)。

## 制限事項

なし
