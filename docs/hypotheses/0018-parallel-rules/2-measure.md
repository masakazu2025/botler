# 確かめ

Build が置いた `local/botler-agent.exe` を、Python の台本から MCP（stdio）で起動して確かめた。initialize のあと、返事を待たずに tools/call を送れるようにした。見たのは次のもの。

- 返事の中身と、返るまでの秒数
- mockapp の画面（スクリーンショット）
- tasklist で、プロセスが残っているか

起動したプロセスと mockapp は、最後に片付けた。

## 1 回目：測り方の項目をひととおり
- 指示：
  - start_job で、時間のかかるコマンドを起動した（1 秒おきに 30 行出す `for /l`、`ping`）。動いているあいだに run_steps で mockapp に入力し、job_status を何度も取った
  - stop_job で、孫のある job を止めた（cmd の中の cmd・ping、PowerShell の `Start-Process ... -Wait`）
  - 3 つを同時に起動し、続けて 4 つ目を起動した。3 つは別々の目印と exit_code（11・22・33）にした
  - 許可していない kind（click・run_steps・press_key・focus_window・start_job・知らない名前・空）と、おかしい args を渡した
  - `timeout_sec` を 1 と 0 にして比べた
  - 画面の入力を使う tool を、返事を待たずに続けて送った（長い run_steps を 2 つ、を 3 回。run_steps・press_key・click・focus_window を 4 つ同時）
  - 見るだけ：job が動いているまま、stdin を閉じた
- 結果：**当たり**。測り方の項目は、すべて期待どおりだった
  - start_job は 0.01〜0.02 秒で番号を返した。そのあいだに送った run_steps は、どれも 0.54〜0.58 秒で成功した。画面の行は指示どおりに増えた（3 行、件数 3・5・7）
  - job_status を 23 回取った。どの回の出力も、前の回の出力の続きになっていた。終わったあとは exited・exit_code 0 で、30 行が 1 回ずつあった。欠けも重なりもない
  - stop_job のあとは、子と孫（cmd・PING.EXE）が 0 件になった。state は stopped。もう一度 stop_job を送ると、isError にならず「すでに終わっている」と返った
  - 3 つ同時の job は、出力と exit_code を取り違えなかった。4 つ目は「同時に動かせる job は 3 個まで」と断られた。3 つが終わったあとは、また起動できた
  - 許可していない kind とおかしい args は、どれも起動せずに断られた。run_steps の args にキー入力を入れて渡したときも、画面に何も入らなかった。断った分は番号を使っていない
  - `timeout_sec` 1 の job は、約 5 秒で timed_out になった。0 の job は約 35 秒たっても running のままで、stop_job で止まった
  - 画面の入力を使う tool を続けて送ると、片方は自分の分（約 2 秒）だけで返った。もう片方は、その分を待ってから返った。1 つずつ実行されている。画面の 6 行は、名前も件数も混ざらなかった。4 つ同時に送ったときも、すべて成功し、入力は混ざらなかった
  - 見るだけ：stdin を閉じると、Agent はすぐ終わった。job の cmd と ping は残り続けた（KILL_ON_JOB_CLOSE を付けていないため）
- 要点（測り方の外で気づいたこと）
  - 終わった job は、出力を読み終えるまでの約 1 秒、running のまま上限 3 に数えられる。続けて起動すると、思ったより早く「3 個動いている」と断られることがあった
  - timed_out と stopped の job は、job_status で `exit_code: なし` と返る
  - 並列に送ると、返事の順は送った順と限らない（README に書いてあるとおり）
  - 画面の入力を並列に送ったのは 2〜4 個まで。もっと多い場面や、鍵を待つあいだに時間切れになる場面は試していない
  - 動いている job で、UTF-8 の文字の途中が末尾に来たときに落とすことは、狙って確かめていない

## 2 回目：Learn で決めた 2 つの直しと、1 回目の項目
- 指示：
  - Agent が終わったら start_job で起動したものを止める（Job Object に KILL_ON_JOB_CLOSE を付ける）直しと、本体のプロセスが終わったらすぐ上限 3 から外す直しを入れた exe で、次を確かめた
  - start_job で 3 つの job を起動してから、stdin を閉じた（cmd の中の cmd・ping、PowerShell の `Start-Process ping -Wait`、ping）
  - 本体はすぐ終わるが、孫（`start /b ping`）が出力を握る job を 3 つ起動した。0.2〜0.3 秒後に 4 つ目を起動した（3 周）
  - 1 回目の項目を、同じ形でもう一度送った
  - 見るだけ：exec_command で `start` したメモ帳と `start /b` した ping、start_job の中で `start /b` した ping
- 結果：**当たり**。測り方の項目は、すべて期待どおりだった
  - stdin を閉じると、Agent はすぐ終わった。start_job で起動したものは、子も孫も 0 件になった
  - 4 つ目は、3 周とも断られずに起動できた。そのとき最初の 3 つの state は running のままで、出力を読み終えたあとに exited になった。出力に欠けも重なりもない
  - 本当に 3 つ動いているときの 4 つ目は、断られた
  - 1 回目の項目は崩れていなかった
    - start_job がすぐ番号を返し、そのあいだの run_steps も待たされない
    - job_status の出力に欠けも重なりもない
    - stop_job で孫まで止まる
    - 3 つ同時でも取り違えない
    - 許可していない kind は断られる
    - timeout_sec 0 は打ち切られない
    - 画面の入力は 1 つずつで、混ざらない
  - 見るだけ
    - exec_command で起動したメモ帳と ping は、Agent を終わらせても残った（exec_command の Job には KILL_ON_JOB_CLOSE を付けていないため）
    - start_job の job が自分で終わると、その中で `start /b` した ping も止まった
- 要点
  - state が exited の job の出力は、本体が終わってから約 1 秒以内に出た分まで。孫があとから出す行は入らない（README のとおり）
  - 直前に起動した job の本体が動いている数 ms のあいだに続けて起動すると、上限で断られることはある（本当に 3 つ動いているため）
  - 画面の入力を使う tool を 5 つ以上同時に送る場面と、鍵を待つあいだに時間切れになる場面は、試していない
