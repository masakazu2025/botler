# botler

Windows の上で、人の代わりにクリックと文字入力を流す道具（bot + butler）。

いま作っているもの：Agent（Go 1.10）が LAN の中の Server から REST で命令を受け、クリックと文字入力などを実行する。

## Agent の起動

`botler-agent.exe` を、`botler.json`（`rest` の設定つき）と同じフォルダーに置いて起動する。リモートの端末ではバックグラウンドで動かす。stdin は使わない（閉じても終了しない）。
