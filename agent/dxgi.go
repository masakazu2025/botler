package main

import (
	"errors"
	"fmt"
	"time"
)

// DXGI Desktop Duplication で撮るときの、COM を呼ばない部分（並べ替え・配置・判断）。
// COM を呼ぶ部分は dxgi_windows.go。

const (
	hrOK            = 0
	hrWaitTimeout   = 0x887A0027 // DXGI_ERROR_WAIT_TIMEOUT
	hrAccessLost    = 0x887A0026 // DXGI_ERROR_ACCESS_LOST
	hrBadFormat     = 0x8000FFFF // 自分で使う印：B8G8R8A8 でない
	dxFirstWaitMS   = 500        // まだ 1 枚も受け取っていない出力は、これだけ待つ
	dxRetryInterval = time.Second
	dxEmptyTries    = 5   // 中身のない最初の面が続いたとき、受け取り直す回数（最初の 1 回を含む）
	dxEmptyWaitMS   = 100 // 受け取り直すときの待ち（短く。画面が動かなくても返す）
)

const (
	methodDXGI = "dxgi"
	methodGDI  = "gdi"
)

var (
	errDxRebuild     = errors.New("DXGI の出力を作り直す必要がある")
	errDxUnavailable = errors.New("DXGI Desktop Duplication は使えない")
	errDxNoContent   = errors.New("DXGI の最初の画像に中身が来ない")
)

// dxRect は仮想スクリーンの座標での長方形（右・下は含まない）。
type dxRect struct{ l, t, r, b int }

func (r dxRect) w() int { return r.r - r.l }
func (r dxRect) h() int { return r.b - r.t }

// dxRotationOK は、出力の回転（DXGI_MODE_ROTATION）が扱えるものか。未指定（0）と回転なし（1）だけ扱う。
func dxRotationOK(rot uint32) bool { return rot == 0 || rot == 1 }

// acquireAction は AcquireNextFrame の結果をどう扱うか。
type acquireAction int

const (
	acqUse     acquireAction = iota // 新しい画像が取れた（pix が nil なら、変わっていないので前のままでよい）
	acqReuse                        // 画面が動かず時間切れ：前の画像をもう一度使う
	acqRebuild                      // ACCESS_LOST：作り直す
	acqFail                         // ほかの失敗（前の画像もないタイムアウトを含む）
)

// classifyAcquire は AcquireNextFrame の HRESULT と、その出力の前の画像があるかから、扱いを決める。
func classifyAcquire(hr uint32, haveFrame bool) acquireAction {
	switch hr {
	case hrOK:
		return acqUse
	case hrWaitTimeout:
		if haveFrame {
			return acqReuse
		}
		return acqFail
	case hrAccessLost:
		return acqRebuild
	}
	return acqFail
}

// acquireTimeoutMS は AcquireNextFrame のタイムアウト。前の画像があれば待たない（刻みを潰さない）。
func acquireTimeoutMS(haveFrame bool) uint32 {
	if haveFrame {
		return 0
	}
	return dxFirstWaitMS
}

// acquireTimeoutRetryMS は、中身のない最初の面を捨てて受け取り直す（attempt 回目、0 始まり）ときのタイムアウト。
func acquireTimeoutRetryMS(haveFrame bool, attempt int) uint32 {
	if haveFrame || attempt == 0 {
		return acquireTimeoutMS(haveFrame)
	}
	return dxEmptyWaitMS
}

// placeOutput は出力の長方形を、仮想スクリーンを原点とするキャンバスの上の位置にする。はみ出す分は切る。
func placeOutput(virt, out dxRect) (x, y int, ok bool) {
	x, y = out.l-virt.l, out.t-virt.t
	if out.w() <= 0 || out.h() <= 0 || x >= virt.w() || y >= virt.h() || x+out.w() <= 0 || y+out.h() <= 0 {
		return 0, 0, false
	}
	return x, y, true
}

// blitBGRA は src（pitch バイトごとの行、w x h 画素、BGRA）を、dst（dstW x dstH 画素、行間なし）の (x, y) に写す。
// キャンバスをはみ出す分は切る。
func blitBGRA(dst []byte, dstW, dstH, x, y int, src []byte, pitch, w, h int) {
	for row := 0; row < h; row++ {
		dy := y + row
		if dy < 0 || dy >= dstH {
			continue
		}
		sx0, sx1 := 0, w // 写す src の列の範囲
		if x < 0 {
			sx0 = -x
		}
		if x+w > dstW {
			sx1 = dstW - x
		}
		if sx0 >= sx1 {
			continue
		}
		so := row*pitch + sx0*4
		n := (sx1 - sx0) * 4
		if so+n > len(src) {
			return
		}
		do := (dy*dstW + x + sx0) * 4
		copy(dst[do:do+n], src[so:so+n])
	}
}

// dxImage は 1 つの出力から受け取った 1 枚。pix が nil なら「前から変わっていない」。
type dxImage struct {
	pix     []byte
	pitch   int
	w, h    int
	release func() // 読み終えたら呼ぶ（nil でもよい）
}

// dxPlane は 1 つの出力（モニター）。本物は COM、テストでは偽物。
type dxPlane interface {
	Rect() dxRect
	// Acquire は新しい画像を受け取る。have は、その出力の前の画像があるか。hr は HRESULT（0 は成功）。
	Acquire(timeoutMS uint32, have bool) (img dxImage, hr uint32)
}

// dxComposer は各出力の画像を仮想スクリーンの座標に並べて 1 枚にする。
// キャンバスは持ち続け、画面が動かない出力は前の画像のまま使う。
type dxComposer struct {
	virt   dxRect
	planes []dxPlane
	have   []bool
	canvas []byte
}

func newDxComposer(virt dxRect, planes []dxPlane) *dxComposer {
	return &dxComposer{virt: virt, planes: planes, have: make([]bool, len(planes)),
		canvas: make([]byte, virt.w()*virt.h()*4)}
}

// grab は全出力を 1 回ずつ見て、キャンバスの写しを返す。作り直しが要るときは errDxRebuild。
// まだ 1 枚も受け取っていない出力で、中身のない面（LastPresentTime が 0。Acquire は pix なしで返す）が
// 来たら使わず、短い待ちで受け取り直す。それでも来なければ errDxNoContent（呼ぶ側が代わりの手で撮る）。
func (c *dxComposer) grab() (*rawShot, error) {
	w, h := c.virt.w(), c.virt.h()
	for i, p := range c.planes {
		var img dxImage
		reuse := false
		for attempt := 0; ; attempt++ {
			var hr uint32
			img, hr = p.Acquire(acquireTimeoutRetryMS(c.have[i], attempt), c.have[i])
			switch classifyAcquire(hr, c.have[i]) {
			case acqRebuild:
				return nil, errDxRebuild
			case acqFail:
				return nil, fmt.Errorf("AcquireNextFrame が失敗した（HRESULT 0x%08X）", hr)
			case acqReuse:
				reuse = true
			}
			if reuse || img.pix != nil || c.have[i] {
				break
			}
			if attempt+1 >= dxEmptyTries {
				return nil, errDxNoContent
			}
		}
		if reuse || img.pix == nil {
			continue
		}
		if x, y, ok := placeOutput(c.virt, p.Rect()); ok {
			blitBGRA(c.canvas, w, h, x, y, img.pix, img.pitch, img.w, img.h)
		}
		if img.release != nil {
			img.release()
		}
		c.have[i] = true
	}
	pix := make([]byte, len(c.canvas))
	copy(pix, c.canvas)
	return &rawShot{w: w, h: h, pix: pix, method: methodDXGI}, nil
}

// retryGate は DXGI が失敗したあと、次に試すまで間をあける（その間は GDI で撮る）。
type retryGate struct{ next time.Time }

func (g *retryGate) allow(now time.Time) bool { return !now.Before(g.next) }
func (g *retryGate) fail(now time.Time)       { g.next = now.Add(dxRetryInterval) }
