# 確かめ

MCP を消した exe を起動し、Server の代わりの受け口（Python）を立てて、別のプロセスから REST で命令を送った。画面の入力は、自作の害のないフォーム（TextBox が 1 つ）だけに送った。

## 1 回目：MCP の受け口を消しても、REST のすべての tool が動くか
- 指示：9 つの tool（click・press_key・focus_window・run_steps・screenshot・exec_command・start_job・job_status・stop_job）を REST で送った。あわせて、違うトークン・一覧にない IP、"rest" の節がない・欠けている設定（14 通り）、stdin に MCP の initialize などを送ること、を試した
- 結果：**当たり**。
  - 9 つの tool はどれも受け付けられ、#28 と同じ動きをした。結果は同じ ID 付きで受け口に届いた
  - フォームには送った文字が入った
  - screenshot（1 枚・連射）の画像は結果に付いて届き、開けた。そのあいだ shots\ にファイルは増えなかった
  - 受け口が失敗を返すと、3 回送り直したあと、画像が shots\ に書かれた
  - start_job（screenshot）と job_status は、今までどおり shots\ に書いてパスを返した
  - 違うトークン・トークンなしは 401、一覧にない IP は 403 で断られ、何も実行されなかった
  - "rest" の節がない・欠けている設定では、ポートを開かず、理由を stderr に出して exit 1 で終わった
  - stdin に MCP のメッセージを送っても何も返さず、実行もしなかった。stdin を閉じても、REST で受け続けた
  - リポジトリの中に、MCP で Agent を使う前提の手順は残っていなかった
- 要点：
  - agent/README.md に、MCP のときの説明（tools/call の並列処理・tools/list）が残っていた
  - テストに "initialize" という名前が残っていた
  - run_steps に、MCP からしか通らない道（shots\ に書く道）が残っていた。消すことにした
  - 一覧にない IP からの命令が、1 回だけ 403 ではなく接続のリセットになった。この場合も何も実行されなかった
