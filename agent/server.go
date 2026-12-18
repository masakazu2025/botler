package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"

	"botler/agent/config"
)

// inputSender は入力を送る側。テストでは差し替える。
type inputSender interface {
	Click(x, y int) error
	PressKey(k keyCombo) error
	// FocusWindow は条件（AND）で 1 つに決めたウィンドウを前面に出し、そのタイトル・pid・実行ファイル名を返す。
	// 失敗は codedError で返してよい（なければ internal）。
	FocusWindow(q focusQuery) (focusResult, error)
}

type server struct {
	cfg   config.Config // 起動のときに読んだ設定。動き出したあとは変えない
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
	codeNotFound         = "not_found"
	codeFailedPrecond    = "failed_precondition"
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

// codedError は、REST のエラーコードを持つエラー。持たないエラーは internal として扱う。
type codedError struct {
	code string
	msg  string
}

func (e *codedError) Error() string { return e.msg }

func newCodedError(code, format string, a ...interface{}) error {
	return &codedError{code: code, msg: fmt.Sprintf(format, a...)}
}

// toolFromErr は err を tool の失敗にする。codedError ならそのコード、そうでなければ internal。
func toolFromErr(prefix string, err error) toolOut {
	if ce, ok := err.(*codedError); ok {
		return toolFail(ce.code, prefix+ce.msg)
	}
	return toolInternal(prefix + err.Error())
}

// jsonInt は引数の整数。100.0・1e2・文字列は受けない（#97 の「仕様に足すこと（仮決め）」）。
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
			return toolFromErr("click に失敗：", err)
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
			return toolFromErr("press_key に失敗：", err)
		}
		return toolOK(nil)
	case "focus_window":
		var a struct {
			Title   *string  `json:"title"`
			PID     *jsonInt `json:"pid"`
			Process *string  `json:"process"`
		}
		if err := decodeArgs(args, &a); err != nil {
			return toolInvalid("focus_window の引数がおかしい（title・process は文字列、pid は整数、未知のキーは不可）")
		}
		q := focusQuery{Title: a.Title, Process: a.Process}
		if a.PID != nil {
			if !fitsInt32(*a.PID) || *a.PID < 0 {
				return toolInvalid("focus_window の pid が範囲外")
			}
			p := int(*a.PID)
			q.PID = &p
		}
		if err := q.validate(); err != nil {
			return toolFromErr("", err)
		}
		r, err := s.input.FocusWindow(q)
		if err != nil {
			return toolFromErr("focus_window に失敗：", err)
		}
		return toolOK(map[string]interface{}{"title": r.Title, "pid": r.PID, "process": r.Process})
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
