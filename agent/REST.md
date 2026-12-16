# REST の取り決め

Agent は LAN の中の Server から HTTP で命令を受け、結果を Server の受け取り用 API に送り返す。Agent の受け口はこれだけ。画面の入力を使う tool は 1 つずつ動き（画面の入力の鍵）、それ以外は並列に動く。HTTP だけ（HTTPS は使えない）。LAN の中だけで使う。

## 設定（botler.json の "rest"）

```json
"rest": {
  "listen": "192.168.1.10:8750",
  "token": "長いランダムな文字列",
  "allow": ["192.168.1.5", "192.168.1.0/24"],
  "result_url": "http://192.168.1.5:9000/results"
}
```

| キー | 中身 |
|---|---|
| `listen` | 受けるアドレス。IP アドレスとポート（ホスト名は不可） |
| `token` | 16 文字以上、空白なし。受けるときも送るときも同じ |
| `allow` | 受け付ける相手の IP か CIDR の配列。空は不可 |
| `result_url` | 結果の送り先。`http://` だけ |

- "rest" の節がなければ受け口がないので、何が要るかを stderr に出して終わる（exit 1）。
- 節があって、どれかが欠けている・おかしいときは、何が悪いかを stderr に出して終わる。ポートは開かない。既定値で開くことはしない。
- stdin は使わない。閉じても終わらない。

## 受ける（Server → Agent）

すべてのリクエストで、先に相手の IP を allow と照らし、なければ `403`（トークンは見ない）。次に `Authorization: Bearer <token>` を定数時間で照らし、違う・なければ `401`。どちらも何も実行しない。

### POST /commands

```json
{"id": "20260101-120000.123-01", "tool": "click", "arguments": {"x": 100, "y": 200}}
```

- `id`：Server が付ける。1〜128 文字で、使える文字は `A-Z a-z 0-9 . _ - :`。Agent は中身を解釈せず、結果に同じものを付けて返す。
- `tool`：tool の名前（click・press_key・focus_window・run_steps・screenshot・exec_command・start_job・job_status・stop_job）。
- `arguments`：tool ごとの引数のオブジェクト。省略すると `{}`。形は [README.md](README.md) の「tool」に書いてある（例：click は `x`・`y`、press_key は `key`、focus_window は `title`、run_steps は `steps`、exec_command は `command`、start_job は `kind`・`args`、job_status・stop_job は `job_id`）。
- 本文は 1 MiB まで。

| 状態 | 意味 |
|---|---|
| 202 | 受け付けた。本文は `{"id": "...", "state": "accepted"}`。実行は裏で、結果は result_url に送る |
| 400 | JSON でない・id が使えない・知らない tool・本文が大きすぎる。実行しない |
| 401 / 403 | 上のとおり |
| 404 / 405 | 知らない URL・違う HTTP メソッド |
| 409 | 同じ id が実行中。実行しない（終わったあとの同じ id は受ける） |

引数が悪いなど tool が失敗したときも 202 で受け、結果の `is_error` を true にして返す。

## 返す（Agent → Server）

実行が終わったら `result_url` に POST する。`Authorization: Bearer <token>` を付ける。`Content-Type: multipart/form-data`。

1. 1 つ目のパート `result`（`application/json`）：

```json
{"id": "...", "tool": "click", "is_error": false, "text": "clicked (100, 200)", "shots": []}
```

`text` は tool の結果の文字。`is_error` は tool が失敗したか（引数がおかしい・実行できなかった）。`shots` は、このあとに付く画像の名前の配列（画像がなければ空）。

2. 続けて画像ごとに 1 パート `shot`（`image/png`）。`filename` が `shots` の名前（同じ順）。名前は `20260101-120000.123.png`（screenshot）や `run-20260101-120000/0001.png`（run_steps の連射。`/` を含む）。

画像がない結果も同じ形（`result` のパートだけ）。

本文は `Content-Length` を付けず、`Transfer-Encoding: chunked` で送る（連射の画像をメモリにまとめずに流すため）。受け口は chunked を読めること。読めない受け口では本文が空に見える。

### 画像

REST で受けた命令の画像（screenshot と、run_steps の `screenshot_interval_ms`）は、ファイルにせずメモリの PNG をそのまま送る。送れたら shots\ には何も書かれない。結果の `text` の中のパートも名前に置き換わる（screenshot の `name:` など）。

メモリで持っている画像は、連射の上限（`screenshot.memory_limit_mib`）に数える。上限に達しているあいだ、連射は撮るのを飛ばす（結果の `skipped_memory`）。送り終えるまで持つので、受け口が遅いと、その分だけ長く持つ。

start_job（kind が screenshot）と job_status は、shots\ にファイルを保存し、結果の `text` にパスを書く。REST の結果には画像は付かない。

### 送り直し

2xx が返らなければ（つながらない・タイムアウト・2xx 以外）、間をあけて送り直す。全部で 3 回（2 秒・10 秒あけて）。

全部だめだったとき：

- 結果は捨てる（取っておく動き・取りに来る API は今はない。今後足す）。
- 画像があれば、shots\ にファイルで書く（`<shots>\<名前>`）。
- stderr に id・理由・書いたファイルを 1 行で出す。

### 起動の知らせ（暫定）

受け口を開けたあと 1 回だけ、結果と同じ形で `result_url` に送る。これは tool ではなく Agent からの知らせで、Server は `tool` が `agent_started` かどうかで結果と見分ける。

```json
{
  "id": "agent-started-20261216-120000.000",
  "tool": "agent_started",
  "is_error": false,
  "text": "started",
  "shots": []
}
```

- `id` の日時は、起動したときのローカル時刻。
- 送り直しは結果と同じ。届かなくても Agent は動き続ける。
- 形は暫定。REST の見直しで、結果とあわせて整える。

## 記録（stderr）

受けたこと・断ったこと（IP・理由）・送れなかったこと・結果を送ったことを、1 行ずつ `botler agent: rest: ...` で出す。
