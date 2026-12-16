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

// toolNames は受け付ける tool の名前。REST はこの名前で受ける。
var toolNames = []string{"click", "press_key", "focus_window", "run_steps", "screenshot", "exec_command", "start_job", "job_status", "stop_job"}

func toolResult(text string, isError bool) map[string]interface{} {
	return map[string]interface{}{
		"content": []interface{}{map[string]interface{}{"type": "text", "text": text}},
		"isError": isError,
	}
}

// callToolMem は tool を 1 つ動かす。mem が nil でなければ、screenshot と run_steps の画像をファイルにせず mem に入れる（REST は必ず渡す）。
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
		return s.runSteps(args, mem)
	case "screenshot":
		if mem == nil {
			return toolResult("screenshot に失敗：画像の入れ物がない", true)
		}
		return s.screenshotMem(mem)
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
