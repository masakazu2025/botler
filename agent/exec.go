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
	defaultMaxOutput  = 65536   // max_output_bytes の初期値（stdout・stderr それぞれ）
	maxMaxOutput      = 1 << 30 // max_output_bytes の上限
)

// execArgs は exec_command の検査済みの引数。
type execArgs struct {
	command    string
	shell      string // "cmd" か "powershell"
	timeoutSec int
	maxOutput  int // 0 は上限なし
}

// execResult は走らせた結果。
type execResult struct {
	stdout, stderr capOut // 上限で切ったあと、デコード前
	exitCode       int
	timedOut       bool
	maxOutput      int
}

// capOut は上限を超えた出力の先頭と末尾。omitted は間で省いたバイト数。
type capOut struct {
	head, tail []byte
	omitted    int64
}

func parseExecArgs(raw json.RawMessage) (execArgs, error) {
	var a struct {
		Command    *string  `json:"command"`
		Shell      *string  `json:"shell"`
		TimeoutSec *float64 `json:"timeout_sec"`
		MaxOutput  *float64 `json:"max_output_bytes"`
	}
	if err := json.Unmarshal(raw, &a); err != nil || a.Command == nil {
		return execArgs{}, fmt.Errorf("exec_command には文字列の command が要る")
	}
	r := execArgs{command: *a.Command, shell: "cmd", timeoutSec: defaultTimeoutSec, maxOutput: defaultMaxOutput}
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
	if a.MaxOutput != nil {
		m := *a.MaxOutput
		if m != float64(int(m)) || m < 0 || m > maxMaxOutput {
			return r, fmt.Errorf("max_output_bytes は 0〜%d の整数（0 は上限なし）", maxMaxOutput)
		}
		r.maxOutput = int(m)
	}
	return r, nil
}

// powershellScript は、出力を UTF-8 にしてから command を走らせる台本。
// -EncodedCommand（UTF-16LE の base64）で渡すので、引用符は崩れない。
// 設定と command は別の行にする（Get-Item などのエラーの表示に設定の行が混ざらない）。
// command を & { } で包めば Write-Error でも混ざらないが、exit code が 0 になってしまうので包まない。
func powershellScript(command string) string {
	s := "[Console]::OutputEncoding=[Text.Encoding]::UTF8\n$OutputEncoding=[Text.Encoding]::UTF8\n$ProgressPreference='SilentlyContinue'\n" + command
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
// cutEnd は末尾で、cutStart は先頭で切れている印。境目の欠けた文字は落とす。
func decodeOutput(b []byte, cutStart, cutEnd bool, oem func([]byte) string) string {
	if len(b) == 0 {
		return ""
	}
	if cutStart { // 先頭の欠けた続きバイトを落とす
		for k := 0; k < utf8.UTFMax && k < len(b); k++ {
			if utf8.Valid(b[k:]) {
				b = b[k:]
				break
			}
		}
	}
	if cutEnd { // 末尾の欠けた文字を落とす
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

// decodeCap は先頭と末尾を別々に直し、省いたところに印を入れてつなぐ。
func decodeCap(c capOut, oem func([]byte) string) string {
	if c.omitted == 0 {
		return decodeOutput(c.head, false, false, oem)
	}
	return decodeOutput(c.head, false, true, oem) +
		fmt.Sprintf("\n...（間の %d バイトを省いた）...\n", c.omitted) +
		decodeOutput(c.tail, true, false, oem)
}

func formatExecResult(r execResult, oem func([]byte) string) string {
	var sb strings.Builder
	if r.timedOut {
		sb.WriteString("timed_out: true（時間切れでプロセスを止めた。出力はそれまでの分）\n")
		sb.WriteString("exit_code: なし\n")
	} else {
		fmt.Fprintf(&sb, "exit_code: %d\n", r.exitCode)
	}
	if r.stdout.omitted > 0 {
		fmt.Fprintf(&sb, "stdout_truncated: true（上限 %d バイト。先頭と末尾だけ、間の %d バイトを省いた）\n", r.maxOutput, r.stdout.omitted)
	}
	if r.stderr.omitted > 0 {
		fmt.Fprintf(&sb, "stderr_truncated: true（上限 %d バイト。先頭と末尾だけ、間の %d バイトを省いた）\n", r.maxOutput, r.stderr.omitted)
	}
	sb.WriteString("--- stdout ---\n")
	sb.WriteString(decodeCap(r.stdout, oem))
	sb.WriteString("\n--- stderr ---\n")
	sb.WriteString(decodeCap(r.stderr, oem))
	sb.WriteString("\n")
	return sb.String()
}
