package main

import (
	"io"
	"io/ioutil"
	"os"
	"strings"
	"sync"
	"testing"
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

func (f *fakeShooter) Grab() (*rawShot, error) {
	f.mu.Lock()
	f.n++
	f.mu.Unlock()
	time.Sleep(f.delay)
	return &rawShot{w: 4, h: 3, pix: make([]byte, 48)}, nil
}

func (f *fakeShooter) Encode(raw *rawShot, w io.Writer) error {
	_, err := w.Write([]byte("png"))
	return err
}

func shotServer(t *testing.T, f *fakeShooter) (*server, func()) {
	dir, err := ioutil.TempDir("", "shots")
	if err != nil {
		t.Fatal(err)
	}
	return &server{input: &fakeInput{}, shooter: f, shotDir: dir}, func() { os.RemoveAll(dir) }
}

func TestScreenshotNoLock(t *testing.T) {
	if usesScreenInput("screenshot") {
		t.Error("screenshot は画面の入力の鍵を取らない")
	}
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	s.inputMu.Lock() // 入力が動いている間も待たない
	mem := &memShots{}
	r := s.callToolMem("screenshot", nil, mem)
	s.inputMu.Unlock()
	defer mem.free()
	txt := toolText(r)
	if r["isError"].(bool) || !strings.Contains(txt, "width: 4") || !strings.Contains(txt, "height: 3") || !strings.Contains(txt, "grab_ms:") || !strings.Contains(txt, ".png") {
		t.Errorf("%v %s", r["isError"], txt)
	}
	if strings.Contains(txt, "capture:") {
		t.Errorf("capture は返さない：%s", txt)
	}
	if n := len(mem.list()); n != 1 {
		t.Errorf("mem に 1 枚のはず：%d", n)
	}
}

// 連射は消した：start_job の kind=screenshot は受けない。
func TestStartJobScreenshotKindGone(t *testing.T) {
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	r := s.callToolMem("start_job", []byte(`{"kind":"screenshot","args":{"interval_ms":100}}`), &memShots{})
	if !r["isError"].(bool) {
		t.Errorf("screenshot の job は起動しないはず：%s", toolText(r))
	}
}
