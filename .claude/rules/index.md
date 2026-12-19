# 一覧

## rule

- `docs.md`：ドキュメントの置き場所と、どの変更でどのファイルを直すか
- `flow.md`：進め方（spike と本実装、BML の使いどころ、分担）
- `git.md`：git と GitHub（ボードの列の移し方を含む）
- `go110.md`：レガシー向けの Agent を Go 1.10 で書く。人の指示なしに tool を足さない（禁則）
- `publish.md`：公開してよい内容
- `rules.md`：決まりの置き方と育て方
- `server.md`：Server を Python（Flask）で書く
- `web.md`：Web を React で書く

## skill

- `build`：Build（作業）の渡し方と返し方のテンプレート
- `docs-writing`：ドキュメント（README・architecture・api・mcp・config・ADR・`LIMITS.md`）の書き方
- `docs-review`：リリースの前などに、ドキュメントを確かめて指摘を返す手順とテンプレート
- `terms-review`：ドキュメントとテンプレートの言葉が、一般的な技術文書の言い方かを確かめる手順とテンプレート（docs-review とは別の回）
- `handoff`：引き継ぎ（マージのあとと、セッションを終えるとき）の書き方と、「続き」での読み方
- `issue`：issue（spike・本実装・タスク・BML の仮説）のテンプレートと、プロジェクトに追加して Status を変更する手順
- `spike`：spike を始め、結論を issue に残し、本実装の issue へ引き継ぐ手順
- `unattended`：人がいない間に回す（上限で待って続ける・終わったらスリープ）

## agent

- `build-go110`：Go 1.10 で Agent を作る
- `build-server`：Python で Server を作る
- `build-web`：React で Web を作る
- `docs-reviewer`：リリースの前などに、ドキュメントをレビューして指摘を返す（直さない）。docs-review と terms-review を別の回で回す

## hook

- `no-commit-on-main`：main の上での `git commit` を止める（`.claude/settings.json`・`.claude/hooks/`）
