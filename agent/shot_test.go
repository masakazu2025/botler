package main

import (
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeShooter は小さなデータを返し、小さなファイルを書くだけの撮り手。
type fakeShooter struct {
	mu        sync.Mutex
	n         int
	delay     time.Duration // 撮る（Grab）のにかかる時間
	saveDelay time.Duration // 保存（Save）にかかる時間
	size      int           // 1 枚のバイト数（0 なら 48）
	failN     int           // この枚数目（1 から）の Grab で失敗する。0 は失敗しない
}

func (f *fakeShooter) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

func (f *fakeShooter) Grab() (*rawShot, error) {
	f.mu.Lock()
	f.n++
	n := f.n
	f.mu.Unlock()
	time.Sleep(f.delay)
	if f.failN > 0 && n == f.failN {
		return nil, fmt.Errorf("撮れない")
	}
	size := f.size
	if size == 0 {
		size = 48
	}
	return &rawShot{w: 4, h: 3, pix: make([]byte, size)}, nil
}

func (f *fakeShooter) Save(raw *rawShot, path string) error {
	time.Sleep(f.saveDelay)
	return ioutil.WriteFile(path, []byte("png"), 0666)
}

func (f *fakeShooter) Encode(raw *rawShot, w io.Writer) error {
	time.Sleep(f.saveDelay)
	_, err := w.Write([]byte("png"))
	return err
}

func shotServer(t *testing.T, f *fakeShooter) (*server, func()) {
	dir, err := ioutil.TempDir("", "shots")
	if err != nil {
		t.Fatal(err)
	}
	return &server{input: &fakeInput{}, shooter: f, shotDir: dir}, func() { os.RemoveAll(dir) }
}

func TestScreenshotNoLock(t *testing.T) {
	if usesScreenInput("screenshot") {
		t.Error("screenshot は画面の入力の鍵を取らない")
	}
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	s.inputMu.Lock() // 入力が動いている間も待たない
	mem := &memShots{}
	r := s.callToolMem("screenshot", nil, mem)
	s.inputMu.Unlock()
	defer mem.free()
	txt := toolText(r)
	if r["isError"].(bool) || !strings.Contains(txt, "width: 4") || !strings.Contains(txt, "height: 3") || !strings.Contains(txt, ".png") {
		t.Errorf("%v %s", r["isError"], txt)
	}
	if n := len(mem.list()); n != 1 {
		t.Errorf("mem に 1 枚のはず：%d", n)
	}
}

func TestParseShotArgs(t *testing.T) {
	bad := []struct{ args, want string }{
		{`{}`, "interval_ms"},
		{`{"interval_ms":"a"}`, "interval_ms"},
		{`{"interval_ms":9}`, "10〜60000"},
		{`{"interval_ms":60001}`, "10〜60000"},
		{`{"interval_ms":250.5}`, "整数"},
		{`{"interval_ms":1000,"duration_sec":0}`, "duration_sec"},
		{`{"interval_ms":1000,"duration_sec":3601}`, "duration_sec"},
		{`{"interval_ms":1000,"duration_sec":1.5}`, "整数"},
		{`{"interval_ms":1000,"duration_sec":600}`, "601 枚"},
		{`{"interval_ms":10,"duration_sec":6}`, "601 枚"},
		{`{"interval_ms":1000,"timeout_sec":3601}`, "timeout_sec"},
	}
	for _, c := range bad {
		if _, err := parseShotArgs([]byte(c.args)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：err=%v", c.args, err)
		}
	}
	for _, a := range []string{`{"interval_ms":10}`, `{"interval_ms":60000}`, `{"interval_ms":1000,"duration_sec":599}`, `{"interval_ms":10,"duration_sec":5}`, `{"interval_ms":6100,"duration_sec":3600,"timeout_sec":0}`, `{"interval_ms":999,"duration_sec":1,"extra":1}`} {
		if _, err := parseShotArgs([]byte(a)); err != nil {
			t.Errorf("%s：%v", a, err)
		}
	}
	a, _ := parseShotArgs([]byte(`{"interval_ms":6100,"duration_sec":3600}`))
	if a.timeoutSec != 3610 {
		t.Errorf("timeout=%d", a.timeoutSec)
	}
}

func TestParseStepsShotInterval(t *testing.T) {
	if _, ok, err := parseStepsShotInterval([]byte(`{"steps":[]}`)); ok || err != nil {
		t.Error("省略は何も撮らない")
	}
	for _, a := range []string{`9`, `60001`, `1.5`} {
		if _, _, err := parseStepsShotInterval([]byte(`{"screenshot_interval_ms":` + a + `}`)); err == nil {
			t.Errorf("%s は断るはず", a)
		}
	}
	d, ok, err := parseStepsShotInterval([]byte(`{"screenshot_interval_ms":10}`))
	if !ok || err != nil || d != 10*time.Millisecond {
		t.Errorf("%v %v %v", d, ok, err)
	}
}

func TestShotJobBadArgsNotStarted(t *testing.T) {
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	r := s.callTool("start_job", []byte(`{"kind":"screenshot","args":{"interval_ms":10,"duration_sec":60}}`))
	if !r["isError"].(bool) || !strings.Contains(toolText(r), "起動していない") {
		t.Errorf("%s", toolText(r))
	}
	// 断った job は番号を使わない
	id := mustStartShot(t, s, `{"interval_ms":1000}`)
	if id != 1 {
		t.Errorf("id=%d", id)
	}
	stopAll(s, id)
}

func mustStartShot(t *testing.T, s *server, args string) int {
	t.Helper()
	r := s.callTool("start_job", []byte(`{"kind":"screenshot","args":`+args+`}`))
	if r["isError"].(bool) {
		t.Fatalf("start_job に失敗：%s", toolText(r))
	}
	var id int
	fmt.Sscanf(toolText(r), "job_id: %d", &id)
	return id
}

func TestShotJobDuration(t *testing.T) {
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	id := mustStartShot(t, s, `{"interval_ms":100,"duration_sec":1}`)
	st := waitState(t, s, id, "exited")
	if !strings.Contains(st, "exit_code: 0\n") {
		t.Errorf("%s", st)
	}
	n := strings.Count(st, ".png\n")
	if n < 9 || n > 11 {
		t.Errorf("枚数 %d：%s", n, st)
	}
	if !strings.Contains(st, "0001  ") || !strings.Contains(st, "job1-") {
		t.Errorf("%s", st)
	}
}

func TestShotJobStop(t *testing.T) {
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	id := mustStartShot(t, s, `{"interval_ms":50}`)
	time.Sleep(300 * time.Millisecond)
	if st := status(t, s, id); !strings.Contains(st, "state: running\n") || !strings.Contains(st, "0002  ") {
		t.Errorf("%s", st)
	}
	stopAll(s, id)
	st := waitState(t, s, id, "stopped")
	n1 := strings.Count(st, ".png\n")
	time.Sleep(200 * time.Millisecond)
	if n2 := strings.Count(status(t, s, id), ".png\n"); n2 != n1 {
		t.Errorf("止めたあとも撮った %d -> %d", n1, n2)
	}
}

func TestShotJobFailure(t *testing.T) {
	s, done := shotServer(t, &fakeShooter{failN: 3})
	defer done()
	id := mustStartShot(t, s, `{"interval_ms":20}`)
	st := waitState(t, s, id, "exited")
	if !strings.Contains(st, "exit_code: 1\n") || !strings.Contains(st, "3 枚目を撮るのに失敗した：撮れない") || !strings.Contains(st, "shots_saved: 2\n") {
		t.Errorf("%s", st)
	}
}

func TestShotJobCountsInLimit(t *testing.T) {
	s, done := shotServer(t, &fakeShooter{})
	defer done()
	var ids []int
	for i := 0; i < 3; i++ {
		ids = append(ids, mustStartShot(t, s, `{"interval_ms":1000}`))
	}
	r := s.callTool("start_job", []byte(`{"kind":"screenshot","args":{"interval_ms":1000}}`))
	if !r["isError"].(bool) || !strings.Contains(toolText(r), "3 個まで") {
		t.Errorf("%s", toolText(r))
	}
	stopAll(s, ids...)
}

// 1 枚に時間がかかっても、刻みは開始からの決まった時刻で、間に合わなかった刻みは飛ばす。
func TestShotRunSkipsMissed(t *testing.T) {
	dir, _ := ioutil.TempDir("", "shots")
	defer os.RemoveAll(dir)
	f := &fakeShooter{delay: 130 * time.Millisecond}
	r, err := startShotRun(f, filepath.Join(dir, "r"), 100*time.Millisecond, time.Second, shotMaxCount)
	if err != nil {
		t.Fatal(err)
	}
	<-r.waited
	shots := r.list()
	// 刻み 0・200・400…（1 枚 130ms なので 100 の刻みは 1 つおきに飛ぶ）。ずれが溜まれば 7 枚に届かない
	if len(shots) < 4 || len(shots) > 6 {
		t.Fatalf("枚数 %d", len(shots))
	}
	for i := 1; i < len(shots); i++ {
		d := shots[i].at.Sub(shots[0].at)
		off := d % (100 * time.Millisecond)
		if off > 40*time.Millisecond && off < 60*time.Millisecond {
			t.Errorf("刻みからずれている：%v", d)
		}
	}
}

func TestShotRunMaxCount(t *testing.T) {
	dir, _ := ioutil.TempDir("", "shots")
	defer os.RemoveAll(dir)
	r, _ := startShotRun(&fakeShooter{}, filepath.Join(dir, "r"), time.Millisecond, 0, 5)
	<-r.waited
	if n := len(r.list()); n != 5 {
		t.Errorf("n=%d", n)
	}
}

func TestRunStepsWithShots(t *testing.T) {
	f := &fakeShooter{}
	s, done := shotServer(t, f)
	defer done()
	var order []string
	s.sleep = func(d time.Duration) {
		order = append(order, fmt.Sprintf("sleep shots=%d", f.count()))
		time.Sleep(d)
	}
	s.inputMu.Lock() // 鍵は run_steps の外で持っていても、撮るほうは待たない
	s.inputMu.Unlock()
	res := runStepsFree(s, []byte(`{"steps":[{"wait_ms":300},{"wait_ms":300}],"screenshot_interval_ms":50}`))
	txt := toolText(res)
	if res["isError"].(bool) || !strings.Contains(txt, "2 個の手順をすべて実行した") || !strings.Contains(txt, "screenshots_prefix:") {
		t.Fatalf("%s", txt)
	}
	if len(order) == 0 || order[0] != "sleep shots=1" {
		// 最初の 1 枚は手順の前
		t.Errorf("order=%v", order)
	}
	var cnt int
	for _, l := range strings.Split(txt, "\n") {
		if strings.HasPrefix(l, "screenshots_count: ") {
			fmt.Sscanf(l, "screenshots_count: %d", &cnt)
		}
	}
	if cnt < 8 || cnt > 14 {
		t.Errorf("count=%d\n%s", cnt, txt)
	}
	// 終わったら止まる
	n := f.count()
	time.Sleep(200 * time.Millisecond)
	if f.count() != n {
		t.Error("run_steps が終わっても撮り続けた")
	}
}

func TestRunStepsShotsStopOnFailure(t *testing.T) {
	f := &fakeShooter{}
	s, done := shotServer(t, f)
	defer done()
	s.input = &failInput{failClick: true}
	res := runStepsFree(s, []byte(`{"steps":[{"click":{"x":1,"y":2}}],"screenshot_interval_ms":50}`))
	txt := toolText(res)
	if !res["isError"].(bool) || !strings.Contains(txt, "失敗したので止めた") || !strings.Contains(txt, "screenshots_count: 1") {
		t.Errorf("%s", txt)
	}
}

func TestRunStepsBadShotInterval(t *testing.T) {
	f := &fakeShooter{}
	s, done := shotServer(t, f)
	defer done()
	c := &fakeInput{}
	s.input = c
	res := runStepsFree(s, []byte(`{"steps":[{"click":{"x":1,"y":2}}],"screenshot_interval_ms":5}`))
	if !res["isError"].(bool) || !strings.Contains(toolText(res), "実行していない") || len(c.clicks) != 0 || f.count() != 0 {
		t.Errorf("%s", toolText(res))
	}
}

func TestRunStepsShotsCap(t *testing.T) {
	f := &fakeShooter{}
	s, done := shotServer(t, f)
	defer done()
	s.sleep = func(d time.Duration) { time.Sleep(d) }
	res := runStepsFree(s, []byte(`{"steps":[{"wait_ms":10}],"screenshot_interval_ms":10}`))
	if res["isError"].(bool) {
		t.Errorf("%s", toolText(res))
	}
}

// 撮るのは保存を待たない。保存が遅くても、刻みどおりに撮ってキューに積む。
func TestShotCaptureDoesNotWaitForSave(t *testing.T) {
	dir, _ := ioutil.TempDir("", "shots")
	defer os.RemoveAll(dir)
	f := &fakeShooter{saveDelay: 300 * time.Millisecond}
	r, _ := startShotRun(f, filepath.Join(dir, "r"), 50*time.Millisecond, 500*time.Millisecond, shotMaxCount)
	time.Sleep(600 * time.Millisecond)
	st := r.counts()
	if st.taken < 10 || st.saved >= st.taken {
		t.Errorf("撮るのが保存に引きずられた：%+v", st)
	}
	<-r.waited
	st = r.counts()
	if st.saved != st.taken || len(r.list()) != st.taken {
		t.Errorf("終わるときは撮った分を全部保存している：%+v", st)
	}
	files, _ := filepath.Glob(filepath.Join(r.dir, "*.png"))
	if len(files) != st.taken {
		t.Errorf("files=%d %+v", len(files), st)
	}
}

// メモリの上限に達しているあいだは撮らずに飛ばし、飛ばした数を数える。
func TestShotMemoryLimit(t *testing.T) {
	old := shotMemLimit
	shotMemLimit = 3000
	defer func() { shotMemLimit = old }()
	dir, _ := ioutil.TempDir("", "shots")
	defer os.RemoveAll(dir)
	f := &fakeShooter{size: 1000, saveDelay: 400 * time.Millisecond}
	r, _ := startShotRun(f, filepath.Join(dir, "r"), 20*time.Millisecond, 300*time.Millisecond, shotMaxCount)
	<-r.waited
	st := r.counts()
	if st.skippedMem == 0 || st.taken > 4+shotSavers() || st.saved != st.taken {
		t.Errorf("%+v", st)
	}
	if shotPool.use != 0 {
		t.Errorf("メモリが返っていない：%d", shotPool.use)
	}
}

// stop_job で止めても、撮れた分は保存してから state が終わりになる。
func TestShotJobStopSavesAll(t *testing.T) {
	s, done := shotServer(t, &fakeShooter{saveDelay: 200 * time.Millisecond})
	defer done()
	id := mustStartShot(t, s, `{"interval_ms":20}`)
	time.Sleep(300 * time.Millisecond)
	if st := status(t, s, id); !strings.Contains(st, "shots_taken: ") || !strings.Contains(st, "skipped_late: ") {
		t.Errorf("running のあいだも数を出す：%s", st)
	}
	s.callTool("stop_job", []byte(fmt.Sprintf(`{"job_id":%d}`, id)))
	st := waitState(t, s, id, "stopped")
	var taken, saved int
	for _, l := range strings.Split(st, "\n") {
		fmt.Sscanf(l, "shots_taken: %d", &taken)
		fmt.Sscanf(l, "shots_saved: %d", &saved)
	}
	if taken == 0 || taken != saved || strings.Count(st, ".png\n") != saved {
		t.Errorf("taken=%d saved=%d\n%s", taken, saved, st)
	}
}

// duration を過ぎた刻みは撮らない。1 枚に時間がかかっても、撮り終えるのは duration の少しあと。
func TestShotRunStopsAtDuration(t *testing.T) {
	dir, _ := ioutil.TempDir("", "shots")
	defer os.RemoveAll(dir)
	f := &fakeShooter{delay: 50 * time.Millisecond}
	begin := time.Now()
	r, _ := startShotRun(f, filepath.Join(dir, "r"), 10*time.Millisecond, 300*time.Millisecond, shotMaxCount)
	<-r.waited
	if el := time.Since(begin); el > 300*time.Millisecond+200*time.Millisecond {
		t.Errorf("duration を過ぎても撮っていた：%v", el)
	}
	shots := r.list()
	if len(shots) < 3 {
		t.Fatalf("枚数 %d", len(shots))
	}
	if span := shots[len(shots)-1].at.Sub(shots[0].at); span > 300*time.Millisecond+20*time.Millisecond {
		t.Errorf("最後の 1 枚の刻みが duration を過ぎている：%v", span)
	}
}

// 2 つの連射は 1 つの上限を分け合い、合わせて上限を超えて積まない。
func TestShotMemoryLimitShared(t *testing.T) {
	old := shotMemLimit
	shotMemLimit = 5000
	defer func() { shotMemLimit = old }()
	dir, _ := ioutil.TempDir("", "shots")
	defer os.RemoveAll(dir)
	shotPool.mu.Lock()
	shotPool.peak = 0
	shotPool.mu.Unlock()
	f1 := &fakeShooter{size: 1000, saveDelay: 300 * time.Millisecond}
	f2 := &fakeShooter{size: 1000, saveDelay: 300 * time.Millisecond}
	r1, _ := startShotRun(f1, filepath.Join(dir, "a"), 10*time.Millisecond, 500*time.Millisecond, shotMaxCount)
	r2, _ := startShotRun(f2, filepath.Join(dir, "b"), 10*time.Millisecond, 500*time.Millisecond, shotMaxCount)
	<-r1.waited
	<-r2.waited
	// 上限は 5 枚分。確かめてから積むので、動いている連射の数だけは超えうる
	if shotPool.peak > 5000+2*1000 {
		t.Errorf("合わせて上限を超えて積んだ：%d", shotPool.peak)
	}
	s1, s2 := r1.counts(), r2.counts()
	if s1.skippedMem == 0 || s2.skippedMem == 0 {
		t.Errorf("どちらも上限で飛ばすはず：%+v %+v", s1, s2)
	}
	// 1 つずつだと 5 枚で上限。2 つが分け合うので、それぞれは 5 枚より少ない
	if s1.taken+s2.taken > 5+2*shotSavers()+4 {
		t.Errorf("taken=%d+%d", s1.taken, s2.taken)
	}
	if shotPool.use != 0 || shotPool.runs != 0 {
		t.Errorf("use=%d runs=%d", shotPool.use, shotPool.runs)
	}
}

func TestShotArgsRejectNonNumbers(t *testing.T) {
	for _, v := range []string{`"x"`, `true`, `{}`, `[1]`, `null`} {
		for _, a := range []string{
			`{"interval_ms":` + v + `}`,
			`{"interval_ms":100,"duration_sec":` + v + `}`,
			`{"interval_ms":100,"timeout_sec":` + v + `}`,
		} {
			if _, err := parseShotArgs([]byte(a)); err == nil || !strings.Contains(err.Error(), "数値") {
				t.Errorf("%s：err=%v", a, err)
			}
		}
		if _, _, err := parseStepsShotInterval([]byte(`{"steps":[],"screenshot_interval_ms":` + v + `}`)); err == nil {
			t.Errorf("screenshot_interval_ms=%s は断るはず", v)
		}
		// run_steps は何も実行しない
		f := &fakeShooter{}
		s, done := shotServer(t, f)
		c := &fakeInput{}
		s.input = c
		res := runStepsFree(s, []byte(`{"steps":[{"click":{"x":1,"y":2}}],"screenshot_interval_ms":`+v+`}`))
		done()
		if !res["isError"].(bool) || len(c.clicks) != 0 || f.count() != 0 {
			t.Errorf("%s：%s", v, toolText(res))
		}
	}
}

func TestShotStatsPlain(t *testing.T) {
	s := shotStats{taken: 3, saved: 2, skippedMem: 1, skippedLate: 4}.String()
	if s != "shots_taken: 3\nshots_saved: 2\nskipped_memory: 1\nskipped_late: 4\n" {
		t.Errorf("%q", s)
	}
}

// runStepsFree は run_steps を空の mem で動かし、画像を手放してから結果を返す（shotPool に残さない）。
func runStepsFree(s *server, args []byte) map[string]interface{} {
	mem := &memShots{}
	defer mem.free()
	return s.runSteps(args, mem)
}
