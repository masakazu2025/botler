---
name: issue
description: 仮説（またはタスク）を issue にするときと、仮説の issue のチェックリストを育てるときと、ボードに載せて列を移すときの手順と型
---

# issue を立てる・育てる

## 立てる

- 仮説は 1 つにつき 1 issue。本文は同じフォルダーの `hypothesis.md` の型で書く。タイトルは仮説を短くしたもの
- どの仮説にも属さず、PR やセッションをまたぐ作業は、タスクの issue にする。本文は `task.md` の型で書く
- 仮説の中に別に確かめるべき仮説ができたら、子の仮説としてサブ issue にし、親の「実験」か「作業」のチェックリストにも載せる
- 立てる前に `.claude/rules/publish.md` に照らし、特定の業務・製品・現場が分かる書き方をしていないか確かめる
- `gh issue create` で立て、その場でボードに載せて列を決める（下の「ボードに載せる・移す」）
- 仮説の issue を立てたら、hypothesis-docs スキルでフォルダーを切り、`1-hypothesis.md` を書く。issue の本文の最後に、そのフォルダーへのリンクを足す。タスクの issue ではフォルダーを切らない

## 育てる（仮説の issue）

- 作業を思いついたら、今の実験に要るものは「作業」に、要らないものは「保留」に足す
- 作業と保留は、分類できるなら分類名の行を立て、その下にインデントを付けて並べる（例：`- mockapp` の下に `  - [ ] …`）
- 作業を終えたら、PR 番号を添えてチェックを付ける
- 実験を回したら、結果を一行添えてチェックを付ける（詳しくは `2-measure.md`）
- spike で決まった仕様は、本文の「決めたこと」に足す

## ボードに載せる・移す

列の決まりは `.claude/rules/git.md` の「GitHub Projects のボード」。

- 載せる：`gh project item-add 7 --owner masakazu2025 --url <issue の URL> --format json -q .id`（返る ID が項目の ID）
- 列の ID を調べる：`gh project field-list 7 --owner masakazu2025 --format json -q '.fields[] | select(.name=="Status")'`（Status の項目の ID と、列ごとの ID が返る。列を直すと ID が変わるので、そのつど調べる）
- 移す：`gh project item-edit --id <項目の ID> --project-id PVT_kwHODDGfFc4BvrIg --field-id <Status の項目の ID> --single-select-option-id <列の ID>`
- 載ったかを確かめる：`gh project item-list 7 --owner masakazu2025 --format json -L 200 -q '.items[] | "#\(.content.number) \(.status)"'`。立てた issue と、その列が出ればよい
