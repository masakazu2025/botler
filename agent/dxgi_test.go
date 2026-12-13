package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestDxRotationOK(t *testing.T) {
	for rot, want := range map[uint32]bool{0: true, 1: true, 2: false, 3: false, 4: false} {
		if dxRotationOK(rot) != want {
			t.Errorf("rotation %d", rot)
		}
	}
}

func TestClassifyAcquire(t *testing.T) {
	cases := []struct {
		hr   uint32
		have bool
		want acquireAction
	}{
		{hrOK, false, acqUse}, {hrOK, true, acqUse},
		{hrWaitTimeout, true, acqReuse}, {hrWaitTimeout, false, acqFail},
		{hrAccessLost, true, acqRebuild}, {hrAccessLost, false, acqRebuild},
		{0x887A0001, true, acqFail},
	}
	for _, c := range cases {
		if got := classifyAcquire(c.hr, c.have); got != c.want {
			t.Errorf("%x %v: %d", c.hr, c.have, got)
		}
	}
	if acquireTimeoutMS(true) != 0 || acquireTimeoutMS(false) == 0 {
		t.Error("前の画像があれば待たない・なければ待つ")
	}
}

func TestPlaceOutput(t *testing.T) {
	virt := dxRect{-1920, 0, 1920, 1080}
	if x, y, ok := placeOutput(virt, dxRect{-1920, 0, 0, 1080}); !ok || x != 0 || y != 0 {
		t.Error(x, y, ok)
	}
	if x, y, ok := placeOutput(virt, dxRect{0, 0, 1920, 1080}); !ok || x != 1920 || y != 0 {
		t.Error(x, y, ok)
	}
	if _, _, ok := placeOutput(virt, dxRect{2000, 0, 3000, 100}); ok {
		t.Error("範囲の外")
	}
	if _, _, ok := placeOutput(virt, dxRect{0, 0, 0, 0}); ok {
		t.Error("空")
	}
}

func TestBlitBGRAPitchAndClip(t *testing.T) {
	// src は 2x2 画素で、行間（pitch）が 12 バイト（4 バイト余る）
	src := make([]byte, 24)
	for i := 0; i < 8; i++ {
		src[i] = byte(1 + i)
		src[12+i] = byte(101 + i)
	}
	dst := make([]byte, 3*3*4)
	blitBGRA(dst, 3, 3, 1, 1, src, 12, 2, 2)
	row := func(y int) []byte { return dst[y*12 : y*12+12] }
	if !bytes.Equal(row(0), make([]byte, 12)) {
		t.Error("0 行目は触らない")
	}
	if !bytes.Equal(row(1)[4:], src[0:8]) || !bytes.Equal(row(2)[4:], src[12:20]) {
		t.Errorf("%v", dst)
	}
	if !bytes.Equal(row(1)[:4], make([]byte, 4)) {
		t.Error("左の画素は触らない")
	}
	// はみ出す分は切る
	dst = make([]byte, 3*3*4)
	blitBGRA(dst, 3, 3, 2, 2, src, 12, 2, 2)
	if !bytes.Equal(dst[2*12+8:], src[0:4]) {
		t.Errorf("%v", dst)
	}
	blitBGRA(dst, 3, 3, -1, -1, src, 12, 2, 2)
	if !bytes.Equal(dst[0:4], src[12+4:12+8]) {
		t.Errorf("%v", dst)
	}
}

type fakePlane struct {
	rect     dxRect
	pix      []byte // 1 回目に返す画像（pitch は w*4）
	w, h     int
	hrs      []uint32 // 呼ばれるごとの HRESULT（尽きたら成功で pix）
	calls    int
	timeouts []uint32
	released int
	noNew    bool // 成功でも pix なし（変わっていない）
	empties  int  // 最初のこの回数は、成功でも pix なし（中身のない最初の面）
}

func (p *fakePlane) Rect() dxRect { return p.rect }
func (p *fakePlane) Acquire(timeoutMS uint32, have bool) (dxImage, uint32) {
	p.timeouts = append(p.timeouts, timeoutMS)
	i := p.calls
	p.calls++
	if i < len(p.hrs) && p.hrs[i] != hrOK {
		return dxImage{}, p.hrs[i]
	}
	if i < p.empties && !have {
		return dxImage{}, 0
	}
	if p.noNew && have {
		return dxImage{}, 0
	}
	return dxImage{pix: p.pix, pitch: p.w * 4, w: p.w, h: p.h, release: func() { p.released++ }}, 0
}

func solid(w, h int, b byte) []byte { return bytes.Repeat([]byte{b, b, b, b}, w*h) }

func TestComposerMultiOutput(t *testing.T) {
	left := &fakePlane{rect: dxRect{-4, 0, 0, 2}, w: 4, h: 2, pix: solid(4, 2, 1)}
	right := &fakePlane{rect: dxRect{0, 0, 4, 2}, w: 4, h: 2, pix: solid(4, 2, 2)}
	c := newDxComposer(dxRect{-4, 0, 4, 2}, []dxPlane{left, right})
	raw, err := c.grab()
	if err != nil {
		t.Fatal(err)
	}
	if raw.w != 8 || raw.h != 2 || raw.method != methodDXGI || len(raw.pix) != 8*2*4 {
		t.Fatalf("%d %d %s", raw.w, raw.h, raw.method)
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 8; x++ {
			want := byte(1)
			if x >= 4 {
				want = 2
			}
			if raw.pix[(y*8+x)*4] != want {
				t.Fatalf("(%d,%d) = %d", x, y, raw.pix[(y*8+x)*4])
			}
		}
	}
	if left.released != 1 || right.released != 1 {
		t.Error("読み終えたら release する")
	}
	// 返した画像を書き換えても、次の撮影には響かない
	raw.pix[0] = 99
	right.noNew = true
	left.noNew = true
	raw2, err := c.grab()
	if err != nil || raw2.pix[0] != 1 {
		t.Errorf("%v %v", err, raw2)
	}
}

func TestComposerTimeoutReusesPrevious(t *testing.T) {
	p := &fakePlane{rect: dxRect{0, 0, 2, 2}, w: 2, h: 2, pix: solid(2, 2, 7), hrs: []uint32{hrOK, hrWaitTimeout, hrWaitTimeout}}
	c := newDxComposer(dxRect{0, 0, 2, 2}, []dxPlane{p})
	for i := 0; i < 3; i++ {
		raw, err := c.grab()
		if err != nil || raw.pix[0] != 7 {
			t.Fatalf("%d: %v", i, err)
		}
	}
	if p.timeouts[0] == 0 || p.timeouts[1] != 0 || p.timeouts[2] != 0 {
		t.Errorf("最初だけ待つ：%v", p.timeouts)
	}
}

func TestComposerFirstTimeoutFails(t *testing.T) {
	p := &fakePlane{rect: dxRect{0, 0, 2, 2}, w: 2, h: 2, hrs: []uint32{hrWaitTimeout}}
	c := newDxComposer(dxRect{0, 0, 2, 2}, []dxPlane{p})
	if _, err := c.grab(); err == nil || err == errDxRebuild {
		t.Errorf("前の画像がないタイムアウトは失敗：%v", err)
	}
}

func TestComposerSkipsEmptyFirstFrame(t *testing.T) {
	p := &fakePlane{rect: dxRect{0, 0, 2, 2}, w: 2, h: 2, pix: solid(2, 2, 9), empties: 2}
	c := newDxComposer(dxRect{0, 0, 2, 2}, []dxPlane{p})
	raw, err := c.grab()
	if err != nil || raw.pix[0] != 9 {
		t.Fatalf("空の面を捨てて次を使う：%v", err)
	}
	if p.calls != 3 || p.timeouts[0] != dxFirstWaitMS || p.timeouts[1] != dxEmptyWaitMS {
		t.Errorf("受け取り直しは短い待ち：%d %v", p.calls, p.timeouts)
	}
}

func TestComposerEmptyFirstFrameGivesUp(t *testing.T) {
	p := &fakePlane{rect: dxRect{0, 0, 2, 2}, w: 2, h: 2, pix: solid(2, 2, 9), empties: 100}
	c := newDxComposer(dxRect{0, 0, 2, 2}, []dxPlane{p})
	if _, err := c.grab(); err != errDxNoContent {
		t.Fatalf("待っても来なければ errDxNoContent：%v", err)
	}
	if p.calls != dxEmptyTries {
		t.Errorf("受け取り直しは %d 回まで：%d", dxEmptyTries, p.calls)
	}
	// 次の回で中身が来れば使える（作りは壊していない）
	p.empties = 0
	if raw, err := c.grab(); err != nil || raw.pix[0] != 9 {
		t.Errorf("%v", err)
	}
}

func TestComposerAccessLostAndFail(t *testing.T) {
	p := &fakePlane{rect: dxRect{0, 0, 2, 2}, w: 2, h: 2, pix: solid(2, 2, 1), hrs: []uint32{hrAccessLost}}
	c := newDxComposer(dxRect{0, 0, 2, 2}, []dxPlane{p})
	if _, err := c.grab(); err != errDxRebuild {
		t.Errorf("%v", err)
	}
	p = &fakePlane{rect: dxRect{0, 0, 2, 2}, w: 2, h: 2, hrs: []uint32{0x887A0001}}
	c = newDxComposer(dxRect{0, 0, 2, 2}, []dxPlane{p})
	if _, err := c.grab(); err == nil || !strings.Contains(err.Error(), "887A0001") || err == errDxRebuild {
		t.Errorf("%v", err)
	}
}

func TestRetryGate(t *testing.T) {
	var g retryGate
	now := time.Now()
	if !g.allow(now) {
		t.Error("最初は試す")
	}
	g.fail(now)
	if g.allow(now.Add(dxRetryInterval / 2)) {
		t.Error("失敗の直後は GDI のまま")
	}
	if !g.allow(now.Add(dxRetryInterval)) {
		t.Error("間をあけたら試す")
	}
}

func TestShotStatsCapture(t *testing.T) {
	st := shotStats{taken: 2, dxgiN: 2, grabTotal: 10 * time.Millisecond, grabMax: 7 * time.Millisecond}
	s := st.String()
	for _, w := range []string{"capture: dxgi\n", "grab_avg_ms: 5.0\n", "grab_max_ms: 7.0\n"} {
		if !strings.Contains(s, w) {
			t.Errorf("%q がない：%s", w, s)
		}
	}
	st = shotStats{taken: 3, dxgiN: 2, gdiN: 1}
	if !strings.Contains(st.String(), "capture: mixed (dxgi 2, gdi 1)") {
		t.Error(st.String())
	}
	if !strings.Contains((shotStats{taken: 1, gdiN: 1}).String(), "capture: gdi\n") {
		t.Error("gdi")
	}
}
