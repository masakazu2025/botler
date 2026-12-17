package main

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"botler/agent/config"
	"time"
)

func execTool(t *testing.T, args string) (string, bool) {
	t.Helper()
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	r := s.callTool("exec_command", json.RawMessage(args))
	return toolText(r), !r.ok
}

func TestParseExecArgs(t *testing.T) {
	bad := []string{`{}`, `{"command":""}`, `{"command":"  "}`, `{"command":1}`,
		`{"command":"x","shell":"bash"}`, `{"command":"x","timeout_sec":0}`,
		`{"command":"x","timeout_sec":601}`, `{"command":"x","timeout_sec":1.5}`,
		`{"command":"x","max_output_bytes":-1}`, `{"command":"x","max_output_bytes":1.5}`, `{"command":"x","max_output_bytes":"a"}`}
	for _, b := range bad {
		if _, err := parseExecArgsWith(json.RawMessage(b), execCommandLimits(config.Default().ExecCommand)); err == nil {
			t.Errorf("断るはず：%s", b)
		}
	}
	a, err := parseExecArgsWith(json.RawMessage(`{"command":"dir"}`), execCommandLimits(config.Default().ExecCommand))
	if err != nil || a.shell != "cmd" || a.timeoutSec != 30 || a.maxOutput != 65536 {
		t.Errorf("初期値：%+v %v", a, err)
	}
}

func TestDecodeOutput(t *testing.T) {
	oem := func(b []byte) string { return "OEM" }
	if got := decodeOutput([]byte("日本語 ok"), false, false, oem); got != "日本語 ok" {
		t.Errorf("UTF-8 は壊さない：%q", got)
	}
	if got := decodeOutput([]byte{0x93, 0xfa}, false, false, oem); got != "OEM" {
		t.Errorf("UTF-8 でなければ OEM：%q", got)
	}
	cut := []byte("あい")[:5] // 文字の途中で切れている
	if got := decodeOutput(cut, false, true, oem); got != "あ" {
		t.Errorf("切れた末尾は落とす：%q", got)
	}
	cutHead := []byte("あい")[1:] // 先頭が文字の途中
	if got := decodeOutput(cutHead, true, false, oem); got != "い" {
		t.Errorf("切れた先頭は落とす：%q", got)
	}
}

func TestCapBuf(t *testing.T) {
	feed := func(max int, chunks ...string) capOut {
		c := &capBuf{max: max}
		for _, s := range chunks {
			c.add([]byte(s))
		}
		return c.snapshot()
	}
	if o := feed(0, "abc", "def"); string(o.head) != "abcdef" || o.omitted != 0 {
		t.Errorf("0 は上限なし：%+v", o)
	}
	if o := feed(10, "abc", "def"); string(o.head)+string(o.tail) != "abcdef" || o.omitted != 0 {
		t.Errorf("上限内：%+v", o)
	}
	o := feed(6, "0123", "4567", "89")
	if string(o.head) != "012" || string(o.tail) != "789" || o.omitted != 4 {
		t.Errorf("先頭と末尾：%q %q %d", o.head, o.tail, o.omitted)
	}
	o = feed(6, "0123456789")
	if string(o.head) != "012" || string(o.tail) != "789" || o.omitted != 4 {
		t.Errorf("1 回で来ても同じ：%q %q %d", o.head, o.tail, o.omitted)
	}
}

func TestDecodeCapMultibyte(t *testing.T) {
	oem := func(b []byte) string { return "OEM" }
	c := &capBuf{max: 8}
	c.add([]byte("あいうえおかきく")) // 24 バイト。先頭 4・末尾 4 は文字の途中で切れる
	got := decodeCap(c.snapshot(), oem)
	if !strings.HasPrefix(got, "あ\n") || !strings.HasSuffix(got, "\nく") || strings.Contains(got, "OEM") {
		t.Errorf("境目の文字：%q", got)
	}
}

func TestExecCmd(t *testing.T) {
	out, isErr := execTool(t, `{"command":"echo \"a & b\" | findstr b & exit /b 7"}`)
	if isErr || !strings.Contains(out, "exit_code: 7") || !strings.Contains(out, `"a & b"`) {
		t.Errorf("isErr=%v\n%s", isErr, out)
	}
	out, isErr = execTool(t, `{"command":"dir C:\\nonexistent_botler"}`)
	if isErr || !strings.Contains(out, "exit_code: 1") {
		t.Errorf("isErr=%v\n%s", isErr, out)
	}
	if i := strings.Index(out, "--- stderr ---"); i < 0 || strings.TrimSpace(out[i+14:]) == "" {
		t.Errorf("stderr が空：%s", out)
	}
}

func TestExecNoStdin(t *testing.T) {
	start := time.Now()
	out, isErr := execTool(t, `{"command":"pause","timeout_sec":20}`)
	if isErr || time.Since(start) > 10*time.Second {
		t.Errorf("pause で止まった：%v %s", isErr, out)
	}
}

func TestExecPowershell(t *testing.T) {
	out, isErr := execTool(t, `{"command":"Write-Output \"日本語 'q'\"; exit 3","shell":"powershell"}`)
	if isErr || !strings.Contains(out, "exit_code: 3") || !strings.Contains(out, "日本語 'q'") {
		t.Errorf("isErr=%v\n%s", isErr, out)
	}
}

func TestExecTimeout(t *testing.T) {
	start := time.Now()
	out, isErr := execTool(t, `{"command":"echo before& ping -n 30 127.0.0.1","timeout_sec":2}`)
	if !isErr || !strings.Contains(out, "timed_out: true") || !strings.Contains(out, "before") {
		t.Errorf("isErr=%v\n%s", isErr, out)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("戻りが遅い：%v", time.Since(start))
	}
}

// killPing は、-l に付けた目印の大きさで起動した自分の ping だけを止める。
func killPing(size string) {
	ps := `Get-CimInstance Win32_Process -Filter "Name='ping.exe'" | Where-Object { $_.CommandLine -like '*-l ` + size + ` *' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }`
	exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps).Run()
}

func TestExecBackgroundHolder(t *testing.T) {
	cases := []struct{ size, cmd string }{
		{"1101", `start \"\" /b ping -n 10 -l 1101 127.0.0.1`},
		{"1102", `start \"\" /b ping -n 10 -l 1102 127.0.0.1 2>nul`},
		{"1103", `start \"\" /b ping -n 10 -l 1103 127.0.0.1 >nul`},
	}
	for _, c := range cases {
		start := time.Now()
		out, isErr := execTool(t, `{"command":"`+c.cmd+`","timeout_sec":20}`)
		elapsed := time.Since(start)
		killPing(c.size)
		if isErr || !strings.Contains(out, "exit_code: 0") || elapsed > 3*time.Second {
			t.Errorf("%s：isErr=%v %v\n%s", c.cmd, isErr, elapsed, out)
		}
	}
}

func TestExecTruncate(t *testing.T) {
	// 既定（64 KB）：先頭と末尾が返り、全体は上限を大きく超えない
	cmd := `powershell -NoProfile -Command \"[Console]::Out.Write('a' * 200000 + 'END')\"`
	out, isErr := execTool(t, `{"command":"`+cmd+`","timeout_sec":60}`)
	if isErr || !strings.Contains(out, "stdout_truncated: true") || !strings.Contains(out, "END") || len(out) > 70000 {
		t.Errorf("既定：isErr=%v len=%d", isErr, len(out))
	}
	// 0 は上限なし
	out, isErr = execTool(t, `{"command":"`+cmd+`","timeout_sec":60,"max_output_bytes":0}`)
	if isErr || strings.Contains(out, "truncated") || len(out) < 200000 {
		t.Errorf("0：isErr=%v len=%d", isErr, len(out))
	}
	// 小さい値：先頭と末尾
	out, isErr = execTool(t, `{"command":"echo HEAD0123456789TAIL","max_output_bytes":10}`)
	if isErr || !strings.Contains(out, "stdout_truncated: true") || !strings.Contains(out, "HEAD0") || !strings.Contains(out, "AIL") {
		t.Errorf("小さい値：isErr=%v\n%s", isErr, out)
	}
}

func TestExecPowershellStderr(t *testing.T) {
	// Write-Error だけは、表示に設定の行が混ざる（PowerShell が台本の頭からの行を出す）。混ざらないのは Get-Item のような cmdlet のエラー
	for _, c := range []string{`Get-Item C:\\nonexistent_botler`} {
		out, isErr := execTool(t, `{"command":"`+c+`","shell":"powershell"}`)
		i := strings.Index(out, "--- stderr ---")
		if isErr || i < 0 || !strings.Contains(out, "exit_code: 1") {
			t.Fatalf("%s：isErr=%v\n%s", c, isErr, out)
		}
		se := out[i:]
		for _, bad := range []string{"OutputEncoding", "ProgressPreference"} {
			if strings.Contains(se, bad) {
				t.Errorf("%s：stderr に %q\n%s", c, bad, se)
			}
		}
		if strings.Contains(se, "CLIXML") { // -OutputFormat Text でも消えない（わかっていること）
			t.Logf("%s：stderr は CLIXML のまま", c)
		}
		if strings.TrimSpace(se[14:]) == "" {
			t.Errorf("%s：stderr が空", c)
		}
	}
}
