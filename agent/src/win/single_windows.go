package win

import (
	"syscall"
	"unsafe"
)

const errorAlreadyExists = 183

var (
	procCreateMutexW = kernel32.NewProc("CreateMutexW")

	// singleMutex はプロセスが終わるまで持つ（GC に回収させない）。
	singleMutex uintptr
)

// AcquireSingle は、同じログオンセッションで最初の Agent なら true を返す。
func AcquireSingle() bool {
	name, err := syscall.UTF16PtrFromString(`Local\botler-agent`)
	if err != nil {
		return true
	}
	h, _, e := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return true // 作れないときは止めない
	}
	singleMutex = h
	if errno, ok := e.(syscall.Errno); ok && errno == errorAlreadyExists {
		return false
	}
	return true
}
