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
	procSetInformationJob    = kernel32.NewProc("SetInformationJobObject")
)

const (
	createNoWindow    = 0x08000000
	processSetQuota   = 0x0100
	processTerminate  = 0x0001
	handleFlagInherit = 0x00000001

	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x2000
	pipeDrainGrace                    = time.Second
	afterKillWait                     = 3 * time.Second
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

// spawnMu は、パイプを作ってから子を起動し、書き側を閉じるまでを 1 つずつにする。
// 並列に起動したときに、ほかの子が書き側のハンドルを引き継いで、読みの終わりが来なくなるのを防ぐ。
var spawnMu sync.Mutex

// spawned は起動した子プロセスと、その出力の読み手。
type spawned struct {
	cmd              *exec.Cmd
	outR, errR       *os.File
	so, se           *capBuf
	outDone, errDone chan struct{}
	waited           chan error
	mu               sync.Mutex
	job              uintptr // Job Object。閉じたあとは 0
}

// setKillOnClose は Job Object に JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE を付ける。
// ハンドルが閉じたとき（finish、または Agent のプロセスが終わったとき）に、Job の中の子の木が止まる。
// JOBOBJECT_EXTENDED_LIMIT_INFORMATION は 32 ビットで 112 バイト、64 ビットで 144 バイト。
// LimitFlags は先頭から 16 バイト目（どちらも同じ）。ほかは 0 のままでよい。
func setKillOnClose(job uintptr) bool {
	size := 112
	if unsafe.Sizeof(uintptr(0)) == 8 {
		size = 144
	}
	buf := make([]byte, size)
	*(*uint32)(unsafe.Pointer(&buf[16])) = jobObjectLimitKillOnJobClose
	r, _, _ := procSetInformationJob.Call(job, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&buf[0])), uintptr(size))
	return r != 0
}

// spawn は a を起動する（待たずに戻る）。起動できなかったときだけ err を返す。
// killOnClose が true なら、Job Object に KILL_ON_JOB_CLOSE を付ける（start_job 用）。
func spawn(a execArgs, killOnClose bool) (*spawned, error) {
	cmd := exec.Command(os.Getenv("ComSpec"))
	if a.shell == "powershell" {
		ps, err := exec.LookPath("powershell.exe")
		if err != nil {
			return nil, fmt.Errorf("powershell.exe が見つからない：%v", err)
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

	spawnMu.Lock()
	defer spawnMu.Unlock()
	// Agent 自身の stdin・stdout を、子プロセスが引き継がないようにする。子の stdin は NUL
	noInherit(os.Stdin)
	noInherit(os.Stdout)
	cmd.Stdin = nil

	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		return nil, err
	}
	noInherit(outR)
	noInherit(errR)
	cmd.Stdout, cmd.Stderr = outW, errW

	if err := cmd.Start(); err != nil {
		outR.Close()
		outW.Close()
		errR.Close()
		errW.Close()
		return nil, fmt.Errorf("起動できない：%v", err)
	}
	outW.Close()
	errW.Close()

	p := &spawned{cmd: cmd, outR: outR, errR: errR, so: &capBuf{max: a.maxOutput}, se: &capBuf{max: a.maxOutput},
		outDone: make(chan struct{}), errDone: make(chan struct{}), waited: make(chan error, 1)}
	go p.so.drain(outR, p.outDone)
	go p.se.drain(errR, p.errDone)

	// 子の木ごと止められるよう Job Object に入れる（できなければ本体だけ止める）
	// exec_command には KILL_ON_JOB_CLOSE を付けない（start で起動した GUI アプリが、終わったあとも残れるように）
	if j, _, _ := procCreateJobObjectW.Call(0, 0); j != 0 {
		if killOnClose && !setKillOnClose(j) {
			syscall.CloseHandle(syscall.Handle(j))
			cmd.Process.Kill()
			outR.Close()
			errR.Close()
			return nil, fmt.Errorf("起動できない：Job Object の設定に失敗した")
		}
		if h, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(cmd.Process.Pid)); err == nil {
			if r, _, _ := procAssignProcessToJob.Call(j, uintptr(h)); r != 0 {
				p.job = j
			}
			syscall.CloseHandle(h)
		}
		if p.job == 0 {
			syscall.CloseHandle(syscall.Handle(j))
		}
	}
	go func() { p.waited <- cmd.Wait() }()
	return p, nil
}

// kill は子の木ごと止める。finish のあとに呼んでも害はない。
func (p *spawned) kill() {
	p.mu.Lock()
	if p.job != 0 {
		procTerminateJobObject.Call(p.job, 1)
	}
	p.mu.Unlock()
	p.cmd.Process.Kill()
}

// finish は、子が終わったあとに出力の読み終わりを（少しだけ）待ち、後始末をする。
func (p *spawned) finish() {
	// 孫プロセスがパイプを握ったままでも戻れるよう、読み終わりを待つのは少しだけ
	// 締め切りは 1 本の合図（閉じたチャンネル）にして、何本目の待ちでも同じ時刻で切る
	expired := make(chan struct{})
	graceTimer := time.AfterFunc(pipeDrainGrace, func() { close(expired) })
	for _, d := range []chan struct{}{p.outDone, p.errDone} {
		select {
		case <-d:
		case <-expired:
		}
	}
	graceTimer.Stop()
	// 読み中のパイプは Close が読みの終わりまで戻らないので、別の goroutine で閉じる
	go p.outR.Close()
	go p.errR.Close()
	p.mu.Lock()
	if p.job != 0 {
		syscall.CloseHandle(syscall.Handle(p.job))
		p.job = 0
	}
	p.mu.Unlock()
}

// exitCodeOf は Wait の結果から終了コードを取り出す。
func exitCodeOf(werr error) (int, error) {
	if ee, ok := werr.(*exec.ExitError); ok {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok {
			return ws.ExitStatus(), nil
		}
		return 0, nil
	} else if werr != nil {
		return 0, fmt.Errorf("待っている途中で失敗：%v", werr)
	}
	return 0, nil
}

// runCommand は a を走らせる。起動できなかったときだけ err を返す。
func runCommand(a execArgs) (execResult, error) {
	var res execResult
	p, err := spawn(a, false)
	if err != nil {
		return res, err
	}
	timer := time.NewTimer(time.Duration(a.timeoutSec) * time.Second)
	defer timer.Stop()
	var werr error
	select {
	case werr = <-p.waited:
	case <-timer.C:
		res.timedOut = true
		p.kill()
		select {
		case werr = <-p.waited:
		case <-time.After(afterKillWait):
		}
	}
	p.finish()

	res.stdout, res.stderr, res.maxOutput = p.so.snapshot(), p.se.snapshot(), a.maxOutput
	if !res.timedOut {
		code, err := exitCodeOf(werr)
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
		out.errData = execOutData(res, oemToUTF8)
		return out
	}
	return toolOK(execData(res, oemToUTF8))
}
