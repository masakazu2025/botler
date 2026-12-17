package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"botler/agent/config"
	"unsafe"
)

type fakeInput struct {
	clicks [][2]int
	keys   []keyCombo
	focus  []focusQuery
	err    error // 次の呼び出しで返すエラー
}

func (f *fakeInput) FocusWindow(q focusQuery) (focusResult, error) {
	f.focus = append(f.focus, q)
	if f.err != nil {
		return focusResult{}, f.err
	}
	t := "T"
	if q.Title != nil {
		t = "T:" + *q.Title
	}
	return focusResult{Title: t, PID: 42, Process: "a.exe"}, nil
}

func (f *fakeInput) Click(x, y int) error {
	if f.err != nil {
		return f.err
	}
	f.clicks = append(f.clicks, [2]int{x, y})
	return nil
}
func (f *fakeInput) PressKey(k keyCombo) error {
	if f.err != nil {
		return f.err
	}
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
	if r := (&server{cfg: config.Default(), input: &fakeInput{}}).callTool("nope", nil); r.ok {
		t.Error("知らない tool は失敗のはず")
	}
}

func TestToolsCall(t *testing.T) {
	f := &fakeInput{}
	s := &server{cfg: config.Default(), input: f}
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
	s := &server{cfg: config.Default(), input: &fakeInput{}}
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

func sp(s string) *string { return &s }
func ip(n int) *int       { return &n }

func TestMatchWindows(t *testing.T) {
	wins := []winInfo{{1, "メモ帳 - a.txt", 10, "notepad.exe"}, {2, "Notepad++ - b", 11, "npp.exe"}, {3, "Calc", 12, "calc.exe"}, {4, "NOTES", 13, "Notepad.EXE"}}
	if m := matchWindows(wins, focusQuery{Title: sp("notepad")}); len(m) != 1 || m[0].hwnd != 2 {
		t.Errorf("notepad: %v", m)
	}
	if m := matchWindows(wins, focusQuery{Title: sp("メモ")}); len(m) != 1 || m[0].hwnd != 1 {
		t.Errorf("メモ: %v", m)
	}
	if m := matchWindows(wins, focusQuery{Title: sp("NOTE")}); len(m) != 2 {
		t.Errorf("NOTE: %v", m)
	}
	if m := matchWindows(wins, focusQuery{Title: sp("zzz")}); len(m) != 0 {
		t.Errorf("zzz: %v", m)
	}
	// process は大文字・小文字を区別しない完全一致
	if m := matchWindows(wins, focusQuery{Process: sp("NOTEPAD.exe")}); len(m) != 2 {
		t.Errorf("process: %v", m)
	}
	if m := matchWindows(wins, focusQuery{Process: sp("notepad")}); len(m) != 0 {
		t.Errorf("process は完全一致: %v", m)
	}
	if m := matchWindows(wins, focusQuery{PID: ip(12)}); len(m) != 1 || m[0].hwnd != 3 {
		t.Errorf("pid: %v", m)
	}
	// AND
	if m := matchWindows(wins, focusQuery{Title: sp("note"), Process: sp("notepad.exe")}); len(m) != 1 || m[0].hwnd != 4 {
		t.Errorf("title+process: %v", m)
	}
	if m := matchWindows(wins, focusQuery{Title: sp("note"), PID: ip(12)}); len(m) != 0 {
		t.Errorf("title+pid: %v", m)
	}
}

func TestPickWindow(t *testing.T) {
	wins := []winInfo{{1, "Notepad - a", 10, "notepad.exe"}, {2, "Notepad - b", 11, "notepad.exe"}, {3, "Calc", 12, "calc.exe"}}
	code := func(err error) string {
		if ce, ok := err.(*codedError); ok {
			return ce.code
		}
		return ""
	}
	if w, err := pickWindow(wins, focusQuery{Title: sp("calc")}); err != nil || w.hwnd != 3 {
		t.Errorf("calc: %v %v", w, err)
	}
	if _, err := pickWindow(wins, focusQuery{Title: sp("zzz")}); code(err) != codeNotFound {
		t.Errorf("zzz: %v", err)
	}
	_, err := pickWindow(wins, focusQuery{Title: sp("notepad")})
	if code(err) != codeFailedPrecond || !strings.Contains(err.Error(), "Notepad - a") || !strings.Contains(err.Error(), "Notepad - b") {
		t.Errorf("notepad: %v", err)
	}
	// 親とダイアログの両方が一致するとき、pid で絞れる
	if w, err := pickWindow(wins, focusQuery{Title: sp("notepad"), PID: ip(11)}); err != nil || w.hwnd != 2 {
		t.Errorf("pid で絞る: %v %v", w, err)
	}
	for name, q := range map[string]focusQuery{
		"空": {}, "空文字列": {Title: sp("")}, "空白": {Title: sp(" ")}, "process 空": {Process: sp("")},
	} {
		if _, err := pickWindow(wins, q); code(err) != codeInvalidArgument {
			t.Errorf("%s は invalid_argument のはず：%v", name, err)
		}
	}
}

func TestFocusWindowTool(t *testing.T) {
	f := &fakeInput{}
	s := &server{cfg: config.Default(), input: f}
	r1 := s.callTool("focus_window", json.RawMessage(`{"title":"メモ"}`))
	if len(f.focus) != 1 || f.focus[0].Title == nil || *f.focus[0].Title != "メモ" {
		t.Errorf("focus: %v", f.focus)
	}
	if !r1.ok || r1.data["title"] != "T:メモ" || r1.data["pid"] != 42 || r1.data["process"] != "a.exe" || len(r1.data) != 3 {
		t.Errorf("1: %+v", r1)
	}
	r := s.callTool("focus_window", json.RawMessage(`{"pid":7,"process":"x.exe"}`))
	if !r.ok || f.focus[1].PID == nil || *f.focus[1].PID != 7 || *f.focus[1].Process != "x.exe" {
		t.Errorf("pid・process: %+v %v", r, f.focus)
	}
	n := len(f.focus)
	for name, args := range map[string]string{
		"なし": `{}`, "空文字列": `{"title":""}`, "空白": `{"title":"  "}`, "title が数": `{"title":1}`,
		"pid が文字列": `{"pid":"1"}`, "pid が小数": `{"pid":1.0}`, "process が数": `{"process":1}`,
		"process 空": `{"process":""}`, "未知のキー": `{"title":"a","x":1}`, "pid が負": `{"pid":-1}`,
	} {
		if r := s.callTool("focus_window", json.RawMessage(args)); r.ok || r.code != codeInvalidArgument || r.message == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if len(f.focus) != n {
		t.Errorf("不正な引数で入力側を呼んでいる")
	}
}

// 入力側が返す codedError のコードを、そのまま tool の失敗にする。持たないエラーは internal。
func TestToolErrorCodes(t *testing.T) {
	for _, c := range []string{codeNotFound, codeFailedPrecond, codeInvalidArgument} {
		f := &fakeInput{err: newCodedError(c, "x")}
		s := &server{cfg: config.Default(), input: f}
		for name, args := range map[string]string{"focus_window": `{"title":"a"}`, "click": `{"x":1,"y":2}`, "press_key": `{"key":"VK_A"}`} {
			if r := s.callTool(name, json.RawMessage(args)); r.ok || r.code != c {
				t.Errorf("%s %s: %+v", name, c, r)
			}
		}
	}
	s := &server{cfg: config.Default(), input: &fakeInput{err: errors.New("boom")}}
	if r := s.callTool("click", json.RawMessage(`{"x":1,"y":2}`)); r.code != codeInternal {
		t.Errorf("internal: %+v", r)
	}
}

func TestRectContains(t *testing.T) {
	r := rect{left: -1920, top: 0, width: 3840, height: 1080} // 左にもう 1 枚ある
	for _, c := range []struct {
		x, y int
		in   bool
	}{
		{0, 0, true}, {-1920, 0, true}, {-1, 500, true}, {1919, 1079, true},
		{1920, 0, false}, {-1921, 0, false}, {0, 1080, false}, {0, -1, false},
	} {
		if got := r.contains(c.x, c.y); got != c.in {
			t.Errorf("(%d,%d)=%v", c.x, c.y, got)
		}
	}
}

type keyEv struct {
	vk uint16
	up bool
}

func TestSendCombo(t *testing.T) {
	run := func(k keyCombo, failAt int) ([]keyEv, error) {
		var ev []keyEv
		err := sendCombo(k, func(vk uint16, up bool) error {
			ev = append(ev, keyEv{vk, up})
			if len(ev) == failAt {
				return errors.New("fail")
			}
			return nil
		})
		return ev, err
	}
	k := keyCombo{Mods: []uint16{0x11, 0x10}, Key: 0x41}
	want := []keyEv{{0x11, false}, {0x10, false}, {0x41, false}, {0x41, true}, {0x10, true}, {0x11, true}}
	if ev, err := run(k, 0); err != nil || !reflect.DeepEqual(ev, want) {
		t.Errorf("正常：%v %v", ev, err)
	}
	// 本体のキーダウンで失敗：本体と修飾キーを逆順で離す
	want = []keyEv{{0x11, false}, {0x10, false}, {0x41, false}, {0x41, true}, {0x10, true}, {0x11, true}}
	if ev, err := run(k, 3); err == nil || !reflect.DeepEqual(ev, want) {
		t.Errorf("本体で失敗：%v %v", ev, err)
	}
	// 2 つ目の修飾キーで失敗：押した（押そうとした）ものを逆順で離し、本体は押さない
	want = []keyEv{{0x11, false}, {0x10, false}, {0x10, true}, {0x11, true}}
	if ev, err := run(k, 2); err == nil || !reflect.DeepEqual(ev, want) {
		t.Errorf("修飾キーで失敗：%v %v", ev, err)
	}
	// 本体のキーアップで失敗：修飾キーも離す
	want = []keyEv{{0x11, false}, {0x10, false}, {0x41, false}, {0x41, true}, {0x10, true}, {0x11, true}}
	if ev, err := run(k, 4); err == nil || !reflect.DeepEqual(ev, want) {
		t.Errorf("キーアップで失敗：%v %v", ev, err)
	}
}

func TestToolDataShapes(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	// 負の座標は受け付ける（範囲の判定は入力側）
	if r := s.callTool("click", json.RawMessage(`{"x":-5,"y":-5}`)); !r.ok {
		t.Errorf("負の座標：%+v", r)
	}
	for _, args := range []string{`{"x":1.0,"y":2}`, `{"x":"1","y":2}`, `{"x":1e2,"y":2}`, `{"x":1,"y":2,"z":3}`, `{"x":99999999999,"y":2}`} {
		if r := s.callTool("click", json.RawMessage(args)); r.ok || r.code != codeInvalidArgument {
			t.Errorf("%s: %+v", args, r)
		}
	}
}

func mustJSON(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}
