package tools

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"botler/agent/src/win"
)

// fakeWin は winAPI の偽物。呼ばれた順を calls に残す。
type fakeWin struct {
	calls []string

	screen    win.Rect
	screenErr error
	monitors  []win.Rect // OnMonitor が true を返す範囲
	windows   []win.Window
	listErr   error

	iconic     bool
	fgAfter    int // SetForeground を何回呼んだら前面になるか（0 は前面にならない）
	fgCalls    int
	failSendAt int // SendKey の何回目で失敗するか（0 は失敗しない）
	sendCalls  int
	cursorErr  error
	mouseErr   error
	foreground bool
}

func (f *fakeWin) rec(format string, a ...interface{}) {
	f.calls = append(f.calls, fmt.Sprintf(format, a...))
}

func (f *fakeWin) VirtualScreen() (win.Rect, error) { return f.screen, f.screenErr }
func (f *fakeWin) OnMonitor(x, y int) bool {
	for _, m := range f.monitors {
		if rectContains(m, x, y) {
			return true
		}
	}
	return false
}
func (f *fakeWin) SetCursorPos(x, y int) error { f.rec("cursor %d,%d", x, y); return f.cursorErr }
func (f *fakeWin) MouseLeft(up bool) error {
	f.rec("mouse up=%v", up)
	return f.mouseErr
}
func (f *fakeWin) SendKey(vk uint16, up bool) error {
	f.sendCalls++
	f.rec("key 0x%x up=%v", vk, up)
	if f.sendCalls == f.failSendAt {
		return errors.New("fail")
	}
	return nil
}
func (f *fakeWin) ListWindows() ([]win.Window, error) { return f.windows, f.listErr }
func (f *fakeWin) IsIconic(h uintptr) bool            { return f.iconic }
func (f *fakeWin) Restore(h uintptr)                  { f.rec("restore %d", h); f.iconic = false }
func (f *fakeWin) SetForeground(h uintptr) {
	f.fgCalls++
	f.rec("setfg %d", h)
	if f.fgAfter > 0 && f.fgCalls >= f.fgAfter {
		f.foreground = true
	}
}
func (f *fakeWin) BringToTop(h uintptr) {
	f.rec("top %d", h)
}
func (f *fakeWin) IsForeground(h uintptr) bool { return f.foreground }

// testWaits は config の既定値と同じ待ち。
var testWaits = InputWaits{ClickWait: 30 * time.Millisecond, KeyWait: 20 * time.Millisecond, ForegroundTries: 10, ForegroundTryWait: 50 * time.Millisecond}

// newRealInput は待たない realInput。待ちは waits に残す。
func newRealInput(f *fakeWin) (realInput, *[]time.Duration) {
	var waits []time.Duration
	return realInput{w: f, waits: testWaits, sleep: func(d time.Duration) { waits = append(waits, d) }}, &waits
}

func twoMonitors() *fakeWin {
	// 左 1920x1080 と右 1920x1080 が、上の高さをそろえずに並び、右の下に隙間ができる
	return &fakeWin{
		screen:   win.Rect{Left: 0, Top: 0, Width: 3840, Height: 1080},
		monitors: []win.Rect{{Left: 0, Top: 0, Width: 1920, Height: 1080}, {Left: 1920, Top: 0, Width: 1920, Height: 600}},
	}
}

func TestRealInputClick(t *testing.T) {
	// 画面の外：invalid_argument で、何も送らない
	f := twoMonitors()
	in, _ := newRealInput(f)
	err := in.Click(4000, 10)
	if ce, ok := err.(*CodedError); !ok || ce.Code != CodeInvalidArgument || !strings.Contains(ce.Msg, "画面の外") {
		t.Errorf("画面の外：%v", err)
	}
	if len(f.calls) != 0 {
		t.Errorf("外のときは何も送らない：%v", f.calls)
	}
	// モニターの隙間：invalid_argument で、何も送らない
	err = in.Click(3000, 900)
	if ce, ok := err.(*CodedError); !ok || ce.Code != CodeInvalidArgument || !strings.Contains(ce.Msg, "隙間") {
		t.Errorf("隙間：%v", err)
	}
	if len(f.calls) != 0 {
		t.Errorf("隙間のときは何も送らない：%v", f.calls)
	}
	// 正常：SetCursorPos → 押す → 離す。それぞれのあとに 30ms 待つ
	in, waits := newRealInput(f)
	if err := in.Click(100, 200); err != nil {
		t.Fatal(err)
	}
	want := []string{"cursor 100,200", "mouse up=false", "mouse up=true"}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("順：%v", f.calls)
	}
	if len(*waits) != 3 {
		t.Errorf("待ち：%v", *waits)
	}
	// 仮想スクリーンが取れない
	f = twoMonitors()
	f.screenErr = errors.New("no screen")
	in, _ = newRealInput(f)
	if err := in.Click(1, 1); err == nil {
		t.Error("仮想スクリーンのエラーが返らない")
	}
	// SetCursorPos の失敗では押さない
	f = twoMonitors()
	f.cursorErr = errors.New("cursor")
	in, _ = newRealInput(f)
	if err := in.Click(1, 1); err == nil || len(f.calls) != 1 {
		t.Errorf("SetCursorPos の失敗：%v %v", err, f.calls)
	}
	// 押すのに失敗したら離さない
	f = twoMonitors()
	f.mouseErr = errors.New("mouse")
	in, _ = newRealInput(f)
	if err := in.Click(1, 1); err == nil || len(f.calls) != 2 {
		t.Errorf("押すのに失敗：%v %v", err, f.calls)
	}
}

func TestRealInputPressKey(t *testing.T) {
	k := KeyCombo{Mods: []uint16{0x11, 0x10}, Key: 0x41}
	f := &fakeWin{}
	in, waits := newRealInput(f)
	if err := in.PressKey(k); err != nil {
		t.Fatal(err)
	}
	want := []string{"key 0x11 up=false", "key 0x10 up=false", "key 0x41 up=false", "key 0x41 up=true", "key 0x10 up=true", "key 0x11 up=true"}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("順：%v", f.calls)
	}
	if len(*waits) != 6 || (*waits)[0] != 20*time.Millisecond {
		t.Errorf("キーごとに 20ms 待つ：%v", *waits)
	}
	// 2 つ目の修飾キーで失敗：押したものを逆順で離し、本体は押さない
	f = &fakeWin{failSendAt: 2}
	in, _ = newRealInput(f)
	if err := in.PressKey(k); err == nil {
		t.Error("失敗が返らない")
	}
	want = []string{"key 0x11 up=false", "key 0x10 up=false", "key 0x10 up=true", "key 0x11 up=true"}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("途中で失敗：%v", f.calls)
	}
}

func TestRealInputFocusWindow(t *testing.T) {
	wins := []win.Window{{HWND: 7, Title: "Notepad - a", PID: 10, Process: "notepad.exe"}, {HWND: 8, Title: "Calc", PID: 11, Process: "calc.exe"}}
	title := "notepad"
	q := FocusQuery{Title: &title}

	// 最小化なら Restore してから前面に出す
	f := &fakeWin{windows: wins, iconic: true, fgAfter: 1}
	in, _ := newRealInput(f)
	r, err := in.FocusWindow(q)
	if err != nil || r.Title != "Notepad - a" || r.PID != 10 || r.Process != "notepad.exe" {
		t.Fatalf("%+v %v", r, err)
	}
	if want := []string{"restore 7", "setfg 7"}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("最小化：%v", f.calls)
	}
	// 最小化でなければ Restore しない
	f = &fakeWin{windows: wins, fgAfter: 1}
	in, _ = newRealInput(f)
	if _, err := in.FocusWindow(q); err != nil || !reflect.DeepEqual(f.calls, []string{"setfg 7"}) {
		t.Errorf("通常：%v %v", f.calls, err)
	}
	// 断られたら ALT を押して離し、もう一度 SetForeground と BringToTop
	f = &fakeWin{windows: wins, fgAfter: 2}
	in, waits := newRealInput(f)
	if _, err := in.FocusWindow(q); err != nil {
		t.Fatal(err)
	}
	want := []string{"setfg 7", "key 0x12 up=false", "key 0x12 up=true", "setfg 7", "top 7"}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("やり直し：%v", f.calls)
	}
	if len(*waits) < 10 {
		t.Errorf("最初の 10 回の確かめで待つはず：%d", len(*waits))
	}
	// それでも駄目なら failed_precondition
	f = &fakeWin{windows: wins}
	in, _ = newRealInput(f)
	_, err = in.FocusWindow(q)
	if ce, ok := err.(*CodedError); !ok || ce.Code != CodeFailedPrecond || !strings.Contains(ce.Msg, "前面に出せなかった：Notepad - a") {
		t.Errorf("前面に出せない：%v", err)
	}
	// 一致なしは not_found（前面化には進まない）
	none := "zzz"
	f = &fakeWin{windows: wins}
	in, _ = newRealInput(f)
	if _, err := in.FocusWindow(FocusQuery{Title: &none}); err == nil || len(f.calls) != 0 {
		t.Errorf("一致なし：%v %v", err, f.calls)
	}
}
