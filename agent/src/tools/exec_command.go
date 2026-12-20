package tools

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"botler/agent/src/win"
)

const (
	minTimeoutSec = 1
)

// ExecArgs は exec_command の検査済みの引数。
type ExecArgs struct {
	Command    string
	Shell      string // "cmd" か "powershell"
	TimeoutSec int
	MaxOutput  int // 0 は上限なし

	AfterKillWait time.Duration // 時間切れで止めたあと、終わるのを待つ長さ
}

// execResult は走らせた結果。
type execResult struct {
	stdout, stderr win.Output // 上限で切ったあと、デコード前
	exitCode       int
	timedOut       bool
	maxOutput      int
}

// ExecLimits は exec_command 系の引数の範囲と初期値。値は呼ぶ側（設定を読む側）が決めて渡す。
type ExecLimits struct {
	Tool                            string
	DefTimeout, MaxTimeout          int
	DefMaxOut, MinMaxOut, MaxMaxOut int           // MinMaxOut は max_output_bytes の下限（0 なら上限なしを許す）、MaxMaxOut は上限
	ZeroTimeout                     bool          // timeout_sec の 0 を「時間切れなし」として許す
	AfterKillWait                   time.Duration // 時間切れで止めたあと、終わるのを待つ長さ
}

// ParseExecArgs は exec_command 系の引数を読んで確かめる。
func ParseExecArgs(raw json.RawMessage, lim ExecLimits) (ExecArgs, error) {
	var a struct {
		Command    *string  `json:"command"`
		Shell      *string  `json:"shell"`
		TimeoutSec *JSONInt `json:"timeout_sec"`
		MaxOutput  *JSONInt `json:"max_output_bytes"`
	}
	if err := DecodeArgs(raw, &a); err != nil || a.Command == nil {
		return ExecArgs{}, fmt.Errorf("%s には文字列の command が要る", lim.Tool)
	}
	r := ExecArgs{Command: *a.Command, Shell: "cmd", TimeoutSec: lim.DefTimeout, MaxOutput: lim.DefMaxOut, AfterKillWait: lim.AfterKillWait}
	if strings.TrimSpace(r.Command) == "" {
		return r, fmt.Errorf("command が空")
	}
	if strings.ContainsRune(r.Command, 0) {
		return r, fmt.Errorf("command に NUL 文字は入れられない")
	}
	if a.Shell != nil {
		if *a.Shell != "cmd" && *a.Shell != "powershell" {
			return r, fmt.Errorf("shell は \"cmd\" か \"powershell\" だけ：%q", *a.Shell)
		}
		r.Shell = *a.Shell
	}
	if a.TimeoutSec != nil {
		t := *a.TimeoutSec
		if lim.ZeroTimeout && t == 0 {
			r.TimeoutSec = 0 // 時間切れなし
		} else if t < minTimeoutSec || t > JSONInt(lim.MaxTimeout) {
			if lim.ZeroTimeout {
				return r, fmt.Errorf("timeout_sec は 0（時間切れなし）か %d〜%d の整数", minTimeoutSec, lim.MaxTimeout)
			}
			return r, fmt.Errorf("timeout_sec は %d〜%d の整数", minTimeoutSec, lim.MaxTimeout)
		} else {
			r.TimeoutSec = int(t)
		}
	}
	if a.MaxOutput != nil {
		m := *a.MaxOutput
		if m < JSONInt(lim.MinMaxOut) || m > JSONInt(lim.MaxMaxOut) {
			if lim.MinMaxOut == 0 {
				return r, fmt.Errorf("max_output_bytes は 0〜%d の整数（0 は上限なし）", lim.MaxMaxOut)
			}
			return r, fmt.Errorf("max_output_bytes は %d〜%d の整数（0 の上限なしは受けない）", lim.MinMaxOut, lim.MaxMaxOut)
		}
		r.MaxOutput = int(m)
	}
	return r, nil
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
func decodeCap(c win.Output, oem func([]byte) string) string {
	return DecodeCapLive(c, false, oem)
}

// DecodeCapLive は、まだ出力が増えている途中なら live を true にする。
// 末尾の欠けた文字（次の読みで続きが来る）を落とし、文字化けさせない。
func DecodeCapLive(c win.Output, live bool, oem func([]byte) string) string {
	if c.Omitted == 0 {
		return decodeOutput(c.Head, false, live, oem)
	}
	return decodeOutput(c.Head, false, true, oem) +
		fmt.Sprintf("\n...（間の %d バイトを省いた）...\n", c.Omitted) +
		decodeOutput(c.Tail, true, live, oem)
}

// execOutData は出力の 4 項目（stdout・stderr と、省いたバイト数）。
func execOutData(r execResult, oem func([]byte) string) map[string]interface{} {
	return map[string]interface{}{
		"stdout":               decodeCap(r.stdout, oem),
		"stderr":               decodeCap(r.stderr, oem),
		"stdout_omitted_bytes": r.stdout.Omitted,
		"stderr_omitted_bytes": r.stderr.Omitted,
	}
}

// execData は exec_command の data。
func execData(r execResult, oem func([]byte) string) map[string]interface{} {
	d := execOutData(r, oem)
	d["exit_code"] = r.exitCode
	return d
}

// runCommand は a を走らせる。起動できなかったときだけ err を返す。
func runCommand(a ExecArgs) (execResult, error) {
	var res execResult
	p, err := win.Spawn(a.Shell, a.Command, a.MaxOutput, false)
	if err != nil {
		return res, err
	}
	timer := time.NewTimer(time.Duration(a.TimeoutSec) * time.Second)
	defer timer.Stop()
	var werr error
	select {
	case werr = <-p.Waited():
	case <-timer.C:
		res.timedOut = true
		p.Kill()
		select {
		case werr = <-p.Waited():
		case <-time.After(a.AfterKillWait):
		}
	}
	p.Finish()

	res.stdout, res.stderr, res.maxOutput = p.Stdout(), p.Stderr(), a.MaxOutput
	if !res.timedOut {
		code, err := win.ExitCode(werr)
		if err != nil {
			return res, err
		}
		res.exitCode = code
	}
	return res, nil
}

// ExecCommand は tool exec_command。引数の範囲は lim で決まる。
func ExecCommand(args []byte, lim ExecLimits) Out {
	a, err := ParseExecArgs(args, lim)
	if err != nil {
		return Invalid(err.Error())
	}
	res, err := runCommand(a)
	if err != nil {
		return Internal("exec_command に失敗：" + err.Error())
	}
	if res.timedOut {
		out := Fail(CodeDeadlineExceeded, fmt.Sprintf("%d 秒でタイムアウト。プロセスを終了した", a.TimeoutSec))
		out.ErrData = execOutData(res, win.OEMToUTF8)
		return out
	}
	return OK(execData(res, win.OEMToUTF8))
}
