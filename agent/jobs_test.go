package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"botler/agent/config"
	"time"
	"unsafe"
)

// toolText は結果を、確かめやすい行の形にする（key: value の行と、--- stdout --- などの区切り）。
// 失敗のときは code と message を入れ、errData があればそれも同じ形で続ける。
func toolText(r toolOut) string {
	var sb strings.Builder
	d := r.data
	if !r.ok {
		fmt.Fprintf(&sb, "code: %s\nmessage: %s\n", r.code, r.message)
		if r.code == codeDeadlineExceeded {
			sb.WriteString("timed_out: true\n")
		}
		d = r.errData
	}
	for _, k := range []string{"job_id", "state", "exit_code"} {
		if v, ok := d[k]; ok && v != nil {
			fmt.Fprintf(&sb, "%s: %v\n", k, v)
		}
	}
	for _, k := range []string{"stdout", "stderr"} {
		if n, _ := d[k+"_omitted_bytes"].(int64); n > 0 {
			fmt.Fprintf(&sb, "%s_truncated: true\n", k)
		}
	}
	if _, ok := d["stdout"]; ok {
		fmt.Fprintf(&sb, "--- stdout ---\n%v\n--- stderr ---\n%v\n", d["stdout"], d["stderr"])
	}
	return sb.String()
}

func startJobArgs(command string, extra string) json.RawMessage {
	b, _ := json.Marshal(command)
	return json.RawMessage(`{"kind":"exec_command","args":{"command":` + string(b) + extra + `}}`)
}

func mustStart(t *testing.T, s *server, command, extra string) int {
	t.Helper()
	r := s.callTool("start_job", startJobArgs(command, extra))
	if !r.ok {
		t.Fatalf("start_job に失敗：%s", toolText(r))
	}
	var id int
	if _, err := fmt.Sscanf(toolText(r), "job_id: %d", &id); err != nil {
		t.Fatalf("job_id が読めない：%q", toolText(r))
	}
	return id
}

func status(t *testing.T, s *server, id int) string {
	t.Helper()
	r := s.callTool("job_status", json.RawMessage(fmt.Sprintf(`{"job_id":%d}`, id)))
	if !r.ok {
		t.Fatalf("job_status に失敗：%s", toolText(r))
	}
	return toolText(r)
}

func waitState(t *testing.T, s *server, id int, want string) string {
	t.Helper()
	for i := 0; i < 200; i++ {
		st := status(t, s, id)
		if strings.Contains(st, "state: "+want+"\n") {
			return st
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("job %d が %s にならない：%s", id, want, status(t, s, id))
	return ""
}

func stopAll(s *server, ids ...int) {
	for _, id := range ids {
		s.callTool("stop_job", json.RawMessage(fmt.Sprintf(`{"job_id":%d}`, id)))
	}
}

func TestStartJobRefusals(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	cases := []string{
		`{"kind":"click","args":{"x":1,"y":2}}`,
		`{"kind":"nope","args":{}}`,
		`{"args":{"command":"echo"}}`,
		`{"kind":"exec_command"}`,
		`{"kind":"exec_command","args":[]}`,
		`{"kind":"exec_command","args":{}}`,
		`{"kind":"exec_command","args":{"command":"echo","timeout_sec":-1}}`,
		`{"kind":"exec_command","args":{"command":"echo","timeout_sec":1.5}}`,
		`{"kind":"exec_command","args":{"command":"echo","timeout_sec":3601}}`,
		`{"kind":"exec_command","args":{"command":"echo","max_output_bytes":0}}`,
		`{"kind":"exec_command","args":{"command":"echo","max_output_bytes":1048577}}`,
		`{"kind":"exec_command","args":{"command":"echo","shell":"bash"}}`,
	}
	for _, c := range cases {
		r := s.callTool("start_job", json.RawMessage(c))
		if r.ok {
			t.Errorf("断るはず：%s", c)
		}
	}
	if s.jobs.next != 0 || s.jobs.running != 0 {
		t.Errorf("何も起動していないはず：next=%d running=%d", s.jobs.next, s.jobs.running)
	}
	// 許してよい境界
	id := mustStart(t, s, "echo ok", `,"timeout_sec":3600,"max_output_bytes":1`)
	waitState(t, s, id, "exited")
}

func TestJobLimit(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	var ids []int
	for i := 0; i < 3; i++ {
		ids = append(ids, mustStart(t, s, "ping -n 30 127.0.0.1", ""))
	}
	r := s.callTool("start_job", startJobArgs("echo 4", ""))
	if r.ok || !strings.Contains(toolText(r), "3 個") {
		t.Errorf("4 つ目は上限の数つきで断るはず：%v", r)
	}
	if r.code != codeFailedPrecond {
		t.Errorf("上限は failed_precondition のはず：%s", r.code)
	}
	stopAll(s, ids...)
	// 止めて空きができたら起動できる
	id := mustStart(t, s, "echo again", "")
	waitState(t, s, id, "exited")
}

func TestJobStatusRunningToExited(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	id := mustStart(t, s, "echo first& ping -n 3 127.0.0.1 >nul& echo second& echo err 1>&2& exit /b 7", "")
	st := status(t, s, id)
	if !strings.Contains(st, "state: running\n") || strings.Contains(st, "exit_code") {
		t.Errorf("始めは running で exit_code なし：%s", st)
	}
	st = waitState(t, s, id, "exited")
	if !strings.Contains(st, "exit_code: 7\n") {
		t.Errorf("exit_code が合わない：%s", st)
	}
	if !strings.Contains(st, "first") || !strings.Contains(st, "second") || strings.Count(st, "first") != 1 || strings.Count(st, "second") != 1 {
		t.Errorf("stdout に欠けか重なり：%s", st)
	}
	if !strings.Contains(st, "--- stderr ---\nerr") {
		t.Errorf("stderr が合わない：%s", st)
	}
	if st2 := status(t, s, id); st2 != st {
		t.Errorf("終わったあとの状態は同じはず：\n%s\n%s", st, st2)
	}
}

func TestJobStatusUnknown(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	for _, tool := range []string{"job_status", "stop_job"} {
		if r := s.callTool(tool, json.RawMessage(`{"job_id":99}`)); r.ok || r.code != codeNotFound {
			t.Errorf("%s：知らない番号は not_found のはず：%+v", tool, r)
		}
		if r := s.callTool(tool, json.RawMessage(`{}`)); r.ok {
			t.Errorf("%s：job_id なしは 失敗のはず", tool)
		}
	}
}

func TestJobTruncate(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	id := mustStart(t, s, "powershell -NoProfile -Command \"1..2000 | % { 'line' + $_ }\"", `,"max_output_bytes":200`)
	st := waitState(t, s, id, "exited")
	if !strings.Contains(st, "stdout_truncated: true") || !strings.Contains(st, "を省いた") {
		t.Errorf("切った印がない：%s", st)
	}
	if !strings.Contains(st, "line1\r\n") && !strings.Contains(st, "line1\n") {
		t.Errorf("先頭が残っていない：%s", st)
	}
	if !strings.Contains(st, "line2000") {
		t.Errorf("末尾が残っていない：%s", st)
	}
}

func TestStopJobKillsTree(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	// cmd の下に孫（ping）がいる。ping -n 78 で見分ける
	id := mustStart(t, s, "cmd /c ping -n 78 127.0.0.1", "")
	count := func() string {
		r := s.callTool("exec_command", json.RawMessage(`{"command":"(Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -like '*ping*-n 78*' } | Measure-Object).Count","shell":"powershell"}`))
		return strings.Replace(toolText(r), "\r", "", -1)
	}
	var seen bool
	for i := 0; i < 40 && !seen; i++ {
		seen = !strings.Contains(count(), "\n0\n")
		time.Sleep(100 * time.Millisecond)
	}
	if !seen {
		t.Fatalf("孫が見えない：%s", count())
	}
	r := s.callTool("stop_job", json.RawMessage(fmt.Sprintf(`{"job_id":%d}`, id)))
	if !r.ok || !strings.Contains(toolText(r), "stopped") {
		t.Fatalf("stop_job：%v", r)
	}
	st := status(t, s, id)
	if !strings.Contains(st, "state: stopped\n") || strings.Contains(st, "exit_code: 0") {
		t.Errorf("stopped のはず：%s", st)
	}
	if c := count(); !strings.Contains(c, "\n0\n") {
		t.Errorf("子の木が残っている：%s", c)
	}
	// すでに終わっている job への stop は 失敗にしない
	r = s.callTool("stop_job", json.RawMessage(fmt.Sprintf(`{"job_id":%d}`, id)))
	if !r.ok {
		t.Errorf("終わった job の stop は 失敗にしない：%v", r)
	}
}

func TestJobTimedOut(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	id := mustStart(t, s, "echo before& ping -n 30 127.0.0.1", `,"timeout_sec":1`)
	st := waitState(t, s, id, "timed_out")
	if !strings.Contains(st, "before") {
		t.Errorf("それまでの出力が要る：%s", st)
	}
}

func TestThreeJobsNoMixup(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	toks := []string{"AAAA", "BBBB", "CCCC"}
	var ids []int
	for i, tk := range toks {
		ids = append(ids, mustStart(t, s, fmt.Sprintf("echo out%s& echo err%s 1>&2& ping -n %d 127.0.0.1 >nul& exit /b %d", tk, tk, 2+i, 10+i), ""))
	}
	for i, id := range ids {
		st := waitState(t, s, id, "exited")
		if !strings.Contains(st, fmt.Sprintf("exit_code: %d\n", 10+i)) {
			t.Errorf("job %d の exit_code が違う：%s", id, st)
		}
		for j, tk := range toks {
			has := strings.Contains(st, "out"+tk) || strings.Contains(st, "err"+tk)
			if has != (i == j) {
				t.Errorf("job %d に %s が混ざった（または欠けた）：%s", id, tk, st)
			}
		}
	}
}

func TestFinishedJobsKept(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	var ids []int
	for i := 0; i < config.Default().Jobs.MaxFinished+3; i++ {
		id := mustStart(t, s, "echo x", "")
		waitState(t, s, id, "exited")
		ids = append(ids, id)
	}
	// 状態が exited になってから一覧に入るまでわずかにずれるので、少し待つ
	time.Sleep(200 * time.Millisecond)
	for i, id := range ids {
		known := s.jobs.get(id) != nil
		if want := i >= 3; known != want {
			t.Errorf("job %d：覚えている=%v、期待 %v", id, known, want)
		}
	}
	if r := s.callTool("job_status", json.RawMessage(fmt.Sprintf(`{"job_id":%d}`, ids[0]))); r.ok {
		t.Error("消えた番号は知らない番号として 失敗のはず")
	}
}

func TestScreenInputToolsAreSerialized(t *testing.T) {
	for _, n := range []string{"click", "press_key", "focus_window"} {
		if !usesScreenInput(n) {
			t.Errorf("%s は画面の入力を使う", n)
		}
	}
	for _, n := range []string{"exec_command", "start_job", "job_status", "stop_job"} {
		if usesScreenInput(n) {
			t.Errorf("%s は画面の入力を使わない", n)
		}
	}
	f := &gateInput{enter: make(chan string, 16), release: make(chan struct{})}
	s := &server{cfg: config.Default(), input: f}
	var wg sync.WaitGroup
	calls := []struct{ name, args string }{
		{"click", `{"x":1,"y":2}`},
		{"press_key", `{"key":"VK_A"}`},
		{"focus_window", `{"title":"x"}`},
		{"click", `{"x":3,"y":4}`},
	}
	for _, c := range calls {
		wg.Add(1)
		go func(name, args string) {
			defer wg.Done()
			s.callTool(name, json.RawMessage(args))
		}(c.name, c.args)
	}
	// 1 つが入力の中に入って止まっている間、ほかは入れない
	first := <-f.enter
	select {
	case second := <-f.enter:
		t.Fatalf("%s の入力中に %s が入った（鍵が効いていない）", first, second)
	case <-time.After(300 * time.Millisecond):
	}
	// そのあいだ、画面の入力を使わない tool は待たされない
	done := make(chan string, 1)
	go func() {
		r := s.callTool("exec_command", json.RawMessage(`{"command":"echo free"}`))
		done <- toolText(r)
	}()
	select {
	case out := <-done:
		if !strings.Contains(out, "free") {
			t.Errorf("exec_command の出力：%s", out)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("画面の入力を待たされた")
	}
	if r := s.callTool("job_status", json.RawMessage(`{"job_id":1}`)); r.ok {
		t.Error("job_status は待たずに（知らない番号として）返るはず")
	}
	close(f.release)
	wg.Wait()
	if f.maxActive != 1 {
		t.Errorf("同時に入力した数の最大は 1 のはず：%d", f.maxActive)
	}
}

// gateInput は入力の中で止まり、同時に入った数を数える。実際には何も送らない。
type gateInput struct {
	mu        sync.Mutex
	active    int
	maxActive int
	enter     chan string
	release   chan struct{}
}

func (g *gateInput) hold(name string) {
	g.mu.Lock()
	g.active++
	if g.active > g.maxActive {
		g.maxActive = g.active
	}
	g.mu.Unlock()
	g.enter <- name
	<-g.release
	g.mu.Lock()
	g.active--
	g.mu.Unlock()
}

func (g *gateInput) Click(x, y int) error      { g.hold("click"); return nil }
func (g *gateInput) PressKey(k keyCombo) error { g.hold("press_key"); return nil }
func (g *gateInput) FocusWindow(q focusQuery) (focusResult, error) {
	g.hold("focus_window")
	return focusResult{}, nil
}

// 画面の入力で止まっている間も、鍵を取らない tool は待たずに動く（callTool は並列に呼べる）。
func TestToolsParallel(t *testing.T) {
	f := &gateInput{enter: make(chan string, 16), release: make(chan struct{})}
	s := &server{cfg: config.Default(), input: f}
	done := make(chan toolOut, 1)
	go func() { done <- s.callTool("click", json.RawMessage(`{"x":1,"y":2}`)) }()
	<-f.enter
	r := s.callTool("exec_command", json.RawMessage(`{"command":"echo par"}`))
	if !r.ok || !strings.Contains(toolText(r), "par") {
		t.Fatalf("鍵を待たずに返るはず：%v", r)
	}
	select {
	case <-done:
		t.Fatal("click は鍵の先で止まっているはず")
	default:
	}
	close(f.release)
	if r := <-done; !r.ok {
		t.Fatalf("%v", r)
	}
}

func TestJobTimeoutZeroMeansNone(t *testing.T) {
	a, err := parseExecArgsWith(json.RawMessage(`{"command":"echo","timeout_sec":0}`), jobLimits(config.Default().Jobs))
	if err != nil || a.timeoutSec != 0 {
		t.Fatalf("0 は時間切れなしとして受ける：%v %+v", err, a)
	}
	a, err = parseExecArgsWith(json.RawMessage(`{"command":"echo"}`), jobLimits(config.Default().Jobs))
	if err != nil || a.timeoutSec != 600 {
		t.Fatalf("初期値は 600：%v %+v", err, a)
	}
	// exec_command（待つほう）の 0 は今までどおり断る
	if _, err := parseExecArgsWith(json.RawMessage(`{"command":"echo","timeout_sec":0}`), execCommandLimits(config.Default().ExecCommand)); err == nil {
		t.Error("exec_command の timeout_sec 0 は断るはず")
	}
	// 0 の job は、時間切れで止められることなく動き続け、stop_job で止まる
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	id := mustStart(t, s, "ping -n 30 127.0.0.1", `,"timeout_sec":0`)
	time.Sleep(1500 * time.Millisecond)
	if st := status(t, s, id); !strings.Contains(st, "state: running\n") {
		t.Errorf("running のまま：%s", st)
	}
	stopAll(s, id)
	waitState(t, s, id, "stopped")
}

// 本体が終わったら、出力の読み残しが済む前でも、すぐ上限の数から外れる。
func TestJobLimitFreedWhenBodyExits(t *testing.T) {
	s := &server{cfg: config.Default(), input: &fakeInput{}}
	var ids []int
	// cmd はすぐ終わるが、start /b の ping がパイプを握ったまま残る（読み終わりは約 1 秒の猶予で打ち切る）
	for i := 0; i < 3; i++ {
		ids = append(ids, mustStart(t, s, "start /b ping -n 6 127.0.0.1", ""))
	}
	var id4 int
	ok := false
	for i := 0; i < 40 && !ok; i++ {
		r := s.callTool("start_job", startJobArgs("echo fourth", ""))
		if r.ok {
			ok = true
			fmt.Sscanf(toolText(r), "job_id: %d", &id4)
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ok {
		t.Fatal("本体が終わったあとも上限で断られ続けた")
	}
	// 出力を読み終えるまでは state を変えない（state が終わりなら出力は出そろっている）
	if st := status(t, s, ids[0]); !strings.Contains(st, "state: running\n") {
		t.Errorf("読み終えるまでは running のはず（上限から外れるのが遅れていないか）：%s", st)
	}
	for _, id := range ids {
		waitState(t, s, id, "exited")
	}
	waitState(t, s, id4, "exited")
}

// start_job の Job Object には KILL_ON_JOB_CLOSE が付き、exec_command のものには付かない。
func TestKillOnJobCloseFlag(t *testing.T) {
	flags := func(killOnClose bool) uint32 {
		p, err := spawn(execArgs{command: "ping -n 20 127.0.0.1", shell: "cmd", timeoutSec: 30, maxOutput: 1024}, killOnClose)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { p.kill(); <-p.waited; p.finish() }()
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
