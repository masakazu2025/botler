package main

import (
	"encoding/json"
	"strings"
	"testing"
	"unsafe"
)

type fakeInput struct {
	clicks [][2]int
	keys   []keyCombo
	focus  []string
}

func (f *fakeInput) FocusWindow(title string) (string, error) {
	f.focus = append(f.focus, title)
	return "T:" + title, nil
}

func (f *fakeInput) Click(x, y int) error { f.clicks = append(f.clicks, [2]int{x, y}); return nil }
func (f *fakeInput) PressKey(k keyCombo) error {
	f.keys = append(f.keys, k)
	return nil
}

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
	if r := (&server{input: &fakeInput{}}).callTool("nope", nil); r.ok {
		t.Error("知らない tool は失敗のはず")
	}
}

func TestToolsCall(t *testing.T) {
	f := &fakeInput{}
	s := &server{input: f}
	r := []toolOut{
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
	isErr := func(i int) bool { return !r[i].ok }
	if isErr(0) || isErr(1) || !isErr(2) || !isErr(3) {
		t.Errorf("成否が合わない：%v", r)
	}
}

// 引数の不正は invalid_argument、click・press_key の data は {}。
func TestToolCodes(t *testing.T) {
	s := &server{input: &fakeInput{}}
	for name, args := range map[string]string{
		"click": `{"x":1}`, "press_key": `{"key":"Tab"}`, "focus_window": `{}`,
		"exec_command": `{}`, "start_job": `{}`, "job_status": `{}`, "stop_job": `{}`, "nope": `{}`,
	} {
		if r := s.callTool(name, json.RawMessage(args)); r.ok || r.code != codeInvalidArgument || r.message == "" {
			t.Errorf("%s：%+v", name, r)
		}
	}
	for name, args := range map[string]string{"click": `{"x":1,"y":2}`, "press_key": `{"key":"VK_TAB"}`} {
		if r := s.callTool(name, json.RawMessage(args)); !r.ok || len(r.data) != 0 || r.data == nil {
			t.Errorf("%s の data は {} のはず：%+v", name, r)
		}
	}
}

func TestParseKey(t *testing.T) {
	cases := map[string]uint16{
		"VK_F11": 0x7A, "0x7A": 0x7A, "0x7a": 0x7A, "vk_return": 0x0D, "VK_A": 'A', "vk_z": 'Z', "VK_3": '3',
		"VK_TAB": 0x09, "VK_F24": 0x87, "VK_NUMPAD0": 0x60, "VK_OEM_1": 0xBA, "VK_LCONTROL": 0xA2,
		"0x01": 0x01, "0xFE": 0xFE, "0X41": 0x41,
	}
	for s, want := range cases {
		c, err := parseKey(s)
		if err != nil || c.Key != want || len(c.Mods) != 0 {
			t.Errorf("%q: %v %v", s, c, err)
		}
	}
	for s, mods := range map[string][]uint16{
		"VK_CONTROL+VK_A":          {0x11},
		"0x11+0x41":                {0x11},
		"VK_SHIFT+0x41":            {0x10},
		"VK_CONTROL+VK_SHIFT+0x41": {0x11, 0x10},
	} {
		c, err := parseKey(s)
		if err != nil || c.Key != 0x41 || len(c.Mods) != len(mods) {
			t.Errorf("%q: %v %v", s, c, err)
			continue
		}
		for i := range mods {
			if c.Mods[i] != mods[i] {
				t.Errorf("%q: mods=%v", s, c.Mods)
			}
		}
	}
	for _, bad := range []string{"Tab", "Ctrl+A", "A", "3", "65", "0x00", "0x1FF", "0xFF", "0x", "VK_NOPE", "VK_A+", "+VK_A", "++", "", "VK_CONTROL+Ctrl+VK_A"} {
		if _, err := parseKey(bad); err == nil {
			t.Errorf("%q はエラーのはず", bad)
		}
	}
}

func TestInputSize(t *testing.T) {
	want := uintptr(28)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		want = 40
	}
	if unsafe.Sizeof(mouseInput{}) != want || unsafe.Sizeof(keyInput{}) != want {
		t.Errorf("INPUT の大きさ：mouse=%d key=%d want=%d", unsafe.Sizeof(mouseInput{}), unsafe.Sizeof(keyInput{}), want)
	}
}

func TestMatchWindows(t *testing.T) {
	wins := []winInfo{{1, "メモ帳 - a.txt"}, {2, "Notepad++ - b"}, {3, "Calc"}, {4, "NOTES"}}
	if m := matchWindows(wins, "notepad"); len(m) != 1 || m[0].hwnd != 2 {
		t.Errorf("notepad: %v", m)
	}
	if m := matchWindows(wins, "メモ"); len(m) != 1 || m[0].hwnd != 1 {
		t.Errorf("メモ: %v", m)
	}
	if m := matchWindows(wins, "NOTE"); len(m) != 2 {
		t.Errorf("NOTE: %v", m)
	}
	if m := matchWindows(wins, "zzz"); len(m) != 0 {
		t.Errorf("zzz: %v", m)
	}
}

func TestPickWindow(t *testing.T) {
	wins := []winInfo{{1, "Notepad - a"}, {2, "Notepad - b"}, {3, "Calc"}}
	if w, err := pickWindow(wins, "calc"); err != nil || w.hwnd != 3 {
		t.Errorf("calc: %v %v", w, err)
	}
	if _, err := pickWindow(wins, "zzz"); err == nil || !strings.Contains(err.Error(), "見つからない") {
		t.Errorf("zzz: %v", err)
	}
	_, err := pickWindow(wins, "notepad")
	if err == nil || !strings.Contains(err.Error(), "Notepad - a") || !strings.Contains(err.Error(), "Notepad - b") {
		t.Errorf("notepad: %v", err)
	}
	if _, err := pickWindow(wins, " "); err == nil {
		t.Error("空の title は断る")
	}
}

func TestFocusWindowTool(t *testing.T) {
	f := &fakeInput{}
	s := &server{input: f}
	r1 := s.callTool("focus_window", json.RawMessage(`{"title":"メモ"}`))
	r2 := s.callTool("focus_window", json.RawMessage(`{}`))
	if len(f.focus) != 1 || f.focus[0] != "メモ" {
		t.Errorf("focus: %v", f.focus)
	}
	if !r1.ok || r1.data["title"] != "T:メモ" {
		t.Errorf("1: %+v", r1)
	}
	if r2.ok || r2.code != codeInvalidArgument {
		t.Errorf("2: %+v", r2)
	}
	if !knownTool("focus_window") {
		t.Errorf("tool の一覧に focus_window がない")
	}
}

func mustJSON(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}
