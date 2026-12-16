# screenshot

[REST API 仕様](README.md) の tool の 1 つ。

画面全体（マルチモニターなら仮想スクリーン全体）をキャプチャする。

## 引数

なし。

## 戻り値（data）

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

Agent はファイルに保存しない（送信がすべて失敗した場合のみ保存する。[README.md](README.md) の「リトライ」を参照）。

## エラー

- `internal`
