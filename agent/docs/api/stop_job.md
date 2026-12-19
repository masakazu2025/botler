# stop_job

[API の一覧](README.md) の 1 つ。

## 概要

* job をプロセスツリーごと強制終了する。

## リクエスト

`POST /commands` の `tool` に `stop_job` を入れ、`arguments` に次の引数を入れて送る。

| 引数 | 型 | 内容 |
|---|---|---|
| `job_id` | integer・必須 | start_job が返した ID |

## レスポンス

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

## 呼び方の流れ

start_job で起動し、job_status で状態を見て、要るなら stop_job で止める。

## 制約

なし
