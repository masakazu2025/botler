---
name: docs-writing
description: ドキュメント（README・architecture・api・mcp・config・ADR・LIMITS.md）を書くとき・直すときの書き方。どのファイルを直すかは docs.md
---

# ドキュメントの書き方

## 型

どのドキュメントも、同じフォルダーの `templates/` にある型から書き始める。`<...>` を埋め、要らない行は消す。

| ドキュメント | 型 |
|---|---|
| リポジトリ直下の `README.md` | `templates/readme-root.md` |
| `<対象>/README.md` | `templates/readme-component.md` |
| `<対象>/docs/architecture.md` | `templates/architecture.md` |
| `<対象>/docs/api/` の 1 ページ | `templates/api.md` |
| `server/docs/mcp/` の 1 ページ | `templates/mcp.md` |
| `<対象>/docs/config.md` | `templates/config.md` |
| ADR | `templates/adr.md` |
| `docs/LIMITS.md` | `templates/limits.md` |

- 文体は「である」調にそろえる

## 書き方の決まり

README・architecture・api・mcp・config・`LIMITS.md` に効く。人も Claude も同じ意味にしか取れないように書く。

- 表か箇条書きで書く。段落の文章は、冒頭の概要の 1〜2 文だけにする
- 1 行に 1 つの事実を書く
- 何が・何を、を省かない（「ここでだけ使う」ではなく「SQLAlchemy は `repository.py` でだけ使う」）
- ファイル・フォルダー・コマンド・キーの名前は、そのまま `` ` `` で囲んで書く
- 言い切る。「〜する」「〜しない」にする。「なるべく」「基本的に」「適宜」「など」「場合がある」は使わない
- 例外は、その決まりと同じ行に書く（「〜しない。ただし〜のときは〜する」）
- 理由は ADR に書き、ADR へリンクする
- 関数と型は、ソースのファイルへのリンクで示す

## 用語

- 技術用語は、一般的に使われているものを使う（エンドポイント・リクエスト・ステータスコード・リトライ・排他ロックなど）
- 一般的な用語があるものを、自分で言い換えた言葉にしない（「受け口」「鍵」「封筒」などにしない）

## api・mcp

- 1 エンドポイント（1 tool）を 1 ページにする
- 書くことは、リクエスト・レスポンス・エラー・制約・呼び方の流れ
- 生成する道具ができたら、生成できる部分（リクエスト・レスポンス・エラーの形）は手で書いたものを消し、制約と呼び方の流れだけを残す

## 制約

- architecture・api・mcp・`LIMITS.md` のどこでも「何が制約か」だけを書き、「なぜ」は ADR へリンクする
- 部品の中の制約が使う人から見える振る舞いに出るときは、`docs/LIMITS.md` に振る舞いの言葉で書く

## ADR

- 部品の中で閉じる判断は `<対象>/docs/adr/`、またがる判断は `docs/adr/` に置く
- ファイル名は `0001-短い題名.md`。番号は、置くフォルダーの中で通しにする
- 項目は、状態（提案・採用・置き換え済み）・背景・決定・結果
- 書いたあとは、状態のほかは直さない

## LIMITS.md

- 各行の末に、あるものを付ける。理由の ADR があれば ADR へのリンク、直す作業があれば issue 番号（#N）、両方あれば両方
