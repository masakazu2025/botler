---
name: issue
description: issue（spike・本実装・タスク・BML の仮説）を作成するときと、プロジェクトに追加して Status を変更するときの手順とテンプレート
---

# issue を作成する

## 作成する

- 種類ごとに、同じフォルダーのテンプレートで本文を書く
  - spike：`spike.md`。`spike` ラベルを付ける。手順は spike スキル
  - 本実装：`impl.md`。spike の結論から作成する
  - タスク：`task.md`。spike なしで、PR やセッションをまたぐ作業
  - BML の仮説：`hypothesis.md`。人が BML でやると決めたときだけ。`bml` ラベルを付ける。タイトルは仮説を短くしたもの
- テンプレートは草案。足りない節は追加し、合わないところは直してよい
- 仮説の中に別に検証すべき仮説ができたら、サブ issue にする
- 作成する前に `.claude/rules/publish.md` に照らし、特定の業務・製品・現場が分かる書き方をしていないか確認する
- `gh issue create` で作成し、その場でプロジェクトに追加して Status を決める（下の「プロジェクトに追加する・Status を変更する」）

## BML の仮説の issue

- 実験を行ったら、結果を issue にコメントし、「実験」の行にチェックを付ける
- 人が判断したら、「結論」に判断と分かったことを書く

## プロジェクトに追加する・Status を変更する

Status の決まりは `.claude/rules/git.md` の「GitHub Projects」。issue をクローズすると、自動で Done になる。

- 追加する：`gh project item-add 7 --owner masakazu2025 --url <issue の URL> --format json -q .id`（返る ID が項目の ID）
- Status の ID を調べる：`gh project field-list 7 --owner masakazu2025 --format json -q '.fields[] | select(.name=="Status")'`（Status のフィールドの ID と、値ごとの ID が返る。値を変更すると ID が変わるので、そのつど調べる）
- 変更する：`gh project item-edit --id <項目の ID> --project-id PVT_kwHODDGfFc4BvrIg --field-id <Status のフィールドの ID> --single-select-option-id <値の ID>`
- 追加できたかを確認する：`gh project item-list 7 --owner masakazu2025 --format json -L 200 -q '.items[] | "#\(.content.number) \(.status)"'`。作成した issue と、その Status が出ればよい
