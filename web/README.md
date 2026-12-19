# botler Web

STEP を並べて編集し、保存せずに Server へ流して、STEP ごとの結果を見る画面（`/`）。

## 入れ方

Node.js（LTS）。

```
cd web
npm ci
```

## 起動

先に Server を起動する（[README.md](../README.md) の「Server の起動」）。そのあと:

```
cd web
npm run dev
```

開発用サーバー（vite）が `/api` を Server にプロキシする。既定は `http://127.0.0.1:9000`（Server の例の設定の `listen` と同じ）。変えるときは環境変数 `BOTLER_SERVER` で渡す。

```
BOTLER_SERVER=http://127.0.0.1:9000 npm run dev
```

## 確かめ

リポジトリの根で `bash .github/scripts/web.sh`（ESLint・`tsc --noEmit`・vitest・ビルド）。
