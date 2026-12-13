package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// 次の値は botler.json（config.go）で変えられる。起動のときに applyConfig が入れる（動き出したあとは変えない）。
var (
	maxRunningJobs    = 3  // 同時に動かせる job の数
	maxFinishedJobs   = 16 // 終わった job を覚えておく数（新しいほうから）
	jobDefaultTimeout = 600
	jobMaxTimeout     = 3600
	jobDefaultMaxOut  = 65536
	jobMaxMaxOut      = 1 << 20
)

const (
	jobStopWait        = 5 * time.Second
	jobStateRunning    = "running"
	jobStateExited     = "exited"
	jobStateTimedOut   = "timed_out"
	jobStateStopped    = "stopped"
	jobStatusToolName  = "job_status"
	stopJobToolName    = "stop_job"
	execCommandKindKey = "exec_command"
	screenshotKindKey  = "screenshot"
)

// jobLimits は start_job の kind=exec_command の引数の範囲。メモリを守るため、出力の上限なし（0）は受けない。
var jobLimits = makeJobLimits()

func makeJobLimits() execLimits {
	return execLimits{execCommandKindKey, jobDefaultTimeout, jobMaxTimeout, jobDefaultMaxOut, 1, jobMaxMaxOut, true}
}

// jobKinds は start_job が受ける kind の一覧（許可の一覧はここ 1 か所）。
// 値は args を検査して、起動する関数を返す。画面の入力を使うものはここに入れない。
// 新しい kind（例：スクリーンショットの連射）は、ここに足す。
var jobKinds = map[string]func(s *server, args json.RawMessage) (jobStarter, error){
	execCommandKindKey: func(s *server, args json.RawMessage) (jobStarter, error) {
		a, err := parseExecArgsWith(args, jobLimits)
		if err != nil {
			return nil, err
		}
		return func(id int) (jobProc, int, error) {
			p, err := spawn(a, true)
			if err != nil {
				return nil, 0, err
			}
			return &execProc{p}, a.timeoutSec, nil
		}, nil
	},
	screenshotKindKey: parseScreenshotJob,
}

// jobStarter は job の本体を起動する。引数は job_id。時間切れの秒数も返す。
type jobStarter func(id int) (jobProc, int, error)

// jobProc は job の本体（子プロセス、または撮り続ける仕事）。
type jobProc interface {
	waitCh() <-chan error // 終わったら 1 回だけ結果が来る
	kill()                // 止める（終わったあとに呼んでも害はない）
	finish()              // 終わったあとの後始末
}

// execProc は子プロセスの job。
type execProc struct{ *spawned }

func (e *execProc) waitCh() <-chan error { return e.waited }

func jobKindNames() string {
	var n []string
	for k := range jobKinds {
		n = append(n, k)
	}
	sort.Strings(n)
	return strings.Join(n, "・")
}

type job struct {
	id        int
	mu        sync.Mutex
	state     string
	exitCode  int
	hasExit   bool
	timedOut  bool // 時間切れで止める
	stopReq   bool
	maxOutput int
	p         jobProc
	done      chan struct{}
}

// jobManager は job の一覧。ゼロ値で使える。
type jobManager struct {
	mu       sync.Mutex
	next     int
	running  int // 動いている（起動中を含む）数
	jobs     map[int]*job
	finished []int // 終わった順
}

// start は上限を確かめて起動し、job_id を返す。上限を超えるときは起動しない。
func (m *jobManager) start(st jobStarter) (int, error) {
	m.mu.Lock()
	if m.running >= maxRunningJobs {
		m.mu.Unlock()
		return 0, fmt.Errorf("起動していない。同時に動かせる job は %d 個まで（今 %d 個動いている）。終わるのを待つか stop_job で止める", maxRunningJobs, m.running)
	}
	m.running++
	m.next++
	id := m.next // 起動に失敗したら返す
	m.mu.Unlock()

	p, timeoutSec, err := st(id)
	if err != nil {
		m.mu.Lock()
		m.running--
		if m.next == id {
			m.next--
		}
		m.mu.Unlock()
		return 0, err
	}
	j := &job{id: id, state: jobStateRunning, p: p, done: make(chan struct{})}
	if ep, ok := p.(*execProc); ok && ep.so != nil {
		j.maxOutput = ep.so.max
	}
	m.mu.Lock()
	if m.jobs == nil {
		m.jobs = map[int]*job{}
	}
	m.jobs[j.id] = j
	m.mu.Unlock()
	go m.watch(j, timeoutSec)
	return j.id, nil
}

// watch は子の終わり（または時間切れ）を見張り、出力を読み終えてから state を決める。
func (m *jobManager) watch(j *job, timeoutSec int) {
	p := j.p
	// timeoutSec が 0 なら時間切れの見張りを付けない（nil のチャンネルは選ばれない）
	var timeout <-chan time.Time
	if timeoutSec > 0 {
		timer := time.NewTimer(time.Duration(timeoutSec) * time.Second)
		defer timer.Stop()
		timeout = timer.C
	}
	var werr error
	select {
	case werr = <-p.waitCh():
	case <-timeout:
		j.mu.Lock()
		j.timedOut = true
		j.mu.Unlock()
		p.kill()
		select {
		case werr = <-p.waitCh():
		case <-time.After(afterKillWait):
		}
	}
	// 本体が終わったので、すぐ上限の数から外す。出力の読み残しはこのあと裏で読み終える
	m.mu.Lock()
	m.running--
	m.mu.Unlock()
	p.finish()

	j.mu.Lock()
	switch {
	case j.stopReq:
		j.state = jobStateStopped
	case j.timedOut:
		j.state = jobStateTimedOut
	default:
		j.state = jobStateExited
		if ec, ok := p.(interface{ exitCode() int }); ok {
			j.exitCode, j.hasExit = ec.exitCode(), true
		} else if code, err := exitCodeOf(werr); err == nil {
			j.exitCode, j.hasExit = code, true
		}
	}
	j.mu.Unlock()

	m.mu.Lock()
	m.finished = append(m.finished, j.id)
	for len(m.finished) > maxFinishedJobs {
		delete(m.jobs, m.finished[0])
		m.finished = m.finished[1:]
	}
	m.mu.Unlock()
	close(j.done)
}

func (m *jobManager) get(id int) *job {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.jobs[id]
}

func parseJobID(args json.RawMessage, tool string) (int, error) {
	var a struct {
		JobID *float64 `json:"job_id"`
	}
	if err := json.Unmarshal(args, &a); err != nil || a.JobID == nil || *a.JobID != float64(int(*a.JobID)) {
		return 0, fmt.Errorf("%s には整数の job_id が要る", tool)
	}
	return int(*a.JobID), nil
}

func (s *server) startJob(args json.RawMessage) map[string]interface{} {
	var a struct {
		Kind *string         `json:"kind"`
		Args json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal(args, &a); err != nil || a.Kind == nil {
		return toolResult("start_job には文字列の kind と、オブジェクトの args が要る", true)
	}
	parse, ok := jobKinds[*a.Kind]
	if !ok {
		return toolResult(fmt.Sprintf("起動していない。kind %q は並列では動かせない（画面の入力を使うものと知らないものは断る）。許可している kind：%s", *a.Kind, jobKindNames()), true)
	}
	var obj map[string]json.RawMessage
	if len(a.Args) == 0 || json.Unmarshal(a.Args, &obj) != nil || obj == nil {
		return toolResult("起動していない。args はオブジェクトで書く", true)
	}
	st, err := parse(s, a.Args)
	if err != nil {
		return toolResult("起動していない。args がおかしい："+err.Error(), true)
	}
	id, err := s.jobs.start(st)
	if err != nil {
		return toolResult(err.Error(), true)
	}
	return toolResult(fmt.Sprintf("job_id: %d\nstate: running\n", id), false)
}

func (s *server) jobStatus(args json.RawMessage) map[string]interface{} {
	id, err := parseJobID(args, jobStatusToolName)
	if err != nil {
		return toolResult(err.Error(), true)
	}
	j := s.jobs.get(id)
	if j == nil {
		return toolResult(fmt.Sprintf("job_id %d は知らない（まだ起動していないか、古くて消えた。終わった job は新しいほうから %d 個だけ覚える）", id, maxFinishedJobs), true)
	}
	if sp, ok := j.p.(*shotRun); ok {
		return toolResult(s.shotJobStatus(j, sp), false)
	}
	ep := j.p.(*execProc)
	// 出力を先に取り、そのあとで state を読む。state が終わっていれば、取った出力は最後まで入っている
	stdout, stderr := ep.so.snapshot(), ep.se.snapshot()
	j.mu.Lock()
	state, code, hasExit := j.state, j.exitCode, j.hasExit
	j.mu.Unlock()
	live := state == jobStateRunning
	if !live {
		stdout, stderr = ep.so.snapshot(), ep.se.snapshot()
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "job_id: %d\nstate: %s\n", id, state)
	if hasExit {
		fmt.Fprintf(&sb, "exit_code: %d\n", code)
	} else if !live {
		sb.WriteString("exit_code: なし\n")
	}
	if stdout.omitted > 0 {
		fmt.Fprintf(&sb, "stdout_truncated: true（上限 %d バイト。先頭と末尾だけ、間の %d バイトを省いた）\n", j.maxOutput, stdout.omitted)
	}
	if stderr.omitted > 0 {
		fmt.Fprintf(&sb, "stderr_truncated: true（上限 %d バイト。先頭と末尾だけ、間の %d バイトを省いた）\n", j.maxOutput, stderr.omitted)
	}
	sb.WriteString("--- stdout ---\n")
	sb.WriteString(decodeCapLive(stdout, live, oemToUTF8))
	sb.WriteString("\n--- stderr ---\n")
	sb.WriteString(decodeCapLive(stderr, live, oemToUTF8))
	sb.WriteString("\n")
	return toolResult(sb.String(), false)
}

func (s *server) stopJob(args json.RawMessage) map[string]interface{} {
	id, err := parseJobID(args, stopJobToolName)
	if err != nil {
		return toolResult(err.Error(), true)
	}
	j := s.jobs.get(id)
	if j == nil {
		return toolResult(fmt.Sprintf("job_id %d は知らない（まだ起動していないか、古くて消えた）", id), true)
	}
	j.mu.Lock()
	if j.state != jobStateRunning {
		st := j.state
		j.mu.Unlock()
		return toolResult(fmt.Sprintf("job_id: %d\nすでに終わっている。state: %s\n", id, st), false)
	}
	j.stopReq = true
	j.mu.Unlock()
	j.p.kill()
	select {
	case <-j.done:
	case <-time.After(jobStopWait):
		return toolResult(fmt.Sprintf("job_id: %d\n止める指示を出した（%s 待ったが、後始末がまだ終わっていない）。job_status で state を見る\n", id, jobStopWait), false)
	}
	return toolResult(fmt.Sprintf("job_id: %d\nstate: stopped\n", id), false)
}
