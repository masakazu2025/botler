# stop_job

[REST API 仕様](README.md) の tool の 1 つ。

job をプロセスツリーごと強制終了する。

## 引数

| 引数 | 型 | 内容 |
|---|---|---|
| `job_id` | integer・必須 | start_job が返した ID |

## 戻り値（data）

```json
{
  "job_id": 1,
  "state": "stopped"
}
```

`state` はレスポンス時点の job の状態：
- `stopped`：終了させた
- `exited`・`timed_out`：すでに終了していた
- `running`：終了を指示したが、待機時間内に後処理が終わらなかった。job_status で確認する

## エラー

- `invalid_argument`
- `not_found`：未知の ID

## 動作の詳細

- Job Object でプロセスツリーごと強制終了する
