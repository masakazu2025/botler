# 確かめ

Agent（`local/botler-agent.exe`。ビルドし直さない）・mockapp・Server（`python -m botler_server`、127.0.0.1:9000）・Web（vite の開発用サーバー、/api を Server へプロキシ）を同じ機械で起動した。Agent の rest 節は listen 127.0.0.1:8750、allow 127.0.0.1、result_url は Server の `/results`。画面はロックされていなかった。

Web の画面は、実際の Chrome を Chrome DevTools Protocol（node のスクリプト）で操作した。STEP の追加・tool の選択・入力・「流す」ボタンは画面のフォームからで、リクエストは vite のプロキシ経由で Server に届いている。ただし座標でのマウスクリックではなく、DOM の操作（`element.click()`、select の change イベント、`Input.insertText`）を使った。結果は画面のスクリーンショットと DOM の文字の両方で見た。mockapp の画面は別にスクリーンショットで見た。

## 1 回目：Web から流し、順に操作され、STEP ごとの結果が出るか・失敗で止まるか
- 指示：
  - 成功：focus_window（mockapp）→ click「新規」→ wait → click タイトル欄 → press_key VK_B・VK_M・VK_L → wait → click「保存」→ wait（10 STEP）。18 STEP（続けてもう 1 件足す）も。成功を 3 回流した
  - 失敗 A：途中に press_key "Tab"（解釈できないキー名）を入れ、そのあとに VK_Y と「保存」の click
  - 失敗 B：先頭に focus_window（無いタイトル）、そのあとに click
  - `bash .github/scripts/server.sh`・`bash .github/scripts/web.sh`
- 結果：**当たり**。
  - 成功：Web に全体「成功」と、STEP ごとに「成功」と Agent の text（focused …、clicked (x, y)、pressed VK_B など）が出た。mockapp にはタスク「bml」が足され、18 STEP では「bml」「zz」がキーの順どおりに足された。順の崩れ・結果のずれはなかった
  - 失敗 A：全体「失敗」、「STEP 6 で失敗：書き方が違う："Tab"…」と赤で出て、6 の行が赤、7〜10 は「飛ばした」。mockapp のタイトル欄は「x」だけで、y も保存も届いていない
  - 失敗 B：STEP 1 が失敗（そのタイトルのウィンドウは見つからない）、2・3 は飛ばした。mockapp に click は届いていない
  - server.sh：ruff check・ruff format --check が通り、pytest 40 件成功。web.sh：ESLint・tsc・vitest 5 件・ビルドが通った
- 要点：
  - STEP の途中の mockapp の画面は撮れていない（連射の間隔が長い）。順に動いた証拠は、最後の画面と STEP ごとの Agent の text
  - focus_window は部分一致なので、Chrome のタブ名と mockapp のタイトルが似ていると「2 件以上」で断られた（取り違えの防ぎが効いた）
  - STEP が 10 を超えると、結果の表は「流す」ボタンの下でスクロールしないと見えない
  - Chrome は前面でないと描画と CDP の入力が止まった。起動時に `--disable-features=CalculateNativeWinOcclusion --disable-backgrounding-occluded-windows --disable-renderer-backgrounding` を付けて直った
  - Server は Agent からの画像のパートを読み捨て、STEP の外の id の結果は警告を出すだけ
