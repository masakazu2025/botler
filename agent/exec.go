package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"botler/agent/config"
	"botler/agent/win"
)

const (
	minTimeoutSec = 1
	afterKillWait = 3 * time.Second // 止めたあと、終わるのを待つ長さ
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
	stdout, stderr win.Output // 上限で切ったあと、デコード前
	exitCode       int
	timedOut       bool
	maxOutput      int
}

// execLimits は exec_command 系の引数の範囲と初期値。
type execLimits struct {
	tool                    string
	defTimeout, maxTimeout  int
	defMaxOut, minMax, maxM int  // minMax は max_output_bytes の下限（0 なら上限なしを許す）
	zeroTimeout             bool // timeout_sec の 0 を「時間切れなし」として許す
}

// execCommandLimits は exec_command の引数の範囲。値は設定（config）から来る。
func execCommandLimits(c config.ExecCommand) execLimits {
	return execLimits{"exec_command", c.DefaultTimeoutSec, c.MaxTimeoutSec, c.DefaultMaxOutputBytes, 0, c.MaxMaxOutputBytes, false}
}

func parseExecArgsWith(raw json.RawMessage, lim execLimits) (execArgs, error) {
	var a struct {
		Command    *string  `json:"command"`
		Shell      *string  `json:"shell"`
		TimeoutSec *jsonInt `json:"timeout_sec"`
		MaxOutput  *jsonInt `json:"max_output_bytes"`
	}
	if err := decodeArgs(raw, &a); err != nil || a.Command == nil {
		return execArgs{}, fmt.Errorf("%s には文字列の command が要る", lim.tool)
	}
	r := execArgs{command: *a.Command, shell: "cmd", timeoutSec: lim.defTimeout, maxOutput: lim.defMaxOut}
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
		if lim.zeroTimeout && t == 0 {
			r.timeoutSec = 0 // 時間切れなし
		} else if t < minTimeoutSec || t > jsonInt(lim.maxTimeout) {
			if lim.zeroTimeout {
				return r, fmt.Errorf("timeout_sec は 0（時間切れなし）か %d〜%d の整数", minTimeoutSec, lim.maxTimeout)
			}
			return r, fmt.Errorf("timeout_sec は %d〜%d の整数", minTimeoutSec, lim.maxTimeout)
		} else {
			r.timeoutSec = int(t)
		}
	}
	if a.MaxOutput != nil {
		m := *a.MaxOutput
		if m < jsonInt(lim.minMax) || m > jsonInt(lim.maxM) {
			if lim.minMax == 0 {
				return r, fmt.Errorf("max_output_bytes は 0〜%d の整数（0 は上限なし）", lim.maxM)
			}
			return r, fmt.Errorf("max_output_bytes は %d〜%d の整数（0 の上限なしは受けない）", lim.minMax, lim.maxM)
		}
		r.maxOutput = int(m)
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
	return decodeCapLive(c, false, oem)
}

// decodeCapLive は、まだ出力が増えている途中なら live を true にする。
// 末尾の欠けた文字（次の読みで続きが来る）を落とし、文字化けさせない。
func decodeCapLive(c win.Output, live bool, oem func([]byte) string) string {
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
func runCommand(a execArgs) (execResult, error) {
	var res execResult
	p, err := win.Spawn(a.shell, a.command, a.maxOutput, false)
	if err != nil {
		return res, err
	}
	timer := time.NewTimer(time.Duration(a.timeoutSec) * time.Second)
	defer timer.Stop()
	var werr error
	select {
	case werr = <-p.Waited():
	case <-timer.C:
		res.timedOut = true
		p.Kill()
		select {
		case werr = <-p.Waited():
		case <-time.After(afterKillWait):
		}
	}
	p.Finish()

	res.stdout, res.stderr, res.maxOutput = p.Stdout(), p.Stderr(), a.maxOutput
	if !res.timedOut {
		code, err := win.ExitCode(werr)
		if err != nil {
			return res, err
		}
		res.exitCode = code
	}
	return res, nil
}

func (s *server) execCommand(args []byte) toolOut {
	a, err := parseExecArgsWith(args, execCommandLimits(s.cfg.ExecCommand))
	if err != nil {
		return toolInvalid(err.Error())
	}
	res, err := runCommand(a)
	if err != nil {
		return toolInternal("exec_command に失敗：" + err.Error())
	}
	if res.timedOut {
		out := toolFail(codeDeadlineExceeded, fmt.Sprintf("%d 秒でタイムアウト。プロセスを終了した", a.timeoutSec))
		out.errData = execOutData(res, win.OEMToUTF8)
		return out
	}
	return toolOK(execData(res, win.OEMToUTF8))
}
