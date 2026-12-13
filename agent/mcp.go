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
			"description": "一連の操作（クリック・キー入力・ウィンドウの前面化・待ち）を 1 回でまとめて実行する。steps に手順の配列を渡すと、前から順に最後まで実行する。1 つの手順はキーを 1 つだけ持つオブジェクトで、{\"click\": {\"x\": 100, \"y\": 200}}（click と同じ）、{\"press_key\": \"VK_CONTROL+VK_A\"}（press_key の key と同じ書き方）、{\"focus_window\": \"タイトルの一部\"}（focus_window の title と同じ。一致が 0 件・2 件以上なら失敗）、{\"wait_ms\": 200}（その間待つ。0〜10000）のどれか。手順の間に自動の待ちは入れないので、画面が変わるのを待ちたいところには wait_ms を入れる。steps は 1〜100 個。実行の前に全体の形を確かめ、おかしければ（キーが 0 個や 2 個以上、知らないキー、型違い、範囲外、press_key のキー名が解釈できない など）一つも実行せず、何番目（1 から数える）の何がおかしいかを返す。実行中に失敗したらそこで止め、何番目の手順がなぜ失敗したかと、それまでに済んだ手順の数を返す（どちらも isError）。全部済むと各手順の結果を返す。",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"steps": map[string]interface{}{
						"type":        "array",
						"description": "手順の配列（1〜100 個）。各要素は click・press_key・focus_window・wait_ms のどれか 1 つだけをキーに持つオブジェクト",
						"minItems":    1,
						"maxItems":    maxSteps,
						"items":       map[string]interface{}{"type": "object"},
					},
				},
				"required": []string{"steps"},
			},
		},
		map[string]interface{}{
			"name":        "exec_command",
			"description": "Windows のコマンドを 1 つ実行し、stdout・stderr・exit_code（errorlevel）を分けて返す。画面操作なしで、レジストリ（reg）・ipconfig・ping・dir・schtasks・アプリ起動（start）・PowerShell などに使う。shell が cmd（初期値）なら cmd.exe /c で渡すので、dir や start などの内部コマンドと | & > \" も使える。powershell なら powershell.exe -NoProfile -NonInteractive で実行する。stdin は空（NUL）で何も入力できない。コンソールは出さない。終了コードが 0 以外でも、実行できたなら isError にはしない（exit_code を見る）。isError になるのは、引数がおかしい・起動できない・時間切れのとき。時間切れ（timeout_sec 秒）ではプロセスの木ごと止め、それまでの出力を返す。stdout・stderr は max_output_bytes（初期値 65536、0 は上限なし）を超えると先頭と末尾だけを返し（間は省いた印つき）、切ったことを返す。確認を出すコマンド（/f なしの reg delete など）は聞き直しを続けて時間切れまで戻らないことがあるので、/f など確認を飛ばすオプションを付ける。出力は UTF-8 に直して返す（日本語 Windows の OEM コードページも読める）。GUI アプリは start を付けて起動する（付けないと終わるまで待つ）。",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"command":          map[string]interface{}{"type": "string", "description": "実行するコマンド（空は不可）"},
					"shell":            map[string]interface{}{"type": "string", "enum": []string{"cmd", "powershell"}, "description": "cmd（初期値）か powershell"},
					"timeout_sec":      map[string]interface{}{"type": "integer", "minimum": minTimeoutSec, "maximum": maxTimeoutSec, "description": "時間切れまでの秒数（初期値 30、1〜600）"},
					"max_output_bytes": map[string]interface{}{"type": "integer", "minimum": 0, "description": "stdout・stderr それぞれの上限バイト数（初期値 65536、0 は上限なし）。超えたら先頭と末尾を返す"},
				},
				"required": []string{"command"},
			},
		},
		map[string]interface{}{
			"name":        "start_job",
			"description": "時間のかかる処理を待たずに起動し、すぐ job_id（1 から増える整数）を返す。あとで job_status で状態と出力を取り、stop_job で止める。kind は \"exec_command\" だけ（画面の入力を使う click・run_steps などや、知らない kind は、何も起動せずに断る）。args は exec_command と同じ command・shell・max_output_bytes・timeout_sec。ただし timeout_sec は 1〜3600（初期値 600。0 を明示すると時間切れなしで、stop_job で止めるか自分で終わるまで動く）、max_output_bytes は 1〜1048576（初期値 65536。0 の上限なしは受けない）。同時に動かせるのは 3 つまで（4 つ目は断る）。画面の入力を待たないので、run_steps が動いているあいだも起動できる。",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"kind": map[string]interface{}{"type": "string", "enum": []string{"exec_command"}, "description": "並列で動かす種類。今は exec_command だけ"},
					"args": map[string]interface{}{"type": "object", "description": "kind ごとの引数。exec_command なら command（必須）・shell・max_output_bytes・timeout_sec"},
				},
				"required": []string{"kind", "args"},
			},
		},
		map[string]interface{}{
			"name":        "job_status",
			"description": "start_job で起動した job の状態を返す。state は running・exited・timed_out・stopped。exit_code は終わった（exited）ときだけ。stdout・stderr は毎回、始めからの全部（動いているあいだはそこまで）。上限を超えたら exec_command と同じく先頭と末尾だけを返し、間の省いたバイト数と stdout_truncated・stderr_truncated を付ける。知らない job_id は isError。終わった job は新しいほうから 16 個まで覚える。",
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
		return s.runSteps(args)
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
