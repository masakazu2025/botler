# 0003 シナリオは Server が 1 STEP ずつ Agent に送る

- ステータス：承認
- 日付：2026-12-19
- 関連する issue：#40・#116

## コンテキスト

シナリオ（STEP の並び）を流すとき、Agent の `run_steps` に丸ごと渡す案と、Server が STEP を 1 つずつ送る案があった（#40）。

## 決定

1 STEP を Agent への命令 1 つにし、Server が結果を待ってから次の STEP を送る。命令の ID は `<run_id>-<STEP の番号>` にする。`wait` は Agent に送らず、Server が待つ。

## 結果

- STEP ごとの結果と、どの STEP で止まったかを Server が持てる
- 失敗した STEP のあとの STEP は、Agent に送らない
- Agent から `run_steps` を消した（#82）
