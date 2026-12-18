package main

import (
	"encoding/json"
	"fmt"
	"sync"

	"botler/agent/config"
	"botler/agent/tools"
)

type server struct {
	cfg   config.Config // 起動のときに読んだ設定。動き出したあとは変えない
	input tools.Input

	inputMu sync.Mutex // 画面の入力の排他ロック。usesScreenInput の tool は、これを取ってから動く
	jobs    jobManager

	shooter tools.Shooter // 画面を撮る側。nil なら本物。テストでは差し替える
	shotDir string        // 保存先。空なら実行ファイルと同じフォルダーの shots。テストでは差し替える
}

// screenInputTools は、画面の入力を使う tool（排他ロックを取って 1 つずつ動く）。使うかどうかを決めるのはここ 1 か所。
// ここにない tool は排他ロックを取らず、並列に動く。
var screenInputTools = map[string]bool{
	"click":        true,
	"press_key":    true,
	"focus_window": true,
}

func usesScreenInput(tool string) bool { return screenInputTools[tool] }

// toolNames は受け付ける tool の名前。REST はこの名前で受ける。
var toolNames = []string{"click", "press_key", "focus_window", "screenshot", "exec_command", "start_job", "job_status", "stop_job"}

// shotsRoot は保存先のフォルダー。Agent の実行ファイルと同じフォルダーの shots。
func (s *server) shotsRoot() string {
	if s.shotDir != "" {
		return s.shotDir
	}
	return tools.ResolveShotDir(s.cfg.Screenshot.Dir)
}

// execCommandLimits は exec_command の引数の範囲。値は設定（config）から来る。
func execCommandLimits(c config.ExecCommand) tools.ExecLimits {
	return tools.ExecLimits{Tool: "exec_command", DefTimeout: c.DefaultTimeoutSec, MaxTimeout: c.MaxTimeoutSec,
		DefMaxOut: c.DefaultMaxOutputBytes, MinMax: 0, MaxM: c.MaxMaxOutputBytes, ZeroTimeout: false}
}

// callTool は tool を 1 つ動かす。
func (s *server) callTool(name string, args json.RawMessage) tools.Out {
	if usesScreenInput(name) {
		s.inputMu.Lock()
		defer s.inputMu.Unlock()
	}
	switch name {
	case "click":
		return tools.Click(s.input, args)
	case "press_key":
		return tools.PressKey(s.input, args)
	case "focus_window":
		return tools.FocusWindow(s.input, args)
	case "screenshot":
		return tools.Screenshot(s.shooter)
	case "exec_command":
		return tools.ExecCommand(args, execCommandLimits(s.cfg.ExecCommand))
	case "start_job":
		return s.startJob(args)
	case "job_status":
		return s.jobStatus(args)
	case "stop_job":
		return s.stopJob(args)
	}
	return tools.Invalid(fmt.Sprintf("知らない tool：%s", name))
}
