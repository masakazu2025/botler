package tools

import "botler/agent/src/win"

// Shot は撮った生の画面。Shooter の引数と戻り値の型で、orch のテストが win を import せずに撮り手の代役を作れるようにする。
type Shot = win.Shot

// JobProc は start_job の job の本体（子プロセス）。win.Proc を包み、orch が win を知らずに済むようにする。
type JobProc struct{ p *win.Proc }

// SpawnJob は引数のとおりに子プロセスを起動する。出力は上限で切り、閉じたら子の木ごと止まる。
func SpawnJob(a ExecArgs) (*JobProc, error) {
	p, err := win.Spawn(a.Shell, a.Command, a.MaxOutput, true)
	if err != nil {
		return nil, err
	}
	return &JobProc{p}, nil
}

// Waited は子が終わると 1 回だけ結果が来るチャンネル。
func (j *JobProc) Waited() <-chan error { return j.p.Waited() }

// Kill は子の木を止める（終わったあとに呼んでも害はない）。
func (j *JobProc) Kill() { j.p.Kill() }

// Finish は終わったあとの後始末。
func (j *JobProc) Finish() { j.p.Finish() }

// MaxOutput は出力の上限（バイト）。
func (j *JobProc) MaxOutput() int { return j.p.MaxOutput() }

// ExitCode は Waited の結果から終了コードを取る。
func (j *JobProc) ExitCode(werr error) (int, error) { return win.ExitCode(werr) }

// JobOutput は、ある時点の出力（上限で切ったあと、デコード前）。
type JobOutput struct{ stdout, stderr win.Output }

// Output は今までの出力を取る。
func (j *JobProc) Output() JobOutput { return JobOutput{j.p.Stdout(), j.p.Stderr()} }

// Stdout・Stderr はデコードした文字列。live（まだ動いている）なら、途中で切れた文字は捨てる。
func (o JobOutput) Stdout(live bool) string { return DecodeCapLive(o.stdout, live, win.OEMToUTF8) }
func (o JobOutput) Stderr(live bool) string { return DecodeCapLive(o.stderr, live, win.OEMToUTF8) }

// StdoutOmitted・StderrOmitted は、上限で省いたバイト数。
func (o JobOutput) StdoutOmitted() int64 { return o.stdout.Omitted }
func (o JobOutput) StderrOmitted() int64 { return o.stderr.Omitted }
