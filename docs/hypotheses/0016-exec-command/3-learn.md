# 学び

## 分かったこと
- `exec_command` 1 つで、reg・ipconfig・ping・アプリの起動・dir・schtasks・PowerShell を画面の操作なしで実行し、stdout・stderr・exit_code を読める形で受け取れた（3 回目で当たり）
- 日本語の Windows のコマンドは CP932 で出力するが、UTF-8 に直して返せば化けない。PowerShell は、出力を UTF-8 にする設定を先頭に付ければ化けない
- stdin に何もつながないと、`pause` はすぐ戻るが、`/f` なしの `reg delete` は聞き直しを続けて戻らない。Agent の側では止めず、確認を飛ばすのは指示を出す側（`/f` など）で対処する。出力は上限（省略で 64 KB）を超えると先頭と末尾を返すので、時間切れで戻っても何を待っていたかが分かる
- `start` で起動したプロセスは、パイプの書く端を引き継いで握る。cmd が終わってもパイプが閉じないので、「本体が終わったら 1 秒で打ち切る」安全網が要る。インストーラなど、子を起動してすぐ終わるものも同じ形になる
- Go 1.10 の Windows では、読み中のパイプを閉じる処理が、読みが終わるまで戻らない。別の goroutine で閉じる必要がある
- PowerShell を `-EncodedCommand` で動かすと、stderr は XML（CLIXML）で返る。`-OutputFormat Text` では消えない。エラーの文は読めるので、そのままにした
- 時間切れのときは、Job Object で子プロセスとその先までまとめて止められた（ping が残らない）

## 確かめていないこと
- [一覧](../../../agent/LIMITS.md) に足した

## 関連する仮説
- #8 一連の操作をまとめて送り、Agent に最後までやらせる（`run_steps`。`exec_command` は手順に入れていない）
