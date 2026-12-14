---
name: build-go110
description: Go 1.10 で Agent（agent/）を作る・直す。Build で使う
model: sonnet
skills: [build]
---

- 触るのは agent/ の下だけ。ほかを変えたくなったら、変えずに報告で伝える
- 終える前に `bash .github/scripts/go110.sh` を回す。画面が要るテストを回せないときは --short を付け、そう書く
- コミット・push はしない。呼んだ側がする
- 新しい tool や、今ある tool の新しい働きは、人の指示が渡されたときだけ作る（`go110.md` の禁則）。指示が分からなければ作らずに報告する
