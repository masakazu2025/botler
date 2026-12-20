package win

import (
	"fmt"
	"unsafe"
)

var (
	procSendInput    = user32.NewProc("SendInput")
	procSetCursorPos = user32.NewProc("SetCursorPos")
	procSetDPIAware  = user32.NewProc("SetProcessDPIAware")

	procMonitorFromPoint = user32.NewProc("MonitorFromPoint")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseeventfLeftDown = 0x0002
	mouseeventfLeftUp   = 0x0004
	keyeventfKeyUp      = 0x0002

	monitorDefaultToNull = 0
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

// Rect は座標の範囲（左上と大きさ）。
type Rect struct{ Left, Top, Width, Height int }

// Init は起動時に呼ぶ。座標を物理ピクセルで扱うため、DPI 対応にする（XP にもある API）。
func Init() {
	if procSetDPIAware.Find() == nil {
		procSetDPIAware.Call()
	}
}

func sendOne(p unsafe.Pointer, size uintptr) error {
	n, _, e := procSendInput.Call(1, uintptr(p), size)
	if n != 1 {
		return fmt.Errorf("SendInput が失敗した：%v", e)
	}
	return nil
}

// VirtualScreen は仮想スクリーン（全モニターを合わせた範囲）。
func VirtualScreen() (Rect, error) {
	m := func(i uintptr) int { r, _, _ := procGetSystemMetrics.Call(i); return int(int32(r)) }
	r := Rect{Left: m(smXVirtualScreen), Top: m(smYVirtualScreen), Width: m(smCXVirtualScreen), Height: m(smCYVirtualScreen)}
	if r.Width <= 0 || r.Height <= 0 {
		return r, fmt.Errorf("仮想スクリーンの大きさが取れなかった")
	}
	return r, nil
}

// OnMonitor は (x, y) がどれかのモニターの上か。MonitorFromPoint（MONITOR_DEFAULTTONULL）で確かめる。
// POINT は値で渡すので、amd64 では 1 つの 64 ビット、386 では 2 つの 32 ビットの引数になる。
func OnMonitor(x, y int) bool {
	var r uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		r, _, _ = procMonitorFromPoint.Call(uintptr(uint32(int32(x)))|uintptr(uint32(int32(y)))<<32, monitorDefaultToNull)
	} else {
		r, _, _ = procMonitorFromPoint.Call(uintptr(int32(x)), uintptr(int32(y)), monitorDefaultToNull)
	}
	return r != 0
}

// SetCursorPos はカーソルを (x, y) に動かす。
func SetCursorPos(x, y int) error {
	if r, _, e := procSetCursorPos.Call(uintptr(x), uintptr(y)); r == 0 {
		return fmt.Errorf("SetCursorPos が失敗した：%v", e)
	}
	return nil
}

// MouseLeft は左ボタンを押す（up が true なら離す）。SendInput 1 回だけ。
func MouseLeft(up bool) error {
	f := uint32(mouseeventfLeftDown)
	if up {
		f = mouseeventfLeftUp
	}
	in := mouseInput{typ: inputMouse, flags: f}
	return sendOne(unsafe.Pointer(&in), unsafe.Sizeof(in))
}

// SendKey はキー vk（仮想キーコード）を押す（up が true なら離す）。SendInput 1 回だけ。
func SendKey(vk uint16, up bool) error {
	in := keyInput{typ: inputKeyboard, vk: vk}
	if up {
		in.flags = keyeventfKeyUp
	}
	return sendOne(unsafe.Pointer(&in), unsafe.Sizeof(in))
}
