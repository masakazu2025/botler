---
name: unattended
description: 人がいない間に Claude Code を回すとき（上限で待って続ける・終わったらスリープ）の手順
---

# 人がいない間に回す

## いつ使う

人が離れるときに、Build・Measure など人の判断が要らない分を進めておく。

## メインの Claude がすること

1. 頼むことを `local/sessions/<名前>.md` に書く
2. 始める（必ず `--background`。Bash のツールの時間切れで切られるため）
   `node .claude/scripts/autopilot.mjs --background --sleep-when-done --name <名前> --prompt-file local/sessions/<名前>.md`
   モデルは既定が sonnet。変えるときは `--model <名前>`
3. 人が戻ったら、`local/autopilot/report-*.md` の最新を読んで伝える（経過は `local/autopilot/autopilot.log`）
4. 続きは `--resume <名前>`（答えがあれば `--prompt-file` で渡す）
5. 終わって要らなくなったら `node .claude/scripts/task-session.mjs --remove <名前>` で worktree を消す

人と一緒に作業している間に別のセッションを立てるときは `task-session.mjs`（`--name <名前> --prompt-file <ファイル>`）を `run_in_background` で回す。切られたら `--continue <名前>`。

仕事のセッションに足される決まりは [task-session.md](task-session.md)。

## 上限

利用の上限で止まったら、戻る時刻まで待って、同じセッションに続きを頼む。見分け方と待ち方は `lib/claude-session.mjs`。数の定数はスクリプトの中だけに置く。

## スリープ

* `--sleep-when-done` のときだけ、スリープする
* 人が使っている・触ってからの時間が読めないときはしない。使っている間は 5 分ごとに見る
* 上限で長く待つときは、スリープ解除タイマーが「有効」で人が使っていなければ、起こすタスクを置いて寝る
* PC の設定は読むだけで、変えない

## 注意

Agent は SendInput で画面を操作するので、画面がロックされていると Measure は確かめられない。ロックされていたら「分からない」として残し、無理に進めない。
