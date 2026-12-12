package main

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	procSendInput    = user32.NewProc("SendInput")
	procSetCursorPos = user32.NewProc("SetCursorPos")
	procSetDPIAware  = user32.NewProc("SetProcessDPIAware")

	procEnumWindows         = user32.NewProc("EnumWindows")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procGetWindowTextLenW   = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procIsIconic            = user32.NewProc("IsIconic")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop    = user32.NewProc("BringWindowToTop")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetAncestor         = user32.NewProc("GetAncestor")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseeventfLeftDown = 0x0002
	mouseeventfLeftUp   = 0x0004
	keyeventfKeyUp      = 0x0002
)

// INPUT は 64 ビットで 40 バイト、32 ビットで 28 バイト。union のぶんの詰め物を型で合わせる。
const ptrSize = unsafe.Sizeof(uintptr(0))

type mouseInput struct {
	typ       uint32
	_         [ptrSize - 4]byte
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	extra     uintptr
}

type keyInput struct {
	typ   uint32
	_     [ptrSize - 4]byte
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

// 起動時に呼ぶ。座標を物理ピクセルで扱うため、DPI 対応にする（XP にもある API）。
func initInput() {
	if procSetDPIAware.Find() == nil {
		procSetDPIAware.Call()
	}
}

type realInput struct{}

func sendOne(p unsafe.Pointer, size uintptr) error {
	n, _, e := procSendInput.Call(1, uintptr(p), size)
	if n != 1 {
		return fmt.Errorf("SendInput が失敗した：%v", e)
	}
	return nil
}

func (realInput) Click(x, y int) error {
	if r, _, e := procSetCursorPos.Call(uintptr(x), uintptr(y)); r == 0 {
		return fmt.Errorf("SetCursorPos が失敗した：%v", e)
	}
	time.Sleep(30 * time.Millisecond)
	for _, f := range []uint32{mouseeventfLeftDown, mouseeventfLeftUp} {
		in := mouseInput{typ: inputMouse, flags: f}
		if err := sendOne(unsafe.Pointer(&in), unsafe.Sizeof(in)); err != nil {
			return err
		}
		time.Sleep(30 * time.Millisecond)
	}
	return nil
}

func sendKey(vk uint16, up bool) error {
	in := keyInput{typ: inputKeyboard, vk: vk}
	if up {
		in.flags = keyeventfKeyUp
	}
	if err := sendOne(unsafe.Pointer(&in), unsafe.Sizeof(in)); err != nil {
		return err
	}
	time.Sleep(20 * time.Millisecond)
	return nil
}

func (realInput) PressKey(k keyCombo) error {
	for _, m := range k.Mods {
		if err := sendKey(m, false); err != nil {
			return err
		}
	}
	err := sendKey(k.Key, false)
	if err == nil {
		err = sendKey(k.Key, true)
	}
	// 失敗しても修飾キーは離す
	for i := len(k.Mods) - 1; i >= 0; i-- {
		if e := sendKey(k.Mods[i], true); err == nil {
			err = e
		}
	}
	return err
}

const (
	swRestore   = 9
	gaRootOwner = 3
	vkMenu      = 0x12
)

// enumCallback は EnumWindows に渡す関数。作ったぶんは解放できないので 1 つだけ作る。
var (
	enumWins     []winInfo
	enumCallback = syscall.NewCallback(func(hwnd, lparam uintptr) uintptr {
		if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		n, _, _ := procGetWindowTextLenW.Call(hwnd)
		if n == 0 {
			return 1
		}
		buf := make([]uint16, n+1)
		got, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if got == 0 {
			return 1
		}
		enumWins = append(enumWins, winInfo{hwnd: hwnd, title: syscall.UTF16ToString(buf)})
		return 1
	})
)

func listWindows() ([]winInfo, error) {
	enumWins = nil
	if r, _, e := procEnumWindows.Call(enumCallback, 0); r == 0 {
		return nil, fmt.Errorf("EnumWindows が失敗した：%v", e)
	}
	res := enumWins
	enumWins = nil
	return res, nil
}

func rootOwner(hwnd uintptr) uintptr {
	r, _, _ := procGetAncestor.Call(hwnd, gaRootOwner)
	if r == 0 {
		return hwnd
	}
	return r
}

// isForeground は、前面のウィンドウが hwnd（またはそのルート所有者の配下）かを返す。
func isForeground(hwnd uintptr) bool {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 {
		return false
	}
	return fg == hwnd || rootOwner(fg) == rootOwner(hwnd)
}

func waitForeground(hwnd uintptr) bool {
	for i := 0; i < 10; i++ {
		if isForeground(hwnd) {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

func (realInput) FocusWindow(title string) (string, error) {
	wins, err := listWindows()
	if err != nil {
		return "", err
	}
	w, err := pickWindow(wins, title)
	if err != nil {
		return "", err
	}
	if r, _, _ := procIsIconic.Call(w.hwnd); r != 0 {
		procShowWindow.Call(w.hwnd, swRestore)
	}
	procSetForegroundWindow.Call(w.hwnd)
	if !waitForeground(w.hwnd) {
		// 前面化を断られたときは、ALT を押して離してから、もう一度出す
		sendKey(vkMenu, false)
		sendKey(vkMenu, true)
		procSetForegroundWindow.Call(w.hwnd)
		procBringWindowToTop.Call(w.hwnd)
		if !waitForeground(w.hwnd) {
			return "", fmt.Errorf("前面に出せなかった：%s", w.title)
		}
	}
	return w.title, nil
}
