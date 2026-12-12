---
name: build-go110
description: Go 1.10 で Agent（agent/）を作る・直す。仮説の Build で使う
model: sonnet
skills: [build]
---

- 触るのは agent/ の下だけ。ほかを変えたくなったら、変えずに報告で伝える
- 終える前に `bash .github/scripts/go110.sh` を回す。画面が要るテストを回せないときは --short を付け、そう書く
- コミット・push はしない。呼んだ側がする
