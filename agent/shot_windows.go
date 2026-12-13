package main

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

var (
	gdi32                  = syscall.NewLazyDLL("gdi32.dll")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procBitBlt             = gdi32.NewProc("BitBlt")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procGdiFlush           = gdi32.NewProc("GdiFlush")
)

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79
	srcCopy           = 0x00CC0020
	dibRGBColors      = 0
)

// bitmapInfoHeader は BITMAPINFOHEADER（40 バイト）。32 ビット色は色表が要らないので、これだけで足りる。
type bitmapInfoHeader struct {
	size          uint32
	width, height int32
	planes, bits  uint16
	compression   uint32
	sizeImage     uint32
	xPels, yPels  int32
	clrUsed       uint32
	clrImportant  uint32
}

// realShooter は GDI（BitBlt・CreateDIBSection。XP にもある）で仮想スクリーン全体を撮る。
// DC と DIB セクション（32bpp・トップダウン）は連射のあいだ使い回し、大きさが変わったときだけ作り直す。
type realShooter struct {
	mu       sync.Mutex
	w, h     int
	mem, bmp uintptr
	old      uintptr
	bits     unsafe.Pointer // DIB のメモリ
}

var theShooter = &autoShooter{gdi: &realShooter{}}

// release は使い回している DC とビットマップを解放する（mu を持って呼ぶ）。
func (s *realShooter) release() {
	if s.mem != 0 {
		procSelectObject.Call(s.mem, s.old)
		procDeleteObject.Call(s.bmp)
		procDeleteDC.Call(s.mem)
	}
	s.mem, s.bmp, s.old, s.bits, s.w, s.h = 0, 0, 0, nil, 0, 0
}

// ensure は w x h の DIB セクションを持った DC を用意する（mu を持って呼ぶ）。
func (s *realShooter) ensure(screen uintptr, w, h int) error {
	if s.mem != 0 && s.w == w && s.h == h {
		return nil
	}
	s.release()
	mem, _, e := procCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return fmt.Errorf("CreateCompatibleDC が失敗した：%v", e)
	}
	hdr := bitmapInfoHeader{size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), width: int32(w), height: -int32(h), planes: 1, bits: 32}
	var bits unsafe.Pointer
	bmp, _, e := procCreateDIBSection.Call(screen, uintptr(unsafe.Pointer(&hdr)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		procDeleteDC.Call(mem)
		return fmt.Errorf("CreateDIBSection が失敗した：%v", e)
	}
	old, _, _ := procSelectObject.Call(mem, bmp)
	s.mem, s.bmp, s.old, s.bits, s.w, s.h = mem, bmp, old, bits, w, h
	return nil
}

func (s *realShooter) Grab() (*rawShot, error) {
	m := func(i uintptr) int32 { r, _, _ := procGetSystemMetrics.Call(i); return int32(r) }
	x, y, w, h := m(smXVirtualScreen), m(smYVirtualScreen), m(smCXVirtualScreen), m(smCYVirtualScreen)
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("画面の大きさが取れない（%d x %d）", w, h)
	}
	screen, _, e := procGetDC.Call(0)
	if screen == 0 {
		return nil, fmt.Errorf("GetDC が失敗した：%v", e)
	}
	defer procReleaseDC.Call(0, screen)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensure(screen, int(w), int(h)); err != nil {
		return nil, err
	}
	r, _, e := procBitBlt.Call(s.mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(x), uintptr(y), srcCopy)
	if r == 0 {
		return nil, fmt.Errorf("BitBlt が失敗した：%v", e)
	}
	procGdiFlush.Call() // 描き終えてから、メモリを読む
	n := int(w) * int(h) * 4
	pix := make([]byte, n)
	copy(pix, (*[1 << 30]byte)(s.bits)[:n:n])
	return &rawShot{w: int(w), h: int(h), pix: pix, method: methodGDI}, nil
}

// Encode は生のデータを PNG にして w に書く。raw は書き換える。
func (*realShooter) Encode(raw *rawShot, w io.Writer) error {
	pix := raw.pix
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+2], pix[i+3] = pix[i+2], pix[i], 255
	}
	img := &image.RGBA{Pix: pix, Stride: raw.w * 4, Rect: image.Rect(0, 0, raw.w, raw.h)}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	return enc.Encode(w, img)
}

func (s *realShooter) Save(raw *rawShot, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = s.Encode(raw, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return fmt.Errorf("PNG を書けない：%v", err)
	}
	return nil
}
