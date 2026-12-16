package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const testToken = "0123456789abcdefXYZ"

// sink は Server の代わりの受け口。
type sink struct {
	mu      sync.Mutex
	status  int // 0 なら 200
	results []restResult
	files   map[string]string // filename -> 中身
	auths   []string
	hits    int
	got     chan struct{}
}

func newSink() *sink { return &sink{got: make(chan struct{}, 16), files: map[string]string{}} }

func (k *sink) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.hits++
	k.auths = append(k.auths, r.Header.Get("Authorization"))
	if k.status != 0 {
		w.WriteHeader(k.status)
		return
	}
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		w.WriteHeader(400)
		return
	}
	mr := multipart.NewReader(r.Body, params["boundary"])
	for {
		p, err := mr.NextPart()
		if err != nil {
			break
		}
		data, _ := ioutil.ReadAll(p)
		switch p.FormName() {
		case "result":
			var res restResult
			json.Unmarshal(data, &res)
			k.results = append(k.results, res)
		case "shot":
			if p.Header.Get("Content-Type") != "image/png" {
				w.WriteHeader(400)
				return
			}
			k.files[partFileName(p)] = string(data)
		}
	}
	k.got <- struct{}{}
}

func partFileName(p *multipart.Part) string {
	_, params, _ := mime.ParseMediaType(p.Header.Get("Content-Disposition"))
	return params["filename"]
}

type restEnv struct {
	rs   *restServer
	ts   *httptest.Server
	sink *sink
	sts  *httptest.Server
	dir  string
	logs []string
	lmu  sync.Mutex
}

func newRestEnv(t *testing.T, allow []string) *restEnv {
	t.Helper()
	dir, err := ioutil.TempDir("", "restshots")
	if err != nil {
		t.Fatal(err)
	}
	e := &restEnv{dir: dir, sink: newSink()}
	e.sts = httptest.NewServer(e.sink)
	s := &server{input: &fakeInput{}, shooter: &fakeShooter{}, shotDir: dir}
	rs, err := newRestServer(s, restConfig{Listen: "127.0.0.1:8750", Token: testToken, Allow: allow, ResultURL: e.sts.URL + "/results"})
	if err != nil {
		t.Fatal(err)
	}
	rs.retryWait = []time.Duration{time.Millisecond, time.Millisecond}
	rs.logf = func(f string, a ...interface{}) {
		e.lmu.Lock()
		e.logs = append(e.logs, fmt.Sprintf(f, a...))
		e.lmu.Unlock()
	}
	e.rs = rs
	e.ts = httptest.NewServer(rs)
	return e
}

func (e *restEnv) close() {
	e.rs.wg.Wait()
	e.ts.Close()
	e.sts.Close()
	os.RemoveAll(e.dir)
}

func (e *restEnv) post(t *testing.T, token, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", e.ts.URL+"/commands", strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := ioutil.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (e *restEnv) waitSink(t *testing.T) {
	t.Helper()
	select {
	case <-e.sink.got:
	case <-time.After(5 * time.Second):
		t.Fatal("結果が受け口に届かない")
	}
}

func TestRestRejectsIPAndToken(t *testing.T) {
	e := newRestEnv(t, []string{"10.9.9.9"}) // 127.0.0.1 は入っていない
	defer e.close()
	if c, _ := e.post(t, testToken, `{"id":"a","tool":"click","arguments":{"x":1,"y":2}}`); c != 403 {
		t.Errorf("IP が違う：%d", c)
	}
	e2 := newRestEnv(t, []string{"127.0.0.0/8"})
	defer e2.close()
	for _, tok := range []string{"", "wrong-token-wrong-token"} {
		if c, _ := e2.post(t, tok, `{"id":"a","tool":"click","arguments":{"x":1,"y":2}}`); c != 401 {
			t.Errorf("トークン %q：%d", tok, c)
		}
	}
	if len(e.s().clicks) != 0 || len(e2.s().clicks) != 0 {
		t.Error("断ったのに実行した")
	}
	if e.sink.hits != 0 || e2.sink.hits != 0 {
		t.Error("断ったのに結果を送った")
	}
}

func (e *restEnv) s() *fakeInput { return e.rs.s.input.(*fakeInput) }

func TestRestBadRequests(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	for _, b := range []string{
		`not json`, `{"id":"","tool":"click"}`, `{"id":"a b","tool":"click"}`,
		`{"id":"` + strings.Repeat("x", 200) + `","tool":"click"}`,
		`{"id":"a","tool":"nope"}`, `{"tool":"click"}`,
		`{"id":"a","tool":"click","arguments":{},"pad":"` + strings.Repeat("x", restMaxBodyBytes) + `"}`,
	} {
		if c, _ := e.post(t, testToken, b); c != 400 {
			t.Errorf("%.40s：%d", b, c)
		}
	}
	if e.sink.hits != 0 || len(e.s().clicks) != 0 {
		t.Error("実行・送信した")
	}
}

func TestRestAcceptAndDeliver(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	c, body := e.post(t, testToken, `{"id":"20260101-1","tool":"click","arguments":{"x":3,"y":4}}`)
	if c != 202 || !strings.Contains(body, `"accepted"`) || !strings.Contains(body, "20260101-1") {
		t.Fatalf("%d %s", c, body)
	}
	e.waitSink(t)
	r := e.sink.results[0]
	if r.ID != "20260101-1" || r.Tool != "click" || r.IsError || r.Text != "clicked (3, 4)" || len(r.Shots) != 0 {
		t.Errorf("%+v", r)
	}
	if e.sink.auths[0] != "Bearer "+testToken {
		t.Errorf("auth %q", e.sink.auths[0])
	}
	if fi := e.s(); len(fi.clicks) != 1 || fi.clicks[0] != [2]int{3, 4} {
		t.Errorf("clicks %v", fi.clicks)
	}
	// エラーの結果も同じ形で届く
	e.post(t, testToken, `{"id":"e1","tool":"click","arguments":{}}`)
	e.waitSink(t)
	if r := e.sink.results[1]; !r.IsError || r.ID != "e1" {
		t.Errorf("%+v", r)
	}
}

func TestRestDuplicateRunningID(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.rs.s.sleep = func(d time.Duration) { time.Sleep(300 * time.Millisecond) }
	c, _ := e.post(t, testToken, `{"id":"w","tool":"run_steps","arguments":{"steps":[{"wait_ms":1}]}}`)
	if c != 202 {
		t.Fatal(c)
	}
	if c, _ := e.post(t, testToken, `{"id":"w","tool":"click","arguments":{"x":1,"y":1}}`); c != 409 {
		t.Errorf("同じ id：%d", c)
	}
	e.waitSink(t)
	// 終わったあとは同じ id を受ける
	if c, _ := e.post(t, testToken, `{"id":"w","tool":"click","arguments":{"x":1,"y":1}}`); c != 202 {
		t.Errorf("終わったあと：%d", c)
	}
	e.waitSink(t)
}

func shotFiles(dir string) []string {
	var res []string
	filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			res = append(res, p)
		}
		return nil
	})
	return res
}

func TestRestScreenshotSentInMemory(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.post(t, testToken, `{"id":"s1","tool":"screenshot"}`)
	e.waitSink(t)
	r := e.sink.results[0]
	if r.IsError || len(r.Shots) != 1 || !strings.HasSuffix(r.Shots[0], ".png") || !strings.Contains(r.Text, r.Shots[0]) {
		t.Fatalf("%+v", r)
	}
	if e.sink.files[r.Shots[0]] != "png" {
		t.Errorf("画像が届かない：%v", e.sink.files)
	}
	e.rs.wg.Wait()
	if left := shotFiles(e.dir); len(left) != 0 {
		t.Errorf("送れたのに shots に書かれた：%v", left)
	}
	if shotPool.use != 0 {
		t.Errorf("メモリの数えが戻っていない：%d", shotPool.use)
	}
}

func TestRestRunStepsShotsInMemory(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.post(t, testToken, `{"id":"r1","tool":"run_steps","arguments":{"steps":[{"wait_ms":100}],"screenshot_interval_ms":20}}`)
	e.waitSink(t)
	r := e.sink.results[0]
	if r.IsError || len(r.Shots) < 2 {
		t.Fatalf("%+v", r)
	}
	for _, n := range r.Shots {
		if !strings.Contains(n, "/") || e.sink.files[n] != "png" {
			t.Errorf("%q が届かない", n)
		}
	}
	if left := shotFiles(e.dir); len(left) != 0 {
		t.Errorf("shots に書かれた：%v", left)
	}
	if shotPool.use != 0 {
		t.Errorf("メモリの数えが戻っていない：%d", shotPool.use)
	}
}

func TestRestFailedDeliveryDropsResultWritesShots(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.sink.status = 500
	e.post(t, testToken, `{"id":"s2","tool":"screenshot"}`)
	e.rs.wg.Wait()
	if e.sink.hits != restSendAttempts {
		t.Errorf("送った回数 %d", e.sink.hits)
	}
	left := shotFiles(e.dir)
	if len(left) != 1 {
		t.Fatalf("shots に書かれていない：%v", left)
	}
	if b, _ := ioutil.ReadFile(left[0]); string(b) != "png" {
		t.Errorf("中身 %q", b)
	}
	e.lmu.Lock()
	defer e.lmu.Unlock()
	if last := e.logs[len(e.logs)-1]; !strings.Contains(last, "捨てた") || !strings.Contains(last, "s2") || !strings.Contains(last, filepath.Base(left[0])) {
		t.Errorf("log %q", last)
	}
	if shotPool.use != 0 {
		t.Errorf("メモリの数えが戻っていない：%d", shotPool.use)
	}
}

func TestRestUnreachableResultURL(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.sts.Close() // 受け口を止める
	e.post(t, testToken, `{"id":"o1","tool":"screenshot"}`)
	e.rs.wg.Wait()
	if len(shotFiles(e.dir)) != 1 {
		t.Errorf("オフラインのとき shots に書かれていない")
	}
}

func TestRestConfig(t *testing.T) {
	good := `{"listen":"192.168.1.10:8750","token":"` + testToken + `","allow":["192.168.1.5","192.168.1.0/24"],"result_url":"http://192.168.1.5:9000/results"}`
	c, err := parseConfig([]byte(`{"rest":` + good + `}`))
	if err != nil || c.Rest == nil || c.Rest.Listen != "192.168.1.10:8750" {
		t.Fatalf("%v %+v", err, c.Rest)
	}
	if c, err := parseConfig([]byte(`{}`)); err != nil || c.Rest != nil {
		t.Errorf("rest がなければ開かない：%v %+v", err, c.Rest)
	}
	for _, tc := range []struct{ body, want string }{
		{`{}`, "rest.listen"},
		{`{"listen":"192.168.1.10:8750","token":"` + testToken + `","allow":[],"result_url":"http://a:1/"}`, "rest.allow"},
		{`{"listen":"192.168.1.10:8750","token":"` + testToken + `","result_url":"http://a:1/"}`, "rest.allow"},
		{`{"listen":"192.168.1.10:8750","allow":["1.2.3.4"],"result_url":"http://a:1/"}`, "rest.token"},
		{`{"listen":"192.168.1.10:8750","token":"short","allow":["1.2.3.4"],"result_url":"http://a:1/"}`, "rest.token"},
		{`{"listen":"192.168.1.10:8750","token":"` + testToken + `","allow":["1.2.3.4"]}`, "rest.result_url"},
		{`{"listen":"192.168.1.10:8750","token":"` + testToken + `","allow":["1.2.3.4"],"result_url":"https://a:1/"}`, "rest.result_url"},
		{`{"listen":"8750","token":"` + testToken + `","allow":["1.2.3.4"],"result_url":"http://a:1/"}`, "rest.listen"},
		{`{"listen":"192.168.1.10:8750","token":"` + testToken + `","allow":["nope"],"result_url":"http://a:1/"}`, "rest.allow"},
		{`{"listen":"192.168.1.10:8750","token":"` + testToken + `","allow":["1.2.3.4"],"result_url":"http://a:1/","x":1}`, "rest.x：知らないキー"},
	} {
		_, err := parseConfig([]byte(`{"rest":` + tc.body + `}`))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s：%v", tc.body, err)
		}
	}
}

func TestRestExampleConfig(t *testing.T) {
	data, err := ioutil.ReadFile("botler.rest.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if c, err := parseConfig(data); err != nil || c.Rest == nil {
		t.Errorf("REST のサンプルが読めない：%v", err)
	}
}

func TestRestNotifyStarted(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.rs.notifyStarted(time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local))
	e.waitSink(t)
	e.sink.mu.Lock()
	defer e.sink.mu.Unlock()
	if len(e.sink.results) != 1 {
		t.Fatalf("知らせが %d 件", len(e.sink.results))
	}
	want := restResult{ID: "agent-started-20261216-120000.000", Tool: "agent_started", Text: "started", Shots: []string{}}
	got := e.sink.results[0]
	if got.ID != want.ID || got.Tool != want.Tool || got.IsError || got.Text != want.Text || len(got.Shots) != 0 {
		t.Errorf("知らせの中身：%+v", got)
	}
	if !restIDOK(got.ID) {
		t.Errorf("id に使えない文字：%s", got.ID)
	}
	if e.sink.auths[0] != "Bearer "+testToken {
		t.Errorf("Authorization：%q", e.sink.auths[0])
	}
}
