# Server（Python）

- Windows 11・Python 3.12。Anaconda は使わず、ライブラリは uv で入れる（pip は使わない）。入れてよいのは Flask・SQLAlchemy・pytest・ruff など、このプロジェクトで決めたものと、人が指定したもの
- Flask と SQLAlchemy 2.x を使い、Flask 専用の拡張（Flask-SQLAlchemy など）は使わない。ローカルで動かすので、Flask の開発用サーバーで起動する
- いずれ FastAPI に移すので、層を分ける
  - api：受けた JSON を確かめ、service を呼び、結果を JSON にして返すだけ。処理を書かない
  - service：処理のすべて。flask を import しない
  - repository：DB の読み書き。SQLAlchemy はここでだけ使う
- リクエストとレスポンスは必ず dataclass で受け渡しし、dict のまま service とやりとりしない。受けた JSON を dataclass に直すところで、型と必須の項目を確かめる。pydantic は使わない
- DB の表は SQLAlchemy のモデルにし、dataclass と混ぜない
- DB のセッションや設定は引数で service に渡す。Flask の g・current_app・app.config に頼らない
- エラーは service が自前の例外で投げ、api が HTTP の状態と決まった形の JSON に直す
- 時間のかかる処理（シナリオの再生）はリクエストの中で待たない。ID を返し、結果はあとで取りに来させる
- MCP は Server（`server/`）の中に作る。仕様は `server/docs/mcp/` に書く（`docs.md`）
- ファイルを書き換えるときは、文字コードと改行を元のまま保つ
- 確かめは `bash .github/scripts/server.sh`（ruff check・ruff format --check・pytest）
- import-linter は、いずれリファクタするときに入れる
