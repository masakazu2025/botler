package main

import (
	"io"
	"sync"
	"time"

	"botler/agent/tools"
	"botler/agent/win"
)

type fakeInput struct {
	clicks [][2]int
	keys   []tools.KeyCombo
	focus  []tools.FocusQuery
	err    error // 次の呼び出しで返すエラー
}

func (f *fakeInput) FocusWindow(q tools.FocusQuery) (tools.FocusResult, error) {
	f.focus = append(f.focus, q)
	if f.err != nil {
		return tools.FocusResult{}, f.err
	}
	t := "T"
	if q.Title != nil {
		t = "T:" + *q.Title
	}
	return tools.FocusResult{Title: t, PID: 42, Process: "a.exe"}, nil
}

func (f *fakeInput) Click(x, y int) error {
	if f.err != nil {
		return f.err
	}
	f.clicks = append(f.clicks, [2]int{x, y})
	return nil
}
func (f *fakeInput) PressKey(k tools.KeyCombo) error {
	if f.err != nil {
		return f.err
	}
	f.keys = append(f.keys, k)
	return nil
}

// fakeShooter は小さなデータを返すだけの撮り手。
type fakeShooter struct {
	mu    sync.Mutex
	n     int
	delay time.Duration // 撮る（Grab）のにかかる時間
}

func (f *fakeShooter) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

func (f *fakeShooter) Grab() (*win.Shot, error) {
	f.mu.Lock()
	f.n++
	f.mu.Unlock()
	time.Sleep(f.delay)
	return &win.Shot{W: 4, H: 3, Pix: make([]byte, 48)}, nil
}

func (f *fakeShooter) Encode(raw *win.Shot, w io.Writer) error {
	_, err := w.Write([]byte("png"))
	return err
}
