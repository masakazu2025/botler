package main

import (
	"io"
	"io/ioutil"
	"os"
	"sync"
	"testing"

	"botler/agent/config"
	"botler/agent/win"
	"time"
)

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

func shotServer(t *testing.T, f *fakeShooter) (*server, func()) {
	dir, err := ioutil.TempDir("", "shots")
	if err != nil {
		t.Fatal(err)
	}
	return &server{cfg: config.Default(), input: &fakeInput{}, shooter: f, shotDir: dir}, func() { os.RemoveAll(dir) }
}

func TestScreenshotNoLock(t *testing.T) {
	if usesScreenInput("screenshot") {
		t.Error("screenshot は画面の入力の鍵を取らない")
	}
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	s.inputMu.Lock() // 入力が動いている間も待たない
	r := s.callTool("screenshot", nil)
	s.inputMu.Unlock()
	if !r.ok || len(r.png) == 0 || r.data["taken_at"] == nil {
		t.Errorf("%+v", r)
	}
	if _, err := time.Parse(timeLayoutMs, r.data["taken_at"].(string)); err != nil {
		t.Errorf("taken_at が RFC 3339（ミリ秒）でない：%v", err)
	}
}

// 連射は消した：start_job の kind=screenshot は受けない。
func TestStartJobScreenshotKindGone(t *testing.T) {
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	r := s.callTool("start_job", []byte(`{"kind":"screenshot","args":{"interval_ms":100}}`))
	if !!r.ok {
		t.Errorf("screenshot の job は起動しないはず：%s", toolText(r))
	}
}
