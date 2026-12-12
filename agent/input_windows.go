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
