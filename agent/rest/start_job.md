# start_job

[REST API 仕様](README.md) の tool の 1 つ。

時間のかかる処理を非同期に起動する。同時実行できる job は 3 つまで（設定で変更可）。

## 引数

| 引数 | 型 | 内容 |
|---|---|---|
| `kind` | string・必須 | `exec_command` のみ |
| `args` | object・必須 | kind ごとの引数。`exec_command` なら exec_command と同じ。ただし `timeout_sec` は 0（タイムアウトなし）か 1〜3600（デフォルト 600）、`max_output_bytes` は 1〜1048576（0 は拒否）。上限とデフォルトは設定で変更可 |

## 戻り値（data）

```json
{
  "job_id": 1
}
```

`job_id` は 1 から始まる連番の整数。

## エラー

- `invalid_argument`：未知の kind・画面入力を使う kind・不正な `args`
- `failed_precondition`：同時実行数の上限に達している
- `internal`：プロセスを起動できない
