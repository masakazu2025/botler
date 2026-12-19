# <コンポーネント名>

<役割。1〜2 文。ほかのコンポーネントとのつながり>

- アーキテクチャ（ディレクトリ構成・レイヤー構成）：[docs/architecture.md](docs/architecture.md)
- API リファレンス：[docs/api/](docs/api/README.md)
- MCP リファレンス（Server だけ）：[docs/mcp/](docs/mcp/README.md)
- 設定リファレンス：[docs/config.md](docs/config.md)
- ADR：[docs/adr/](docs/adr/)

## 技術スタック

| カテゴリ | 技術 | バージョン | 選定理由 |
|---|---|---|---|
| <言語・フレームワーク・ライブラリ・DB・パッケージマネージャー・ビルドツール・ビルドの対象のどれか> | <名前> | <バージョンの範囲> | [ADR-NNNN](docs/adr/NNNN-題名.md) |

- 採用しない技術：<名前>（[ADR-NNNN](docs/adr/NNNN-題名.md)）
- 依存関係：[<依存関係を書いたファイル>](<パス>)

## 制限事項

コンポーネント全体にかかる制限事項。使う人から見える振る舞いの制限事項は [docs/LIMITS.md](../docs/LIMITS.md)、エンドポイントごとの制限事項は API リファレンスの各ページにある。

- <何が制限されるか>（[ADR-NNNN](docs/adr/NNNN-題名.md)・#N）

## ビルド

```sh
<ビルドのコマンド>
```

## テスト

```sh
<テストのコマンド>
```
