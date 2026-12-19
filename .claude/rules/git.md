# Git と GitHub

## Git

### ブランチ

* 作業は、最新の origin/main から作成したブランチで行う。`git fetch` のあと `git switch -c <短い名前> origin/main` で作成する。main に直接コミットしない

* 1 つの作業につき 1 ブランチ・1 PR にする。issue のない小さな作業は、複数をまとめて 1 PR にしてよい

* ルールの変更は、作業とは別のブランチで行う

### コミット

* ステージするファイルはパスで指定する（`git add <パス>`）。`git add -A` と `git add .` は使わない

* コミットメッセージは日本語で、1 行目を「対象：変更内容」にする（例：`README：インストール手順を追加`）

* 1 コミットに 1 つの変更。ファイルの移動・リネームと、内容の変更は別のコミットにする

* 機密情報（.env、秘密鍵、トークン）は `local/` かリポジトリの外に置く。コミットしない

* 動作確認用や検証用の一時ファイルは `local/` に置く（`local/` は `.gitignore` で除外している）

### push

* push の前に、公開してよい内容か確認する（`publish.md`）

* force push はしない（main には絶対にしない）

* spike のブランチは push しない（spike スキル）

### タグ

* ドキュメントのレビューの指摘を直した PR をマージしたら、main のそのコミットに `docs-review/yyyymmdd` のタグを打って push する。次のレビューで、前回からの差分を取るのに使う（docs-review スキル）

## GitHub

### PR

* 作業が終わったら push して PR を作成する。本文は「何を・なぜ・どう確認したか」

* PR を作成したら、報告に PR の URL を貼る。CI が走らない PR では、マージしてよいかを聞くときにも URL を貼る

* PR を作成したあとの修正は、同じブランチに push する（PR に反映される）

* issue があれば `Refs #N`、クローズするなら `Closes #N` と書く。仮説の issue は `Refs` にし、クローズするかは人が決める。仮説の issue に `Closes` は使わない

### マージ

* マージの前に `gh pr checks` で CI の結果を確認する。事前にマージ許可が出ているものについては、実行された CI がすべて成功したら、Claude がマージしてよい（ソースを変更しない PR では CI は実行されない）

* CI が失敗している・完了していないときは、人に報告して待つ。マージしない

* マージは squash で行い、マージしたブランチは削除する

* マージしたら、マージした内容を人に報告する。そのあと main で CI が実行されたら、その結果も確認する

* 変わったファイルが `.github/workflows/` のどの `paths` にも当たらないときは、main の CI を見ずに「CI の対象外」と報告し、そのまま引き継ぎを書く

* main の CI を確認したら、引き継ぎを `local/handoff/yyyymmdd_NNN.md` に書く。テンプレートは handoff スキル

## GitHub Projects

* プロジェクトは botler（Projects の 7）。Status の値は Backlog・Todo・In Progress・Done。追加と Status の変更のコマンドは issue スキルにある

* issue を作成したら、すぐにプロジェクトに追加する。Status は、着手しないなら Backlog、これから着手するなら Todo にする

* 着手する段階になったら Todo に、ブランチを作成したら In Progress に変更する

* issue をクローズすると、自動で Done になる。仮説の issue をクローズするかは人が決める

* 管理用の issue（#86 など）はオープンのまま、Backlog に置く。クローズしない
