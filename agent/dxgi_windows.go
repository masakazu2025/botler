package main

import (
	"fmt"
	"io"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// DXGI Desktop Duplication（Windows 8 から）。cgo を使わず、DLL は遅延ロード、COM は vtable を直接呼ぶ。
// XP などでは DLL や関数がないので、使えないとして GDI に戻る。

var (
	d3d11DLL               = syscall.NewLazyDLL("d3d11.dll")
	dxgiDLL                = syscall.NewLazyDLL("dxgi.dll")
	procD3D11CreateDevice  = d3d11DLL.NewProc("D3D11CreateDevice")
	procCreateDXGIFactory1 = dxgiDLL.NewProc("CreateDXGIFactory1")
)

type guid struct {
	d1 uint32
	d2 uint16
	d3 uint16
	d4 [8]byte
}

var (
	iidFactory   = guid{0x770aae78, 0xf26f, 0x4dba, [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	iidOutput1   = guid{0x00cddea8, 0x939b, 0x4b83, [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}}
	iidTexture2D = guid{0x6f15aaf2, 0xd208, 0x4e89, [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
)

// vtable の番号
const (
	vtRelease = 2
	// IDXGIFactory1（EnumAdapters1）
	vtFactoryEnumAdapters = 12
	// IDXGIAdapter
	vtAdapterEnumOutputs = 7
	// IDXGIOutput
	vtOutputGetDesc = 7
	// IDXGIOutput1
	vtOutput1DuplicateOutput = 22
	// IDXGIOutputDuplication
	vtDupAcquireNextFrame = 8
	vtDupReleaseFrame     = 14
	// ID3D11Device
	vtDeviceCreateTexture2D = 5
	// ID3D11DeviceContext
	vtCtxMap          = 14
	vtCtxUnmap        = 15
	vtCtxCopyResource = 47
	// ID3D11Texture2D
	vtTexGetDesc = 10
)

const (
	dxgiFormatB8G8R8A8 = 87
	d3d11SDKVersion    = 7
	d3d11BGRASupport   = 0x20
	d3dDriverUnknown   = 0
	usageStaging       = 3
	cpuAccessRead      = 0x20000
	mapRead            = 1
)

type outputDesc struct {
	deviceName [32]uint16
	rect       [4]int32
	attached   int32
	rotation   uint32
	monitor    uintptr
}

type texDesc struct {
	width, height, mipLevels, arraySize, format uint32
	sampleCount, sampleQuality                  uint32
	usage, bindFlags, cpuAccess, miscFlags      uint32
}

type frameInfo struct {
	lastPresentTime, lastMouseUpdateTime int64
	accumulatedFrames                    uint32
	rectsCoalesced, protectedMasked      int32
	pointerX, pointerY                   int32
	pointerVisible                       int32
	totalMetadata, pointerShape          uint32
}

type mappedRes struct {
	data       unsafe.Pointer
	rowPitch   uint32
	depthPitch uint32
}

// ptrOf は COM のアドレス（uintptr）をポインターにする（vet の unsafe.Pointer の注意を避ける）。
func ptrOf(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

// vcall は COM オブジェクト obj の idx 番目のメソッドを呼ぶ。戻りは HRESULT。
func vcall(obj uintptr, idx uintptr, args ...uintptr) uint32 {
	vt := *(*uintptr)(ptrOf(obj))
	fn := *(*uintptr)(ptrOf(vt + idx*unsafe.Sizeof(uintptr(0))))
	var a [9]uintptr
	a[0] = obj
	copy(a[1:], args)
	r, _, _ := syscall.Syscall9(fn, uintptr(len(args)+1), a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7], a[8])
	return uint32(r)
}

func comRelease(obj uintptr) {
	if obj != 0 {
		vcall(obj, vtRelease)
	}
}

// dxScratch は COM に渡す出力用の領域。スタックが動いても壊れないよう、ヒープに置いて使い回す（mu を持って使う）。
type dxScratch struct {
	obj1, obj2 uintptr
	od         outputDesc
	td, td2    texDesc
	fi         frameInfo
	mp         mappedRes
	dev, ctx   uintptr
}

// dxDevice は 1 つのアダプターの D3D11 デバイスと、そのコンテキスト。
type dxDevice struct{ dev, ctx uintptr }

// dxOutputPlane は 1 つの出力の Desktop Duplication。
type dxOutputPlane struct {
	sc       *dxScratch
	dev      *dxDevice
	dup      uintptr
	rect     dxRect
	staging  uintptr
	sw, sh   uint32
	released bool
}

func (p *dxOutputPlane) Rect() dxRect { return p.rect }

func (p *dxOutputPlane) releaseStaging() {
	comRelease(p.staging)
	p.staging, p.sw, p.sh = 0, 0, 0
}

func (p *dxOutputPlane) Acquire(timeoutMS uint32, have bool) (dxImage, uint32) {
	sc := p.sc
	sc.obj1 = 0
	if hr := vcall(p.dup, vtDupAcquireNextFrame, uintptr(timeoutMS), uintptr(unsafe.Pointer(&sc.fi)), uintptr(unsafe.Pointer(&sc.obj1))); hr != 0 {
		return dxImage{}, hr
	}
	res := sc.obj1
	if sc.fi.lastPresentTime == 0 {
		// マウスだけの更新（have のとき：画面は変わっていない）、または作った直後の中身のない面
		// （!have のとき：まだデスクトップの画像が入っていない。使わず、呼ぶ側が受け取り直す）
		comRelease(res)
		vcall(p.dup, vtDupReleaseFrame)
		return dxImage{}, 0
	}
	sc.obj2 = 0
	hr := vcall(res, 0, uintptr(unsafe.Pointer(&iidTexture2D)), uintptr(unsafe.Pointer(&sc.obj2)))
	comRelease(res)
	tex := sc.obj2
	if hr != 0 {
		vcall(p.dup, vtDupReleaseFrame)
		return dxImage{}, hr
	}
	defer comRelease(tex)
	vcall(tex, vtTexGetDesc, uintptr(unsafe.Pointer(&sc.td)))
	if sc.td.format != dxgiFormatB8G8R8A8 {
		vcall(p.dup, vtDupReleaseFrame)
		return dxImage{}, hrBadFormat
	}
	if p.staging == 0 || p.sw != sc.td.width || p.sh != sc.td.height {
		p.releaseStaging()
		sc.td2 = sc.td
		sc.td2.mipLevels, sc.td2.arraySize = 1, 1
		sc.td2.sampleCount, sc.td2.sampleQuality = 1, 0
		sc.td2.usage, sc.td2.bindFlags, sc.td2.cpuAccess, sc.td2.miscFlags = usageStaging, 0, cpuAccessRead, 0
		sc.obj2 = 0
		if hr := vcall(p.dev.dev, vtDeviceCreateTexture2D, uintptr(unsafe.Pointer(&sc.td2)), 0, uintptr(unsafe.Pointer(&sc.obj2))); hr != 0 {
			vcall(p.dup, vtDupReleaseFrame)
			return dxImage{}, hr
		}
		p.staging, p.sw, p.sh = sc.obj2, sc.td.width, sc.td.height
	}
	vcall(p.dev.ctx, vtCtxCopyResource, p.staging, tex)
	vcall(p.dup, vtDupReleaseFrame)
	if hr := vcall(p.dev.ctx, vtCtxMap, p.staging, 0, mapRead, 0, uintptr(unsafe.Pointer(&sc.mp))); hr != 0 {
		return dxImage{}, hr
	}
	pitch, h := int(sc.mp.rowPitch), int(p.sh)
	n := pitch * h
	pix := (*[1 << 30]byte)(sc.mp.data)[:n:n]
	staging, ctx := p.staging, p.dev.ctx
	return dxImage{pix: pix, pitch: pitch, w: int(p.sw), h: h,
		release: func() { vcall(ctx, vtCtxUnmap, staging, 0) }}, 0
}

// dxSession は作った COM オブジェクトの一式。
type dxSession struct {
	comp    *dxComposer
	devices []*dxDevice
	planes  []*dxOutputPlane
}

func (s *dxSession) close() {
	for _, p := range s.planes {
		p.releaseStaging()
		comRelease(p.dup)
	}
	for _, d := range s.devices {
		comRelease(d.ctx)
		comRelease(d.dev)
	}
	s.planes, s.devices, s.comp = nil, nil, nil
}

// openDxSession は全アダプターの全出力に Desktop Duplication を作る。
// 回転した出力・使えない環境は errDxUnavailable（回転なしに戻るまで GDI）。
func openDxSession(sc *dxScratch, virt dxRect) (*dxSession, error) {
	if procD3D11CreateDevice.Find() != nil || procCreateDXGIFactory1.Find() != nil {
		return nil, errDxUnavailable
	}
	s := &dxSession{}
	ok := false
	defer func() {
		if !ok {
			s.close()
		}
	}()
	sc.obj1 = 0
	if hr, _, _ := procCreateDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidFactory)), uintptr(unsafe.Pointer(&sc.obj1))); hr != 0 || sc.obj1 == 0 {
		return nil, errDxUnavailable
	}
	factory := sc.obj1
	defer comRelease(factory)
	for ai := uintptr(0); ; ai++ {
		sc.obj1 = 0
		if vcall(factory, vtFactoryEnumAdapters, ai, uintptr(unsafe.Pointer(&sc.obj1))) != 0 {
			break
		}
		adapter := sc.obj1
		err := s.openAdapter(sc, adapter)
		comRelease(adapter)
		if err != nil {
			return nil, err
		}
	}
	if len(s.planes) == 0 {
		return nil, fmt.Errorf("Desktop Duplication の出力がない")
	}
	planes := make([]dxPlane, len(s.planes))
	for i, p := range s.planes {
		planes[i] = p
	}
	s.comp = newDxComposer(virt, planes)
	ok = true
	return s, nil
}

func (s *dxSession) openAdapter(sc *dxScratch, adapter uintptr) error {
	sc.dev, sc.ctx = 0, 0
	hr, _, _ := procD3D11CreateDevice.Call(adapter, d3dDriverUnknown, 0, d3d11BGRASupport, 0, 0, d3d11SDKVersion,
		uintptr(unsafe.Pointer(&sc.dev)), 0, uintptr(unsafe.Pointer(&sc.ctx)))
	if uint32(hr) != 0 || sc.dev == 0 {
		return nil // このアダプターでは撮れない（出力がないものなど）。ほかを見る
	}
	d := &dxDevice{dev: sc.dev, ctx: sc.ctx}
	used := false
	defer func() {
		if !used {
			comRelease(d.ctx)
			comRelease(d.dev)
		}
	}()
	for oi := uintptr(0); ; oi++ {
		sc.obj1 = 0
		if vcall(adapter, vtAdapterEnumOutputs, oi, uintptr(unsafe.Pointer(&sc.obj1))) != 0 {
			return nil
		}
		out := sc.obj1
		p, err := s.openOutput(sc, d, out)
		comRelease(out)
		if err != nil {
			return err
		}
		if p != nil {
			if !used {
				s.devices = append(s.devices, d)
				used = true
			}
			s.planes = append(s.planes, p)
		}
	}
}

func (s *dxSession) openOutput(sc *dxScratch, d *dxDevice, out uintptr) (*dxOutputPlane, error) {
	if hr := vcall(out, vtOutputGetDesc, uintptr(unsafe.Pointer(&sc.od))); hr != 0 {
		return nil, fmt.Errorf("IDXGIOutput::GetDesc が失敗した（0x%08X）", hr)
	}
	if sc.od.attached == 0 {
		return nil, nil
	}
	if !dxRotationOK(sc.od.rotation) {
		return nil, errDxUnavailable
	}
	rect := dxRect{int(sc.od.rect[0]), int(sc.od.rect[1]), int(sc.od.rect[2]), int(sc.od.rect[3])}
	sc.obj2 = 0
	if hr := vcall(out, 0, uintptr(unsafe.Pointer(&iidOutput1)), uintptr(unsafe.Pointer(&sc.obj2))); hr != 0 {
		return nil, errDxUnavailable
	}
	out1 := sc.obj2
	defer comRelease(out1)
	sc.obj1 = 0
	if hr := vcall(out1, vtOutput1DuplicateOutput, d.dev, uintptr(unsafe.Pointer(&sc.obj1))); hr != 0 {
		return nil, fmt.Errorf("DuplicateOutput が失敗した（0x%08X）", hr)
	}
	return &dxOutputPlane{sc: sc, dev: d, dup: sc.obj1, rect: rect}, nil
}

// autoShooter は DXGI Desktop Duplication で撮り、使えないとき（XP・失敗・設定の method が gdi）は GDI で撮る。
type autoShooter struct {
	gdi *realShooter

	mu       sync.Mutex
	sc       dxScratch
	sess     *dxSession
	virt     dxRect
	gate     retryGate
	disabled bool // 回転した出力や DLL がない：以後は試さない
}

func currentVirtualRect() dxRect {
	m := func(i uintptr) int { r, _, _ := procGetSystemMetrics.Call(i); return int(int32(r)) }
	x, y, w, h := m(smXVirtualScreen), m(smYVirtualScreen), m(smCXVirtualScreen), m(smCYVirtualScreen)
	return dxRect{x, y, x + w, y + h}
}

func (a *autoShooter) closeSession() {
	if a.sess != nil {
		a.sess.close()
		a.sess = nil
	}
}

// open は Desktop Duplication を作る。失敗したら gate に記録する。
func (a *autoShooter) open(virt dxRect) bool {
	now := time.Now()
	if !a.gate.allow(now) {
		return false
	}
	s, err := openDxSession(&a.sc, virt)
	if err != nil {
		a.gate.fail(now)
		if err == errDxUnavailable {
			a.disabled = true
		}
		return false
	}
	a.sess, a.virt = s, virt
	return true
}

func (a *autoShooter) grabDXGI() *rawShot {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.disabled {
		return nil
	}
	virt := currentVirtualRect()
	if virt.w() <= 0 || virt.h() <= 0 {
		return nil
	}
	if a.sess != nil && a.virt != virt {
		a.closeSession()
	}
	if a.sess == nil && !a.open(virt) {
		return nil
	}
	raw, err := a.sess.comp.grab()
	if err == errDxNoContent {
		// 中身が来なかった：作りは壊れていないので、そのまま持ち、この回だけ GDI で撮る（次の回でまた受け取る）
		return nil
	}
	if err == errDxRebuild {
		// ACCESS_LOST（解像度の変更・UAC・ロック画面など）：作り直して、もう 1 回だけ撮る
		a.closeSession()
		if !a.open(virt) {
			return nil
		}
		raw, err = a.sess.comp.grab()
		if err == errDxNoContent {
			return nil
		}
	}
	if err != nil {
		a.closeSession()
		a.gate.fail(time.Now())
		return nil
	}
	return raw
}

func (a *autoShooter) Grab() (*rawShot, error) {
	if shotMethod != methodGDI {
		if raw := a.grabDXGI(); raw != nil {
			return raw, nil
		}
	}
	return a.gdi.Grab()
}

func (a *autoShooter) Encode(raw *rawShot, w io.Writer) error { return a.gdi.Encode(raw, w) }

func (a *autoShooter) Save(raw *rawShot, path string) error { return a.gdi.Save(raw, path) }
