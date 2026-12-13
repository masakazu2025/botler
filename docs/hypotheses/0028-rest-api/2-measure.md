# 確かめ

Build した exe（ビルドし直さない）を別のフォルダーに写し、隣に botler.json を置いて起動した。Server の代わりに、multipart を読んで result の JSON と shot の PNG を保存し、Authorization ヘッダーも記録する受け口を Python で作った。命令は REST で送り、受け口に届いたものと stderr を見た。画面を動かす tool は mockapp だけに送った。

## 1 回目：REST で全部の tool を動かし、守りと設定の欠けを確かめる
- 指示：MCP にある 9 つの tool を REST で送った（click・press_key・focus_window・run_steps・exec_command・start_job・job_status・stop_job・screenshot）。同じ引数で MCP にも送り、比べた。受け口を 500 で失敗させた場合と、止めて接続を断った場合も試した。トークン・相手の IP・設定の欠けを変えて送った
- 結果：**当たり**。
  - どの tool も 202 が返り、結果は送った ID と同じ ID で、Bearer 付きで受け口に届いた
  - mockapp には、REST で打ったキーが入っていた
  - MCP の結果と、エラーの有無も文言も一致した。違うのは screenshot の結果だけで、MCP は保存先のパス、REST は画像の名前を返す（決めたとおり）
  - screenshot の 1 枚と run_steps の連射の 10 枚は、結果と一緒に届き、PNG として開けた。shots\ には何も書かれなかった
  - 受け口が失敗すると、受け口が受けた時刻で 0.4・2.4・12.4 秒の 3 回送ってきた。そのあと画像は shots\ に書かれ、stderr に「結果を捨てた」と、書いた画像の名前が出た。画像のない結果は、捨てたことだけが出た
  - トークンが違う・ない・1 文字の過不足があると 401 で断った。allow にない相手は、トークンが正しくても 403 で断った（127.0.0.1 と LAN の IP の両方で試した）。断った命令はどれも実行されていなかった（ファイルを作るコマンドを送り、作られないことで見た）
  - 設定が欠けている・おかしいと（キーがない、トークンが短い、allow が空、result_url が https、listen にポートがない など）、stderr に「rest.○○：…」と出て終わり、ポートは開かなかった
  - MCP は今までどおり動いた。REST が開いているときは、MCP と REST が同じプロセスで両方動き、stdin を閉じても終わらなかった
- 要点：
  - LAN の IP で受けても、ファイアウォールの許可を求める画面は出なかった
  - 結果は Content-Length なしの chunked で送られる。chunked を読めない受け口では、本文が空に見える。REST.md には書かれていない
  - start_job で撮る画像は、REST でも shots\ に書かれ、結果には付かない（決めたとおり）
  - 空の botler.json（0 バイト）だと、Agent は起動しない
  - 測っていないこと：たくさんの命令を一度に送る負荷、受け口がつながったまま返さないとき
