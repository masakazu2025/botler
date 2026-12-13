package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	shotMinDurationS = 1
	shotTimeLayout   = "20060102-150405"
	shotMsLayout     = "2006-01-02 15:04:05.000"
)

// 次の値は botler.json（config.go）で変えられる。起動のときに applyConfig が入れる（動き出したあとは変えない）。
var (
	shotMinIntervalMS = 10
	shotMaxIntervalMS = 60000
	shotMaxDurationS  = 3600
	shotMaxCount      = 600 // 1 job（1 回の run_steps）で撮る枚数の上限
	shotDirSetting    = "shots"
	shotMethod        = "auto" // "auto"（DXGI を試し、だめなら GDI）か "gdi"（いつも GDI）
)

// shotMemLimit は、キューに積んでいる生のビットマップの合計の上限（exe は 32 ビットなので）。テストでは変える。
var shotMemLimit int64 = 256 << 20

// shotPool は、全部の連射（start_job の screenshot と run_steps の screenshot_interval_ms）で合わせた、
// キューに積んでいる生のデータの合計と、動いている連射の数。プロセスで 1 つ。
type shotPoolT struct {
	mu   sync.Mutex
	use  int64
	peak int64 // 積んだ合計の最大（テスト用）
	runs int
}

var shotPool shotPoolT

// full は、積んでいる合計が上限に達しているか。
func (p *shotPoolT) full() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.use >= shotMemLimit && p.use > 0
}

func (p *shotPoolT) add(n int64) {
	p.mu.Lock()
	p.use += n
	if p.use > p.peak {
		p.peak = p.use
	}
	p.mu.Unlock()
}

// begin は連射の始まり、end は終わり（保存し終えたあと）。ほかに動いている連射がなくなったら、OS にメモリを返す。
func (p *shotPoolT) begin() {
	p.mu.Lock()
	p.runs++
	p.mu.Unlock()
}

func (p *shotPoolT) end() {
	p.mu.Lock()
	p.runs--
	last := p.runs == 0
	p.mu.Unlock()
	if last {
		debug.FreeOSMemory()
	}
}

// rawShot は撮ったままの生のビットマップ（BGRA、上の行から）。
type rawShot struct {
	w, h   int
	pix    []byte
	method string // 撮った方式（dxgi / gdi）。分からないときは空
}

// shooter は画面を撮る（Grab）のと、PNG にして書く（Save）のを分けて持つ。テストでは差し替える。
type shooter interface {
	// Grab は画面全体を生のデータで取る。PNG 化・書き込みはしない。
	Grab() (*rawShot, error)
	// Save は生のデータを PNG にして path に書く。raw は書き換えてよい。
	Save(raw *rawShot, path string) error
	// Encode は生のデータを PNG にして w に書く（REST で、ファイルにせずメモリで渡すときに使う）。raw は書き換えてよい。
	Encode(raw *rawShot, w io.Writer) error
}

// memShot はメモリにある 1 枚の PNG。
type memShot struct {
	name string
	data []byte
}

// memShots は、REST で受けた命令の画像をメモリに集める入れ物。持っているあいだの PNG の大きさは
// shotPool に数え、上限（shotMemLimit）に達していれば、連射は撮るのを飛ばす。送り終えたら free で返す。
type memShots struct {
	mu    sync.Mutex
	items []memShot
	bytes int64
}

func (m *memShots) add(name string, data []byte) {
	m.mu.Lock()
	m.items = append(m.items, memShot{name, data})
	m.bytes += int64(len(data))
	m.mu.Unlock()
	shotPool.add(int64(len(data)))
}

// list は名前の順に返す。
func (m *memShots) list() []memShot {
	m.mu.Lock()
	res := append([]memShot(nil), m.items...)
	m.mu.Unlock()
	sort.Slice(res, func(i, j int) bool { return res[i].name < res[j].name })
	return res
}

// free は持っている分を shotPool に返し、手放す。
func (m *memShots) free() {
	m.mu.Lock()
	n := m.bytes
	m.items, m.bytes = nil, 0
	m.mu.Unlock()
	shotPool.add(-n)
}

// encodeShot は raw を PNG にしてメモリに入れる。
func encodeShot(sh shooter, raw *rawShot) ([]byte, error) {
	var buf bytes.Buffer
	if err := sh.Encode(raw, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// shotRec は保存できた 1 枚。
type shotRec struct {
	n    int
	at   time.Time
	path string
}

// shotItem は、撮ってキューに積んだ 1 枚。連番と時刻は撮った時点のもの。
type shotItem struct {
	n   int
	at  time.Time
	raw *rawShot
}

// shotStats は撮った・保存した・飛ばした枚数。
type shotStats struct {
	taken, saved, skippedMem, skippedLate int
	dxgiN, gdiN                           int           // 撮った方式ごとの枚数
	grabTotal, grabMax                    time.Duration // 取り込み（PNG 化の前まで）にかかった時間の合計と最大
}

// captureMethod は連射で使った方式。dxgi だけ・gdi だけ・両方（途中で GDI に戻った）・不明。
func (st shotStats) captureMethod() string {
	switch {
	case st.dxgiN > 0 && st.gdiN > 0:
		return fmt.Sprintf("mixed (dxgi %d, gdi %d)", st.dxgiN, st.gdiN)
	case st.dxgiN > 0:
		return methodDXGI
	case st.gdiN > 0:
		return methodGDI
	}
	return "unknown"
}

func msOf(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func (st shotStats) String() string {
	s := fmt.Sprintf("shots_taken: %d\nshots_saved: %d\nskipped_memory: %d\nskipped_late: %d\n",
		st.taken, st.saved, st.skippedMem, st.skippedLate)
	if st.taken > 0 && (st.dxgiN+st.gdiN > 0 || st.grabMax > 0) {
		s += fmt.Sprintf("capture: %s\ngrab_avg_ms: %.1f\ngrab_max_ms: %.1f\n",
			st.captureMethod(), msOf(st.grabTotal)/float64(st.taken), msOf(st.grabMax))
	}
	return s
}

// shotSavers は保存する goroutine の数：CPU の数 - 1、最小 1、最大 4。
func shotSavers() int {
	n := runtime.NumCPU() - 1
	if n < 1 {
		n = 1
	}
	if n > 4 {
		n = 4
	}
	return n
}

// shotRun は決まった刻みで撮り続ける仕事。撮る goroutine は生のデータをキューに積むだけで、
// 保存する goroutine が並列に PNG にして書く。jobProc として start_job の job になり、run_steps の裏でも使う。
type shotRun struct {
	sh       shooter
	dir      string
	interval time.Duration
	duration time.Duration // 0 は決めない
	max      int

	mu    sync.Mutex
	shots []shotRec
	err   error
	stats shotStats

	queue    chan shotItem
	stop     chan struct{}
	stopOnce sync.Once
	first    chan struct{} // 最初の 1 枚を撮り終えたら（失敗でも）閉じる
	done     chan struct{} // 撮るのも保存するのも終えたら閉じる
	waited   chan error

	mem *memShots // nil でなければ、ファイルに書かず PNG をここに入れる（dir は名前の前置きで、作らない）
}

func (r *shotRun) waitCh() <-chan error { return r.waited }

// kill は撮るのを止める。キューに残った分は保存する（保存し終えたら done が閉じる）。
func (r *shotRun) kill()   { r.stopOnce.Do(func() { close(r.stop) }) }
func (r *shotRun) finish() { <-r.done }

// exitCode は終わったときの終了コード。撮れなかった・保存できなかったときは 1。
func (r *shotRun) exitCode() int {
	if r.failure() != nil {
		return 1
	}
	return 0
}

func (r *shotRun) failure() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

func (r *shotRun) setErr(err error) {
	r.mu.Lock()
	if r.err == nil {
		r.err = err
	}
	r.mu.Unlock()
	r.kill()
}

// list は保存できた分を連番順に返す。
func (r *shotRun) list() []shotRec {
	r.mu.Lock()
	res := append([]shotRec(nil), r.shots...)
	r.mu.Unlock()
	sort.Slice(res, func(i, j int) bool { return res[i].n < res[j].n })
	return res
}

func (r *shotRun) counts() shotStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stats
}

// uniqueDir は base（なければ base-2、base-3 …）の名前でフォルダーを作る。
func uniqueDir(base string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(base), 0777); err != nil {
		return "", err
	}
	for i := 1; i < 1000; i++ {
		d := base
		if i > 1 {
			d = fmt.Sprintf("%s-%d", base, i)
		}
		err := os.Mkdir(d, 0777)
		if err == nil {
			return d, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("フォルダーを作れない：%s", base)
}

// startShotRun は dir を作って撮り始める。最初の 1 枚はすぐ撮る。
// duration が 0 でなければ、その時間が過ぎたら撮るのをやめる。max 枚撮ってもやめる。
func startShotRun(sh shooter, base string, interval, duration time.Duration, max int) (*shotRun, error) {
	return startShotRunTo(sh, base, interval, duration, max, nil)
}

// startShotRunTo は mem が nil でなければ、フォルダーを作らず、撮った PNG を mem に入れる（名前は base の最後の名前/0001.png）。
func startShotRunTo(sh shooter, base string, interval, duration time.Duration, max int, mem *memShots) (*shotRun, error) {
	dir := filepath.Base(base)
	if mem == nil {
		var err error
		if dir, err = uniqueDir(base); err != nil {
			return nil, fmt.Errorf("保存先のフォルダーを作れない：%v", err)
		}
	}
	r := &shotRun{sh: sh, dir: dir, mem: mem, interval: interval, duration: duration, max: max,
		queue: make(chan shotItem, max), stop: make(chan struct{}), first: make(chan struct{}),
		done: make(chan struct{}), waited: make(chan error, 1)}
	shotPool.begin()
	var wg sync.WaitGroup
	for i := shotSavers(); i > 0; i-- {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.saveLoop()
		}()
	}
	go func() {
		r.captureLoop()
		close(r.queue)
		wg.Wait() // キューに残った分を保存し終えてから終える
		r.mu.Lock()
		failed := r.err
		r.mu.Unlock()
		close(r.done)
		r.waited <- failed
		shotPool.end()
	}()
	return r, nil
}

// saveLoop はキューから取り出して PNG にして書く。
func (r *shotRun) saveLoop() {
	for it := range r.queue {
		size := int64(len(it.raw.pix))
		if r.failure() != nil {
			// 失敗したあとは、残りを捨ててメモリを返す
			r.release(size)
			continue
		}
		path := filepath.Join(r.dir, fmt.Sprintf("%04d.png", it.n))
		var err error
		if r.mem != nil {
			path = r.dir + "/" + fmt.Sprintf("%04d.png", it.n)
			var data []byte
			if data, err = encodeShot(r.sh, it.raw); err == nil {
				r.mem.add(path, data) // 先に数えてから raw を返す（上限の判定に隙間ができない）
			}
		} else {
			err = r.sh.Save(it.raw, path)
		}
		it.raw = nil
		r.release(size)
		if err != nil {
			r.setErr(fmt.Errorf("%d 枚目を保存するのに失敗した：%v", it.n, err))
			continue
		}
		r.mu.Lock()
		r.shots = append(r.shots, shotRec{n: it.n, at: it.at, path: path})
		r.stats.saved++
		r.mu.Unlock()
	}
}

func (r *shotRun) release(size int64) { shotPool.add(-size) }

// captureLoop は開始からの決まった刻み（start + n*interval）で撮って、キューに積むだけにする。
// 撮るのに時間がかかって刻みを過ぎたら、その刻みは飛ばす。
func (r *shotRun) captureLoop() {
	defer func() {
		select {
		case <-r.first:
		default:
			close(r.first)
		}
	}()
	start := time.Now()
	taken := 0
	for n := 0; ; {
		target := start.Add(time.Duration(n) * r.interval)
		if r.duration > 0 && target.Sub(start) > r.duration {
			return
		}
		if wait := time.Until(target); wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-t.C:
			case <-r.stop:
				t.Stop()
				return
			}
		} else {
			select {
			case <-r.stop:
				return
			default:
			}
		}
		at := time.Now()
		r.mu.Lock()
		r.mu.Unlock()
		full := shotPool.full()
		if full {
			r.mu.Lock()
			r.stats.skippedMem++
			r.mu.Unlock()
		}
		if !full {
			t0 := time.Now()
			raw, err := r.sh.Grab()
			grab := time.Since(t0)
			if err != nil {
				r.setErr(fmt.Errorf("%d 枚目を撮るのに失敗した：%v", taken+1, err))
				return
			}
			taken++
			size := int64(len(raw.pix))
			shotPool.add(size)
			r.mu.Lock()
			r.stats.taken = taken
			r.stats.grabTotal += grab
			if grab > r.stats.grabMax {
				r.stats.grabMax = grab
			}
			switch raw.method {
			case methodDXGI:
				r.stats.dxgiN++
			case methodGDI:
				r.stats.gdiN++
			}
			r.mu.Unlock()
			r.queue <- shotItem{n: taken, at: at, raw: raw}
			if n == 0 {
				close(r.first)
			}
			if taken >= r.max {
				return
			}
		}
		// 次の刻み：今より後の、最初の刻み（間に合わなかった刻みは飛ばす）
		next := int((time.Since(start) + r.interval - 1) / r.interval)
		if next <= n {
			next = n + 1
		}
		if !full && next > n+1 {
			r.mu.Lock()
			r.stats.skippedLate += next - n - 1
			r.mu.Unlock()
		}
		n = next
	}
}

// shotArgs は start_job の kind=screenshot の検査済みの引数。
type shotArgs struct {
	interval   time.Duration
	duration   time.Duration // 0 は決めない
	timeoutSec int
}

// shotCountFor は、間隔と時間から見込む枚数（最初の 1 枚を含む）。
func shotCountFor(interval, duration time.Duration) int {
	return int(duration/interval) + 1
}

func wholeInRange(f *float64, name string, lo, hi int) (int, error) {
	if *f != float64(int(*f)) || *f < float64(lo) || *f > float64(hi) {
		return 0, fmt.Errorf("%s は %d〜%d の整数", name, lo, hi)
	}
	return int(*f), nil
}

func parseShotInterval(f *float64, name string) (time.Duration, error) {
	ms, err := wholeInRange(f, name, shotMinIntervalMS, shotMaxIntervalMS)
	return time.Duration(ms) * time.Millisecond, err
}

func parseShotArgs(raw json.RawMessage) (shotArgs, error) {
	var r shotArgs
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return r, fmt.Errorf("screenshot の args はオブジェクトで書く")
	}
	var a struct{ IntervalMS, DurationS, TimeoutSec *float64 }
	var err error
	for name, dst := range map[string]**float64{"interval_ms": &a.IntervalMS, "duration_sec": &a.DurationS, "timeout_sec": &a.TimeoutSec} {
		if *dst, err = numArg(obj, name); err != nil {
			return r, err
		}
	}
	if a.IntervalMS == nil {
		return r, fmt.Errorf("screenshot には整数の interval_ms（%d〜%d）が要る", shotMinIntervalMS, shotMaxIntervalMS)
	}
	if r.interval, err = parseShotInterval(a.IntervalMS, "interval_ms"); err != nil {
		return r, err
	}
	r.timeoutSec = jobDefaultTimeout
	if a.DurationS != nil {
		sec, err := wholeInRange(a.DurationS, "duration_sec", shotMinDurationS, shotMaxDurationS)
		if err != nil {
			return r, err
		}
		r.duration = time.Duration(sec) * time.Second
		if n := shotCountFor(r.interval, r.duration); n > shotMaxCount {
			return r, fmt.Errorf("interval_ms %d と duration_sec %d では %d 枚になる。1 job で撮れるのは %d 枚まで（間隔を広げるか、時間を短くする）",
				int(r.interval/time.Millisecond), sec, n, shotMaxCount)
		}
		if sec+10 > r.timeoutSec {
			r.timeoutSec = sec + 10
		}
	}
	if a.TimeoutSec != nil {
		t := *a.TimeoutSec
		if t == 0 {
			r.timeoutSec = 0
		} else if t != float64(int(t)) || t < 1 || t > float64(jobMaxTimeout) {
			return r, fmt.Errorf("timeout_sec は 0（時間切れなし）か 1〜%d の整数", jobMaxTimeout)
		} else {
			r.timeoutSec = int(t)
		}
	}
	return r, nil
}

// parseScreenshotJob は start_job の kind=screenshot。
func parseScreenshotJob(s *server, raw json.RawMessage) (jobStarter, error) {
	a, err := parseShotArgs(raw)
	if err != nil {
		return nil, err
	}
	return func(id int) (jobProc, int, error) {
		base := filepath.Join(s.shotsRoot(), fmt.Sprintf("job%d-%s", id, time.Now().Format(shotTimeLayout)))
		r, err := startShotRun(s.shooterOrReal(), base, a.interval, a.duration, shotMaxCount)
		if err != nil {
			return nil, 0, err
		}
		return r, a.timeoutSec, nil
	}, nil
}

// shotLines は撮れた 1 枚ごとに 1 行（連番・時刻・パス）にする。
func shotLines(shots []shotRec) string {
	var sb strings.Builder
	for _, sh := range shots {
		fmt.Fprintf(&sb, "%04d  %s  %s\n", sh.n, sh.at.Format(shotMsLayout), sh.path)
	}
	return sb.String()
}

func (s *server) shotJobStatus(j *job, r *shotRun) string {
	j.mu.Lock()
	state, code, hasExit := j.state, j.exitCode, j.hasExit
	j.mu.Unlock()
	shots := r.list()
	var sb strings.Builder
	fmt.Fprintf(&sb, "job_id: %d\nstate: %s\n", j.id, state)
	if hasExit {
		fmt.Fprintf(&sb, "exit_code: %d\n", code)
	} else if state != jobStateRunning {
		sb.WriteString("exit_code: なし\n")
	}
	if err := r.failure(); err != nil {
		fmt.Fprintf(&sb, "error: %v\n", err)
	}
	fmt.Fprintf(&sb, "dir: %s\n%s--- shots ---\n", r.dir, r.counts())
	sb.WriteString(shotLines(shots))
	return sb.String()
}

// shotsRoot は保存先のフォルダー。Agent の実行ファイルと同じフォルダーの shots。
func (s *server) shotsRoot() string {
	if s.shotDir != "" {
		return s.shotDir
	}
	return resolveShotDir(shotDirSetting)
}

// resolveShotDir は設定の保存先を絶対のパスにする。相対なら実行ファイルのフォルダーから。
func resolveShotDir(dir string) string {
	if filepath.IsAbs(dir) {
		return dir
	}
	exe, err := os.Executable()
	if err != nil {
		return dir
	}
	return filepath.Join(filepath.Dir(exe), dir)
}

// shotsDirDesc は tool の説明文に載せる保存先。相対なら「exe と同じフォルダーの」を付ける。
func shotsDirDesc() string {
	d := strings.TrimRight(shotDirSetting, `\/`)
	if filepath.IsAbs(shotDirSetting) {
		return d
	}
	return "exe と同じフォルダーの " + d
}

func (s *server) shooterOrReal() shooter {
	if s.shooter != nil {
		return s.shooter
	}
	return theShooter
}

// screenshot は tool screenshot。画面の入力を使わないので、鍵は取らない。
func (s *server) screenshot() map[string]interface{} {
	if err := os.MkdirAll(s.shotsRoot(), 0777); err != nil {
		return toolResult("screenshot に失敗：保存先を作れない："+err.Error(), true)
	}
	at := time.Now()
	path := filepath.Join(s.shotsRoot(), at.Format("20060102-150405.000")+".png")
	sh := s.shooterOrReal()
	t0 := time.Now()
	raw, err := sh.Grab()
	grab := time.Since(t0)
	if err != nil {
		return toolResult("screenshot に失敗："+err.Error(), true)
	}
	w, h, method := raw.w, raw.h, raw.method
	if method == "" {
		method = "unknown"
	}
	if err := sh.Save(raw, path); err != nil {
		return toolResult("screenshot に失敗："+err.Error(), true)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return toolResult(fmt.Sprintf("path: %s\nwidth: %d\nheight: %d\ntime: %s\ncapture: %s\ngrab_ms: %.1f\n", abs, w, h, at.Format(shotMsLayout), method, msOf(grab)), false)
}

// screenshotMem は REST 用。撮った PNG をファイルにせず mem に入れ、結果には名前を書く。
func (s *server) screenshotMem(mem *memShots) map[string]interface{} {
	at := time.Now()
	name := at.Format("20060102-150405.000") + ".png"
	sh := s.shooterOrReal()
	t0 := time.Now()
	raw, err := sh.Grab()
	grab := time.Since(t0)
	if err != nil {
		return toolResult("screenshot に失敗："+err.Error(), true)
	}
	w, h, method := raw.w, raw.h, raw.method
	if method == "" {
		method = "unknown"
	}
	data, err := encodeShot(sh, raw)
	if err != nil {
		return toolResult("screenshot に失敗："+err.Error(), true)
	}
	mem.add(name, data)
	return toolResult(fmt.Sprintf("name: %s\nwidth: %d\nheight: %d\ntime: %s\ncapture: %s\ngrab_ms: %.1f\n", name, w, h, at.Format(shotMsLayout), method, msOf(grab)), false)
}

// numArg は obj の name が数値ならそれを返す。ないときは nil。数値でない（文字列・真偽値・オブジェクト・null など）ときは err。
func numArg(obj map[string]json.RawMessage, name string) (*float64, error) {
	raw, ok := obj[name]
	if !ok {
		return nil, nil
	}
	var f float64
	if string(bytes.TrimSpace(raw)) == "null" || json.Unmarshal(raw, &f) != nil {
		return nil, fmt.Errorf("%s は数値で書く", name)
	}
	return &f, nil
}
