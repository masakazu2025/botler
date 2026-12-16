# REST API 仕様

Agent は LAN 内の Server から HTTP でコマンドを受け取り、実行結果を Server の結果受信エンドポイントに POST で返す。Agent の外部インターフェースはこの REST API だけ。画面入力を使う tool は排他ロック（mutex）で 1 つずつ直列に実行し、それ以外は並行に実行する。HTTP のみ（HTTPS 非対応）。LAN 内での利用が前提。

この仕様は #82 で改訂したもの。Agent と Server の実装はまだこの仕様に追従していない（#82 の手順 3 で、この仕様からテストを書いて合わせる）。

## 設定（botler.json の "rest"）

```json
"rest": {
  "listen": "192.168.1.10:8750",
  "token": "長いランダムな文字列",
  "allow": [
    "192.168.1.5",
    "192.168.1.0/24"
  ],
  "result_url": "http://192.168.1.5:9000/results"
}
```

| キー | 内容 |
|---|---|
| `listen` | 待ち受けアドレス。IP アドレス:ポート（ホスト名は不可） |
| `token` | Bearer トークン。16 文字以上、空白なし。受信・送信の両方で使う。Server はこのトークンで Agent を識別する |
| `allow` | 接続を許可するクライアントの IP アドレスか CIDR の配列。空配列は不可 |
| `result_url` | 結果の送信先 URL。`http://` のみ |

- "rest" セクションがなければ、必要な設定を stderr に出力して終了する（exit 1）。
- セクションがあり、キーの欠落・不正な値があれば、エラー内容を stderr に出力して終了する。ポートは開かない。デフォルト値で起動することはしない。
- stdin は使わない。stdin が閉じても終了しない。

## 受信（Server → Agent）

すべてのリクエストで、まず送信元 IP を `allow` と照合し、一致しなければ `403`（トークンは検証しない）。次に `Authorization: Bearer <token>` を定数時間比較で検証し、不一致・ヘッダーなしなら `401`。どちらの場合も何も実行しない。

### POST /commands

リクエストボディ：

```json
{
  "id": "20261217-01",
  "tool": "click",
  "arguments": {
    "x": 100,
    "y": 200
  }
}
```

| フィールド | 型 | 内容 |
|---|---|---|
| `id` | string・必須 | Server が採番するコマンド ID。1〜128 文字、使用可能な文字は `A-Z a-z 0-9 . _ - :`。Agent は解釈せず、結果にそのまま入れて返す |
| `tool` | string・必須 | tool 名。下の「tool」を参照 |
| `arguments` | object・任意 | tool ごとの引数。省略時は `{}` |

リクエストボディの上限は 1 MiB。

受け付けたら `202 Accepted` を返す。tool は非同期に実行し、結果は `result_url` に送る。

```json
{
  "id": "20261217-01",
  "state": "accepted"
}
```

拒否する場合は、以下のステータスコードとエラーレスポンスを返し、何も実行しない。

```json
{
  "error": {
    "code": "already_exists",
    "message": "id 20261217-01 は実行中"
  }
}
```

| ステータス | `code` | 条件 |
|---|---|---|
| 400 | `invalid_argument` | JSON として不正・id が不正・未知の tool・ボディが上限超過 |
| 401 | `unauthenticated` | トークンが不一致・Authorization ヘッダーなし |
| 403 | `permission_denied` | 送信元 IP が `allow` にない |
| 404 | `not_found` | 未知のパス |
| 405 | `unimplemented` | POST 以外のメソッド |
| 409 | `already_exists` | 同じ id のコマンドが実行中（実行が終わった id の再送は受け付ける） |

ステータスコードと `code` の対応は、gRPC のステータスコードと HTTP ステータスの対応表に従う（405 は対応表にないため、意味の近い `unimplemented` とする）。`message` は人間向けの説明で、書式は規定しない。

引数の不正など tool の実行時エラーは `202` で受け付け、結果の `ok` を `false` にして返す。

## 送信（Agent → Server）

`result_url` に POST する。ヘッダーは `Authorization: Bearer <token>` と `Content-Type: application/json`。ボディは 1 つの JSON で、共通のエンベロープで包む。

### エンベロープ

```json
{
  "type": "result",
  "sent_at": "2026-12-17T12:00:05.123+09:00",
  "agent": {
    "version": "0.1.0"
  },
  "body": {
    "...": "type ごとのペイロード"
  }
}
```

| フィールド | 型 | 内容 |
|---|---|---|
| `type` | string | `result`（tool の実行結果）か `started`（起動通知） |
| `sent_at` | string | 送信時刻。RFC 3339 形式、ローカル時刻＋タイムゾーンオフセット、ミリ秒まで |
| `agent.version` | string | Agent のバージョン。ビルド時に埋め込む。未設定なら `dev` |
| `body` | object | `type` が `result` のときのペイロード。`started` では省略 |

### 実行結果（type: result）

成功時：

```json
{
  "id": "20261217-03",
  "tool": "focus_window",
  "ok": true,
  "data": {
    "title": "無題 - メモ帳",
    "pid": 1234,
    "process": "notepad.exe"
  }
}
```

失敗時：

```json
{
  "id": "20261217-03",
  "tool": "focus_window",
  "ok": false,
  "error": {
    "code": "not_found",
    "message": "一致する可視ウィンドウがない（title: メモ帳）"
  }
}
```

| フィールド | 型 | 内容 |
|---|---|---|
| `id`・`tool` | string | コマンドと同じ値 |
| `ok` | boolean | `true` なら `data`、`false` なら `error` を持つ。両方を持つことはない |
| `data` | object | tool ごとの戻り値（下の「tool」を参照）。`ok: true` のときのみ |
| `error.code` | string | 下表のエラーコード。`tool` と組み合わせて解釈する |
| `error.message` | string | 人間向けの説明。書式は規定しない |
| `error.data` | object | 失敗時にも部分的な結果を返す場合のみ（exec_command のタイムアウト） |

| `code` | 意味 |
|---|---|
| `invalid_argument` | 引数が不正（欠落・型の不一致・範囲外・未知の値） |
| `not_found` | 対象が見つからない（ウィンドウ・job） |
| `failed_precondition` | 現在の画面・システムの状態では実行できない（ウィンドウが複数一致・フォアグラウンド化の失敗・job 数の上限） |
| `deadline_exceeded` | タイムアウト |
| `internal` | Agent 内部か OS API の呼び出しでのエラー（SendInput・画面キャプチャ・プロセス起動など） |

### 起動通知（type: started）

ポートを開いた直後に 1 回だけ送る。`body` は省略する。

```json
{
  "type": "started",
  "sent_at": "2026-12-17T12:00:00.000+09:00",
  "agent": {
    "version": "0.1.0"
  }
}
```

送信に失敗しても Agent は動作を続ける。

### リトライ

2xx 以外（接続失敗・タイムアウト・2xx 以外のステータス）の場合はリトライする。最大 3 回（間隔は 2 秒・10 秒）。実行結果・起動通知の両方に適用する。

すべて失敗した場合：

- 実行結果は破棄する（保持して再取得させる仕組みは今はない）。
- 画像があれば `screenshot.dir`（デフォルトは exe と同じフォルダーの `shots\`）にファイルとして保存する。ファイル名はキャプチャ時刻（`20261217-120005.100.png`）。
- stderr に id・失敗理由・保存したファイルを 1 行で出力する。

## tool

画面入力を使う（排他ロックを取る）のは click・press_key・focus_window。それ以外はロックを待たずに実行する。どの tool も、引数が不正なら何も実行せずに `invalid_argument` を返す。動作の詳細は [README.md](README.md) の「tool」を参照。

### click

指定座標にカーソルを移動して左クリックする。

| 引数 | 型 | 内容 |
|---|---|---|
| `x`・`y` | integer・必須 | スクリーン座標（物理ピクセル） |

`data`：`{}`

エラー：`invalid_argument`・`internal`

### press_key

キーを押して離す（キーダウン→キーアップ）。

| 引数 | 型 | 内容 |
|---|---|---|
| `key` | string・必須 | 仮想キーコード名（`VK_XX`）か 16 進（`0x01`〜`0xFE`）。`+` で連結すると修飾キーとの組み合わせ（例 `VK_CONTROL+VK_A`）。書式の詳細は README |

`data`：`{}`

エラー：`invalid_argument`（未知の VK 名など）・`internal`

### focus_window

可視のトップレベルウィンドウを 1 つ選び、フォアグラウンドにする。最小化されていれば元に戻す。

| 引数 | 型 | 内容 |
|---|---|---|
| `title` | string・任意 | ウィンドウタイトルの部分一致。大文字・小文字を区別しない |
| `pid` | integer・任意 | プロセス ID |
| `process` | string・任意 | 実行ファイル名（例 `notepad.exe`）。大文字・小文字を区別しない完全一致 |

いずれも任意だが、1 つ以上必須。指定した条件をすべて満たす（AND）ウィンドウを検索する。

`data`：

```json
{
  "title": "無題 - メモ帳",
  "pid": 1234,
  "process": "notepad.exe"
}
```

フォアグラウンドにしたウィンドウの完全なタイトル・プロセス ID・実行ファイル名。

エラー：
- `invalid_argument`：条件が 1 つもない・空文字列・型の不一致
- `not_found`：一致するウィンドウがない
- `failed_precondition`：複数のウィンドウが一致した（誤操作を防ぐためフォアグラウンドにしない。`message` に一致したタイトルの一覧）・フォアグラウンド化に失敗した
- `internal`

### screenshot

画面全体（マルチモニターなら仮想スクリーン全体）をキャプチャする。引数なし。

`data`：

```json
{
  "taken_at": "2026-12-17T12:00:05.100+09:00",
  "png": "iVBORw0KGgo..."
}
```

| フィールド | 型 | 内容 |
|---|---|---|
| `taken_at` | string | キャプチャ時刻（RFC 3339、ミリ秒まで） |
| `png` | string | PNG 画像の base64 エンコード。幅・高さは PNG のヘッダーから取得する |

Agent はファイルに保存しない（送信がすべて失敗した場合のみ保存する。上の「リトライ」を参照）。

エラー：`internal`

### exec_command

Windows のコマンドを 1 つ実行し、終了まで待つ（同期実行）。

| 引数 | 型 | 内容 |
|---|---|---|
| `command` | string・必須 | 実行するコマンドライン。空文字列・NUL 文字を含むものは拒否 |
| `shell` | string・任意 | `cmd`（デフォルト）か `powershell` |
| `timeout_sec` | integer・任意 | 1〜600。デフォルト 30 |
| `max_output_bytes` | integer・任意 | stdout・stderr それぞれの上限バイト数。0〜1073741824（0 は無制限）。デフォルト 65536 |

`data`：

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

エラー：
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

### start_job

時間のかかる処理を非同期に起動する。同時実行できる job は 3 つまで。

| 引数 | 型 | 内容 |
|---|---|---|
| `kind` | string・必須 | `exec_command` のみ |
| `args` | object・必須 | kind ごとの引数。`exec_command` なら exec_command と同じ。ただし `timeout_sec` は 0（タイムアウトなし）か 1〜3600（デフォルト 600）、`max_output_bytes` は 1〜1048576（0 は拒否） |

`data`：

```json
{
  "job_id": 1
}
```

`job_id` は 1 から始まる連番の整数。

エラー：
- `invalid_argument`：未知の kind・画面入力を使う kind・不正な `args`
- `failed_precondition`：すでに 3 つの job が実行中
- `internal`：プロセスを起動できない

### job_status

job の状態と、開始時からの出力を返す。

| 引数 | 型 | 内容 |
|---|---|---|
| `job_id` | integer・必須 | start_job が返した ID |

`data`：

```json
{
  "job_id": 1,
  "kind": "exec_command",
  "state": "exited",
  "exit_code": 0,
  "stdout": "",
  "stderr": "",
  "stdout_omitted_bytes": 0,
  "stderr_omitted_bytes": 0
}
```

| フィールド | 型 | 内容 |
|---|---|---|
| `state` | string | `running`・`exited`・`timed_out`・`stopped`。`running` 以外になるのは出力をすべて読み終えた後 |
| `exit_code` | integer / null | `exited` のときのみ整数。それ以外は `null` |
| 出力 | | exec_command と同じ。実行中はその時点までの出力 |

エラー：
- `invalid_argument`
- `not_found`：未知の ID（終了した job は新しい順に 16 個まで保持し、古いものは破棄する）

### stop_job

job をプロセスツリーごと強制終了する。

| 引数 | 型 | 内容 |
|---|---|---|
| `job_id` | integer・必須 | start_job が返した ID |

`data`：

```json
{
  "job_id": 1,
  "state": "stopped"
}
```

`state` はレスポンス時点の job の状態：
- `stopped`：終了させた
- `exited`・`timed_out`：すでに終了していた
- `running`：終了を指示したが、待機時間内に後処理が終わらなかった。job_status で確認する

エラー：
- `invalid_argument`
- `not_found`：未知の ID

## ログ（stderr）

リクエストの受信・拒否（送信元 IP・理由）・送信の失敗・結果の送信を、1 行ずつ `botler agent: rest: ...` の形式で出力する。
