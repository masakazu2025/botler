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

## 2 回目：出力の上限と PowerShell を直したあと、ひととおり
- 指示：1 回目と同じ項目に加えて、`max_output_bytes` を省略・0・200 で `dir /s C:\Windows\System32` と 30000 行の echo、境目に日本語が来る出力、PowerShell の `Write-Error 'oops'`
- 結果：**外れ**。`start "" notepad` が 357.8 秒戻らず、timeout_sec（初期値 30）も効かなかった。メモ帳を閉じた直後に戻った。そのあいだ cmd.exe はもう終わっていた
  - コードを見ると、本体のプロセス（cmd.exe）が終わったあとに出力の通り道（パイプ）が閉じるのを待つところで、待ちが「1 秒まで」になっていなかった。1 秒の合図を 1 本目（stdout）の待ちで使い切ると、2 本目（stderr）は閉じるまで待ち続ける。`start` で起動したアプリが両方を引き継いで握っていると、アプリが終わるまで戻らない。時間切れは本体のプロセスが動いているあいだだけ見ているので、ここでは効かない。1 回目の 19.5 秒・89.7 秒も、同じ理由と見られる
  - 当たりだったもの
    - `max_output_bytes`：省略は約 64 KB で先頭と末尾（間の 1612872 バイトを省いた、と出る）、0 は切らずに全部（1698152 バイト）、200 は先頭と末尾が短く返る。-1 は断る
    - `/f` なしの `reg delete`：timeout_sec 8 で時間切れになり、出力は約 64 KB に収まり、末尾に「(Yes/No)」が見えた
    - PowerShell：stderr は CLIXML のままだが、エラーの文は読み取れる。`Get-Item` には前に付けた設定の行が混ざらない。`Write-Error` には混ざる（README に書いたとおり）
    - reg・ipconfig・ping・dir・schtasks・引用符と記号・`pause`：1 回目と同じく期待どおり
- 要点
  - CP932 の出力を先頭と末尾で切ると、境目に化けた文字が 1〜2 文字出る（例：末尾が `{語テスト995`）。README の「境目の欠けた文字は落とす」は CP932 では合っていない。UTF-8（PowerShell）の境目はきれいだった
  - `/f` なしの `reg delete` の聞き直しは、5〜8 秒で 4〜7 MB の出力になる。切って返すが、Agent は読み続けるので CPU とメモリを使う
  - Windows 11 のメモ帳は、explorer の子として別のプロセスで起動し、もう 1 つ子を作る

## 3 回目：パイプの待ちを締め切りの時刻にしたあと、ひととおり
- 指示：`start "" notepad` を 5 回続けて送り、続けて `echo ok`。`start "" /b ping -n 10 127.0.0.1` と、`> nul 2>&1` を付けた形。ほかは 2 回目と同じ項目（reg・ipconfig・ping・dir・schtasks・PowerShell・`pause`・`/f` なしの reg delete・`max_output_bytes`・記号・時間切れ）
- 結果：**当たり**。測り方の項目はすべて期待どおり
  - `start "" notepad`：5 回とも exit_code 0 で戻り、メモ帳が開いた。秒数は 0.5〜1.3 秒（3 回回して同じ傾向）。本体が終わったあと約 1 秒待ってから戻っている。続けて送った `echo ok` は 0.1 秒で返った
  - `start "" /b ping`：素のままも `> nul 2>&1` 付きも 1.1 秒で戻り、続くコマンドもすぐ返った
  - `/f` なしの reg delete：5.0 秒で時間切れとして戻り、約 4.8 MB を省いて、末尾に「(Yes/No)」が見えた
  - `max_output_bytes`：省略・0・200 とも 2 回目と同じく効いた
  - 時間切れ：`ping -n 60` を timeout_sec 5 で、5.0 秒で戻り、ping.exe は残らなかった
  - reg・ipconfig・ping・dir・schtasks・PowerShell（CLIXML のまま、エラーの文は読める）・`pause`・記号：期待どおり
- 要点
  - `start` で起動したメモ帳は、Agent を終わらせたあとも残った（1 回の起動でプロセスが 2 つできる）
  - `start /b` で起動したものの出力は、本体が終わってから約 1 秒のあいだに出た分だけ、結果に混ざる。README の「start で起動したものの出力は受け取らない」とは少しずれる
  - PowerShell のエラーの「発生場所 行:4」は、Agent が前に付けた設定の行のぶんだけ、利用者の書いた行の番号とずれる
  - `/f` なしの reg delete は、5 秒で約 4.8 MB を出し続ける。そのあいだ Agent は読み続ける
