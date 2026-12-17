package main

import (
	"encoding/json"
	"fmt"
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
}

func usesScreenInput(tool string) bool { return screenInputTools[tool] }

// toolNames は受け付ける tool の名前。REST はこの名前で受ける。
var toolNames = []string{"click", "press_key", "focus_window", "screenshot", "exec_command", "start_job", "job_status", "stop_job"}

// エラーの code（rest/README.md の表）。
const (
	codeInvalidArgument  = "invalid_argument"
	codeInternal         = "internal"
	codeDeadlineExceeded = "deadline_exceeded"
	timeLayoutMs         = "2006-01-02T15:04:05.000-07:00" // RFC 3339・ローカル時刻・ミリ秒まで
	shotFileNameLayout   = "20060102-150405.000"
)

// toolOut は tool 1 回の結果。ok なら data、そうでなければ code・message（と errData）を持つ。
type toolOut struct {
	ok      bool
	data    map[string]interface{}
	code    string
	message string
	errData map[string]interface{} // 失敗でも返す部分的な結果（exec_command のタイムアウト）

	// screenshot のときだけ。送れなかったときにファイルへ書くために持つ（data["png"] は送る直前に入れる）
	png     []byte
	takenAt time.Time
}

func toolOK(data map[string]interface{}) toolOut {
	if data == nil {
		data = map[string]interface{}{}
	}
	return toolOut{ok: true, data: data}
}

func toolFail(code, msg string) toolOut { return toolOut{code: code, message: msg} }

func toolInvalid(msg string) toolOut { return toolFail(codeInvalidArgument, msg) }

func toolInternal(msg string) toolOut { return toolFail(codeInternal, msg) }

// callTool は tool を 1 つ動かす。
func (s *server) callTool(name string, args json.RawMessage) toolOut {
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
			return toolInvalid("click には数値の x, y が要る")
		}
		x, y := int(*a.X), int(*a.Y)
		if err := s.input.Click(x, y); err != nil {
			return toolInternal("click に失敗：" + err.Error())
		}
		return toolOK(nil)
	case "press_key":
		var a struct {
			Key *string `json:"key"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Key == nil {
			return toolInvalid("press_key には文字列の key が要る")
		}
		k, err := parseKey(*a.Key)
		if err != nil {
			return toolInvalid(err.Error())
		}
		if err := s.input.PressKey(k); err != nil {
			return toolInternal("press_key に失敗：" + err.Error())
		}
		return toolOK(nil)
	case "focus_window":
		var a struct {
			Title *string `json:"title"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Title == nil {
			return toolInvalid("focus_window には文字列の title が要る")
		}
		t, err := s.input.FocusWindow(*a.Title)
		if err != nil {
			return toolInternal("focus_window に失敗：" + err.Error())
		}
		return toolOK(map[string]interface{}{"title": t})
	case "screenshot":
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
	return toolInvalid(fmt.Sprintf("知らない tool：%s", name))
}
