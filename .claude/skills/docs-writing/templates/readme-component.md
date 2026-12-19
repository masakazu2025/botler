# <部品名>

<役目。1〜2 文。ほかの部品とのつながり>

- アーキテクチャ（構造・層の決まり）：[docs/architecture.md](docs/architecture.md)
- API の仕様：[docs/api/](docs/api/)
- 設定：[docs/config.md](docs/config.md)
- 判断の記録：[docs/adr/](docs/adr/)

## 技術スタック

| 種類 | 使うもの | 決まり |
|---|---|---|
| <言語・フレームワーク・DB・道具など> | <名前とバージョン> | <守る範囲>（[ADR-NNNN](docs/adr/NNNN-題名.md)） |

- 使わないもの：<名前>（[ADR-NNNN](docs/adr/NNNN-題名.md)）
- 依存の全部：[<pyproject.toml・package.json など>](<パス>)

## 制約

部品全体にかかる制約。使う人から見える振る舞いの制約は [docs/LIMITS.md](../docs/LIMITS.md)、エンドポイントごとの制約は [docs/api/](docs/api/) の各ページにある。

- <何が制約か>（[ADR-NNNN](docs/adr/NNNN-題名.md)・#N）

## ビルド

```sh
<ビルドのコマンド>
```

## テスト

```sh
<テストのコマンド>
```
