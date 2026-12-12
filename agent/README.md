# Agent

MCP（stdio、JSON-RPC 2.0、1 行 1 メッセージ）で `click`・`press_key`・`focus_window`・`run_steps`・`exec_command` を受ける。入力は `SendInput` で送り、コマンドは子プロセスで実行する。Go 1.10・標準ライブラリだけ。

## tool

- `click`：`x`, `y`（画面の座標・物理ピクセル）へ動かして左クリック
- `press_key`：`key` を 1 回に 1 キー押して離す。書き方は 2 つだけ
  - `VK_XX`：Windows の仮想キー名（winuser.h の `VK_` 定数のうちキーボードのもの。例 `VK_F11`、`VK_RETURN`）。公式にはない `VK_A`〜`VK_Z`・`VK_0`〜`VK_9` も受ける
  - 16 進：`0x01`〜`0xFE`（例 `0x7A`）
  - 大文字・小文字は区別しない。`Tab`、`Ctrl`、`A`、10 進の `65` などは断る
  - `+` でつなぐと組み合わせになる。最後が押して離すキー、それより前は押しっぱなしにするキー（押す順に押し、逆順に離す）。例 `VK_CONTROL+VK_A`、`0x11+0x41`、`VK_SHIFT+0x41`
  - 文字を打つのではなくキーを押すので、`VK_T` は小文字の t になる。大文字は `VK_SHIFT+VK_T`
- `focus_window`：`title`（ウィンドウのタイトルの一部。大文字・小文字は区別しない）を含む、見えているトップレベルのウィンドウを前面に出す。続けて送る `click`・`press_key` をそのウィンドウに届けるのに使う
  - 最小化されていれば元に戻す
  - 一致が 0 件なら「見つからない」、2 件以上なら取り違えを防ぐため前面に出さず、一致したタイトルの一覧を返す（どちらも isError）
  - 前面化を断られたときは ALT を押して離してから出し直す。それでも前面に来なければ「前面に出せなかった」を返す
  - 成功すると、前面に出したウィンドウのタイトルを返す
- `run_steps`：`steps`（手順の配列、1〜100 個）を前から順に実行する。手順はキーを 1 つだけ持つオブジェクトで、`{"click": {"x": 100, "y": 200}}`・`{"press_key": "VK_CONTROL+VK_A"}`・`{"focus_window": "メモ帳"}`・`{"wait_ms": 200}`（0〜10000）のどれか
  - 手順の間に勝手な待ちは入れない。待つのは `wait_ms` を書いたときだけ
  - 実行の前に全体の形を確かめ、おかしければ一つも実行せずに、何番目の何がおかしいかを返す（isError）
  - 途中で失敗したらそこで止め、何番目の手順（中身つき）がなぜ失敗したかと、済んだ手順の数を返す（isError）。focus_window の 0 件・2 件以上の一致も失敗として止める
  - 成功は手順をすべて送ったことだけを表す。キーが効いたかどうかは表さない
- `exec_command`：Windows のコマンドを 1 つ実行し、stdout・stderr・exit_code（errorlevel）を分けて返す。画面操作なしで reg・ipconfig・ping・dir・schtasks・start・PowerShell などを使うため。`run_steps` の手順には入れない
  - 引数：`command`（必須、空は断る）、`shell`（`"cmd"` が初期値、`"powershell"`、それ以外は断る）、`timeout_sec`（整数 1〜600、初期値 30）、`max_output_bytes`（整数、stdout・stderr それぞれの上限。初期値 65536、`0` は上限なし、負の数などは断る）
  - cmd は `cmd.exe /s /c "<command>"`、powershell は `powershell.exe -NoProfile -NonInteractive -OutputFormat Text -EncodedCommand ...`（UTF-8 出力にする前置きは `command` と別の行に置く。Get-Item などの cmdlet のエラーの表示には前置きの行が混ざらない。`Write-Error` の表示には混ざる。`& { }` で包めば避けられるが、終了コードが 0 になってしまうので包まない）。`-OutputFormat Text` をつけても stderr は CLIXML（`#< CLIXML` と XML）のまま返ることがある。XML を読み解く処理は持たない。`CmdLine` で命令行を直接渡すので、`|`・`&`・`>`・`"` は崩れない。コンソールは出さない
  - stdin は NUL。Agent 自身の stdin・stdout は子が引き継がないようにする。何も入力できない
  - 返すのは `exit_code`・`stdout`・`stderr` の見出しつきの文。終了コードが 0 以外でも実行できたなら isError にしない。isError は引数がおかしい・起動できない・時間切れ
  - 出力は UTF-8 に直す。すでに正しい UTF-8 ならそのまま、そうでなければ OEM コードページ（`GetOEMCP`、日本語 Windows では CP932）として直す
  - stdout・stderr は `max_output_bytes` を超えたら、先頭の半分と末尾の半分を返し、間に省いたバイト数の印を入れる。切ったことは `stdout_truncated: true`・`stderr_truncated: true` で返す。末尾を見れば何を待っていたか（「(Yes/No)」など）が分かる。切ったあともパイプは読み続けて子を止めない。UTF-8 の判定・OEM からの変換は先頭と末尾それぞれで行い、UTF-8 の出力は境目の欠けた文字を落とす。CP932 の出力は境目の欠けた 2 バイト文字を見分けないので、境目に化けた文字が 1〜2 文字出ることがある
  - 確認を出すコマンド（`/f` なしの `reg delete` など）は、stdin に何もつながないので聞き直しを続けることがあり、時間切れまで戻らない。`/f` など確認を飛ばすオプションを付けるのは、指示を出す側で対処する
  - 時間切れは子の木ごと Job Object で止め、それまでの出力と `timed_out: true` を返す（isError）。本体が終わって（時間切れなら止めて）から約 1 秒で、stdout・stderr のどちらの待ちも打ち切って戻る
  - `start` などで起動され、cmd より長生きするプロセスがパイプを握っていても、本体が終わってから約 1 秒で戻る。その約 1 秒のあいだに出た出力は結果に混ざることがあり、そのあとに出た出力は受け取らない（読む端を閉じる）
  - コンソールのプログラムを `start /b` で動かすときは、出力を `> nul 2>&1` やファイルに向ける（Agent が読む端を閉じたあとに書き込むと失敗するため）
  - GUI アプリは `start` を付けて起動する（付けないと終わるまで待つ）

キーの呼び名と VK の対応表は呼ぶ側が持つ。Agent は VK だけを知っている。

## ビルド

Go 1.10 で、Windows 向けに作る（リポジトリの根で）。

```
cd agent
set GOOS=windows
set GOARCH=386
go build -o botler-agent.exe .
```

確かめは `GO110=<Go 1.10 の go のパス> bash .github/scripts/go110.sh`。

## Claude Code への登録

```
claude mcp add botler -- C:\path\to\botler-agent.exe
```
