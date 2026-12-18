package main

import (
	"encoding/json"
	"testing"

	"botler/agent/config"
	"botler/agent/tools"
)

func TestToolList(t *testing.T) {
	if n := len(toolNames); n != 8 {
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
	if r := (&server{cfg: config.Default(), input: &fakeInput{}}).callTool("nope", nil); r.OK {
		t.Error("知らない tool は失敗のはず")
	}
}

func TestToolsCall(t *testing.T) {
	f := &fakeInput{}
	s := &server{cfg: config.Default(), input: f}
	r := []tools.Out{
		s.callTool("click", json.RawMessage(`{"x":10,"y":20}`)),
		s.callTool("press_key", json.RawMessage(`{"key":"vk_control+VK_a"}`)),
		s.callTool("press_key", json.RawMessage(`{"key":"Tab"}`)),
		s.callTool("click", json.RawMessage(`{"x":1}`)),
	}
	if len(f.clicks) != 1 || f.clicks[0] != [2]int{10, 20} {
		t.Errorf("clicks=%v", f.clicks)
	}
	if len(f.keys) != 1 || f.keys[0].Key != 'A' || len(f.keys[0].Mods) != 1 || f.keys[0].Mods[0] != 0x11 {
		t.Errorf("keys=%v", f.keys)
	}
	isErr := func(i int) bool { return !r[i].OK }
	if isErr(0) || isErr(1) || !isErr(2) || !isErr(3) {
		t.Errorf("成否が合わない：%v", r)
	}
}

// 引数の不正は invalid_argument、click・press_key の data は {}。
func TestToolCodes(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	for name, args := range map[string]string{
		"click": `{"x":1}`, "press_key": `{"key":"Tab"}`, "focus_window": `{}`,
		"exec_command": `{}`, "start_job": `{}`, "job_status": `{}`, "stop_job": `{}`, "nope": `{}`,
	} {
		if r := s.callTool(name, json.RawMessage(args)); r.OK || r.Code != tools.CodeInvalidArgument || r.Message == "" {
			t.Errorf("%s：%+v", name, r)
		}
	}
	for name, args := range map[string]string{"click": `{"x":1,"y":2}`, "press_key": `{"key":"VK_TAB"}`} {
		if r := s.callTool(name, json.RawMessage(args)); !r.OK || len(r.Data) != 0 || r.Data == nil {
			t.Errorf("%s の data は {} のはず：%+v", name, r)
		}
	}
}
