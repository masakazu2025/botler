package tools

import (
	"time"

	"botler/agent/src/win"
)

const (
	vkMenu = 0x12 // ALT

)

// InputWaits は入力の待ち時間と回数。値は設定（config）から来る。
type InputWaits struct {
	ClickWait         time.Duration // カーソルを動かしたあと・ボタンの上げ下げのあとの待ち
	KeyWait           time.Duration // キーの上げ下げのあとの待ち
	ForegroundTries   int           // 前面になったかを見る回数
	ForegroundTryWait time.Duration // 前面になったかを見る間隔
}

// realInput は winAPI だけを呼んで、入力を送る手順を組む。
type realInput struct {
	w     winAPI
	waits InputWaits
	sleep func(time.Duration) // nil なら time.Sleep。テストでは差し替えて待たない
}

func (r realInput) nap(d time.Duration) {
	if r.sleep != nil {
		r.sleep(d)
		return
	}
	time.Sleep(d)
}

// rectContains は (x, y) が範囲の中か。負の座標も、範囲に入っていれば true。
func rectContains(r win.Rect, x, y int) bool {
	return x >= r.Left && x < r.Left+r.Width && y >= r.Top && y < r.Top+r.Height
}

func (r realInput) Click(x, y int) error {
	vs, err := r.w.VirtualScreen()
	if err != nil {
		return err
	}
	if !rectContains(vs, x, y) {
		return NewCodedError(CodeInvalidArgument, "座標 (%d, %d) が画面の外：x は %d〜%d、y は %d〜%d", x, y, vs.Left, vs.Left+vs.Width-1, vs.Top, vs.Top+vs.Height-1)
	}
	// 仮想スクリーンは全モニターを囲む長方形なので、大きさや位置の違うモニターの間に隙間ができる
	if !r.w.OnMonitor(x, y) {
		return NewCodedError(CodeInvalidArgument, "座標 (%d, %d) にモニターがない（モニターの間の隙間）", x, y)
	}
	if err := r.w.SetCursorPos(x, y); err != nil {
		return err
	}
	r.nap(r.waits.ClickWait)
	for _, up := range []bool{false, true} {
		if err := r.w.MouseLeft(up); err != nil {
			return err
		}
		r.nap(r.waits.ClickWait)
	}
	return nil
}

func (r realInput) sendKey(vk uint16, up bool) error {
	if err := r.w.SendKey(vk, up); err != nil {
		return err
	}
	r.nap(r.waits.KeyWait)
	return nil
}

func (r realInput) PressKey(k KeyCombo) error { return sendCombo(k, r.sendKey) }

func (r realInput) waitForeground(h uintptr) bool {
	for i := 0; i < r.waits.ForegroundTries; i++ {
		if r.w.IsForeground(h) {
			return true
		}
		r.nap(r.waits.ForegroundTryWait)
	}
	return false
}

func (r realInput) FocusWindow(q FocusQuery) (FocusResult, error) {
	if err := q.validate(); err != nil {
		return FocusResult{}, err
	}
	wins, err := r.w.ListWindows()
	if err != nil {
		return FocusResult{}, err
	}
	w, err := pickWindow(wins, q)
	if err != nil {
		return FocusResult{}, err
	}
	if r.w.IsIconic(w.HWND) {
		r.w.Restore(w.HWND)
	}
	r.w.SetForeground(w.HWND)
	if !r.waitForeground(w.HWND) {
		// 前面化を断られたときは、ALT を押して離してから、もう一度出す
		r.sendKey(vkMenu, false)
		r.sendKey(vkMenu, true)
		r.w.SetForeground(w.HWND)
		r.w.BringToTop(w.HWND)
		if !r.waitForeground(w.HWND) {
			return FocusResult{}, NewCodedError(CodeFailedPrecond, "前面に出せなかった：%s", w.Title)
		}
	}
	return FocusResult{Title: w.Title, PID: w.PID, Process: w.Process}, nil
}
