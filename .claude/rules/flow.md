# 進め方

## spike と本実装

- 技術的にできるか分からないことは、spike で確認する。手順は spike スキル
- spike のコードは破棄し、結論を issue に残す。本実装は、その結論をもとに本実装の issue で新しく実装する
- 実装すれば動くと分かっている作業は、spike なしで実装する。PR 1 本で終わるなら PR だけにし、PR やセッションをまたぐならタスクの issue を作成する（issue スキル）

## BML

- BML（Build–Measure–Learn）は、人が「BML でやる」と決めたときだけ使う。外れたら方向が変わる大きな前提に気づいたら、Claude は BML を提案する
- 1 仮説につき 1 issue。記録は issue だけに残す（issue スキルの `hypothesis.md`）
- Measure はメインの Claude が行い、結果を issue にコメントする。人も結果を確認する
- Learn は人が決める（継続・方向転換・中止）。Claude は結果と分かったことの報告までにする。終わりを示唆しない（「仮説は当たりと言える」など）

## 分担

- Build は言語ごとの agent に任せる。Agent（Go 1.10）は `build-go110`、Server（Python）は `build-server`、Web（React）は `build-web`。Server と Web にまたがるときは、Server を先に実装する
- Build の agent は、実装が終わったら実行ファイルをビルドして `local/` に置き、そのパスを返す
- 確認は CI と、メインの Claude が実際に動かして期待どおりかを見ること。Build をした agent には確認させない
