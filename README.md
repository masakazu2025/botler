# botler

Windows の上で、人の代わりにクリックと文字入力を流す道具（bot + butler）。

いま作っているもの：Agent（Go 1.10）が LAN の中の Server から REST で命令を受け、クリックと文字入力などを実行する。

## Agent の起動

`botler-agent.exe` を、`botler.json`（`rest` の設定つき）と同じフォルダーに置いて起動する。リモートの端末ではバックグラウンドで動かす。stdin は使わない（閉じても終了しない）。

## Server の起動

Python 3.12 と [uv](https://docs.astral.sh/uv/) が要る。依存は `server/pyproject.toml` に書き、`server/uv.lock` で固定する。`pip` は使わない。設定は [server/docs/config.md](server/docs/config.md)。

```
cd server
uv sync
uv run python -m botler_server botler-server.json
```

Flask の開発用サーバー（threaded）で起動する。設定が悪いときは、何が悪いかを stderr に出して終わる。
