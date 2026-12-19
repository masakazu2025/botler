# botler Server

STEP の並び（シナリオ）を受け、保存せずに裏で流し、Agent に命令を順に送る。流す先は、登録した端末（業務アプリが動き、Agent が入っている機械）。結果は Agent から `/results` に届き、`GET /api/runs/<run_id>` で見られる。端末は sqlite に残るが、run は今はメモリにだけ持つので、Server を止めると消える。

- アーキテクチャ（ディレクトリ構成・レイヤー構成）：[docs/architecture.md](docs/architecture.md)
- API リファレンス：[docs/api/](docs/api/README.md)
- 設定リファレンス：[docs/config.md](docs/config.md)
- ADR：[docs/adr/](docs/adr/)

## 技術スタック

| カテゴリ | 技術 | バージョン | 選定理由 |
|---|---|---|---|
| 言語 | Python | 3.12 | [ADR-0001](docs/adr/0001-python-flask-sqlalchemy-uv.md) |
| フレームワーク | Flask | 指定なし（Flask の開発用サーバーで起動する） | [ADR-0001](docs/adr/0001-python-flask-sqlalchemy-uv.md) |
| ライブラリ | SQLAlchemy | 2.x | [ADR-0001](docs/adr/0001-python-flask-sqlalchemy-uv.md) |
| パッケージマネージャー | uv | 指定なし | [ADR-0001](docs/adr/0001-python-flask-sqlalchemy-uv.md) |

- 採用しない技術：Anaconda・pip・Flask 専用の拡張（Flask-SQLAlchemy など）（[ADR-0001](docs/adr/0001-python-flask-sqlalchemy-uv.md)）、pydantic（[ADR-0002](docs/adr/0002-layers-and-dataclass.md)）
- 依存関係：[pyproject.toml](pyproject.toml)（`uv.lock` で固定する）

## 制限事項

部品全体にかかる制限事項。使う人から見える振る舞いの制限事項は [docs/LIMITS.md](../docs/LIMITS.md)、エンドポイントごとの制限事項は API リファレンスの各ページにある。

- なし

## ビルド

ビルドはない。依存を入れるだけ（リポジトリの根で）。

```sh
cd server
uv sync
```

## テスト

```sh
bash .github/scripts/server.sh
```

`uv` で `ruff check`・`ruff format --check`・`pytest` を回す（リポジトリの根で）。
