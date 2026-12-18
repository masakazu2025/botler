package main

import (
	"io/ioutil"
	"os"
	"testing"

	"botler/agent/config"
	"botler/agent/tools"
	"time"
)

func shotServer(t *testing.T, f *fakeShooter) (*server, func()) {
	dir, err := ioutil.TempDir("", "shots")
	if err != nil {
		t.Fatal(err)
	}
	return &server{cfg: config.Default(), input: &fakeInput{}, shooter: f, shotDir: dir}, func() { os.RemoveAll(dir) }
}

func TestScreenshotNoLock(t *testing.T) {
	if usesScreenInput("screenshot") {
		t.Error("screenshot は画面の入力の排他ロックを取らない")
	}
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	s.inputMu.Lock() // 入力が動いている間も待たない
	r := s.callTool("screenshot", nil)
	s.inputMu.Unlock()
	if !r.OK || len(r.PNG) == 0 || r.Data["taken_at"] == nil {
		t.Errorf("%+v", r)
	}
	if _, err := time.Parse(tools.TimeLayoutMs, r.Data["taken_at"].(string)); err != nil {
		t.Errorf("taken_at が RFC 3339（ミリ秒）でない：%v", err)
	}
}

// 連射は消した：start_job の kind=screenshot は受けない。
func TestStartJobScreenshotKindGone(t *testing.T) {
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	r := s.callTool("start_job", []byte(`{"kind":"screenshot","args":{"interval_ms":100}}`))
	if !!r.OK {
		t.Errorf("screenshot の job は起動しないはず：%s", toolText(r))
	}
}
