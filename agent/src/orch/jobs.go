package orch

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"botler/agent/src/config"
	"botler/agent/src/tools"
)

const (
	jobStateRunning    = "running"
	jobStateExited     = "exited"
	jobStateTimedOut   = "timed_out"
	jobStateStopped    = "stopped"
	jobStatusToolName  = "job_status"
	stopJobToolName    = "stop_job"
	execCommandKindKey = "exec_command"
)

// jobLimits は start_job の kind=exec_command の引数の範囲。メモリを守るため、出力の上限なし（0）は受けない。
func jobLimits(c config.Jobs) tools.ExecLimits {
	return tools.ExecLimits{Tool: execCommandKindKey, DefTimeout: c.DefaultTimeoutSec, MaxTimeout: c.MaxTimeoutSec,
		DefMaxOut: c.DefaultMaxOutputBytes, MinMaxOut: 1, MaxMaxOut: c.MaxMaxOutputBytes, ZeroTimeout: true,
		AfterKillWait: time.Duration(c.AfterKillWaitSec) * time.Second}
}

// jobKinds は start_job が受ける kind の一覧（許可の一覧はここ 1 か所）。
// 値は args を検査して、起動する関数を返す。画面の入力を使うものはここに入れない。
var jobKinds = map[string]func(s *Orch, args json.RawMessage) (jobStarter, error){
	execCommandKindKey: func(s *Orch, args json.RawMessage) (jobStarter, error) {
		a, err := tools.ParseExecArgs(args, jobLimits(s.cfg.Jobs))
		if err != nil {
			return nil, err
		}
		return func(id int) (jobProc, int, error) {
			p, err := tools.SpawnJob(a)
			if err != nil {
				return nil, 0, err
			}
			return &execProc{p}, a.TimeoutSec, nil
		}, nil
	},
}

// jobStarter は job の本体を起動する。引数は job_id。時間切れの秒数も返す。
type jobStarter func(id int) (jobProc, int, error)

// jobProc は job の本体（子プロセス）。
type jobProc interface {
	waitCh() <-chan error             // 終わったら 1 回だけ結果が来る
	kill()                            // 止める（終わったあとに呼んでも害はない）
	finish()                          // 終わったあとの後始末
	exitCode(werr error) (int, error) // waitCh の結果から終了コードを取る
}

// execProc は子プロセスの job。
type execProc struct{ *tools.JobProc }

func (e *execProc) waitCh() <-chan error             { return e.Waited() }
func (e *execProc) kill()                            { e.Kill() }
func (e *execProc) finish()                          { e.Finish() }
func (e *execProc) exitCode(werr error) (int, error) { return e.ExitCode(werr) }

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
func (m *jobManager) start(st jobStarter, maxRunning, maxFinished int, afterKillWait time.Duration) (int, error) {
	m.mu.Lock()
	if m.running >= maxRunning {
		m.mu.Unlock()
		return 0, tools.NewCodedError(tools.CodeFailedPrecond, "起動していない。同時に動かせる job は %d 個まで（今 %d 個動いている）。終わるのを待つか stop_job で止める", maxRunning, m.running)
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
	if ep, ok := p.(*execProc); ok && ep.JobProc != nil {
		j.maxOutput = ep.MaxOutput()
	}
	m.mu.Lock()
	if m.jobs == nil {
		m.jobs = map[int]*job{}
	}
	m.jobs[j.id] = j
	m.mu.Unlock()
	go m.watch(j, timeoutSec, maxFinished, afterKillWait)
	return j.id, nil
}

// watch は子の終わり（または時間切れ）を見張り、出力を読み終えてから state を決める。
func (m *jobManager) watch(j *job, timeoutSec, maxFinished int, afterKillWait time.Duration) {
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
		if code, err := p.exitCode(werr); err == nil {
			j.exitCode, j.hasExit = code, true
		}
	}
	j.mu.Unlock()

	m.mu.Lock()
	m.finished = append(m.finished, j.id)
	for len(m.finished) > maxFinished {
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
		JobID *tools.JSONInt `json:"job_id"`
	}
	if err := tools.DecodeArgs(args, &a); err != nil || a.JobID == nil || !tools.FitsInt32(*a.JobID) {
		return 0, fmt.Errorf("%s には整数の job_id が要る", tool)
	}
	return int(*a.JobID), nil
}

func (s *Orch) startJob(args json.RawMessage) tools.Out {
	var a struct {
		Kind *string         `json:"kind"`
		Args json.RawMessage `json:"args"`
	}
	if err := tools.DecodeArgs(args, &a); err != nil || a.Kind == nil {
		return tools.Invalid("start_job には文字列の kind と、オブジェクトの args が要る")
	}
	parse, ok := jobKinds[*a.Kind]
	if !ok {
		return tools.Invalid(fmt.Sprintf("起動していない。kind %q は並列では動かせない（画面の入力を使うものと知らないものは断る）。許可している kind：%s", *a.Kind, jobKindNames()))
	}
	var obj map[string]json.RawMessage
	if len(a.Args) == 0 || json.Unmarshal(a.Args, &obj) != nil || obj == nil {
		return tools.Invalid("起動していない。args はオブジェクトで書く")
	}
	st, err := parse(s, a.Args)
	if err != nil {
		return tools.Invalid("起動していない。args がおかしい：" + err.Error())
	}
	id, err := s.jobs.start(st, s.cfg.Jobs.MaxRunning, s.cfg.Jobs.MaxFinished, time.Duration(s.cfg.Jobs.AfterKillWaitSec)*time.Second)
	if err != nil {
		return tools.FromErr("", err)
	}
	return tools.OK(map[string]interface{}{"job_id": id})
}

func (s *Orch) jobStatus(args json.RawMessage) tools.Out {
	id, err := parseJobID(args, jobStatusToolName)
	if err != nil {
		return tools.Invalid(err.Error())
	}
	j := s.jobs.get(id)
	if j == nil {
		return tools.Fail(tools.CodeNotFound, fmt.Sprintf("job_id %d は知らない（まだ起動していないか、古くて消えた。終わった job は新しいほうから %d 個だけ覚える）", id, s.cfg.Jobs.MaxFinished))
	}
	ep := j.p.(*execProc)
	// 出力を先に取り、そのあとで state を読む。state が終わっていれば、取った出力は最後まで入っている
	out := ep.Output()
	j.mu.Lock()
	state, code, hasExit := j.state, j.exitCode, j.hasExit
	j.mu.Unlock()
	live := state == jobStateRunning
	if !live {
		out = ep.Output()
	}
	var exit interface{} // exited のときだけ整数。それ以外は null
	if hasExit {
		exit = code
	}
	return tools.OK(map[string]interface{}{
		"job_id":               id,
		"kind":                 execCommandKindKey,
		"state":                state,
		"exit_code":            exit,
		"stdout":               out.Stdout(live),
		"stderr":               out.Stderr(live),
		"stdout_omitted_bytes": out.StdoutOmitted(),
		"stderr_omitted_bytes": out.StderrOmitted(),
	})
}

func (s *Orch) stopJob(args json.RawMessage) tools.Out {
	id, err := parseJobID(args, stopJobToolName)
	if err != nil {
		return tools.Invalid(err.Error())
	}
	j := s.jobs.get(id)
	if j == nil {
		return tools.Fail(tools.CodeNotFound, fmt.Sprintf("job_id %d は知らない（まだ起動していないか、古くて消えた）", id))
	}
	data := func(state string) tools.Out {
		return tools.OK(map[string]interface{}{"job_id": id, "state": state})
	}
	j.mu.Lock()
	if j.state != jobStateRunning {
		st := j.state
		j.mu.Unlock()
		return data(st) // すでに終わっている
	}
	j.stopReq = true
	j.mu.Unlock()
	j.p.kill()
	select {
	case <-j.done:
	case <-time.After(time.Duration(s.cfg.Jobs.StopWaitSec) * time.Second):
		return data(jobStateRunning) // 止める指示は出したが、後始末がまだ。job_status で見る
	}
	return data(jobStateStopped)
}
