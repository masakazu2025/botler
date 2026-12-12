package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	defaultTimeoutSec = 30
	minTimeoutSec     = 1
	maxTimeoutSec     = 600
	maxOutputBytes    = 1 << 20 // stdout・stderr それぞれ
)

// execArgs は exec_command の検査済みの引数。
type execArgs struct {
	command    string
	shell      string // "cmd" か "powershell"
	timeoutSec int
}

// execResult は走らせた結果。
type execResult struct {
	stdout, stderr       []byte // 上限で切ったあと、デコード前
	stdoutCut, stderrCut bool
	exitCode             int
	timedOut             bool
}

func parseExecArgs(raw json.RawMessage) (execArgs, error) {
	var a struct {
		Command    *string  `json:"command"`
		Shell      *string  `json:"shell"`
		TimeoutSec *float64 `json:"timeout_sec"`
	}
	if err := json.Unmarshal(raw, &a); err != nil || a.Command == nil {
		return execArgs{}, fmt.Errorf("exec_command には文字列の command が要る")
	}
	r := execArgs{command: *a.Command, shell: "cmd", timeoutSec: defaultTimeoutSec}
	if strings.TrimSpace(r.command) == "" {
		return r, fmt.Errorf("command が空")
	}
	if strings.ContainsRune(r.command, 0) {
		return r, fmt.Errorf("command に NUL 文字は入れられない")
	}
	if a.Shell != nil {
		if *a.Shell != "cmd" && *a.Shell != "powershell" {
			return r, fmt.Errorf("shell は \"cmd\" か \"powershell\" だけ：%q", *a.Shell)
		}
		r.shell = *a.Shell
	}
	if a.TimeoutSec != nil {
		t := *a.TimeoutSec
		if t != float64(int(t)) || t < minTimeoutSec || t > maxTimeoutSec {
			return r, fmt.Errorf("timeout_sec は %d〜%d の整数", minTimeoutSec, maxTimeoutSec)
		}
		r.timeoutSec = int(t)
	}
	return r, nil
}

// powershellScript は、出力を UTF-8 にしてから command を走らせる台本。
// -EncodedCommand（UTF-16LE の base64）で渡すので、引用符は崩れない。
func powershellScript(command string) string {
	s := "[Console]::OutputEncoding=[Text.Encoding]::UTF8;$OutputEncoding=[Text.Encoding]::UTF8;$ProgressPreference='SilentlyContinue';\n" + command
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// decodeOutput は子プロセスの出力を UTF-8 にする。すでに正しい UTF-8 ならそのまま。
// そうでなければ OEM コードページ（日本語 Windows では CP932）として直す。
// oem は OEM コードページから UTF-8 への変換（Windows の API を使う）。
func decodeOutput(b []byte, cut bool, oem func([]byte) string) string {
	if len(b) == 0 {
		return ""
	}
	if cut { // 切った末尾が文字の途中なら落とす
		for k := 0; k < utf8.UTFMax && k < len(b); k++ {
			if utf8.Valid(b[:len(b)-k]) {
				return string(b[:len(b)-k])
			}
		}
	} else if utf8.Valid(b) {
		return string(b)
	}
	return oem(b)
}

func formatExecResult(r execResult, oem func([]byte) string) string {
	var sb strings.Builder
	if r.timedOut {
		sb.WriteString("timed_out: true（時間切れでプロセスを止めた。出力はそれまでの分）\n")
		sb.WriteString("exit_code: なし\n")
	} else {
		fmt.Fprintf(&sb, "exit_code: %d\n", r.exitCode)
	}
	if r.stdoutCut {
		fmt.Fprintf(&sb, "stdout_truncated: true（先頭 %d バイトだけ）\n", maxOutputBytes)
	}
	if r.stderrCut {
		fmt.Fprintf(&sb, "stderr_truncated: true（先頭 %d バイトだけ）\n", maxOutputBytes)
	}
	sb.WriteString("--- stdout ---\n")
	sb.WriteString(decodeOutput(r.stdout, r.stdoutCut, oem))
	sb.WriteString("\n--- stderr ---\n")
	sb.WriteString(decodeOutput(r.stderr, r.stderrCut, oem))
	sb.WriteString("\n")
	return sb.String()
}
