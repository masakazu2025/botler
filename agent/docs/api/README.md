# Agent の API リファレンス

Agent は LAN 内の Server から HTTP でコマンドを受け取り、実行結果を Server の結果の送信先 URL（`result_url`）へ POST で返す。Agent の外部インターフェースはこの REST API だけ。画面入力を使う tool は排他ロック（mutex）で 1 つずつ直列に実行し、それ以外は並行に実行する。HTTP のみ（HTTPS 非対応）。LAN 内での利用が前提。

接続先・トークンなどの設定は [設定リファレンス](../config.md)を参照。

## 認証

すべてのリクエストで、まず送信元 IP を `allow` と照合し、一致しなければ `403`（トークンは検証しない）。次に `Authorization: Bearer <token>` を定数時間比較で検証し、不一致・ヘッダーなしなら `401`。どちらの場合も何も実行しない。

## 共通の形式

### リクエスト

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
| `id` | string・必須 | Server が採番するコマンド ID。1〜128 文字（`rest.max_id_len` で変えられる）、使用可能な文字は `A-Z a-z 0-9 . _ - :`。Agent は解釈せず、結果にそのまま入れて返す |
| `tool` | string・必須 | tool 名。下の「一覧」の各ファイルを参照 |
| `arguments` | object・任意 | tool ごとの引数。省略時は `{}` |

リクエストボディの上限は 1 MiB（`rest.max_body_bytes` で変えられる）。

受け付けたら `202 Accepted` を返す。tool は非同期に実行し、結果は `result_url` に送る。

```json
{
  "id": "20261217-01",
  "state": "accepted"
}
```

### レスポンス

`result_url` に POST する。ヘッダーは `Authorization: Bearer <token>` と `Content-Type: application/json`。ボディは 1 つの JSON で、共通のエンベロープで包む。

#### エンベロープ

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

#### 実行結果（type: result）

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
| `data` | object | tool ごとの戻り値（下の「一覧」の各ファイルを参照）。`ok: true` のときのみ |
| `error.code` | string | 下表のエラーコード。`tool` と組み合わせて解釈する |
| `error.message` | string | 人間向けの説明。書式は規定しない |
| `error.data` | object | 失敗時にも部分的な結果を返す場合のみ（exec_command のタイムアウト） |

#### 起動通知（type: started）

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

### エラー

拒否する場合は、以下のステータスコードとエラーレスポンスを返し、何も実行しない。

```json
{
  "error": {
    "code": "already_exists",
    "message": "id 20261217-01 は実行中"
  }
}
```

| ステータスコード | エラーコード | 条件 |
|---|---|---|
| 400 | `invalid_argument` | JSON として不正・id が不正・未知の tool・ボディが上限超過 |
| 401 | `unauthenticated` | トークンが不一致・Authorization ヘッダーなし |
| 403 | `permission_denied` | 送信元 IP が `allow` にない |
| 404 | `not_found` | 未知のパス |
| 405 | `unimplemented` | POST 以外のメソッド |
| 409 | `already_exists` | 同じ id のコマンドが実行中（実行が終わった id の再送は受け付ける） |

ステータスコードと `code` の対応は、gRPC のステータスコードと HTTP ステータスの対応表に従う（405 は対応表にないため、意味の近い `unimplemented` とする）。`message` は人間向けの説明で、書式は規定しない。

tool の実行時エラー（引数の不正を含む）は `202` で受け付け、結果の `ok` を `false` にして返す。

| エラーコード | 意味 |
|---|---|
| `invalid_argument` | 引数が不正（欠落・型の不一致・範囲外・未知の値） |
| `not_found` | 対象が見つからない（ウィンドウ・job） |
| `failed_precondition` | 現在の画面・システムの状態では実行できない（ウィンドウが複数一致・フォアグラウンド化の失敗・job 数の上限） |
| `deadline_exceeded` | タイムアウト |
| `internal` | 上記以外の失敗（Agent 内部のエラー・OS API の呼び出しの失敗） |

## 共通の動作

### リトライ

2xx 以外（接続失敗・タイムアウト・2xx 以外のステータス）の場合はリトライする。最大 3 回（間隔は 2 秒・10 秒。`rest.send_attempts`・`rest.send_retry_wait_sec` で変えられる）。実行結果・起動通知の両方に適用する。

すべて失敗した場合：

- 実行結果は破棄する（保持して再取得させる仕組みは今はない）。
- 画像があれば `screenshot.dir`（デフォルトは exe と同じフォルダーの `shots\`）にファイルとして保存する。ファイル名はキャプチャ時刻（`20261217-120005.100.png`）。
- stderr に id・失敗理由・保存したファイルを 1 行で出力する。

### 並行実行

- `POST /commands` で受けたコマンドは、1 つずつ goroutine で並行に処理する。結果はコマンドの `id` で対応づけるので、返る順は送った順とは限らない
- 画面入力を使う tool（click・press_key・focus_window）は、Agent 内の 1 つの排他ロック（mutex）を取ってから実行する。画面入力は同時に 1 つしか動かない
- どの tool が画面入力を使うかは [`agent/src/orch/orch.go`](../../src/orch/orch.go) の `screenInputTools` で決める

### 呼び出し順序

job を扱う 3 つの tool は、次の順に呼ぶ。ほかの tool に呼び出し順序はない。

1. [start_job](start_job.md) で job を起動し、`job_id` を受け取る
2. [job_status](job_status.md) に `job_id` を渡し、`state` が `running` 以外になるまで繰り返し呼ぶ
3. 終わるのを待たずに止めるときは、[stop_job](stop_job.md) に `job_id` を渡す

### ログ（stderr）

リクエストの受信・拒否（送信元 IP・理由）・送信の失敗・結果の送信を、1 行ずつ `botler agent: rest: ...` の形式で出力する。

## 一覧

「画面入力」が「使う」の tool は排他ロックを取って直列に実行し、それ以外はロックを待たずに実行する。どの tool も、引数が不正なら何も実行せずに `invalid_argument` を返す。引数・戻り値・エラー・動作の詳細は各ファイルを参照。

| tool | 内容 | 画面入力 |
|---|---|---|
| [click](click.md) | 指定座標にカーソルを移動して左クリックする。 | 使う |
| [press_key](press_key.md) | キーを押して離す（キーダウン→キーアップ）。 | 使う |
| [focus_window](focus_window.md) | 可視のトップレベルウィンドウを 1 つ選び、フォアグラウンドにする。最小化されていれば元に戻す。 | 使う |
| [screenshot](screenshot.md) | 画面全体（マルチモニターなら仮想スクリーン全体）をキャプチャする。引数なし。 | — |
| [exec_command](exec_command.md) | Windows のコマンドを 1 つ実行し、終了まで待つ（同期実行）。 | — |
| [start_job](start_job.md) | 時間のかかる処理を非同期に起動する。同時実行できる job は 3 つまで（設定で変更可）。 | — |
| [job_status](job_status.md) | job の状態と、開始時からの出力を返す。 | — |
| [stop_job](stop_job.md) | job をプロセスツリーごと強制終了する。 | — |
