package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func execTool(t *testing.T, args string) (string, bool) {
	t.Helper()
	s := &server{input: &fakeInput{}}
	r := s.callTool("exec_command", json.RawMessage(args))
	return r["content"].([]interface{})[0].(map[string]interface{})["text"].(string), r["isError"].(bool)
}

func TestParseExecArgs(t *testing.T) {
	bad := []string{`{}`, `{"command":""}`, `{"command":"  "}`, `{"command":1}`,
		`{"command":"x","shell":"bash"}`, `{"command":"x","timeout_sec":0}`,
		`{"command":"x","timeout_sec":601}`, `{"command":"x","timeout_sec":1.5}`}
	for _, b := range bad {
		if _, err := parseExecArgs(json.RawMessage(b)); err == nil {
			t.Errorf("断るはず：%s", b)
		}
	}
	a, err := parseExecArgs(json.RawMessage(`{"command":"dir"}`))
	if err != nil || a.shell != "cmd" || a.timeoutSec != 30 {
		t.Errorf("初期値：%+v %v", a, err)
	}
}

func TestDecodeOutput(t *testing.T) {
	oem := func(b []byte) string { return "OEM" }
	if got := decodeOutput([]byte("日本語 ok"), false, oem); got != "日本語 ok" {
		t.Errorf("UTF-8 は壊さない：%q", got)
	}
	if got := decodeOutput([]byte{0x93, 0xfa}, false, oem); got != "OEM" {
		t.Errorf("UTF-8 でなければ OEM：%q", got)
	}
	cut := []byte("あい")[:5] // 文字の途中で切れている
	if got := decodeOutput(cut, true, oem); got != "あ" {
		t.Errorf("切れた末尾は落とす：%q", got)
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

func TestExecTruncate(t *testing.T) {
	out, isErr := execTool(t, `{"command":"powershell -NoProfile -Command \"[Console]::Out.Write('x' * 3000000)\"","timeout_sec":60}`)
	if isErr || !strings.Contains(out, "stdout_truncated: true") || len(out) > 1<<20+1000 {
		t.Errorf("isErr=%v len=%d", isErr, len(out))
	}
}
