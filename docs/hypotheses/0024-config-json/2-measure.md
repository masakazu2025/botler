# 確かめ

Build が作った local の 32 ビットの exe を、別のフォルダーにコピーして使った（ビルドし直していない）。その隣に botler.json を置いたり消したりし、毎回プロセスを新しく起動して、stdio で initialize → tools/list → tools/call を送った。説明文は tools/list の返事を保存し、JSON なしのときとの差を見た。入力は mockapp で確かめた。

## 1 回目：JSON の有無・変えた値・戻す・悪い JSON・今までの tool
- 指示：
  - JSON なし
  - 値を変えた JSON
    - jobs.max_running=2
    - exec_command.default_timeout_sec=2、max_timeout_sec=5
    - run_steps.max_steps=3
    - screenshot.dir（絶対パス・相対パス）
    - screenshot.method="gdi"、memory_limit_mib=1、min_interval_ms=100
  - JSON を消す・既定値のサンプルに戻す
  - 悪い JSON（壊れた・空・知らないキー・型違い・範囲外・最上位が配列・UTF-16）と、BOM 付きの正しい JSON
  - JSON なしで、今までの tool
- 結果：**当たり**。
  - JSON なし：説明文の数は今までと同じ（job は 3 個まで、600 枚、256 MiB、run_steps 100 個など）。4 つ目の start_job を断った
  - 変えた値：どれもその値どおりに動いた
    - 3 つ目の start_job を断った
    - timeout_sec なしの ping -n 6 は 2.0 秒で時間切れ
    - timeout_sec 6 は断り、5 は通した
    - 4 手順は断り、3 手順は通した
    - 画像は指定した絶対パスに保存された。相対パスでは exe のフォルダーからになった
    - 返事が capture: gdi になった
    - 連射で skipped_memory が出た
    - interval_ms 50 を断り、100 は通した
  - 説明文と schema：数が変えた値になり、古い数は残っていなかった
  - 戻す：JSON を消すと、説明文が JSON なしのときと完全に一致し、動きも元に戻った。サンプルを置いたときも同じ
  - 悪い JSON：どれも終了コード 1 で起動しなかった。stderr に、ファイルのパスと「jobs.max_runing：知らないキー」「jobs.max_running：型が違う（int で書く。string は書けない）」「"x" は書けない（"auto" か "gdi"）」のような、キーと理由が出た。BOM 付きの正しい JSON と {} は読めた
  - 今までの tool：mockapp への入力、run_steps（連射付き）、exec_command、start_job・job_status・stop_job、screenshot（1 枚と連射）が今までどおり動いた
- 要点：
  - 起動して最初の DXGI の 1 枚が真っ黒になった（4 回とも。2 枚目からは写る。gdi は 1 枚目から写る）。前からあったのか、今回の変更で起きたのかは、前の exe がなく確かめていない
  - {"jobs": null} のような null は、エラーにならず既定値で起動した
  - 範囲の外は代表のものだけで、全キーの境目までは試していない
