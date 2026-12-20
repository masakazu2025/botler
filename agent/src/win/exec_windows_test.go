package win

import (
	"testing"
	"unsafe"
)

func TestCapBuf(t *testing.T) {
	feed := func(max int, chunks ...string) Output {
		c := &capBuf{max: max}
		for _, s := range chunks {
			c.add([]byte(s))
		}
		return c.snapshot()
	}
	if o := feed(0, "abc", "def"); string(o.Head) != "abcdef" || o.Omitted != 0 {
		t.Errorf("0 は上限なし：%+v", o)
	}
	if o := feed(10, "abc", "def"); string(o.Head)+string(o.Tail) != "abcdef" || o.Omitted != 0 {
		t.Errorf("上限内：%+v", o)
	}
	o := feed(6, "0123", "4567", "89")
	if string(o.Head) != "012" || string(o.Tail) != "789" || o.Omitted != 4 {
		t.Errorf("先頭と末尾：%q %q %d", o.Head, o.Tail, o.Omitted)
	}
	o = feed(6, "0123456789")
	if string(o.Head) != "012" || string(o.Tail) != "789" || o.Omitted != 4 {
		t.Errorf("1 回で来ても同じ：%q %q %d", o.Head, o.Tail, o.Omitted)
	}
	// 文字の途中で切れても、バイトのままそっくり残す
	c := &capBuf{max: 8}
	c.add([]byte("あいうえおかきく")) // 24 バイト
	if o := c.snapshot(); len(o.Head) != 4 || len(o.Tail) != 4 || o.Omitted != 16 {
		t.Errorf("日本語：%+v", o)
	}
}

// start_job の Job Object には KILL_ON_JOB_CLOSE が付き、exec_command のものには付かない。
func TestKillOnJobCloseFlag(t *testing.T) {
	flags := func(killOnClose bool) uint32 {
		p, err := Spawn("cmd", "ping -n 20 127.0.0.1", 1024, killOnClose)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { p.Kill(); <-p.waited; p.Finish() }()
		if p.job == 0 {
			t.Fatal("Job Object に入っていない")
		}
		buf := make([]byte, 144)
		r, _, _ := procQueryInformationJob.Call(p.job, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
		if r == 0 {
			// 32 ビットは 112 バイト
			r, _, _ = procQueryInformationJob.Call(p.job, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&buf[0])), 112, 0)
		}
		if r == 0 {
			t.Fatal("QueryInformationJobObject に失敗")
		}
		return uint32(buf[16]) | uint32(buf[17])<<8 | uint32(buf[18])<<16 | uint32(buf[19])<<24
	}
	if f := flags(true); f&jobObjectLimitKillOnJobClose == 0 {
		t.Errorf("start_job 用には KILL_ON_JOB_CLOSE が付くはず：0x%x", f)
	}
	if f := flags(false); f&jobObjectLimitKillOnJobClose != 0 {
		t.Errorf("exec_command 用には付けないはず：0x%x", f)
	}
}

var procQueryInformationJob = kernel32.NewProc("QueryInformationJobObject")
