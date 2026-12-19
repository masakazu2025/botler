# 0002 api・service・repository の 3 層に分け、dataclass で受け渡す

- ステータス：承認
- 日付：2026-12-19
- 関連する issue：#116

## コンテキスト

Server は、いずれ FastAPI に移す。
dataclass で受け渡すこと、pydantic を使わないこと、DB のモデルと dataclass を混ぜないことの理由は、記録に残っていない。

## 決定

いずれ FastAPI に移すので、api・service・repository の 3 層に分ける。

- api：受けた JSON を確かめ、service を呼び、結果を JSON にして返すだけ。処理を書かない
- service：処理のすべて。`flask` を import しない
- repository：DB の読み書き。SQLAlchemy は repository でだけ使う

リクエストとレスポンスは dataclass で受け渡しし、dict のまま service とやりとりしない。受けた JSON を dataclass に直すところで、型と必須の項目を確かめる。pydantic は使わない。DB の表は SQLAlchemy のモデルにし、dataclass と混ぜない。DB のセッションや設定は引数で service に渡し、Flask の `g`・`current_app`・`app.config` に頼らない。エラーは service が自前の例外で投げ、api が HTTP のステータスコードと決まった形の JSON に直す。

## 結果

- `flask` を import するのは api だけ。service は Flask に依存しない
- SQLAlchemy を import するのは repository だけ
- import-linter は、いずれリファクタするときに入れる。今は linter がない
