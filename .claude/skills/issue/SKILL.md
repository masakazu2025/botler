---
name: issue
description: 仮説（またはテーマ）を issue にするときの手順と型。1 仮説（またはテーマ）につき 1 issue
---

# 仮説（またはテーマ）を issue にする

- 1 仮説（またはテーマ）につき 1 issue。タイトルはそれを短くしたもの
- 本文は同じフォルダーの `hypothesis.md` の型で書く。書くのはその 2 つだけ。どう作るか（Build）、どう確かめるか（Measure の手順）は書かない
- 立てる前に `.claude/rules/publish.md` に照らし、特定の業務・製品・現場が分かる書き方をしていないか確かめる
- `gh issue create` で立てる
- 立てたら、hypothesis-docs スキルでフォルダーを切り、`1-hypothesis.md` を書く。issue の本文の最後に、そのフォルダーへのリンクを足す
