package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procMultiByteToWideChar  = kernel32.NewProc("MultiByteToWideChar")
	procGetOEMCP             = kernel32.NewProc("GetOEMCP")
	procCreateJobObjectW     = kernel32.NewProc("CreateJobObjectW")
	procAssignProcessToJob   = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject   = kernel32.NewProc("TerminateJobObject")
	procSetHandleInformation = kernel32.NewProc("SetHandleInformation")
)

const (
	createNoWindow    = 0x08000000
	processSetQuota   = 0x0100
	processTerminate  = 0x0001
	handleFlagInherit = 0x00000001
	pipeDrainGrace    = time.Second
	afterKillWait     = 3 * time.Second
)

// oemToUTF8 は OEM コードページ（GetOEMCP。コンソールの有無によらない）の文字列を UTF-8 にする。
func oemToUTF8(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	cp, _, _ := procGetOEMCP.Call()
	n, _, _ := procMultiByteToWideChar.Call(cp, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0)
	if n == 0 {
		return string(b)
	}
	w := make([]uint16, n)
	procMultiByteToWideChar.Call(cp, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&w[0])), n)
	return string(utf16.Decode(w))
}

// capBuf は先頭 max/2 バイトと末尾 max-max/2 バイトだけ貯め、間は捨てる（パイプは読み続ける）。
// max が 0 なら全部貯める。
type capBuf struct {
	mu      sync.Mutex
	max     int
	head    []byte
	tail    []byte
	omitted int64
}

func (c *capBuf) add(p []byte) {
	if c.max == 0 {
		c.head = append(c.head, p...)
		return
	}
	headMax, tailMax := c.max/2, c.max-c.max/2
	if room := headMax - len(c.head); room > 0 {
		if room > len(p) {
			room = len(p)
		}
		c.head = append(c.head, p[:room]...)
		p = p[room:]
	}
	if len(p) == 0 {
		return
	}
	c.tail = append(c.tail, p...)
	if over := len(c.tail) - tailMax; over > 0 {
		c.omitted += int64(over)
		n := copy(c.tail, c.tail[over:])
		c.tail = c.tail[:n]
	}
}

func (c *capBuf) drain(r io.Reader, done chan<- struct{}) {
	defer close(done)
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			c.mu.Lock()
			c.add(buf[:n])
			c.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (c *capBuf) snapshot() capOut {
	c.mu.Lock()
	defer c.mu.Unlock()
	return capOut{append([]byte(nil), c.head...), append([]byte(nil), c.tail...), c.omitted}
}

func noInherit(f *os.File) {
	procSetHandleInformation.Call(f.Fd(), handleFlagInherit, 0)
}

// runCommand は a を走らせる。起動できなかったときだけ err を返す。
func runCommand(a execArgs) (execResult, error) {
	var res execResult
	cmd := exec.Command(os.Getenv("ComSpec"))
	if a.shell == "powershell" {
		ps, err := exec.LookPath("powershell.exe")
		if err != nil {
			return res, fmt.Errorf("powershell.exe が見つからない：%v", err)
		}
		cmd = exec.Command(ps)
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + ps + `" -NoProfile -NonInteractive -OutputFormat Text -EncodedCommand ` + powershellScript(a.command)}
	} else {
		if cmd.Path == "" || os.Getenv("ComSpec") == "" {
			cmd = exec.Command("cmd.exe")
		}
		// /s で外側の引用符だけを外させ、中身（| & > " など）はそのまま cmd に届ける
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + cmd.Path + `" /s /c "` + a.command + `"`}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags = createNoWindow

	// Agent 自身の stdin（MCP の通り道）を、子プロセスが引き継がないようにする。子の stdin は NUL
	noInherit(os.Stdin)
	noInherit(os.Stdout)
	cmd.Stdin = nil

	outR, outW, err := os.Pipe()
	if err != nil {
		return res, err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		return res, err
	}
	noInherit(outR)
	noInherit(errR)
	cmd.Stdout, cmd.Stderr = outW, errW

	if err := cmd.Start(); err != nil {
		outR.Close()
		outW.Close()
		errR.Close()
		errW.Close()
		return res, fmt.Errorf("起動できない：%v", err)
	}
	outW.Close()
	errW.Close()

	so, se := &capBuf{max: a.maxOutput}, &capBuf{max: a.maxOutput}
	outDone, errDone := make(chan struct{}), make(chan struct{})
	go so.drain(outR, outDone)
	go se.drain(errR, errDone)

	// 子の木ごと止められるよう Job Object に入れる（できなければ本体だけ止める）
	var job uintptr
	if j, _, _ := procCreateJobObjectW.Call(0, 0); j != 0 {
		if h, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(cmd.Process.Pid)); err == nil {
			if r, _, _ := procAssignProcessToJob.Call(j, uintptr(h)); r != 0 {
				job = j
			}
			syscall.CloseHandle(h)
		}
		if job == 0 {
			syscall.CloseHandle(syscall.Handle(j))
		}
	}
	kill := func() {
		if job != 0 {
			procTerminateJobObject.Call(job, 1)
		}
		cmd.Process.Kill()
	}

	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	timer := time.NewTimer(time.Duration(a.timeoutSec) * time.Second)
	defer timer.Stop()
	var werr error
	select {
	case werr = <-waited:
	case <-timer.C:
		res.timedOut = true
		kill()
		select {
		case werr = <-waited:
		case <-time.After(afterKillWait):
		}
	}
	// 孫プロセスがパイプを握ったままでも戻れるよう、読み終わりを待つのは少しだけ
	// 締め切りは 1 本の合図（閉じたチャンネル）にして、何本目の待ちでも同じ時刻で切る
	expired := make(chan struct{})
	graceTimer := time.AfterFunc(pipeDrainGrace, func() { close(expired) })
	for _, d := range []chan struct{}{outDone, errDone} {
		select {
		case <-d:
		case <-expired:
		}
	}
	graceTimer.Stop()
	// 読み中のパイプは Close が読みの終わりまで戻らないので、別の goroutine で閉じる
	go outR.Close()
	go errR.Close()
	if job != 0 {
		syscall.CloseHandle(syscall.Handle(job))
	}

	res.stdout, res.stderr, res.maxOutput = so.snapshot(), se.snapshot(), a.maxOutput
	if !res.timedOut {
		if ee, ok := werr.(*exec.ExitError); ok {
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok {
				res.exitCode = ws.ExitStatus()
			}
		} else if werr != nil {
			return res, fmt.Errorf("待っている途中で失敗：%v", werr)
		}
	}
	return res, nil
}

func (s *server) execCommand(args []byte) map[string]interface{} {
	a, err := parseExecArgs(args)
	if err != nil {
		return toolResult(err.Error(), true)
	}
	res, err := runCommand(a)
	if err != nil {
		return toolResult("exec_command に失敗："+err.Error(), true)
	}
	return toolResult(formatExecResult(res, oemToUTF8), res.timedOut)
}
