# focus_window

[REST API 仕様](README.md) の tool の 1 つ。

可視のトップレベルウィンドウを 1 つ選び、フォアグラウンドにする。最小化されていれば元に戻す。

## 引数

| 引数 | 型 | 内容 |
|---|---|---|
| `title` | string・任意 | ウィンドウタイトルの部分一致。大文字・小文字を区別しない |
| `pid` | integer・任意 | プロセス ID |
| `process` | string・任意 | 実行ファイル名（例 `notepad.exe`）。大文字・小文字を区別しない完全一致 |

いずれも任意だが、1 つ以上必須。指定した条件をすべて満たす（AND）ウィンドウを検索する。

## 戻り値（data）

```json
{
  "title": "無題 - メモ帳",
  "pid": 1234,
  "process": "notepad.exe"
}
```

フォアグラウンドにしたウィンドウの完全なタイトル・プロセス ID・実行ファイル名。

## エラー

- `invalid_argument`：条件が 1 つもない・空文字列・空白だけの `title`・型の不一致・未知のキー
- `not_found`：一致するウィンドウがない
- `failed_precondition`：複数のウィンドウが一致した（誤操作を防ぐためフォアグラウンドにしない。`message` に一致したタイトルの一覧）・フォアグラウンド化に失敗した
- `internal`

## 動作の詳細

- 続けて送る click・press_key を、そのウィンドウに届けるために使う
- ダイアログと親ウィンドウが両方 `title` に一致するときは、`pid`・`process` で絞れる（`failed_precondition` の `message` に各ウィンドウの pid・実行ファイル名が出る）
- `pid` は `GetWindowThreadProcessId`、実行ファイル名は `CreateToolhelp32Snapshot`＋`Process32FirstW`/`Process32NextW` で取る
- 最小化の解除は `ShowWindowAsync` で行う（応答しないウィンドウで Agent が止まらないようにするため）
- 最小化されていれば元のサイズに戻す
- フォアグラウンド化を OS に拒否されたときは、ALT キーを押して離してから再試行する。それでもフォアグラウンドにならなければ `failed_precondition`

## やらないこと

問題が起きるまで、検証も修正もしないと決めたこと。

- フォアグラウンド化を拒否されたときの動作（ALT を押して再試行・`failed_precondition` を返す）は、実装しただけで一度も動作確認していない。ALT はその時点のフォアグラウンドウィンドウに届くので、そのウィンドウのメニューバーが選択状態になりうる（#11）
