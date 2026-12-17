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

	procEnumWindows        = user32.NewProc("EnumWindows")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procGetWindowTextLenW  = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW     = user32.NewProc("GetWindowTextW")
	procIsIconic           = user32.NewProc("IsIconic")
	procShowWindowAsync    = user32.NewProc("ShowWindowAsync")
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
	procMonitorFromPoint   = user32.NewProc("MonitorFromPoint")

	procCreateSnapshot      = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32First      = kernel32.NewProc("Process32FirstW")
	procProcess32Next       = kernel32.NewProc("Process32NextW")
	procCloseHandle         = kernel32.NewProc("CloseHandle")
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

// virtualScreen は仮想スクリーン（全モニターを合わせた範囲）。
func virtualScreen() (rect, error) {
	m := func(i uintptr) int { r, _, _ := procGetSystemMetrics.Call(i); return int(int32(r)) }
	r := rect{left: m(smXVirtualScreen), top: m(smYVirtualScreen), width: m(smCXVirtualScreen), height: m(smCYVirtualScreen)}
	if r.width <= 0 || r.height <= 0 {
		return r, fmt.Errorf("仮想スクリーンの大きさが取れなかった")
	}
	return r, nil
}

// onMonitor は (x, y) がどれかのモニターの上か。MonitorFromPoint（MONITOR_DEFAULTTONULL）で確かめる。
// POINT は値で渡すので、amd64 では 1 つの 64 ビット、386 では 2 つの 32 ビットの引数になる。
func onMonitor(x, y int) bool {
	var r uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		r, _, _ = procMonitorFromPoint.Call(uintptr(uint32(int32(x)))|uintptr(uint32(int32(y)))<<32, monitorDefaultToNull)
	} else {
		r, _, _ = procMonitorFromPoint.Call(uintptr(int32(x)), uintptr(int32(y)), monitorDefaultToNull)
	}
	return r != 0
}

func (realInput) Click(x, y int) error {
	vs, err := virtualScreen()
	if err != nil {
		return err
	}
	if !vs.contains(x, y) {
		return newCodedError(codeInvalidArgument, "座標 (%d, %d) が画面の外：x は %d〜%d、y は %d〜%d", x, y, vs.left, vs.left+vs.width-1, vs.top, vs.top+vs.height-1)
	}
	// 仮想スクリーンは全モニターを囲む長方形なので、大きさや位置の違うモニターの間に隙間ができる
	if !onMonitor(x, y) {
		return newCodedError(codeInvalidArgument, "座標 (%d, %d) にモニターがない（モニターの間の隙間）", x, y)
	}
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

func (realInput) PressKey(k keyCombo) error { return sendCombo(k, sendKey) }

const (
	th32csSnapProcess    = 0x2
	monitorDefaultToNull = 0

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
		var pid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		enumWins = append(enumWins, winInfo{hwnd: hwnd, title: syscall.UTF16ToString(buf), pid: int(pid)})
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
	names := processNames() // 取れなくても、process を指定しないかぎり困らない
	for i := range res {
		res[i].process = names[res[i].pid]
	}
	return res, nil
}

type processEntry struct {
	size      uint32
	usage     uint32
	pid       uint32
	heapID    uintptr
	moduleID  uint32
	threads   uint32
	parentPID uint32
	priClass  int32
	flags     uint32
	exeFile   [260]uint16
}

// processNames は、プロセス ID から実行ファイル名への対応。
func processNames() map[int]string {
	names := map[int]string{}
	h, _, _ := procCreateSnapshot.Call(th32csSnapProcess, 0)
	if h == 0 || h == ^uintptr(0) {
		return names
	}
	defer procCloseHandle.Call(h)
	var e processEntry
	e.size = uint32(unsafe.Sizeof(e))
	r, _, _ := procProcess32First.Call(h, uintptr(unsafe.Pointer(&e)))
	for r != 0 {
		names[int(e.pid)] = syscall.UTF16ToString(e.exeFile[:])
		r, _, _ = procProcess32Next.Call(h, uintptr(unsafe.Pointer(&e)))
	}
	return names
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

func (realInput) FocusWindow(q focusQuery) (focusResult, error) {
	if err := q.validate(); err != nil {
		return focusResult{}, err
	}
	wins, err := listWindows()
	if err != nil {
		return focusResult{}, err
	}
	w, err := pickWindow(wins, q)
	if err != nil {
		return focusResult{}, err
	}
	if r, _, _ := procIsIconic.Call(w.hwnd); r != 0 {
		procShowWindowAsync.Call(w.hwnd, swRestore)
	}
	procSetForegroundWindow.Call(w.hwnd)
	if !waitForeground(w.hwnd) {
		// 前面化を断られたときは、ALT を押して離してから、もう一度出す
		sendKey(vkMenu, false)
		sendKey(vkMenu, true)
		procSetForegroundWindow.Call(w.hwnd)
		procBringWindowToTop.Call(w.hwnd)
		if !waitForeground(w.hwnd) {
			return focusResult{}, newCodedError(codeFailedPrecond, "前面に出せなかった：%s", w.title)
		}
	}
	return focusResult{Title: w.title, PID: w.pid, Process: w.process}, nil
}
