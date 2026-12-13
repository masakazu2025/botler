package main

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
)

// inputSender は入力を送る側。テストでは差し替える。
type inputSender interface {
	Click(x, y int) error
	PressKey(k keyCombo) error
	// FocusWindow はタイトルの一部で 1 つに決めたウィンドウを前面に出し、そのタイトルを返す。
	FocusWindow(title string) (string, error)
}

type server struct {
	input inputSender
	sleep func(time.Duration) // wait_ms の待ち。nil なら time.Sleep。テストでは差し替える

	inputMu sync.Mutex // 画面の入力の鍵。usesScreenInput の tool は、これを取ってから動く
	jobs    jobManager

	shooter shooter // 画面を撮る側。nil なら本物。テストでは差し替える
	shotDir string  // 保存先。空なら実行ファイルと同じフォルダーの shots。テストでは差し替える
}

// screenInputTools は、画面の入力を使う tool（鍵を取って 1 つずつ動く）。使うかどうかを決めるのはここ 1 か所。
// ここにない tool は鍵を取らず、並列に動く。
var screenInputTools = map[string]bool{
	"click":        true,
	"press_key":    true,
	"focus_window": true,
	"run_steps":    true,
}

func usesScreenInput(tool string) bool { return screenInputTools[tool] }

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  interface{}     `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// serve は 1 行ずつ読む。tools/call は goroutine で並列に処理し（画面の入力を使うものは鍵で 1 つずつになる）、
// それ以外は順に処理する。書き出しは 1 か所で直列にし、1 行が混ざらないようにする。
// 入力が終わったら、動いている tools/call の返事を書き終えてから戻る。
func (s *server) serve(r io.Reader, w io.Writer) error {
	sc := newScanner(r)
	enc := json.NewEncoder(w) // Encode は末尾に改行を付ける
	var wmu sync.Mutex
	var werr error
	write := func(resp *response) {
		if resp == nil {
			return
		}
		wmu.Lock()
		defer wmu.Unlock()
		if err := enc.Encode(resp); err != nil && werr == nil {
			werr = err
		}
	}
	var wg sync.WaitGroup
	for sc.Scan() {
		line := append([]byte(nil), sc.Bytes()...)
		if len(trimSpace(line)) == 0 {
			continue
		}
		var m struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(line, &m) == nil && m.Method == "tools/call" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				write(s.handle(line))
			}()
			continue
		}
		write(s.handle(line))
	}
	wg.Wait()
	wmu.Lock()
	defer wmu.Unlock()
	if werr != nil {
		return werr
	}
	return sc.Err()
}

func trimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\r' || b[0] == '\n') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t' || b[len(b)-1] == '\r' || b[len(b)-1] == '\n') {
		b = b[:len(b)-1]
	}
	return b
}

// handle は 1 メッセージを処理する。返事がいらないときは nil。
func (s *server) handle(line []byte) *response {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return &response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}}
	}
	hasID := len(req.ID) > 0 && string(req.ID) != "null"
	fail := func(code int, msg string) *response {
		if !hasID {
			return nil
		}
		return &response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{code, msg}}
	}
	ok := func(result interface{}) *response {
		if !hasID {
			return nil
		}
		return &response{JSONRPC: "2.0", ID: req.ID, Result: result}
	}

	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-03-26"
		}
		return ok(map[string]interface{}{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
			"serverInfo":      map[string]interface{}{"name": "botler-agent", "version": "0.1.0"},
		})
	case "ping":
		return ok(map[string]interface{}{})
	case "tools/list":
		return ok(map[string]interface{}{"tools": toolList()})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return fail(-32602, "invalid params")
		}
		return ok(s.callTool(p.Name, p.Arguments))
	}
	if len(req.Method) >= 14 && req.Method[:14] == "notifications/" {
		return nil
	}
	return fail(-32601, "method not found: "+req.Method)
}

func toolList() []interface{} {
	return []interface{}{
		map[string]interface{}{
			"name":        "click",
			"description": "画面の座標（物理ピクセル）へマウスを動かし、左ボタンを押して離す。",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"x": map[string]interface{}{"type": "integer", "description": "画面の X 座標（ピクセル）"},
					"y": map[string]interface{}{"type": "integer", "description": "画面の Y 座標（ピクセル）"},
				},
				"required": []string{"x", "y"},
			},
		},
		map[string]interface{}{
			"name":        "press_key",
			"description": "キーを 1 回に 1 キー押して離す。key は VK_XX（Windows の仮想キー名。例 VK_F11、VK_RETURN、VK_A）か 16 進（例 0x7A）で書く。+ でつなぐと、最後以外は押しっぱなしにするキーで、最後が押して離すキー（例 VK_CONTROL+VK_A、0x11+0x41）。大文字・小文字は区別しない。名前（Tab、Ctrl など）や 10 進は受けない。VK_A〜VK_Z と VK_0〜VK_9 は公式にはないが受ける。文字を打つのではなくキーを押すので、VK_T は小文字の t になる。大文字は VK_SHIFT+VK_T のように書く。",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"key": map[string]interface{}{"type": "string", "description": "VK_XX か 16 進（0x01〜0xFE）。組み合わせは + でつなぐ（例 VK_CONTROL+VK_A、0x11+0x41）"},
				},
				"required": []string{"key"},
			},
		},
		map[string]interface{}{
			"name":        "focus_window",
			"description": "タイトルに title（一部でよい。大文字・小文字は区別しない）を含む、見えているトップレベルのウィンドウを前面に出す。最小化されていれば元に戻す。一致が 0 件なら見つからないと返し、2 件以上なら取り違えを防ぐため前面に出さず一致したタイトルの一覧を返す。続けて送る click や press_key を、そのウィンドウに届けるのに使う。",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"title": map[string]interface{}{"type": "string", "description": "ウィンドウのタイトルに含まれる文字列"},
				},
				"required": []string{"title"},
			},
		},
		map[string]interface{}{
			"name":        "run_steps",
			"description": fmt.Sprintf("一連の操作（クリック・キー入力・ウィンドウの前面化・待ち）を 1 回でまとめて実行する。steps に手順の配列を渡すと、前から順に最後まで実行する。1 つの手順はキーを 1 つだけ持つオブジェクトで、{\"click\": {\"x\": 100, \"y\": 200}}（click と同じ）、{\"press_key\": \"VK_CONTROL+VK_A\"}（press_key の key と同じ書き方）、{\"focus_window\": \"タイトルの一部\"}（focus_window の title と同じ。一致が 0 件・2 件以上なら失敗）、{\"wait_ms\": 200}（その間待つ。0〜%d）のどれか。手順の間に自動の待ちは入れないので、画面が変わるのを待ちたいところには wait_ms を入れる。steps は 1〜%d 個。実行の前に全体の形を確かめ、おかしければ（キーが 0 個や 2 個以上、知らないキー、型違い、範囲外、press_key のキー名が解釈できない など）一つも実行せず、何番目（1 から数える）の何がおかしいかを返す。実行中に失敗したらそこで止め、何番目の手順がなぜ失敗したかと、それまでに済んだ手順の数を返す（どちらも isError）。全部済むと各手順の結果を返す。省略可の screenshot_interval_ms（%d〜%d）を渡すと、手順を流しているあいだ裏で画面を撮り続け（最初の 1 枚は手順を始める前）、終わったら（途中で失敗しても）止める。撮るのは入力の鍵を取らないので手順を待たせない。結果に保存したフォルダー・枚数（撮った・保存した・飛ばした数）・各 1 枚のパスを足す。撮れるのは %d 枚まで（超えたら撮るのだけ止め、手順は続ける）。", maxWaitMS, maxSteps, shotMinIntervalMS, shotMaxIntervalMS, shotMaxCount),
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"steps": map[string]interface{}{
						"type":        "array",
						"description": fmt.Sprintf("手順の配列（1〜%d 個）。各要素は click・press_key・focus_window・wait_ms のどれか 1 つだけをキーに持つオブジェクト", maxSteps),
						"minItems":    1,
						"maxItems":    maxSteps,
						"items":       map[string]interface{}{"type": "object"},
					},
					"screenshot_interval_ms": map[string]interface{}{"type": "integer", "minimum": shotMinIntervalMS, "maximum": shotMaxIntervalMS, "description": fmt.Sprintf("省略可。指定すると、手順を流しているあいだ、この間隔（ミリ秒、%d〜%d）で裏で画面を撮り続ける。%d 枚まで", shotMinIntervalMS, shotMaxIntervalMS, shotMaxCount)},
				},
				"required": []string{"steps"},
			},
		},
		map[string]interface{}{
			"name":        "screenshot",
			"description": fmt.Sprintf("画面全体（モニターが複数なら全部をつないだ仮想スクリーン全体）を 1 枚撮り、%s\\yyyymmdd-hhmmss.mmm.png に PNG で保存して、絶対パス・幅・高さ・撮った時刻を返す。操作の前後の画面を見て、狙いどおりになったかを確かめるのに使う。画面の入力を使わないので、run_steps が動いているあいだも待たずに撮れる。連射は start_job の kind \"screenshot\"、run_steps の screenshot_interval_ms を使う。", shotsDirDesc()),
			"inputSchema": map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
		},
		map[string]interface{}{
			"name":        "exec_command",
			"description": fmt.Sprintf("Windows のコマンドを 1 つ実行し、stdout・stderr・exit_code（errorlevel）を分けて返す。画面操作なしで、レジストリ（reg）・ipconfig・ping・dir・schtasks・アプリ起動（start）・PowerShell などに使う。shell が cmd（初期値）なら cmd.exe /c で渡すので、dir や start などの内部コマンドと | & > \" も使える。powershell なら powershell.exe -NoProfile -NonInteractive で実行する。stdin は空（NUL）で何も入力できない。コンソールは出さない。終了コードが 0 以外でも、実行できたなら isError にはしない（exit_code を見る）。isError になるのは、引数がおかしい・起動できない・時間切れのとき。時間切れ（timeout_sec 秒）ではプロセスの木ごと止め、それまでの出力を返す。stdout・stderr は max_output_bytes（初期値 %d、0 は上限なし）を超えると先頭と末尾だけを返し（間は省いた印つき）、切ったことを返す。確認を出すコマンド（/f なしの reg delete など）は聞き直しを続けて時間切れまで戻らないことがあるので、/f など確認を飛ばすオプションを付ける。出力は UTF-8 に直して返す（日本語 Windows の OEM コードページも読める）。GUI アプリは start を付けて起動する（付けないと終わるまで待つ）。", defaultMaxOutput),
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"command":          map[string]interface{}{"type": "string", "description": "実行するコマンド（空は不可）"},
					"shell":            map[string]interface{}{"type": "string", "enum": []string{"cmd", "powershell"}, "description": "cmd（初期値）か powershell"},
					"timeout_sec":      map[string]interface{}{"type": "integer", "minimum": minTimeoutSec, "maximum": maxTimeoutSec, "description": fmt.Sprintf("時間切れまでの秒数（初期値 %d、%d〜%d）", defaultTimeoutSec, minTimeoutSec, maxTimeoutSec)},
					"max_output_bytes": map[string]interface{}{"type": "integer", "minimum": 0, "description": fmt.Sprintf("stdout・stderr それぞれの上限バイト数（初期値 %d、0 は上限なし）。超えたら先頭と末尾を返す", defaultMaxOutput)},
				},
				"required": []string{"command"},
			},
		},
		map[string]interface{}{
			"name":        "start_job",
			"description": fmt.Sprintf("時間のかかる処理を待たずに起動し、すぐ job_id（1 から増える整数）を返す。あとで job_status で状態と出力を取り、stop_job で止める。kind は \"exec_command\" と \"screenshot\"（画面の入力を使う click・run_steps などや、知らない kind は、何も起動せずに断る）。exec_command の args は command・shell・max_output_bytes・timeout_sec。ただし timeout_sec は 1〜%d（初期値 %d。0 を明示すると時間切れなしで、stop_job で止めるか自分で終わるまで動く）、max_output_bytes は 1〜%d（初期値 %d。0 の上限なしは受けない）。同時に動かせるのは %d 個まで（4 つ目は断る）。画面の入力を待たないので、run_steps が動いているあいだも起動できる。screenshot は、決まった間隔で画面を撮り続ける連射。args は interval_ms（必須、%d〜%d）・duration_sec（省略可、1〜%d。あればその時間だけ撮って終わる。省略すると stop_job か timeout_sec まで、最大 %d 枚）・timeout_sec（exec_command と同じ）。1 job は %d 枚まで（間隔と時間から見込んだ枚数が超える指定は断る）。撮る刻みは開始からの決まった間隔で、間に合わなかった刻みは飛ばす。撮るのは生のビットマップをメモリに積むだけで、PNG 化と保存は別の goroutine が並列に進める（積んだ合計が %d MiB に達しているあいだの刻みは飛ばす）。止めたときも、撮れた分は保存してから終わる。保存先は %s\\job<番号>-yyyymmdd-hhmmss\\0001.png から。job_status は撮った枚数・保存した枚数・メモリの上限で飛ばした数・間に合わず飛ばした数（running のあいだも）と、保存できた 1 枚ごとに連番・時刻・パスを 1 行ずつ（連番順）返す。", jobMaxTimeout, jobDefaultTimeout, jobMaxMaxOut, jobDefaultMaxOut, maxRunningJobs, shotMinIntervalMS, shotMaxIntervalMS, shotMaxDurationS, shotMaxCount, shotMaxCount, shotMemLimit>>20, shotsDirDesc()),
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"kind": map[string]interface{}{"type": "string", "enum": []string{"exec_command", "screenshot"}, "description": "並列で動かす種類。exec_command か screenshot"},
					"args": map[string]interface{}{"type": "object", "description": "kind ごとの引数。exec_command なら command（必須）・shell・max_output_bytes・timeout_sec。screenshot なら interval_ms（必須）・duration_sec・timeout_sec"},
				},
				"required": []string{"kind", "args"},
			},
		},
		map[string]interface{}{
			"name":        "job_status",
			"description": fmt.Sprintf("start_job で起動した job の状態を返す。state は running・exited・timed_out・stopped。exit_code は終わった（exited）ときだけ。stdout・stderr は毎回、始めからの全部（動いているあいだはそこまで）。上限を超えたら exec_command と同じく先頭と末尾だけを返し、間の省いたバイト数と stdout_truncated・stderr_truncated を付ける。知らない job_id は isError。終わった job は新しいほうから %d 個まで覚える。", maxFinishedJobs),
			"inputSchema": map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{"job_id": map[string]interface{}{"type": "integer", "description": "start_job が返した番号"}},
				"required":   []string{"job_id"},
			},
		},
		map[string]interface{}{
			"name":        "stop_job",
			"description": "動いている job を、子プロセスの木ごと止め、state を stopped にする。すでに終わっていればその旨を返す（isError にしない）。知らない job_id は isError。",
			"inputSchema": map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{"job_id": map[string]interface{}{"type": "integer", "description": "start_job が返した番号"}},
				"required":   []string{"job_id"},
			},
		},
	}
}

func toolResult(text string, isError bool) map[string]interface{} {
	return map[string]interface{}{
		"content": []interface{}{map[string]interface{}{"type": "text", "text": text}},
		"isError": isError,
	}
}

func (s *server) callTool(name string, args json.RawMessage) map[string]interface{} {
	return s.callToolMem(name, args, nil)
}

// callToolMem は callTool と同じ。mem が nil でなければ（REST）、screenshot と run_steps の画像をファイルにせず mem に入れる。
func (s *server) callToolMem(name string, args json.RawMessage, mem *memShots) map[string]interface{} {
	if usesScreenInput(name) {
		s.inputMu.Lock()
		defer s.inputMu.Unlock()
	}
	switch name {
	case "click":
		var a struct {
			X *float64 `json:"x"`
			Y *float64 `json:"y"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.X == nil || a.Y == nil {
			return toolResult("click には数値の x, y が要る", true)
		}
		x, y := int(*a.X), int(*a.Y)
		if err := s.input.Click(x, y); err != nil {
			return toolResult("click に失敗："+err.Error(), true)
		}
		return toolResult(fmt.Sprintf("clicked (%d, %d)", x, y), false)
	case "press_key":
		var a struct {
			Key *string `json:"key"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Key == nil {
			return toolResult("press_key には文字列の key が要る", true)
		}
		k, err := parseKey(*a.Key)
		if err != nil {
			return toolResult(err.Error(), true)
		}
		if err := s.input.PressKey(k); err != nil {
			return toolResult("press_key に失敗："+err.Error(), true)
		}
		return toolResult("pressed "+*a.Key, false)
	case "focus_window":
		var a struct {
			Title *string `json:"title"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Title == nil {
			return toolResult("focus_window には文字列の title が要る", true)
		}
		t, err := s.input.FocusWindow(*a.Title)
		if err != nil {
			return toolResult("focus_window に失敗："+err.Error(), true)
		}
		return toolResult("focused "+t, false)
	case "run_steps":
		return s.runStepsMem(args, mem)
	case "screenshot":
		if mem != nil {
			return s.screenshotMem(mem)
		}
		return s.screenshot()
	case "exec_command":
		return s.execCommand(args)
	case "start_job":
		return s.startJob(args)
	case "job_status":
		return s.jobStatus(args)
	case "stop_job":
		return s.stopJob(args)
	}
	return toolResult("知らない tool："+name, true)
}
