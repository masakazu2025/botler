# 確かめ

Build が置いた `local/botler-agent.exe` を、Python の台本から MCP（stdio）で起動し、initialize のあと `exec_command` を順に呼んだ。返事の exit_code・stdout・stderr と、かかった秒数を見た。プロセスが残るかは tasklist で見た。作ったレジストリキー・タスク・ファイルは最後に片付けた。

## 1 回目：測り方の項目をひととおり
- 指示：reg（add・query・delete /f・ないキーの query）、`ipconfig` と `ipconfig | findstr IPv4`、`ping`（127.0.0.1 と 192.0.2.1）、`start "" notepad`、日本語と空白を含む名前の `dir` とないパスの `dir`、`echo "a b" & echo c`・`echo x > ファイル`、schtasks（query・create・query /tn・delete /f）、PowerShell（`Get-Date`・日本語の `Write-Output`・`exit 3`・`Get-Item C:\nonexistent`・記号を含む文字列）、`pause`、`/f` なしの `reg delete`
- 結果：**外れ**。ほとんどは期待どおりで、外れたのは次の 2 つ
  - `/f` なしの `reg delete` が止まらずには戻らなかった。「完全に削除しますか? (Yes/No)」が繰り返し出続け、出力が 1 MB に達して切られ、30 秒の時間切れで戻った。stdin が NUL なので EOF が返り続け、聞き直しを繰り返したと見られる
  - PowerShell の stderr が CLIXML（`#< CLIXML` で始まる XML）のまま返る。日本語の本文は読めるが、改行は `_x000D__x000A_` になる。`Write-Error` の stderr には、前に付けた文字コードの設定の行も混ざった
  - 当たりだったもの
    - reg：書いた値が読め、消せる。ないキーは exit_code 1 と stderr のエラー文
    - ipconfig：化けない。パイプも効く
    - ping：届くあて先は 0、届かないあて先は 1
    - `start "" notepad`：0.6 秒で戻り、メモ帳が開く
    - dir：日本語と空白を含む名前が正しく出る。ないパスは 1 と stderr
    - 引用符・`&`・`>`：崩れない
    - schtasks：作る・確かめる・消すができた。消したあとの query は 1 と stderr
    - PowerShell：stdout は化けず、`exit 3` は 3、エラーは 1
    - `pause`：0.1 秒で戻る
- 要点（軽く試したこと。判定には入れない）
  - `ping -n 60 127.0.0.1` を timeout_sec 5 で送ると、5.0 秒で時間切れとして戻った。それまでの出力も返った。ping.exe は残らなかった
  - `start` なしの `notepad` を timeout_sec 5 で送った。1 回目は 89.7 秒、2 回目は 6.1 秒で、どちらも時間切れとして戻り、メモ帳は消えた。1 回目が遅かった理由は分からない
  - `start "" notepad` で開いたメモ帳が、Agent を終わらせたあと消えていた。Measure は「Agent と一緒に止まった」と見たが、人が手で閉じていたのが理由だった。Job を閉じたら中のプロセスも止める設定はコードに入っていない
  - `start "" notepad` が戻るまでの時間は、0.6 秒の回と 19.5 秒の回があった。理由は分からない
  - CP932 の出力は化けなかった。UTF-8 かどうかの見分けを誤った場面はなかった
