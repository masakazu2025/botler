# stop_job

[API リファレンス](README.md) の 1 つ。

## 概要

- job をプロセスツリーごと強制終了する。

## リクエスト

`POST /commands` の `tool` に `stop_job` を入れ、`arguments` に次のパラメータを入れて送る。

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `job_id` | integer | 必須 | start_job が返した ID |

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

| エラーコード | 条件 |
|---|---|
| `invalid_argument` | 引数が不正（欠落・型の不一致・範囲外・未知の値） |
| `not_found` | 未知の ID |

## 動作の詳細

- Job Object でプロセスツリーごと強制終了する

## 呼び出し順序

start_job のあと、job が終わるのを待たずに止めるときに呼ぶ。流れの全体は [API リファレンス](README.md#呼び出し順序)。

## 制限事項

なし
