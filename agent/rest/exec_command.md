# exec_command

[REST API 仕様](README.md) の tool の 1 つ。

Windows のコマンドを 1 つ実行し、終了まで待つ（同期実行）。

## 引数

| 引数 | 型 | 内容 |
|---|---|---|
| `command` | string・必須 | 実行するコマンドライン。空文字列・NUL 文字を含むものは拒否 |
| `shell` | string・任意 | `cmd`（デフォルト）か `powershell` |
| `timeout_sec` | integer・任意 | 1〜600。デフォルト 30（上限とデフォルトは設定で変更可） |
| `max_output_bytes` | integer・任意 | stdout・stderr それぞれの上限バイト数。0〜1073741824（0 は無制限）。デフォルト 65536（上限とデフォルトは設定で変更可） |

## 戻り値（data）

```json
{
  "exit_code": 1,
  "stdout": "...",
  "stderr": "...",
  "stdout_omitted_bytes": 0,
  "stderr_omitted_bytes": 0
}
```

- 終了コードが 0 以外でも、プロセスを実行できたなら `ok: true`
- 出力は UTF-8 に変換する（有効な UTF-8 ならそのまま、そうでなければ OEM コードページとしてデコードする）
- `*_omitted_bytes`：上限を超えた場合に、先頭と末尾を半分ずつ残して省略したバイト数。省略がなければ 0

## エラー

- `invalid_argument`
- `deadline_exceeded`：タイムアウト。プロセスツリーごと強制終了する。`error.data` にそれまでの出力（上の `data` から `exit_code` を除いたもの）を入れる

```json
{
  "code": "deadline_exceeded",
  "message": "30 秒でタイムアウト。プロセスを終了した",
  "data": {
    "stdout": "途中までの出力...",
    "stderr": "",
    "stdout_omitted_bytes": 0,
    "stderr_omitted_bytes": 0
  }
}
```

- `internal`：プロセスを起動できない（powershell.exe が見つからないなど）
