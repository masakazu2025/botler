package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"unsafe"
)

type fakeInput struct {
	clicks [][2]int
	keys   []keyCombo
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
	if len(tools) != 2 {
		t.Errorf("tool は 2 つ：%v", tools)
	}
	if r[2]["error"].(map[string]interface{})["code"].(float64) != -32601 {
		t.Error("-32601 のはず")
	}
}

func TestToolsCall(t *testing.T) {
	f := &fakeInput{}
	r := run(t, f, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"click","arguments":{"x":10,"y":20}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"press_key","arguments":{"key":"Ctrl+a"}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"press_key","arguments":{"key":"Foo"}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"click","arguments":{"x":1}}}
`)
	if len(f.clicks) != 1 || f.clicks[0] != [2]int{10, 20} {
		t.Errorf("clicks=%v", f.clicks)
	}
	if len(f.keys) != 1 || f.keys[0].Key != 'A' || len(f.keys[0].Mods) != 1 || f.keys[0].Mods[0] != vkCtrl {
		t.Errorf("keys=%v", f.keys)
	}
	isErr := func(i int) bool { return r[i]["result"].(map[string]interface{})["isError"].(bool) }
	if isErr(0) || isErr(1) || !isErr(2) || !isErr(3) {
		t.Errorf("isError が合わない：%v", r)
	}
}

func TestParseKey(t *testing.T) {
	cases := map[string]uint16{
		"T": 'T', "t": 'T', "3": '3', "Tab": vkTab, "Enter": vkReturn, "Escape": vkEscape,
		"Backspace": vkBack, "Delete": vkDelete, "Left": vkLeft, "Down": vkDown, "Space": vkSpace,
	}
	for s, want := range cases {
		c, err := parseKey(s)
		if err != nil || c.Key != want || len(c.Mods) != 0 {
			t.Errorf("%q: %v %v", s, c, err)
		}
	}
	c, err := parseKey("Ctrl+Shift+Tab")
	if err != nil || len(c.Mods) != 2 || c.Mods[0] != vkCtrl || c.Mods[1] != vkShift || c.Key != vkTab {
		t.Errorf("combo: %v %v", c, err)
	}
	c, err = parseKey("Win+R")
	if err != nil || len(c.Mods) != 1 || c.Mods[0] != 0x5B || c.Key != 'R' {
		t.Errorf("Win+R: %v %v", c, err)
	}
	c, err = parseKey("WIN+r")
	if err != nil || len(c.Mods) != 1 || c.Mods[0] != vkLWin || c.Key != 'R' {
		t.Errorf("WIN+r: %v %v", c, err)
	}
	for _, bad := range []string{"", "Foo", "Ctrl+", "Meta+A", "ab"} {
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
