// Package fake は、tools.Input と tools.Shooter の偽物。テストからだけ import する。
package fake

import (
	"io"
	"sync"
	"time"

	"botler/agent/src/tools"
)

// Input は呼ばれた内容を覚えるだけの入力。
type Input struct {
	Clicks [][2]int
	Keys   []tools.KeyCombo
	Focus  []tools.FocusQuery
	Err    error // 次の呼び出しで返すエラー
}

func (f *Input) FocusWindow(q tools.FocusQuery) (tools.FocusResult, error) {
	f.Focus = append(f.Focus, q)
	if f.Err != nil {
		return tools.FocusResult{}, f.Err
	}
	t := "T"
	if q.Title != nil {
		t = "T:" + *q.Title
	}
	return tools.FocusResult{Title: t, PID: 42, Process: "a.exe"}, nil
}

func (f *Input) Click(x, y int) error {
	if f.Err != nil {
		return f.Err
	}
	f.Clicks = append(f.Clicks, [2]int{x, y})
	return nil
}
func (f *Input) PressKey(k tools.KeyCombo) error {
	if f.Err != nil {
		return f.Err
	}
	f.Keys = append(f.Keys, k)
	return nil
}

// Shooter は小さなデータを返すだけの撮り手。
type Shooter struct {
	mu    sync.Mutex
	n     int
	Delay time.Duration // 撮る（Grab）のにかかる時間
}

func (f *Shooter) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

func (f *Shooter) Grab() (*tools.Shot, error) {
	f.mu.Lock()
	f.n++
	f.mu.Unlock()
	time.Sleep(f.Delay)
	return &tools.Shot{W: 4, H: 3, Pix: make([]byte, 48)}, nil
}

func (f *Shooter) Encode(raw *tools.Shot, w io.Writer) error {
	_, Err := w.Write([]byte("png"))
	return Err
}
