# GET /api/terminals

[API リファレンス](README.md) の 1 つ。

## 概要

- 登録した端末の一覧を返す

## リクエスト

`GET /api/terminals`

パラメータはない。

## レスポンス

| フィールド | 型 | 説明 |
|---|---|---|
| `terminals` | array | 端末の配列（`name` 順）。`token` は返さない |

## エラー

なし

## 呼び出し順序

なし

## 制限事項

なし
