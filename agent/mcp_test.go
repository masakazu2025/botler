package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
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

func run(t *testing.T, f *fakeInput, in string) []map[string]interface{} {
	t.Helper()
	var out bytes.Buffer
	s := &server{input: f}
	if err := s.serve(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var res []map[string]interface{}
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("bad line %q: %v", l, err)
		}
		res = append(res, m)
	}
	// tools/call は並列に処理するので、返事の順は入れ替わりうる。id の順に直す
	sort.SliceStable(res, func(i, j int) bool {
		a, _ := res[i]["id"].(float64)
		b, _ := res[j]["id"].(float64)
		return a < b
	})
	return res
}

func TestInitializeAndList(t *testing.T) {
	r := run(t, &fakeInput{}, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"nope"}
`)
	if len(r) != 3 {
		t.Fatalf("返事は 3 つのはず：%v", r)
	}
	if r[0]["result"].(map[string]interface{})["protocolVersion"] != "2024-11-05" {
		t.Error("protocolVersion を返していない")
	}
	tools := r[1]["result"].(map[string]interface{})["tools"].([]interface{})
	if len(tools) != 9 {
		t.Errorf("tool は 9 つ：%d 個", len(tools))
	}
	if r[2]["error"].(map[string]interface{})["code"].(float64) != -32601 {
		t.Error("-32601 のはず")
	}
}

func TestToolsCall(t *testing.T) {
	f := &fakeInput{}
	r := run(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"click","arguments":{"x":10,"y":20}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"press_key","arguments":{"key":"vk_control+VK_a"}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"press_key","arguments":{"key":"Tab"}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"click","arguments":{"x":1}}}
`)
	if len(f.clicks) != 1 || f.clicks[0] != [2]int{10, 20} {
		t.Errorf("clicks=%v", f.clicks)
	}
	if len(f.keys) != 1 || f.keys[0].Key != 'A' || len(f.keys[0].Mods) != 1 || f.keys[0].Mods[0] != 0x11 {
		t.Errorf("keys=%v", f.keys)
	}
	isErr := func(i int) bool { return r[i]["result"].(map[string]interface{})["isError"].(bool) }
	if isErr(0) || isErr(1) || !isErr(2) || !isErr(3) {
		t.Errorf("isError が合わない：%v", r)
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
	res := run(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"focus_window","arguments":{"title":"メモ"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"focus_window","arguments":{}}}
{"jsonrpc":"2.0","id":3,"method":"tools/list"}
`)
	if len(f.focus) != 1 || f.focus[0] != "メモ" {
		t.Errorf("focus: %v", f.focus)
	}
	if res[0]["result"].(map[string]interface{})["isError"] != false {
		t.Errorf("1: %v", res[0])
	}
	if res[1]["result"].(map[string]interface{})["isError"] != true {
		t.Errorf("2: %v", res[1])
	}
	if !strings.Contains(string(mustJSON(res[2])), "focus_window") {
		t.Errorf("tools/list に focus_window がない")
	}
}

func mustJSON(v interface{}) []byte {
	b, _ := json.Marshal(v)
	return b
}

func runSteps(t *testing.T, f *fakeInput, steps string) (string, bool) {
	t.Helper()
	args := `{"steps":` + steps + `}`
	r := run(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"run_steps","arguments":`+args+`}}`+"\n")
	res := r[0]["result"].(map[string]interface{})
	text := res["content"].([]interface{})[0].(map[string]interface{})["text"].(string)
	return text, res["isError"].(bool)
}

func TestRunStepsBadShape(t *testing.T) {
	long := "[" + strings.Repeat(`{"wait_ms":1},`, 100) + `{"wait_ms":1}]`
	cases := []struct{ name, steps, want string }{
		{"空", `[]`, "空"},
		{"101 個", long, "101"},
		{"配列でない", `{"click":{}}`, "配列"},
		{"null", `null`, "steps"},
		{"キー 0 個", `[{"wait_ms":1},{}]`, "2 番目"},
		{"キー 2 個", `[{"wait_ms":1,"click":{"x":1,"y":2}}]`, "1 番目"},
		{"知らないキー", `[{"wait_ms":1},{"wait_ms":1},{"drag":1}]`, "3 番目"},
		{"オブジェクトでない", `[1]`, "1 番目"},
		{"click の型", `[{"click":{"x":"a","y":2}}]`, "click"},
		{"click の欠け", `[{"click":{"x":1}}]`, "click"},
		{"press_key の型", `[{"press_key":5}]`, "press_key"},
		{"press_key の名前", `[{"wait_ms":1},{"press_key":"Tab"}]`, "2 番目"},
		{"focus_window の型", `[{"focus_window":1}]`, "focus_window"},
		{"focus_window が空", `[{"focus_window":" "}]`, "空"},
		{"wait_ms が負", `[{"wait_ms":-1}]`, "0〜10000"},
		{"wait_ms が大きい", `[{"wait_ms":10001}]`, "0〜10000"},
		{"wait_ms が小数", `[{"wait_ms":1.5}]`, "整数"},
	}
	for _, c := range cases {
		f := &fakeInput{}
		text, isErr := runSteps(t, f, c.steps)
		if !isErr || !strings.Contains(text, c.want) || !strings.Contains(text, "実行していない") {
			t.Errorf("%s：isErr=%v text=%q", c.name, isErr, text)
		}
		if len(f.clicks)+len(f.keys)+len(f.focus) != 0 {
			t.Errorf("%s：形がおかしいのに実行した", c.name)
		}
	}
	// 前の手順が正しくても、後ろがおかしければ一つも実行しない
	f := &fakeInput{}
	runSteps(t, f, `[{"click":{"x":1,"y":2}},{"press_key":"zzz"}]`)
	if len(f.clicks) != 0 {
		t.Error("click を実行してしまった")
	}
}

func TestRunStepsOK(t *testing.T) {
	f := &fakeInput{}
	text, isErr := runSteps(t, f, `[{"focus_window":"もどき"},{"click":{"x":10,"y":20}},{"wait_ms":0},{"press_key":"VK_CONTROL+VK_A"}]`)
	if isErr || !strings.Contains(text, "4 個の手順をすべて実行した") || !strings.Contains(text, "focused T:もどき") {
		t.Errorf("isErr=%v text=%q", isErr, text)
	}
	if len(f.focus) != 1 || len(f.clicks) != 1 || len(f.keys) != 1 {
		t.Errorf("focus=%v clicks=%v keys=%v", f.focus, f.clicks, f.keys)
	}
}

func TestRunStepsWait(t *testing.T) {
	var slept []time.Duration
	f := &fakeInput{}
	s := &server{input: f, sleep: func(d time.Duration) { slept = append(slept, d) }}
	res := s.runSteps([]byte(`{"steps":[{"wait_ms":200},{"wait_ms":0}]}`))
	if res["isError"].(bool) || len(slept) != 2 || slept[0] != 200*time.Millisecond || slept[1] != 0 {
		t.Errorf("slept=%v res=%v", slept, res)
	}
}

type failInput struct {
	fakeInput
	failClick bool
}

func (f *failInput) Click(x, y int) error {
	if f.failClick {
		return fmt.Errorf("だめ")
	}
	return f.fakeInput.Click(x, y)
}

func (f *failInput) FocusWindow(title string) (string, error) {
	return "", fmt.Errorf("見つからない：%q", title)
}

func TestRunStepsStopsOnFailure(t *testing.T) {
	f := &failInput{failClick: true}
	s := &server{input: f}
	res := s.runSteps([]byte(`{"steps":[{"press_key":"VK_A"},{"click":{"x":1,"y":2}},{"press_key":"VK_B"}]}`))
	text := res["content"].([]interface{})[0].(map[string]interface{})["text"].(string)
	if !res["isError"].(bool) || !strings.Contains(text, "2 番目") || !strings.Contains(text, "だめ") ||
		!strings.Contains(text, `"x": 1`) || !strings.Contains(text, "済んだ手順：1 個") {
		t.Errorf("text=%q", text)
	}
	if len(f.keys) != 1 {
		t.Errorf("失敗のあとも実行した：keys=%v", f.keys)
	}

	f2 := &failInput{}
	s = &server{input: f2}
	res = s.runSteps([]byte(`{"steps":[{"focus_window":"x"},{"press_key":"VK_B"}]}`))
	text = res["content"].([]interface{})[0].(map[string]interface{})["text"].(string)
	if !res["isError"].(bool) || !strings.Contains(text, "1 番目") || !strings.Contains(text, "済んだ手順：0 個") || len(f2.keys) != 0 {
		t.Errorf("text=%q", text)
	}
}
