package orch

import (
	"encoding/json"
	"testing"

	"botler/agent/src/config"
	"botler/agent/src/fake"
	"botler/agent/src/tools"
)

func knownTool(name string) bool {
	for _, n := range ToolNames {
		if n == name {
			return true
		}
	}
	return false
}

func TestToolList(t *testing.T) {
	if n := len(ToolNames); n != 8 {
		t.Errorf("tool は 8 つ：%d 個", n)
	}
	for _, name := range []string{"click", "press_key", "focus_window", "screenshot", "exec_command", "start_job", "job_status", "stop_job"} {
		if !knownTool(name) {
			t.Errorf("%s が tool の一覧にない", name)
		}
	}
	if knownTool("nope") {
		t.Error("知らない tool を知っていると言っている")
	}
	if r := (New(config.Default(), Deps{Input: &fake.Input{}})).CallTool("nope", nil); r.OK {
		t.Error("知らない tool は失敗のはず")
	}
}

func TestToolsCall(t *testing.T) {
	f := &fake.Input{}
	s := New(config.Default(), Deps{Input: f})
	r := []tools.Out{
		s.CallTool("click", json.RawMessage(`{"x":10,"y":20}`)),
		s.CallTool("press_key", json.RawMessage(`{"key":"vk_control+VK_a"}`)),
		s.CallTool("press_key", json.RawMessage(`{"key":"Tab"}`)),
		s.CallTool("click", json.RawMessage(`{"x":1}`)),
	}
	if len(f.Clicks) != 1 || f.Clicks[0] != [2]int{10, 20} {
		t.Errorf("clicks=%v", f.Clicks)
	}
	if len(f.Keys) != 1 || f.Keys[0].Key != 'A' || len(f.Keys[0].Mods) != 1 || f.Keys[0].Mods[0] != 0x11 {
		t.Errorf("keys=%v", f.Keys)
	}
	isErr := func(i int) bool { return !r[i].OK }
	if isErr(0) || isErr(1) || !isErr(2) || !isErr(3) {
		t.Errorf("成否が合わない：%v", r)
	}
}

// 引数の不正は invalid_argument、click・press_key の data は {}。
func TestToolCodes(t *testing.T) {
	s := New(config.Default(), Deps{Input: &fake.Input{}})
	for name, args := range map[string]string{
		"click": `{"x":1}`, "press_key": `{"key":"Tab"}`, "focus_window": `{}`,
		"exec_command": `{}`, "start_job": `{}`, "job_status": `{}`, "stop_job": `{}`, "nope": `{}`,
	} {
		if r := s.CallTool(name, json.RawMessage(args)); r.OK || r.Code != tools.CodeInvalidArgument || r.Message == "" {
			t.Errorf("%s：%+v", name, r)
		}
	}
	for name, args := range map[string]string{"click": `{"x":1,"y":2}`, "press_key": `{"key":"VK_TAB"}`} {
		if r := s.CallTool(name, json.RawMessage(args)); !r.OK || len(r.Data) != 0 || r.Data == nil {
			t.Errorf("%s の data は {} のはず：%+v", name, r)
		}
	}
}
