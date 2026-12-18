package win

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procEnumWindows        = user32.NewProc("EnumWindows")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procGetWindowTextLenW  = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW     = user32.NewProc("GetWindowTextW")
	procIsIconic           = user32.NewProc("IsIconic")
	procShowWindowAsync    = user32.NewProc("ShowWindowAsync")
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")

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
	th32csSnapProcess = 0x2

	swRestore   = 9
	gaRootOwner = 3
)

// Window はトップレベルのウィンドウ 1 つ。HWND は Windows が付けた番号。
type Window struct {
	HWND    uintptr
	Title   string
	PID     int
	Process string // 実行ファイル名。分からなければ空
}

// enumCallback は EnumWindows に渡す関数。作ったぶんは解放できないので 1 つだけ作る。
var (
	enumMu       sync.Mutex
	enumWins     []Window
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
		enumWins = append(enumWins, Window{HWND: hwnd, Title: syscall.UTF16ToString(buf), PID: int(pid)})
		return 1
	})
)

// ListWindows は、見えていてタイトルが空でないトップレベルのウィンドウを返す。
func ListWindows() ([]Window, error) {
	enumMu.Lock()
	enumWins = nil
	if r, _, e := procEnumWindows.Call(enumCallback, 0); r == 0 {
		enumMu.Unlock()
		return nil, fmt.Errorf("EnumWindows が失敗した：%v", e)
	}
	res := enumWins
	enumWins = nil
	enumMu.Unlock()
	names := processNames() // 取れなくても、process を指定しないかぎり困らない
	for i := range res {
		res[i].Process = names[res[i].PID]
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

// IsIconic は最小化されているか。
func IsIconic(h uintptr) bool {
	r, _, _ := procIsIconic.Call(h)
	return r != 0
}

// Restore は最小化を元に戻す（ShowWindowAsync SW_RESTORE）。
func Restore(h uintptr) { procShowWindowAsync.Call(h, swRestore) }

// SetForeground は SetForegroundWindow を 1 回呼ぶ。断られることがある。
func SetForeground(h uintptr) { procSetForegroundWindow.Call(h) }

// BringToTop は BringWindowToTop を 1 回呼ぶ。
func BringToTop(h uintptr) { procBringWindowToTop.Call(h) }

func rootOwner(hwnd uintptr) uintptr {
	r, _, _ := procGetAncestor.Call(hwnd, gaRootOwner)
	if r == 0 {
		return hwnd
	}
	return r
}

// IsForeground は、前面のウィンドウが h（またはそのルート所有者の配下）かを返す。
func IsForeground(h uintptr) bool {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 {
		return false
	}
	return fg == h || rootOwner(fg) == rootOwner(h)
}
