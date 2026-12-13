# Agent

LAN の中の Server から HTTP の REST で `click`・`press_key`・`focus_window`・`run_steps`・`screenshot`・`exec_command`・`start_job`・`job_status`・`stop_job` の命令を受け、結果を Server に送り返す（取り決めは [REST.md](REST.md)）。入力は `SendInput` で送り、コマンドは子プロセスで実行する。Go 1.10・標準ライブラリだけ。

制約とやらないことは [LIMITS.md](LIMITS.md)。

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
  - 省略可の `screenshot_interval_ms`（10〜60000）：指定すると、手順を流しているあいだ裏で同じ撮り方で撮り続け（最初の 1 枚は手順を始める前）、終わったら（途中で失敗しても）止める。撮るのは鍵を取らないので手順を待たせない。結果の末尾に `screenshots_dir`・`screenshots_count`（保存した枚数）・`shots_taken` などの 4 つの数と、`capture`（`dxgi`・`gdi`・両方なら `mixed (dxgi N, gdi M)`）・`grab_avg_ms`・`grab_max_ms`（取り込み 1 回の平均と最大。job_status と同じ）・各 1 枚のパス（連番・時刻・パス）を足す。保存先は `shots\run-yyyymmdd-hhmmss\`。600 枚を超えたら撮るのだけ止め、手順は続ける。範囲外や数値でない値（文字列・真偽値・オブジェクト・null）は、手順を一つも実行せずに断る（start_job の interval_ms・duration_sec・timeout_sec も数値でなければ断る）
- `screenshot`：画面全体（モニターが複数なら全部をつないだ仮想スクリーン全体。`SM_XVIRTUALSCREEN` など）を 1 枚撮り、PNG は結果に付けて Server に送り（送れなかったときは exe と同じフォルダーの `shots\yyyymmdd-hhmmss.mmm.png`。保存先は設定 `screenshot.dir`）、名前・幅・高さ・撮った時刻・`capture`（撮った方式。`dxgi` か `gdi`）・`grab_ms`（取り込み＝PNG 化の前までにかかった ms）を返す。引数なし
  - 撮り方：Windows 8 以降は DXGI Desktop Duplication（`d3d11.dll`・`dxgi.dll` を遅延ロードし、COM は cgo なしで vtable を直接呼ぶ。出力ごとの画像を仮想スクリーンの座標に並べて 1 枚にする）。使えないときは GDI（BitBlt）に戻る：XP などで DLL・関数がない、回転したモニターがある、作れない・撮れない（失敗後は 1 秒あけて再び試す間、GDI で撮る）、`ACCESS_LOST`（解像度の変更・UAC・ロック画面など）のときは作り直し、作り直せなければその回は GDI。作った直後（作り直した直後も）の、まだデスクトップの画像が入っていない面（`LastPresentTime` が 0）は使わず、短い待ちで最大 5 回受け取り直す。それでも来なければ、その回だけ GDI で撮る（作りは壊さず、次の回でまた受け取る）。画面が動かず新しい画像がないときは、前の画像をもう一度使う（連射の刻みを潰さない）
  - 設定 `screenshot.method` が `"gdi"` のときは DXGI を試さず、いつも GDI で撮る（比べるため。初期値は `"auto"`）。環境変数 `BOTLER_SHOT` は使わない
  - `GetDC(0)`・`BitBlt(SRCCOPY)`・`GetDIBits`（32bpp）で撮る（XP にもある API）。起動時に DPI 対応にしてあるので、物理ピクセルで撮る。PNG は `png.Encoder` の `BestSpeed`
  - 画面の入力を使わないので鍵を取らない。`run_steps` の再生中でも待たずに撮れる
  - 連射は 2 通り：`start_job` の `kind: "screenshot"`、`run_steps` の `screenshot_interval_ms`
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
  - GUI アプリは `start` を付けて起動する（付けないと終わるまで待つ）。Agent が終わっても残る。見張って止めたいなら `start_job` を使う

- `start_job`：時間のかかる処理を、待たずに起動して `job_id`（1 から増える整数）を返す。並列で動かせる入口はこれ 1 つ。引数は `kind`（必須）と `args`（オブジェクト）
  - `kind` は `"exec_command"` と `"screenshot"`。許可する kind の一覧は `jobs.go` の `jobKinds` の 1 か所。`click`・`run_steps` など画面の入力を使うもの、知らない kind、おかしい `args` は、何も起動せずに断る（isError、理由つき）
  - `exec_command` の `args` は exec_command と同じ `command`・`shell`・`max_output_bytes`・`timeout_sec`。ただし `timeout_sec` は 1〜3600（初期値 600）で、`0` を明示すると時間切れなし（`stop_job` で止めるか自分で終わるまで動く）。`max_output_bytes` は 1〜1048576（初期値 65536）で、`0`（上限なし）は断る（メモリを守るため）
  - 起動の仕方は exec_command と同じ（Job Object・stdin は NUL・コンソールなし・UTF-8 に直す）。子は goroutine で見張る
  - `kind: "screenshot"`：決まった間隔で画面を撮り続ける。`args` は `interval_ms`（必須、10〜60000）・`duration_sec`（省略可、1〜3600）・`timeout_sec`（exec_command の job と同じ。`duration_sec` があれば初期値は `duration_sec` + 10 秒以上）
    - `duration_sec` あり：その時間だけ撮って終わる。省略：`stop_job` か `timeout_sec` まで撮り、600 枚で終わる
    - 1 job は 600 枚まで。`duration_sec` と `interval_ms` から見込んだ枚数（`duration_sec * 1000 / interval_ms + 1`）が 600 を超える指定は、何も起動せずに断る。範囲外の値も断る。不明な引数は無視する（exec_command と同じ）
    - 撮る刻みは開始からの決まった間隔（開始 + n × 間隔）。1 枚にかかる時間で間隔がずれていかない。撮るのが間に合わなかった刻みは飛ばす
    - 撮る goroutine は刻みごとに BitBlt と GetDIBits で生のビットマップ（BGRA）を取ってキューに積むだけにする。PNG（BestSpeed）化と書き込みは、別の goroutine が並列に進める（数は `NumCPU()-1`、最小 1・最大 4）。ファイル名の連番と時刻は撮った時点のもの（保存の順は前後してよい）
    - キューに積んでいる生のデータの合計は、job ごとではなく、全部の連射（`start_job` の screenshot と `run_steps` の `screenshot_interval_ms`）を合わせて 256 MiB まで（exe は 32 ビットなので。プロセスで 1 つのカウンター）。上限に達しているあいだの刻みは、どの連射も撮らずに飛ばし、数える。連射が終わって（保存し終えて）ほかに動いている連射がなくなったら、`debug.FreeOSMemory` で OS にメモリを返す。上限が数えるのはキューに積んだ生のデータだけで、PNG 化の途中のバッファなどは入らない。保存が追いつかない場面では、プロセスのメモリ（作業セット）は上限の約 2.5 倍、650 MiB ほどまで増えうる（#19 の Measure で 620 MiB）
    - 速く撮れる間隔と続く長さ：DXGI では取り込みが 1 枚 4〜9ms なので 10ms 間隔でも撮れるが、PNG 化と保存が追いつかない。1920x1080 では最初の約 30〜36 枚（約 0.3 秒）で上限に届き、そのあとは刻みを飛ばす（#21 の Measure で 2 秒に 62〜66 枚）。20ms でも飛ばし、50ms 以上なら飛ばさなかった。長く続けて撮るなら 50ms 以上にする。GDI では取り込みが 1 枚約 35〜55ms なので、間隔は約 50ms より縮まない
    - 数の行の意味：`shots_taken` は撮った枚数、`shots_saved` は保存できた枚数、`skipped_memory` はメモリの上限で飛ばした刻みの数、`skipped_late` は撮るのが刻みに間に合わず飛ばした刻みの数。続けて `capture`（使った方式：`dxgi`・`gdi`・両方なら `mixed (dxgi N, gdi M)`）・`grab_avg_ms`・`grab_max_ms`（取り込み 1 回＝PNG 化の前までの平均と最大の ms。DXGI では最初の 1 回だけ初期化で長い）
    - 止めたとき（`duration_sec`・`stop_job`・`timeout_sec`・600 枚）は、撮るのを止め、キューに残った分を全部保存してから job を終える（`state` が終わりになるのは保存し終えてから）
    - 保存先は `shots\job<番号>-yyyymmdd-hhmmss\0001.png`、`0002.png` …
    - `job_status` は `state`・`exit_code`（正常に終われば 0。撮れなかった・保存できなかったら 1 で、`error:` に理由）・`dir` と、`shots_taken`（撮った枚数）・`shots_saved`（保存した枚数）・`skipped_memory`（メモリの上限で飛ばした数）・`skipped_late`（撮るのが間に合わず飛ばした数）・`capture`・`grab_avg_ms`・`grab_max_ms`（取り込みの方式と時間）を running のあいだも返し、保存できた 1 枚ごとに 1 行（連番順。連番・撮った時刻（ミリ秒）・絶対パス）を返す
    - 同時 3 つの上限に数える
  - 同時に動いている job は 3 つまで。4 つ目は起動せずに断る（上限の数つき、isError）
  - `start` は付けない。待たずに戻るのは start_job そのものなので、`notepad` のように直接書けばよい。そのアプリが job の本体になり、閉じるまで上限の 1 つを使う。`timeout_sec` を省くと 600 秒で止まるので、開いたままにするなら `0` を明示する。Agent が終わると一緒に止まる。`start` を付けると本体の cmd がすぐ終わり、job の後始末でアプリも止まる
  - 使い分け：Agent が終わっても開いたままにしたいアプリは、`exec_command` に `start` を付けて起動する。見張って、あとで止めたいものは、`start_job` に `start` を付けずに起動する
- `job_status`：`job_id` の `state`（`running`・`exited`・`timed_out`・`stopped`）、`exit_code`（`exited` のときだけ）、`stdout`・`stderr` を返す。出力は毎回、始めからの全部（動いているあいだはそこまで）。上限を超えたら exec_command と同じく先頭の半分と末尾の半分に間の印をつけ、`stdout_truncated: true`・`stderr_truncated: true` を付ける。`state` が `running` でなくなるのは出力を読み終えたあと。知らない番号は isError。終わった job は新しいほうから 16 個まで覚え、古いものは消す（消した番号は知らない番号）
- `stop_job`：`job_id` の job を Job Object で子の木ごと止め、`state` を `stopped` にする。すでに終わっていればその旨を返す（isError にしない）。知らない番号は isError

## 並列と画面の入力の鍵

- `tools/call` は goroutine で並列に処理する（`initialize` など、ほかのメッセージは今までどおり順に処理する）。返事の書き出しは 1 か所で直列にして、1 行が混ざらないようにする。返事の順は、呼んだ順とは限らない（`id` で対応づける）。入力が閉じたら、処理中の `tools/call` の返事を書き終えてから終わる
- tool ごとに「画面の入力を使うか」を `tools.go` の `screenInputTools` で決める。使うのは `click`・`press_key`・`focus_window`・`run_steps`。使わないのは `screenshot`・`exec_command`・`start_job`・`job_status`・`stop_job`
- 画面の入力を使う tool は、Agent の中の 1 つの鍵（mutex）を取ってから動く。`run_steps` は全手順のあいだ鍵を持つ。だから画面の入力は同時に 1 つしか動かない。鍵を使わない tool は、画面の入力を待たずに動く
- Agent が終わると、`start_job` で起動したものは子の木ごと止まる。start_job 用の Job Object には `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` を付けていて（`SetInformationJobObject`、`JOBOBJECT_EXTENDED_LIMIT_INFORMATION`）、Agent のプロセスが終わるとハンドルが閉じるため。job が自分で終わったときも、読み終えたあとにハンドルを閉じるので、残っていた子（`start` で起動したものなど）は止まる。`exec_command` の Job Object には付けない（`start` で起動した GUI アプリが、コマンドが終わったあとも残れるように）
- 同時に動かせる 3 つの数え方：job の本体のプロセスが終わったら（時間切れ・`stop_job` で止めた場合も）、すぐ数から外す。出力の読み残しは、そのあと裏で読み終える（孫が出力の端を握っていても約 1 秒で打ち切る）。`job_status` の `state` は、出力を読み終えてから `exited`・`timed_out`・`stopped` に変える。`state` が終わりなら出力は出そろっている

キーの呼び名と VK の対応表は呼ぶ側が持つ。Agent は VK だけを知っている。

## 設定（botler.json）

上限・初期値・保存先・撮り方は、exe と同じフォルダーの `botler.json` で変えられる。書き換えて Agent を起動し直せば効く（ビルドし直さない）。

- 項目はすべて省略できる。省略した項目は、ここに書いた初期値のまま。ファイルがなければ全部初期値で、今までと同じ動き
- 全部の初期値を書いたサンプルが [botler.example.json](botler.example.json)。コピーして `botler.json` にし、変えたいところだけ残すとよい（ほかは消してよい）
- 悪い設定（壊れた JSON・知らないキー・型違い・意味のない値）のときは、起動せずに stderr に「どのキーがなぜ悪いか」を出して終了コード 1 で終わる。値が範囲の外とは、0 以下、初期値が上限より大きい、`method` が `auto`・`gdi` 以外、など
- tool の説明文（`tools/list`）に出る数（「3 個まで」「1〜3600」「600 枚」「256 MiB」など）は、設定の値から作る。説明と動きは食い違わない
- 起動時に 1 回だけ読む。動いている Agent には効かない

| キー | 初期値 | 意味 |
| --- | --- | --- |
| `exec_command.default_timeout_sec` | 30 | exec_command の `timeout_sec` を省いたときの秒数（1〜上限） |
| `exec_command.max_timeout_sec` | 600 | `timeout_sec` の上限（1 以上） |
| `exec_command.default_max_output_bytes` | 65536 | `max_output_bytes` を省いたときの値（0〜上限。0 は上限なし） |
| `exec_command.max_max_output_bytes` | 1073741824 | `max_output_bytes` の上限（1 以上） |
| `jobs.max_running` | 3 | 同時に動かせる job の数（1 以上） |
| `jobs.max_finished` | 16 | 終わった job を覚えておく数（1 以上） |
| `jobs.default_timeout_sec` | 600 | start_job の `timeout_sec` を省いたときの秒数（1〜上限）。連射の job も同じ |
| `jobs.max_timeout_sec` | 3600 | start_job の `timeout_sec` の上限（1 以上） |
| `jobs.default_max_output_bytes` | 65536 | start_job の `max_output_bytes` を省いたときの値（1〜上限） |
| `jobs.max_max_output_bytes` | 1048576 | start_job の `max_output_bytes` の上限（1 以上） |
| `screenshot.dir` | `"shots"` | 画像の保存先。相対なら exe のフォルダーから、絶対（`D:\\pics` など。JSON では `\` を 2 つ書く）ならそのまま |
| `screenshot.method` | `"auto"` | 撮り方。`"auto"`（DXGI を試し、だめなら GDI）か `"gdi"`（いつも GDI）。以前の `BOTLER_SHOT=gdi` と同じ |
| `screenshot.min_interval_ms` | 10 | 連射の間隔の下限（1 以上） |
| `screenshot.max_interval_ms` | 60000 | 連射の間隔の上限（下限以上） |
| `screenshot.max_duration_sec` | 3600 | start_job の screenshot の `duration_sec` の上限（1 以上） |
| `screenshot.max_count` | 600 | 1 job（1 回の run_steps）で撮る枚数の上限（1 以上） |
| `screenshot.memory_limit_mib` | 256 | キューに積む生のビットマップの合計の上限（MiB。1 以上） |
| `run_steps.max_steps` | 100 | run_steps の手順の数の上限（1 以上） |
| `run_steps.max_wait_ms` | 10000 | `wait_ms` の上限（0 以上） |

例（job を 5 つまで、保存先を別のフォルダーに、いつも GDI で撮る）：

```json
{
  "jobs": { "max_running": 5 },
  "screenshot": { "dir": "D:\\pics", "method": "gdi" }
}
```

内部の仕組みの定数（DXGI の待ち時間、tool 名、状態名、時刻の書式、`run_steps` の最小値など）は設定にしない。

## REST で受ける

Agent は、LAN の中の Server から HTTP の REST で命令を受け、結果を Server に送り返す。取り決めは [REST.md](REST.md)。受け口はこれだけ。`botler.json` に `"rest"` の節（書き方は [botler.rest.example.json](botler.rest.example.json)）が要り、なければ受け口がないので、stderr に理由を出して終わる（exit 1）。`listen`・`token`（16 文字以上）・`allow`（IP か CIDR、空は不可）・`result_url`（`http://` だけ）のどれかが欠けている・おかしいときも、stderr に出して終わり、ポートは開かない。stdin は使わない（閉じても終わらない）。

## ビルド

Go 1.10 で、Windows 向けに作る（リポジトリの根で）。

```
cd agent
set GOOS=windows
set GOARCH=386
go build -o botler-agent.exe .
```

確かめは `GO110=<Go 1.10 の go のパス> bash .github/scripts/go110.sh`。

## 起動

`botler-agent.exe` を、`botler.json`（`"rest"` の節つき）と同じフォルダーに置いて起動する。リモートの端末では裏で動かす。
