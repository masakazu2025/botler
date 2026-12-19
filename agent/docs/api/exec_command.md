# exec_command

[API リファレンス](README.md) の 1 つ。

## 概要

- Windows のコマンドを 1 つ実行し、終了まで待つ（同期実行）。

## リクエスト

`POST /commands` の `tool` に `exec_command` を入れ、`arguments` に次のパラメータを入れて送る。

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `command` | string | 必須 | 実行するコマンドライン。空文字列・NUL 文字を含むものは拒否 |
| `shell` | string | 任意 | `cmd`（デフォルト）か `powershell` |
| `timeout_sec` | integer | 任意 | 1〜600。デフォルト 30（上限とデフォルトは設定で変更可） |
| `max_output_bytes` | integer | 任意 | stdout・stderr それぞれの上限バイト数。0〜1073741824（0 は無制限）。デフォルト 65536（上限とデフォルトは設定で変更可） |

## レスポンス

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

| エラーコード | 条件 |
|---|---|
| `invalid_argument` | 引数が不正（欠落・型の不一致・範囲外・未知の値） |
| `deadline_exceeded` | タイムアウト。プロセスツリーごと強制終了する。`error.data` にそれまでの出力（上の `data` から `exit_code` を除いたもの）を入れる |
| `internal` | プロセスを起動できない（`powershell.exe` が見つからない） |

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

## 動作の詳細

画面操作なしで `reg`・`ipconfig`・`ping`・`dir`・`schtasks`・`start`・PowerShell を使うための tool。

### 起動

- cmd は `cmd.exe /s /c "<command>"`、powershell は `powershell.exe -NoProfile -NonInteractive -OutputFormat Text -EncodedCommand ...` で起動する
- `CreateProcess` にコマンドラインを直接渡すので、`|`・`&`・`>`・`"` はエスケープされずにそのまま届く。コンソールウィンドウは表示しない
- stdin は NUL に接続する。Agent 自身の stdin・stdout のハンドルは子プロセスに継承させない。入力はできない
- powershell では、出力を UTF-8 にする前置きを `command` とは別の行に置く。そのため `Write-Error` の表示には前置きの行が混ざり、エラーの行番号もその分ずれる（`& { }` で包めば避けられるが、終了コードが 0 になるので包まない）
- `-OutputFormat Text` を付けても、stderr が CLIXML（`#< CLIXML` で始まる XML）のまま返ることがある。Agent は XML をパースしない

### 出力

- 出力は UTF-8 に変換する。有効な UTF-8 ならそのまま、そうでなければ OEM コードページ（`GetOEMCP`。日本語 Windows では CP932）としてデコードする
- `max_output_bytes` を超えたら、先頭の半分と末尾の半分を返し、間に省略したバイト数の目印を入れる。末尾を見れば、何の入力を待っていたか（「(Yes/No)」）が分かる
- 上限を超えたあともパイプは読み続け、子プロセスを止めない
- UTF-8 の判定と OEM からの変換は、先頭と末尾それぞれで行う
- UTF-8：境界で欠けた文字を落とす
- CP932：境界の欠けた 2 バイト文字を判定しないので、境界で 1〜2 文字が文字化けする

### 終了とタイムアウト

- タイムアウトしたら、Job Object でプロセスツリーごと強制終了する
- 本体が終了して（タイムアウトなら強制終了して）から約 1 秒で、stdout・stderr の読み取りを打ち切って返す
- cmd より長く生きるプロセス（`start` で起動したものなど）がパイプを握っていても、本体の終了から約 1 秒で返す
- その約 1 秒の間に出た出力は、結果に混ざる
- それより後の出力は受け取らない（読み取り側を閉じる）

### 使い方の注意

- 確認プロンプトを出すコマンド（`/f` なしの `reg delete`）は、stdin に何も接続しないので確認を繰り返し、タイムアウトまで戻らない
- 確認を省くオプション（`reg delete` の `/f`）は、呼び出し側で付ける
- コンソールプログラムを `start /b` で動かすときは、出力を `> nul 2>&1` かファイルにリダイレクトする（Agent が読み取り側を閉じた後に書き込むと失敗するため）
- GUI アプリは `start` を付けて起動する（付けないと終了まで待つ）。Agent が終了しても残る。監視して後で止めたいなら [start_job](start_job.md) を使う

## 呼び出し順序

なし

## 制限事項

（#N）はどの仮説で分かったか。解消したら、その行を消す。

- CP932 の出力を先頭と末尾で切り詰めると、境界で 1〜2 文字が文字化けする（#16）
- PowerShell の `Write-Error` の表示には、Agent が前置きした設定の行が混ざる。エラーの行番号（「行:4」）も、その分だけ実際の行番号とずれる（#16）
- `/f` なしの `reg delete` のように出力を出し続けるコマンドは、タイムアウトまで Agent が読み続け、CPU とメモリを使う（5 秒で約 4.8 MB）（#16）
- `start /b` で起動したプロセスの出力は、本体の終了から約 1 秒の間に出た分だけ結果に混ざる（#16）
- パイプの読み取り側は、パイプを握っているプロセスが終了するまで残る（#16）
- 管理者権限が必要な操作（HKLM への書き込み、UAC のプロンプトが出るもの）は試していない（#16）
- 日本語以外のコードページの Windows では試していない（#16）
