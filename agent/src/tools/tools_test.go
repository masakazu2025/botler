package tools

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"botler/agent/src/win"
)

// testServer は tool 1 つを名前で呼ぶ（main の callTool の代わり）。排他ロックは知らない。
type testServer struct{ input Input }

func (s *testServer) callTool(name string, args json.RawMessage) Out {
	switch name {
	case "click":
		return Click(s.input, args)
	case "press_key":
		return PressKey(s.input, args)
	case "focus_window":
		return FocusWindow(s.input, args)
	}
	return Invalid("知らない tool：" + name)
}

type fakeInput struct {
	clicks [][2]int
	keys   []KeyCombo
	focus  []FocusQuery
	err    error // 次の呼び出しで返すエラー
}

func (f *fakeInput) FocusWindow(q FocusQuery) (FocusResult, error) {
	f.focus = append(f.focus, q)
	if f.err != nil {
		return FocusResult{}, f.err
	}
	t := "T"
	if q.Title != nil {
		t = "T:" + *q.Title
	}
	return FocusResult{Title: t, PID: 42, Process: "a.exe"}, nil
}

func (f *fakeInput) Click(x, y int) error {
	if f.err != nil {
		return f.err
	}
	f.clicks = append(f.clicks, [2]int{x, y})
	return nil
}
func (f *fakeInput) PressKey(k KeyCombo) error {
	if f.err != nil {
		return f.err
	}
	f.keys = append(f.keys, k)
	return nil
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

func sp(s string) *string { return &s }
func ip(n int) *int       { return &n }

func TestMatchWindows(t *testing.T) {
	wins := []win.Window{{HWND: 1, Title: "メモ帳 - a.txt", PID: 10, Process: "notepad.exe"}, {HWND: 2, Title: "Notepad++ - b", PID: 11, Process: "npp.exe"}, {HWND: 3, Title: "Calc", PID: 12, Process: "calc.exe"}, {HWND: 4, Title: "NOTES", PID: 13, Process: "Notepad.EXE"}}
	if m := matchWindows(wins, FocusQuery{Title: sp("notepad")}); len(m) != 1 || m[0].HWND != 2 {
		t.Errorf("notepad: %v", m)
	}
	if m := matchWindows(wins, FocusQuery{Title: sp("メモ")}); len(m) != 1 || m[0].HWND != 1 {
		t.Errorf("メモ: %v", m)
	}
	if m := matchWindows(wins, FocusQuery{Title: sp("NOTE")}); len(m) != 2 {
		t.Errorf("NOTE: %v", m)
	}
	if m := matchWindows(wins, FocusQuery{Title: sp("zzz")}); len(m) != 0 {
		t.Errorf("zzz: %v", m)
	}
	// process は大文字・小文字を区別しない完全一致
	if m := matchWindows(wins, FocusQuery{Process: sp("NOTEPAD.exe")}); len(m) != 2 {
		t.Errorf("process: %v", m)
	}
	if m := matchWindows(wins, FocusQuery{Process: sp("notepad")}); len(m) != 0 {
		t.Errorf("process は完全一致: %v", m)
	}
	if m := matchWindows(wins, FocusQuery{PID: ip(12)}); len(m) != 1 || m[0].HWND != 3 {
		t.Errorf("pid: %v", m)
	}
	// AND
	if m := matchWindows(wins, FocusQuery{Title: sp("note"), Process: sp("notepad.exe")}); len(m) != 1 || m[0].HWND != 4 {
		t.Errorf("title+process: %v", m)
	}
	if m := matchWindows(wins, FocusQuery{Title: sp("note"), PID: ip(12)}); len(m) != 0 {
		t.Errorf("title+pid: %v", m)
	}
}

func TestPickWindow(t *testing.T) {
	wins := []win.Window{{HWND: 1, Title: "Notepad - a", PID: 10, Process: "notepad.exe"}, {HWND: 2, Title: "Notepad - b", PID: 11, Process: "notepad.exe"}, {HWND: 3, Title: "Calc", PID: 12, Process: "calc.exe"}}
	code := func(err error) string {
		if ce, ok := err.(*CodedError); ok {
			return ce.Code
		}
		return ""
	}
	if w, err := pickWindow(wins, FocusQuery{Title: sp("calc")}); err != nil || w.HWND != 3 {
		t.Errorf("calc: %v %v", w, err)
	}
	if _, err := pickWindow(wins, FocusQuery{Title: sp("zzz")}); code(err) != CodeNotFound {
		t.Errorf("zzz: %v", err)
	}
	_, err := pickWindow(wins, FocusQuery{Title: sp("notepad")})
	if code(err) != CodeFailedPrecond || !strings.Contains(err.Error(), "Notepad - a") || !strings.Contains(err.Error(), "Notepad - b") {
		t.Errorf("notepad: %v", err)
	}
	// 親とダイアログの両方が一致するとき、pid で絞れる
	if w, err := pickWindow(wins, FocusQuery{Title: sp("notepad"), PID: ip(11)}); err != nil || w.HWND != 2 {
		t.Errorf("pid で絞る: %v %v", w, err)
	}
	for name, q := range map[string]FocusQuery{
		"空": {}, "空文字列": {Title: sp("")}, "空白": {Title: sp(" ")}, "process 空": {Process: sp("")},
	} {
		if _, err := pickWindow(wins, q); code(err) != CodeInvalidArgument {
			t.Errorf("%s は invalid_argument のはず：%v", name, err)
		}
	}
}

func TestFocusWindowTool(t *testing.T) {
	f := &fakeInput{}
	s := &testServer{input: f}
	r1 := s.callTool("focus_window", json.RawMessage(`{"title":"メモ"}`))
	if len(f.focus) != 1 || f.focus[0].Title == nil || *f.focus[0].Title != "メモ" {
		t.Errorf("focus: %v", f.focus)
	}
	if !r1.OK || r1.Data["title"] != "T:メモ" || r1.Data["pid"] != 42 || r1.Data["process"] != "a.exe" || len(r1.Data) != 3 {
		t.Errorf("1: %+v", r1)
	}
	r := s.callTool("focus_window", json.RawMessage(`{"pid":7,"process":"x.exe"}`))
	if !r.OK || f.focus[1].PID == nil || *f.focus[1].PID != 7 || *f.focus[1].Process != "x.exe" {
		t.Errorf("pid・process: %+v %v", r, f.focus)
	}
	n := len(f.focus)
	for name, args := range map[string]string{
		"なし": `{}`, "空文字列": `{"title":""}`, "空白": `{"title":"  "}`, "title が数": `{"title":1}`,
		"pid が文字列": `{"pid":"1"}`, "pid が小数": `{"pid":1.0}`, "process が数": `{"process":1}`,
		"process 空": `{"process":""}`, "未知のキー": `{"title":"a","x":1}`, "pid が負": `{"pid":-1}`,
	} {
		if r := s.callTool("focus_window", json.RawMessage(args)); r.OK || r.Code != CodeInvalidArgument || r.Message == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if len(f.focus) != n {
		t.Errorf("不正な引数で入力側を呼んでいる")
	}
}

// 入力側が返す codedError のコードを、そのまま tool の失敗にする。持たないエラーは internal。
func TestToolErrorCodes(t *testing.T) {
	for _, c := range []string{CodeNotFound, CodeFailedPrecond, CodeInvalidArgument} {
		f := &fakeInput{err: NewCodedError(c, "x")}
		s := &testServer{input: f}
		for name, args := range map[string]string{"focus_window": `{"title":"a"}`, "click": `{"x":1,"y":2}`, "press_key": `{"key":"VK_A"}`} {
			if r := s.callTool(name, json.RawMessage(args)); r.OK || r.Code != c {
				t.Errorf("%s %s: %+v", name, c, r)
			}
		}
	}
	s := &testServer{input: &fakeInput{err: errors.New("boom")}}
	if r := s.callTool("click", json.RawMessage(`{"x":1,"y":2}`)); r.Code != CodeInternal {
		t.Errorf("internal: %+v", r)
	}
}

func TestRectContains(t *testing.T) {
	r := win.Rect{Left: -1920, Top: 0, Width: 3840, Height: 1080} // 左にもう 1 枚ある
	for _, c := range []struct {
		x, y int
		in   bool
	}{
		{0, 0, true}, {-1920, 0, true}, {-1, 500, true}, {1919, 1079, true},
		{1920, 0, false}, {-1921, 0, false}, {0, 1080, false}, {0, -1, false},
	} {
		if got := rectContains(r, c.x, c.y); got != c.in {
			t.Errorf("(%d,%d)=%v", c.x, c.y, got)
		}
	}
}

type keyEv struct {
	vk uint16
	up bool
}

func TestSendCombo(t *testing.T) {
	run := func(k KeyCombo, failAt int) ([]keyEv, error) {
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
	k := KeyCombo{Mods: []uint16{0x11, 0x10}, Key: 0x41}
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
	s := &testServer{input: &fakeInput{}}
	// 負の座標は受け付ける（範囲の判定は入力側）
	if r := s.callTool("click", json.RawMessage(`{"x":-5,"y":-5}`)); !r.OK {
		t.Errorf("負の座標：%+v", r)
	}
	for _, args := range []string{`{"x":1.0,"y":2}`, `{"x":"1","y":2}`, `{"x":1e2,"y":2}`, `{"x":1,"y":2,"z":3}`, `{"x":99999999999,"y":2}`} {
		if r := s.callTool("click", json.RawMessage(args)); r.OK || r.Code != CodeInvalidArgument {
			t.Errorf("%s: %+v", args, r)
		}
	}
}

func mustJSON(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}
