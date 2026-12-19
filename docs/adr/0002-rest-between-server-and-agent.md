# 0002 Server と Agent を REST でつなぎ、結果は Agent から送り返す

- ステータス：承認
- 日付：2026-12-19
- 関連する issue：#28・#116

## コンテキスト

Agent は MCP で命令を受けていた。Server から LAN 越しに Agent へ命令を送る形が要った（#28）。

## 決定

Agent は HTTP の REST で命令を受け、すぐ `202` を返す。結果は、あとで Agent から Server の結果受信エンドポイントに POST する。命令の ID は Server が付け、Agent は解釈せずにそのまま返す。

## 結果

- MCP の 9 つの tool が、同じ結果のまま REST で動いた（#28）
- 時間のかかる命令でも、Server のリクエストが待たされない
- Server の結果受信エンドポイントは、chunked の multipart を読める必要がある
- 守りは、設定がそろわなければポートを開かない・相手の IP の一覧・トークンの三重にする
- 形は Agent の [API リファレンス](../../agent/docs/api/README.md) にある
