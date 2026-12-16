# REST の取り決め

Agent は LAN の中の Server から HTTP で命令を受け、結果を Server の受け取り用 API に送り返す。Agent の受け口はこれだけ。画面の入力を使う tool は 1 つずつ動き（画面の入力の鍵）、それ以外は並列に動く。HTTP だけ（HTTPS は使えない）。LAN の中だけで使う。

この取り決めは #82 で決め直した形。Agent と Server のコードは、まだこの形になっていない（#82 の手順 3 で、この取り決めからテストを書いて合わせる）。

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

| キー | 中身 |
|---|---|
| `listen` | 受けるアドレス。IP アドレスとポート（ホスト名は不可） |
| `token` | 16 文字以上、空白なし。受けるときも送るときも同じ。Server は、このトークンでどの Agent かを見分ける |
| `allow` | 受け付ける相手の IP か CIDR の配列。空は不可 |
| `result_url` | 結果の送り先。`http://` だけ |

- "rest" の節がなければ受け口がないので、何が要るかを stderr に出して終わる（exit 1）。
- 節があって、どれかが欠けている・おかしいときは、何が悪いかを stderr に出して終わる。ポートは開かない。既定値で開くことはしない。
- stdin は使わない。閉じても終わらない。

## 受ける（Server → Agent）

すべてのリクエストで、先に相手の IP を allow と照らし、なければ `403`（トークンは見ない）。次に `Authorization: Bearer <token>` を定数時間で照らし、違う・なければ `401`。どちらも何も実行しない。

### POST /commands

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

- `id`：Server が付ける。1〜128 文字で、使える文字は `A-Z a-z 0-9 . _ - :`。Agent は中身を解釈せず、結果に同じものを付けて返す。
- `tool`：tool の名前。下の「tool」にあるもの。
- `arguments`：tool ごとの引数のオブジェクト。省略すると `{}`。
- 本文は 1 MiB まで。

受け付けたら `202` で、本文は次のとおり。実行は裏で、結果は result_url に送る。

```json
{
  "id": "20261217-01",
  "state": "accepted"
}
```

断るときは、次の状態と本文で返し、何も実行しない。

```json
{
  "error": {
    "code": "already_exists",
    "message": "id 20261217-01 は実行中"
  }
}
```

| 状態 | `code` | 場面 |
|---|---|---|
| 400 | `invalid_argument` | JSON でない・id が使えない・知らない tool・本文が大きすぎる |
| 401 | `unauthenticated` | トークンが違う・ない |
| 403 | `permission_denied` | allow にない IP |
| 404 | `not_found` | 知らない URL |
| 405 | `unimplemented` | POST 以外 |
| 409 | `already_exists` | 同じ id が実行中（終わったあとの同じ id は受ける） |

状態と `code` の対応は、gRPC の状態と HTTP の状態の対応表に沿う（405 は表にないので、意味の近い `unimplemented`）。`message` は人が読む文で、形は決めない。

引数が悪いなど tool が失敗したときは 202 で受け、結果の `ok` を false にして返す。

## 返す（Agent → Server）

`result_url` に POST する。`Authorization: Bearer <token>` と `Content-Type: application/json` を付ける。本文は JSON 1 つで、共通の封筒に包む。

### 封筒

```json
{
  "type": "result",
  "sent_at": "2026-12-17T12:00:05.123+09:00",
  "agent": {
    "version": "0.1.0"
  },
  "body": {
    "...": "type ごとの中身"
  }
}
```

| キー | 中身 |
|---|---|
| `type` | `result`（tool の結果）か `started`（起動の知らせ） |
| `sent_at` | 送った時刻。RFC 3339 で、ローカル時刻に時差を付ける。ミリ秒まで |
| `agent.version` | Agent の版。ビルドで埋める。埋めていなければ `dev` |
| `body` | `type` が `result` のときの結果。`started` のときは付けない |

### 結果（type: result）

成功：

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

失敗：

```json
{
  "id": "20261217-03",
  "tool": "focus_window",
  "ok": false,
  "error": {
    "code": "not_found",
    "message": "一致する見えているウィンドウはない（title: メモ帳）"
  }
}
```

| キー | 中身 |
|---|---|
| `id`・`tool` | 命令と同じもの |
| `ok` | 真偽値。true なら `data`、false なら `error` が付き、両方は付かない |
| `data` | tool ごとの値（下の「tool」）。`ok` が true のときだけ |
| `error.code` | 下の表のどれか。`tool` と組で読む |
| `error.message` | 人が読む文。形は決めない |
| `error.data` | 失敗しても途中までの値を返したいときだけ付く（exec_command の時間切れ） |

| `code` | 意味 |
|---|---|
| `invalid_argument` | 引数がおかしい（ない・型が違う・範囲の外・知らない値） |
| `not_found` | 相手が見つからない（ウィンドウ・job） |
| `failed_precondition` | 今の画面やシステムの状態では実行できない（ウィンドウが 2 つ以上に一致した・前面に出せなかった） |
| `deadline_exceeded` | 時間切れ |
| `internal` | Agent の中や OS の呼び出しが失敗した（SendInput・撮影・プロセスの起動など） |

### 起動の知らせ（type: started）

受け口を開けたあと 1 回だけ送る。`body` は付けない。

```json
{
  "type": "started",
  "sent_at": "2026-12-17T12:00:00.000+09:00",
  "agent": {
    "version": "0.1.0"
  }
}
```

届かなくても Agent は動き続ける。

### 送り直し

2xx が返らなければ（つながらない・タイムアウト・2xx 以外）、間をあけて送り直す。全部で 3 回（2 秒・10 秒あけて）。結果も起動の知らせも同じ。

全部だめだったとき：

- 結果は捨てる（取っておく動き・取りに来る API は今はない）。
- 画像があれば、`screenshot.dir`（既定は exe の隣の `shots\`）にファイルで書く。名前は撮った時刻（`20261217-120005.100.png`）。
- stderr に id・理由・書いたファイルを 1 行で出す。

## tool

画面の入力を使う（鍵を取る）のは click・press_key・focus_window。ほかは鍵を待たずに動く。どの tool も、引数がおかしければ何もせずに `invalid_argument` を返す。動きの細かいところは [README.md](README.md) の「tool」。

### click

画面の座標へ動かして左クリックする。

| 引数 | 型 | 中身 |
|---|---|---|
| `x`・`y` | 整数・必須 | 画面の座標（物理ピクセル） |

`data`：`{}`

失敗：`invalid_argument`・`internal`

### press_key

キーを押して離す。

| 引数 | 型 | 中身 |
|---|---|---|
| `key` | 文字列・必須 | `VK_XX`（仮想キー名）か `0x01`〜`0xFE`。`+` でつなぐと組み合わせ（例 `VK_CONTROL+VK_A`）。書き方は README |

`data`：`{}`

失敗：`invalid_argument`（知らない VK 名など）・`internal`

### focus_window

見えているトップレベルのウィンドウを 1 つ選んで前面に出す。最小化されていれば元に戻す。

| 引数 | 型 | 中身 |
|---|---|---|
| `title` | 文字列 | タイトルの一部。大文字・小文字は区別しない |
| `pid` | 整数 | プロセス ID |
| `process` | 文字列 | exe のファイル名（例 `notepad.exe`）。大文字・小文字は区別しない完全一致 |

どれも省略できるが、1 つ以上は要る。指定したものすべてに当てはまるウィンドウを探す。

`data`：

```json
{
  "title": "無題 - メモ帳",
  "pid": 1234,
  "process": "notepad.exe"
}
```

前面に出したウィンドウのタイトルの全体・プロセス ID・exe のファイル名。

失敗：
- `invalid_argument`：どれもない・空・型が違う
- `not_found`：一致するウィンドウがない
- `failed_precondition`：2 つ以上に一致した（取り違えを防ぐため前面に出さない。`message` に一致したタイトルの一覧）・前面に出せなかった
- `internal`

### screenshot

画面全体（モニターが複数なら仮想スクリーン全体）を 1 枚撮る。引数なし。

`data`：

```json
{
  "taken_at": "2026-12-17T12:00:05.100+09:00",
  "png": "iVBORw0KGgo..."
}
```

- `taken_at`：撮った時刻（RFC 3339、ミリ秒まで）
- `png`：PNG を base64 にしたもの。幅と高さは PNG から読む

Agent はファイルに書かない（送れなかったときだけ書く。上の「送り直し」）。

失敗：`internal`

### exec_command

Windows のコマンドを 1 つ実行し、終わるまで待つ。

| 引数 | 型 | 中身 |
|---|---|---|
| `command` | 文字列・必須 | 実行するコマンド。空・NUL 文字は断る |
| `shell` | 文字列 | `cmd`（既定）か `powershell` |
| `timeout_sec` | 整数 | 1〜600。既定 30 |
| `max_output_bytes` | 整数 | stdout・stderr それぞれの上限。0〜1073741824（0 は上限なし）。既定 65536 |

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

- 終了コードが 0 でなくても、実行できたなら `ok: true`
- 出力は UTF-8 に直す（正しい UTF-8 ならそのまま、そうでなければ OEM コードページとして直す）
- `*_omitted_bytes`：上限を超えたとき、先頭の半分と末尾の半分を残して省いたバイト数。省いていなければ 0

失敗：
- `invalid_argument`
- `deadline_exceeded`：時間切れ。子の木ごと止める。`error.data` にそれまでの出力（上の `data` から `exit_code` を除いたもの）

```json
{
  "code": "deadline_exceeded",
  "message": "30 秒で時間切れ。プロセスを止めた",
  "data": {
    "stdout": "途中までの出力...",
    "stderr": "",
    "stdout_omitted_bytes": 0,
    "stderr_omitted_bytes": 0
  }
}
```

- `internal`：起動できない（powershell.exe が見つからないなど）

### start_job

時間のかかる処理を、待たずに起動する。同時に動かせる job は 3 つまで。

| 引数 | 型 | 中身 |
|---|---|---|
| `kind` | 文字列・必須 | `exec_command` だけ |
| `args` | オブジェクト・必須 | kind の引数。`exec_command` なら exec_command と同じ。ただし `timeout_sec` は 0（時間切れなし）か 1〜3600（既定 600）、`max_output_bytes` は 1〜1048576（0 は断る） |

`data`：

```json
{
  "job_id": 1
}
```

`job_id` は 1 から増える整数。

失敗：
- `invalid_argument`：知らない kind・画面の入力を使う kind・おかしい `args`
- `failed_precondition`：すでに 3 つ動いている
- `internal`：起動できない

### job_status

job の状態と、始めからの出力を返す。

| 引数 | 型 | 中身 |
|---|---|---|
| `job_id` | 整数・必須 | start_job が返した番号 |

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

- `state`：`running`・`exited`・`timed_out`・`stopped`。`running` でなくなるのは出力を読み終えたあと
- `exit_code`：`exited` のときだけ数。ほかは null
- 出力は exec_command と同じ。動いているあいだは、そこまでの分

失敗：
- `invalid_argument`
- `not_found`：知らない番号（終わった job は新しいほうから 16 個まで覚え、古いものは消す）

### stop_job

job を子の木ごと止める。

| 引数 | 型 | 中身 |
|---|---|---|
| `job_id` | 整数・必須 | start_job が返した番号 |

`data`：

```json
{
  "job_id": 1,
  "state": "stopped"
}
```

`state` は返すときの job の状態：
- `stopped`：止めた
- `exited`・`timed_out`：もう終わっていた
- `running`：止める指示は出したが、待つ時間のうちに後始末が終わらなかった。job_status で見る

失敗：
- `invalid_argument`
- `not_found`：知らない番号

## 記録（stderr）

受けたこと・断ったこと（IP・理由）・送れなかったこと・結果を送ったことを、1 行ずつ `botler agent: rest: ...` で出す。
