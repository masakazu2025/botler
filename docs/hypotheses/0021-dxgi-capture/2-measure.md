# 確かめ

Build が置いた `local/botler-agent.exe`（32 ビット）を、Python の台本から MCP（stdio）で起動して確かめた。見たのは次のもの。

- 返事の `capture:`（dxgi / gdi）と、取り込みにかかった時間（`grab_ms`・`grab_avg_ms`・`grab_max_ms`）
- 連射の枚数・飛ばした数・撮れた時刻の間隔
- 撮れた PNG

台本とログは `local/m21/`、撮れた PNG は `local/shots/` に置いたまま。

## 1 回目：測り方の項目をひととおり
- 指示：screenshot を 6 回。start_job の screenshot を interval_ms=10・duration_sec=2 と interval_ms=200・duration_sec=2。run_steps（wait_ms 1000、screenshot_interval_ms=200）。それぞれ環境変数なしと `BOTLER_SHOT=gdi` で
- 結果：**分からない**
  - 測った時、画面がロックされていた（LogonUI.exe が動き、撮れた PNG にはロック画面だけが写っていた）。DXGI で撮れた回は一度もなく、6 回とも `capture: gdi` だった
  - そのため、DXGI の 4 項目（取り込み 10ms 以下、10ms の連射、画面が動かないときの枚数、GDI と同じ画面）は測れていない
- 要点：
  - DXGI が使えないとき（ここではロック中）は GDI に戻って撮れた。撮れなかった回・エラーの回はない。XP や DLL がない場面は作れないので測っていない
  - #19 の取り方（screenshot 1 枚、start_job の連射、run_steps の screenshot_interval_ms）はエラーなく動いた。stop_job と mockapp の画面は試していない
  - ロック画面の GDI の取り込みは 1 枚 190〜850ms で、#19 の 33〜37ms より桁違いに遅い。ロック画面は別のデスクトップなので、ふだんの GDI の速さではない。DXGI の失敗と作り直しの試み（1 秒おき）が上乗せされているかは、`grab_ms` からは分からない
  - Build の試しで出た DXGI の数字（2 回目以降の平均 8.9ms、間隔約 10ms）も、Build のときはロック画面だった。ロック画面でも DXGI で撮れた回があったのか、Measure の時と状態が違ったのかは分かっていない

## 2 回目：ロックを解いて測り直す
- 指示：mockapp を Measure が起動し、前面に出して測った（終わったら閉じた）。screenshot を 1 プロセスで 6 回。start_job の screenshot を interval_ms=10 で duration_sec=2・5、画面を動かさずに 200ms×2 秒・50ms×5 秒・20ms×3 秒。同じ画面を dxgi と gdi で撮って画素を比べた。#19 の取り方（screenshot 1 枚、interval_ms=100 の連射を 1.5 秒後に stop_job、mockapp に入力する run_steps を screenshot_interval_ms=200 で）。環境変数なしと `BOTLER_SHOT=gdi` の両方で
- 結果：**当たり**
  - 1 枚の取り込み：dxgi は 2 回目以降 4〜8.5ms。1 回目はデバイスと複製を作る分を含み、7.8〜115.5ms とぶれた。gdi は 33.9〜54.9ms
  - interval_ms=10：dxgi は、メモリの上限に届くまでの先頭 36 枚の間隔が 9〜11ms。skipped_late は 2 秒で 1〜2、5 秒で 3。gdi は間隔約 50ms で、skipped_late が 2 秒で 164
  - 画面を動かさない連射：dxgi で 200ms×2 秒は 11 枚、50ms×5 秒は 101 枚で、どちらも「時間 ÷ 間隔 + 1」のとおり。20ms×3 秒は 81 枚で、上限で飛ばした 70 を足すと 151 で合う
  - 画素の比較：1920x1080 のうち違うのは 6 画素で、差は最大 1。mockapp の領域は 0 画素
  - #19 の取り方：どれも capture: dxgi で動いた。stop_job で止めた連射は 16 枚撮って 16 枚保存し、間隔 98〜102ms。run_steps は 13 手順が成功し、9 枚に入力が順に写っていた
- 要点：
  - 10ms の連射が 10ms 刻みを保てるのは、1080p の生データで約 30〜36 枚（メモリの上限 256 MiB）まで。そのあとは PNG 化と保存が追いつかず、上限で刻みを飛ばす。2 秒で 62〜66 枚、5 秒で 113 枚。20ms 間隔でも飛ばし、50ms 以上なら飛ばさなかった
  - 画面が完全には止まっていない（背後の VS Code、タスクバーの時計）。前の画像を使い回す動きは、枚数がそろうことからの推測で、直接は見ていない
  - 1 回目の、Build は「ロック画面でも dxgi」、Measure はロック中ずっと gdi だった食い違いは、再現も説明もできていない
  - job_status の stopped のときの `exit_code`（「なし」）と run_steps の見出し行が、台本では文字化けして見えた。Agent と台本のどちらの文字コードの扱いかは確かめていない
