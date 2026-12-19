# Server のアーキテクチャ

## ディレクトリ構成

依存関係のルールを確かめる単位（ファイル）まで、ツリーで書く。

```text
server/
  botler_server/
    __main__.py            起動（`main.py` を呼ぶ）
    main.py                設定を読み、各部品を組み立て、Flask の開発用サーバーで起動する
    config.py              設定（JSON）の読み込みと検証
    api.py                 [api] HTTP のエンドポイント。受けた JSON を確かめ、service を呼び、結果を JSON にして返す
    schemas.py             [api] 受けた JSON を dataclass に直し、型と必須の項目を確かめる
    service.py             [service] シナリオ（STEP の並び）を流す処理のすべて
    terminal_service.py    [service] 端末の登録・一覧・取得・更新・削除
    click_button.py        [service] STEP click_button（画面を撮ってボタン名を見つけ、真ん中を押す）
    button_finder.py       [service] 画面の絵から、ボタン名の文字を見つける（click を知らない独立したモジュール）
    gdi_text.py            [service] Windows の GDI で文字を描く
    keymap.py              [service] キーマップ（キー名 → VK 文字列）と、設定の読み取りの差し替え口
    mockapp_keymap.py      [service] mockapp 用のキーマップの読み取り
    agent_client.py        [service] Agent の REST を呼ぶ
    repository.py          [repository] run の置き場（今はメモリだけ）
    terminal_repository.py [repository] 端末の置き場（sqlite。SQLAlchemy 経由）
    orm.py                 [repository] DB の表（SQLAlchemy のモデル）
    models.py              api と service のあいだで受け渡す dataclass
    errors.py              service が投げる自前の例外
  tests/                   pytest
  pyproject.toml           依存関係
  uv.lock                  依存関係の固定
  botler-server.example.json  設定のサンプル
```

## レイヤー構成

いずれ FastAPI に移すので、api・service・repository の 3 層に分ける（[ADR-0002](adr/0002-layers-and-dataclass.md)）。

- api：受けた JSON を確かめ、service を呼び、結果を JSON にして返すだけ。処理を書かない。`flask` を import するのは api だけ
- service：処理のすべて。`flask` を import しない
- repository：DB の読み書き。SQLAlchemy は repository でだけ使う
- リクエストとレスポンスは dataclass（`models.py`）で受け渡しし、dict のまま service とやりとりしない。受けた JSON を dataclass に直すところ（`schemas.py`）で、型と必須の項目を確かめる。pydantic は使わない（[ADR-0002](adr/0002-layers-and-dataclass.md)）
- DB の表は SQLAlchemy のモデル（`orm.py`）にし、dataclass と混ぜない（[ADR-0002](adr/0002-layers-and-dataclass.md)）
- DB のセッションや設定は引数で service に渡す。Flask の `g`・`current_app`・`app.config` に頼らない（[ADR-0002](adr/0002-layers-and-dataclass.md)）
- エラーは service が自前の例外（`errors.py`）で投げ、api が HTTP のステータスコードと決まった形の JSON に直す（[ADR-0002](adr/0002-layers-and-dataclass.md)）
- 時間のかかる処理（シナリオの再生）はリクエストの中で待たない。ID を返し、結果はあとで取りに来させる（[ADR-0003](adr/0003-async-run.md)）

## 依存関係のルール

import してよい向き（矢印の先を import する）：

```text
main                -> config, api, service, terminal_service, repository, terminal_repository, agent_client, button_finder, gdi_text, mockapp_keymap
api                 -> schemas, service, terminal_service, errors
schemas             -> models, errors
service             -> terminal_service, repository, click_button, button_finder, config, models, errors
terminal_service    -> terminal_repository, keymap, models, errors
terminal_repository -> orm, models, errors
repository          -> models
click_button        -> button_finder, config, models
mockapp_keymap      -> keymap, models, errors
keymap              -> models
agent_client        -> errors
orm, models, errors, config, button_finder, gdi_text -> （何も import しない）
```

- `flask` を import するのは `api.py` だけ
- SQLAlchemy を import するのは `orm.py` と `terminal_repository.py` だけ

linter はまだない。import-linter は、いずれリファクタするときに入れる。
