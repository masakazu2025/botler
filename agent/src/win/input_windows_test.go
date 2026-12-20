package win

import (
	"testing"
	"unsafe"
)

func TestInputSize(t *testing.T) {
	want := uintptr(28)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		want = 40
	}
	if unsafe.Sizeof(mouseInput{}) != want || unsafe.Sizeof(keyInput{}) != want {
		t.Errorf("INPUT の大きさ：mouse=%d key=%d want=%d", unsafe.Sizeof(mouseInput{}), unsafe.Sizeof(keyInput{}), want)
	}
}
