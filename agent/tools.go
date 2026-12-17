package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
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

func fitsInt32(n jsonInt) bool { return n >= -1<<31 && n < 1<<31 }

func toolInternal(msg string) toolOut { return toolFail(codeInternal, msg) }

// jsonInt は引数の整数。100.0・1e2・文字列は受けない（rest/README.md の「引数に足すこと」）。
type jsonInt int64

func (n *jsonInt) UnmarshalJSON(b []byte) error {
	v, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil {
		return fmt.Errorf("整数でない：%s", b)
	}
	*n = jsonInt(v)
	return nil
}

// decodeArgs は全 tool に共通の引数の読み方。未知のキーは受けない。
func decodeArgs(raw []byte, v interface{}) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return fmt.Errorf("引数のあとに余計な文字がある")
	}
	return nil
}

// callTool は tool を 1 つ動かす。
func (s *server) callTool(name string, args json.RawMessage) toolOut {
	if usesScreenInput(name) {
		s.inputMu.Lock()
		defer s.inputMu.Unlock()
	}
	switch name {
	case "click":
		var a struct {
			X *jsonInt `json:"x"`
			Y *jsonInt `json:"y"`
		}
		if err := decodeArgs(args, &a); err != nil || a.X == nil || a.Y == nil {
			return toolInvalid("click には整数の x, y が要る（未知のキー・小数・文字列は不可）")
		}
		if !fitsInt32(*a.X) || !fitsInt32(*a.Y) {
			return toolInvalid("click の x, y が大きすぎる")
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
		if err := decodeArgs(args, &a); err != nil || a.Key == nil {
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
		if err := decodeArgs(args, &a); err != nil || a.Title == nil {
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
