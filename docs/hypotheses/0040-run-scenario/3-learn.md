# 学び

## 分かったこと

* Server が STEP を 1 つずつ Agent に送り、結果が届くのを待ってから次を送る形で、Web から流したシナリオが mockapp を順に操作した。STEP ごとの結果（Agent の text）が Web に出て、失敗した STEP で止まり、残りは「飛ばした」になって Agent に送られなかった（1 回目で当たり）

* 1 STEP ＝ Agent への命令 1 つにした。Agent の run_steps に丸ごと渡さず Server が順に送るので、STEP ごとの結果と、どの STEP で止まったかを Server が持てる。命令の id は `<run_id>-<STEP の番号>` で、届いた結果をこれで STEP に引き当てる

* wait は Agent に送らず、Server が自分で待つ

* 流すのは待たずに run_id を返し、Web は 500ms ごとに取りに行く。server.md の「時間のかかる処理はリクエストの中で待たない」に合う

* Agent の結果は chunked の multipart で届くが、Flask（Werkzeug）の開発用サーバーで読めた

* Web の画面を外から操作して確かめるには、Chrome DevTools Protocol が使えた。Chrome は前面でないと描画と入力が止まるので、起動のフラグが要る（2-measure.md）

* 仮決め：Anaconda がこの機械になかったので、入っていた Python 3.12 に ruff を pip で足して使った。SQLAlchemy は入っておらず、この仮説では保存しないので使っていない（#41 で入れる）。CI に server（Python）と web（Node）のワークフローを足した。Server の既定ポートは 9000、Agent は 8750 にした

## 制約とやらないこと

* [Server の制約とやらないこと](../../../server/LIMITS.md) を新しく作り、「シナリオを流す」の節を足した

## 関連する仮説

* \#28 REST で Server から命令を受け、結果を Server に送り返す

* \#41 シナリオを sqlite に保存し、ID と名称で探せる
