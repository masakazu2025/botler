package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

const testToken = "0123456789abcdefXYZ"

// gotEnv は受け口に届いた 1 通。
type gotEnv struct {
	raw    []byte
	ctype  string
	Type   string          `json:"type"`
	SentAt string          `json:"sent_at"`
	Agent  agentInfo       `json:"agent"`
	Body   json.RawMessage `json:"body"`
}

// gotBody は type が result の body。キーの有無を確かめるため data・error は生のまま持つ。
type gotBody struct {
	ID    string                     `json:"id"`
	Tool  string                     `json:"tool"`
	OK    bool                       `json:"ok"`
	Data  map[string]json.RawMessage `json:"data"`
	Error *struct {
		Code    string                     `json:"code"`
		Message string                     `json:"message"`
		Data    map[string]json.RawMessage `json:"data"`
	} `json:"error"`
}

func (g gotEnv) body(t *testing.T) gotBody {
	t.Helper()
	var b gotBody
	if err := json.Unmarshal(g.Body, &b); err != nil {
		t.Fatalf("body が読めない：%v %s", err, g.raw)
	}
	return b
}

func (g gotEnv) keys(t *testing.T, raw []byte) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// sink は Server の代わりの結果受信側。
type sink struct {
	mu       sync.Mutex
	status   int // 0 なら 200
	failures int // 先頭の何回かだけ 500 を返す
	envs     []gotEnv
	auths    []string
	hits     int
	got      chan struct{}
}

func newSink() *sink { return &sink{got: make(chan struct{}, 16)} }

func (k *sink) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.hits++
	k.auths = append(k.auths, r.Header.Get("Authorization"))
	if k.status != 0 {
		w.WriteHeader(k.status)
		return
	}
	if k.hits <= k.failures {
		w.WriteHeader(500)
		return
	}
	raw, _ := ioutil.ReadAll(r.Body)
	g := gotEnv{raw: raw, ctype: r.Header.Get("Content-Type")}
	if err := json.Unmarshal(raw, &g); err != nil {
		w.WriteHeader(400)
		return
	}
	k.envs = append(k.envs, g)
	k.got <- struct{}{}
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

// request は任意のメソッド・パスで送る。
func (e *restEnv) request(t *testing.T, method, path, token, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, e.ts.URL+path, strings.NewReader(body))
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

// wantErrBody は拒否のレスポンスが {"error":{"code":want,"message":空でない}} だけであることを確かめる。
func wantErrBody(t *testing.T, label, body, want string) {
	t.Helper()
	var m map[string]json.RawMessage
	var er struct{ Code, Message string }
	if json.Unmarshal([]byte(body), &m) != nil || len(m) != 1 || json.Unmarshal(m["error"], &er) != nil {
		t.Errorf("%s：エラーの形が違う：%s", label, body)
		return
	}
	if er.Code != want || er.Message == "" {
		t.Errorf("%s：code=%q message=%q（want %s）", label, er.Code, er.Message, want)
	}
}

func TestRestRejectsIPAndToken(t *testing.T) {
	e := newRestEnv(t, []string{"10.9.9.9"}) // 127.0.0.1 は入っていない
	defer e.close()
	// IP が先：トークンが正しくても 403。トークンは見ない
	c, b := e.post(t, testToken, `{"id":"a","tool":"click","arguments":{"x":1,"y":2}}`)
	if c != 403 {
		t.Errorf("IP が違う：%d", c)
	}
	wantErrBody(t, "403", b, "permission_denied")
	if c, b := e.post(t, "", `{}`); c != 403 {
		t.Errorf("IP が違い、トークンもない：%d %s", c, b)
	}
	e2 := newRestEnv(t, []string{"127.0.0.0/8"})
	defer e2.close()
	for _, tok := range []string{"", "wrong-token-wrong-token"} {
		c, b := e2.post(t, tok, `{"id":"a","tool":"click","arguments":{"x":1,"y":2}}`)
		if c != 401 {
			t.Errorf("トークン %q：%d", tok, c)
		}
		wantErrBody(t, "401", b, "unauthenticated")
	}
	if len(e.s().clicks) != 0 || len(e2.s().clicks) != 0 {
		t.Error("断ったのに実行した")
	}
	if e.sink.hits != 0 || e2.sink.hits != 0 {
		t.Error("断ったのに結果を送った")
	}
}

func (e *restEnv) s() *fakeInput { return e.rs.s.input.(*fakeInput) }

func TestRestNotFoundAndMethod(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	c, b := e.request(t, "POST", "/nope", testToken, `{}`)
	if c != 404 {
		t.Errorf("知らないパス：%d", c)
	}
	wantErrBody(t, "404", b, "not_found")
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		c, b := e.request(t, m, "/commands", testToken, "")
		if c != 405 {
			t.Errorf("%s：%d", m, c)
		}
		wantErrBody(t, "405 "+m, b, "unimplemented")
	}
}

func TestRestBadRequests(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	for _, b := range []string{
		`not json`, `{"id":"","tool":"click"}`, `{"id":"a b","tool":"click"}`,
		`{"id":"` + strings.Repeat("x", 200) + `","tool":"click"}`,
		`{"id":"a","tool":"nope"}`, `{"tool":"click"}`,
		`{"id":"a","tool":"click","arguments":{},"pad":"` + strings.Repeat("x", restMaxBodyBytes) + `"}`,
	} {
		c, body := e.post(t, testToken, b)
		if c != 400 {
			t.Errorf("%.40s：%d", b, c)
		}
		wantErrBody(t, fmt.Sprintf("%.40s", b), body, "invalid_argument")
	}
	if e.sink.hits != 0 || len(e.s().clicks) != 0 {
		t.Error("実行・送信した")
	}
}

// ボディはちょうど 1 MiB まで受け、1 バイトでも超えたら 400。
func TestRestBodyLimit(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	head := `{"id":"big","tool":"click","arguments":{"x":1,"y":2},"pad":"`
	mk := func(n int) string { return head + strings.Repeat("x", n-len(head)-2) + `"}` }
	exact := mk(1 << 20)
	if len(exact) != 1<<20 {
		t.Fatalf("テストの本文が 1 MiB でない：%d", len(exact))
	}
	if c, b := e.post(t, testToken, exact); c != 202 {
		t.Fatalf("ちょうど 1 MiB は受けるはず：%d %.80s", c, b)
	}
	e.waitSink(t)
	c, b := e.post(t, testToken, mk(1<<20+1))
	if c != 400 {
		t.Errorf("1 MiB + 1 バイト：%d", c)
	}
	wantErrBody(t, "超過", b, "invalid_argument")
}

var (
	reSentAt = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}[+-]\d\d:\d\d$`)
	reShot   = regexp.MustCompile(`^\d{8}-\d{6}\.\d{3}\.png$`)
)

func TestRestAcceptAndDeliver(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	jst := time.FixedZone("JST", 9*3600)
	e.rs.now = func() time.Time { return time.Date(2026, 12, 17, 12, 0, 5, 123000000, jst) }
	c, body := e.post(t, testToken, `{"id":"20260101-1","tool":"click","arguments":{"x":3,"y":4}}`)
	if c != 202 {
		t.Fatalf("%d %s", c, body)
	}
	var acc map[string]string
	if json.Unmarshal([]byte(body), &acc) != nil || acc["id"] != "20260101-1" || acc["state"] != "accepted" || len(acc) != 2 {
		t.Errorf("202 の中身：%s", body)
	}
	e.waitSink(t)
	g := e.sink.envs[0]
	if g.ctype != "application/json" {
		t.Errorf("Content-Type %q", g.ctype)
	}
	if g.Type != "result" || g.SentAt != "2026-12-17T12:00:05.123+09:00" || g.Agent.Version != "dev" {
		t.Errorf("エンベロープ：%s", g.raw)
	}
	if keys := g.keys(t, g.raw); len(keys) != 4 {
		t.Errorf("エンベロープのキー（type・sent_at・agent・body）：%s", g.raw)
	}
	r := g.body(t)
	if r.ID != "20260101-1" || r.Tool != "click" || !r.OK || r.Data == nil || len(r.Data) != 0 || r.Error != nil {
		t.Errorf("%+v", r)
	}
	if bk := g.keys(t, g.Body); len(bk) != 4 || bk["error"] != nil {
		t.Errorf("成功の body は id・tool・ok・data だけ：%s", g.Body)
	}
	if e.sink.auths[0] != "Bearer "+testToken {
		t.Errorf("auth %q", e.sink.auths[0])
	}
	if fi := e.s(); len(fi.clicks) != 1 || fi.clicks[0] != [2]int{3, 4} {
		t.Errorf("clicks %v", fi.clicks)
	}
	// 失敗の結果：ok=false・error{code,message}。data は持たない
	e.post(t, testToken, `{"id":"e1","tool":"click","arguments":{}}`)
	e.waitSink(t)
	g = e.sink.envs[1]
	r = g.body(t)
	if r.ID != "e1" || r.OK || r.Error == nil || r.Error.Code != "invalid_argument" || r.Error.Message == "" || r.Data != nil {
		t.Errorf("%+v", r)
	}
	if bk := g.keys(t, g.Body); len(bk) != 4 || bk["data"] != nil || bk["ok"] == nil {
		t.Errorf("失敗の body は id・tool・ok・error だけ：%s", g.Body)
	}
}

func TestRestSentAtFormat(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.post(t, testToken, `{"id":"f","tool":"click","arguments":{"x":1,"y":1}}`)
	e.waitSink(t)
	if at := e.sink.envs[0].SentAt; !reSentAt.MatchString(at) {
		t.Errorf("sent_at の形：%q", at)
	}
}

func TestRestResultExecCommandShape(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.post(t, testToken, `{"id":"x1","tool":"exec_command","arguments":{"command":"echo hi& exit /b 3"}}`)
	e.waitSink(t)
	r := e.sink.envs[0].body(t)
	var code int
	var out string
	json.Unmarshal(r.Data["exit_code"], &code)
	json.Unmarshal(r.Data["stdout"], &out)
	if !r.OK || code != 3 || !strings.Contains(out, "hi") || r.Data["stderr"] == nil || r.Data["stdout_omitted_bytes"] == nil || r.Data["stderr_omitted_bytes"] == nil {
		t.Errorf("exec_command の data：%+v", r.Data)
	}
}

func TestRestStartJobShape(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.post(t, testToken, `{"id":"j1","tool":"start_job","arguments":{"kind":"exec_command","args":{"command":"echo hi"}}}`)
	e.waitSink(t)
	r := e.sink.envs[0].body(t)
	if !r.OK || string(r.Data["job_id"]) != "1" {
		t.Errorf("start_job の data：%+v", r.Data)
	}
	e.post(t, testToken, `{"id":"j2","tool":"stop_job","arguments":{"job_id":1}}`)
	e.waitSink(t)
	r = e.sink.envs[1].body(t)
	if !r.OK || string(r.Data["job_id"]) != "1" || r.Data["state"] == nil {
		t.Errorf("stop_job の data：%+v", r.Data)
	}
}

// slowInput は Click に 300 ms かかる入力（動いている最中の tool を作るため）。
type slowInput struct{ fakeInput }

func (*slowInput) Click(x, y int) error { time.Sleep(300 * time.Millisecond); return nil }

func TestRestDuplicateRunningID(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.rs.s.input = &slowInput{}
	c, _ := e.post(t, testToken, `{"id":"w","tool":"click","arguments":{"x":1,"y":1}}`)
	if c != 202 {
		t.Fatal(c)
	}
	c, b := e.post(t, testToken, `{"id":"w","tool":"click","arguments":{"x":1,"y":1}}`)
	if c != 409 {
		t.Errorf("同じ id：%d", c)
	}
	wantErrBody(t, "409", b, "already_exists")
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
	r := e.sink.envs[0].body(t)
	var taken, png string
	json.Unmarshal(r.Data["taken_at"], &taken)
	json.Unmarshal(r.Data["png"], &png)
	if !r.OK || len(r.Data) != 2 || !reSentAt.MatchString(taken) {
		t.Fatalf("screenshot の data：%+v", r.Data)
	}
	if raw, err := base64.StdEncoding.DecodeString(png); err != nil || string(raw) != "png" {
		t.Errorf("png の base64：%q %v", png, err)
	}
	e.rs.wg.Wait()
	if left := shotFiles(e.dir); len(left) != 0 {
		t.Errorf("送れたのに shots に書かれた：%v", left)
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
	if !reShot.MatchString(filepath.Base(left[0])) {
		t.Errorf("ファイル名はキャプチャ時刻（20261217-120005.100.png）：%s", left[0])
	}
	if b, _ := ioutil.ReadFile(left[0]); string(b) != "png" {
		t.Errorf("中身 %q", b)
	}
	e.lmu.Lock()
	defer e.lmu.Unlock()
	if last := e.logs[len(e.logs)-1]; !strings.Contains(last, "捨てた") || !strings.Contains(last, "s2") || !strings.Contains(last, filepath.Base(left[0])) || !strings.Contains(last, "500") {
		t.Errorf("log %q", last)
	}
}

// 画像のないコマンドが送れなかったときは、何も保存しない。
func TestRestFailedDeliveryWithoutImage(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.sink.status = 500
	e.post(t, testToken, `{"id":"c9","tool":"click","arguments":{"x":1,"y":1}}`)
	e.rs.wg.Wait()
	if e.sink.hits != restSendAttempts || len(shotFiles(e.dir)) != 0 {
		t.Errorf("hits=%d files=%v", e.sink.hits, shotFiles(e.dir))
	}
}

// リトライ：2xx 以外は最大 3 回。途中で 2xx になればそこで止める。待ちは 2 秒・10 秒。
func TestRestRetryThenSuccess(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.sink.failures = 2
	e.post(t, testToken, `{"id":"r1","tool":"screenshot"}`)
	e.waitSink(t)
	e.rs.wg.Wait()
	if e.sink.hits != 3 || len(e.sink.envs) != 1 {
		t.Errorf("hits=%d envs=%d", e.sink.hits, len(e.sink.envs))
	}
	if left := shotFiles(e.dir); len(left) != 0 {
		t.Errorf("送れたのに保存した：%v", left)
	}
	if rs, err := newRestServer(&server{}, restConfig{Listen: "127.0.0.1:8750", Token: testToken, Allow: []string{"127.0.0.1"}, ResultURL: "http://127.0.0.1:1/"}); err != nil ||
		len(rs.retryWait) != 2 || rs.retryWait[0] != 2*time.Second || rs.retryWait[1] != 10*time.Second || restSendAttempts != 3 {
		t.Errorf("既定のリトライ：%v %v", rs, err)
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
	old := version
	version = "9.8.7"
	defer func() { version = old }()
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	jst := time.FixedZone("JST", 9*3600)
	e.rs.now = func() time.Time { return time.Date(2026, 12, 17, 12, 0, 0, 0, jst) }
	e.rs.notifyStarted()
	e.waitSink(t)
	e.sink.mu.Lock()
	defer e.sink.mu.Unlock()
	if len(e.sink.envs) != 1 {
		t.Fatalf("知らせが %d 件", len(e.sink.envs))
	}
	g := e.sink.envs[0]
	if g.Type != "started" || g.SentAt != "2026-12-17T12:00:00.000+09:00" || g.Agent.Version != "9.8.7" || g.ctype != "application/json" {
		t.Errorf("知らせの中身：%s", g.raw)
	}
	if keys := g.keys(t, g.raw); len(keys) != 3 || keys["body"] != nil {
		t.Errorf("started は body を持たない：%s", g.raw)
	}
	if e.sink.auths[0] != "Bearer "+testToken {
		t.Errorf("Authorization：%q", e.sink.auths[0])
	}
}

// 起動通知も同じリトライ。全部だめでも Agent は動き続け、stderr に 1 行出す。
func TestRestNotifyStartedFails(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	e.sink.status = 503
	e.rs.notifyStarted()
	e.rs.wg.Wait()
	if e.sink.hits != restSendAttempts {
		t.Errorf("送った回数 %d", e.sink.hits)
	}
	e.lmu.Lock()
	defer e.lmu.Unlock()
	if last := e.logs[len(e.logs)-1]; !strings.Contains(last, "捨てた") || !strings.Contains(last, "started") || !strings.Contains(last, "503") {
		t.Errorf("log %q", last)
	}
}

func TestVersionDefault(t *testing.T) {
	if version != "dev" {
		t.Errorf("ビルドで埋め込まないときは dev：%q", version)
	}
}

// rawAuth は Authorization ヘッダーをそのまま付けて送る（Bearer でない形式を試すため）。
func (e *restEnv) rawAuth(t *testing.T, auth, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", e.ts.URL+"/commands", strings.NewReader(body))
	req.Header.Set("Authorization", auth)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := ioutil.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

const shotCmd = `{"id":"a","tool":"screenshot"}`

// Bearer でない形式は 401。IP が allow にないときは、Bearer でなくても 403（IP が先）。
func TestRestAuthorizationForms(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	for _, h := range []string{testToken, "Basic " + testToken, "Token " + testToken, "Bearer", "Bearer ", "Bearer  " + testToken, "Bearer " + testToken + "x"} {
		c, b := e.rawAuth(t, h, shotCmd)
		if c != 401 {
			t.Errorf("%q：%d", h, c)
		}
		wantErrBody(t, h, b, "unauthenticated")
	}
	e2 := newRestEnv(t, []string{"10.9.9.9"})
	defer e2.close()
	for _, h := range []string{testToken, "Basic x", "Bearer wrong-token-wrong-token"} {
		c, b := e2.rawAuth(t, h, shotCmd)
		if c != 403 {
			t.Errorf("IP 違い・%q：%d", h, c)
		}
		wantErrBody(t, h, b, "permission_denied")
	}
	if e.sink.hits != 0 || e2.sink.hits != 0 || e.rs.s.shooter.(*fakeShooter).count() != 0 {
		t.Error("断ったのに実行・送信した")
	}
}

func TestRestIDBounds(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	ok := []string{"a", strings.Repeat("x", 128), "A", "z", "0", "9", ".", "_", "-", ":", "aZ09._-:"}
	for _, id := range ok {
		c, b := e.post(t, testToken, fmt.Sprintf(`{"id":%q,"tool":"screenshot"}`, id))
		if c != 202 {
			t.Errorf("id %.20q：%d %s", id, c, b)
			continue
		}
		e.waitSink(t)
		e.rs.wg.Wait()
	}
	bad := []string{`""`, `"` + strings.Repeat("x", 129) + `"`, `"a b"`, `" "`, `"a/b"`, `"日本語"`, `"a\tb"`, `"a\nb"`, `"a@b"`, `"a+b"`, `"a,b"`, `"a\\b"`, `1`, `null`, `true`, `["a"]`, `{}`}
	for _, id := range bad {
		c, b := e.post(t, testToken, `{"id":`+id+`,"tool":"screenshot"}`)
		if c != 400 {
			t.Errorf("id %.20s：%d", id, c)
		}
		wantErrBody(t, "id "+id, b, "invalid_argument")
	}
	if c, b := e.post(t, testToken, `{"tool":"screenshot"}`); c != 400 {
		t.Errorf("id なし：%d", c)
	} else {
		wantErrBody(t, "id なし", b, "invalid_argument")
	}
	if e.sink.hits != len(ok) {
		t.Errorf("送信は %d 回のはず：%d", len(ok), e.sink.hits)
	}
}

func TestRestToolField(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	for _, tl := range []string{`"nope"`, `""`, `"Click"`, `" click"`, `1`, `null`, `["click"]`} {
		c, b := e.post(t, testToken, `{"id":"a","tool":`+tl+`}`)
		if c != 400 {
			t.Errorf("tool %s：%d", tl, c)
		}
		wantErrBody(t, "tool "+tl, b, "invalid_argument")
	}
	if c, _ := e.post(t, testToken, `{"id":"a"}`); c != 400 {
		t.Errorf("tool なし：%d", c)
	}
}

func TestRestInvalidJSON(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	for _, b := range []string{``, `{`, `{"id":"a","tool":"screenshot"`, `[]`, `"x"`, `null`, `{"id":"a","tool":"screenshot"} x`} {
		c, body := e.post(t, testToken, b)
		if c != 400 {
			t.Errorf("%q：%d %s", b, c, body)
			continue
		}
		wantErrBody(t, b, body, "invalid_argument")
	}
}

// arguments は省略と null が {} と同じ。オブジェクトでなければ 400。
func TestRestArgumentsForm(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	for i, a := range []string{``, `,"arguments":null`, `,"arguments":{}`, `,"arguments": null `} {
		c, b := e.post(t, testToken, fmt.Sprintf(`{"id":"ok%d","tool":"screenshot"%s}`, i, a))
		if c != 202 {
			t.Errorf("%q：%d %s", a, c, b)
			continue
		}
		e.waitSink(t)
		e.rs.wg.Wait()
	}
	// 省略・null は {} と同じ：click は必須の引数がなく invalid_argument の結果になる
	c, _ := e.post(t, testToken, `{"id":"nul","tool":"click","arguments":null}`)
	if c != 202 {
		t.Fatalf("null：%d", c)
	}
	e.waitSink(t)
	if g := e.sink.envs[len(e.sink.envs)-1].body(t); g.OK || g.Error == nil || g.Error.Code != "invalid_argument" {
		t.Errorf("null の click：%+v", g)
	}
	hits := e.sink.hits
	for _, a := range []string{`[]`, `[1]`, `"x"`, `""`, `1`, `1.5`, `true`, `false`} {
		c, b := e.post(t, testToken, `{"id":"bad","tool":"click","arguments":`+a+`}`)
		if c != 400 {
			t.Errorf("arguments %s：%d", a, c)
		}
		wantErrBody(t, "arguments "+a, b, "invalid_argument")
	}
	if e.sink.hits != hits || len(e.s().clicks) != 0 {
		t.Error("断ったのに実行・送信した")
	}
}

// 引数の境界は tool の実行時エラー：202 で受け、結果は ok:false・invalid_argument。何も実行しない。
func TestRestArgumentBoundaries(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	cases := []struct{ tool, args string }{
		{"click", `{"x":1,"y":2,"z":3}`},
		{"click", `{"x":100.0,"y":2}`},
		{"click", `{"x":1e2,"y":2}`},
		{"click", `{"x":1,"y":2.5}`},
		{"click", `{"x":"1","y":2}`},
		{"click", `{"x":null,"y":2}`},
		{"press_key", `{"key":"Tab","extra":1}`},
		{"focus_window", `{"title":"a","extra":1}`},
		{"exec_command", `{"command":"echo","extra":1}`},
		{"exec_command", `{"command":"echo","timeout_sec":10.0}`},
		{"exec_command", `{"command":"echo","timeout_sec":1e1}`},
		{"exec_command", `{"command":"echo","timeout_sec":"10"}`},
		{"exec_command", `{"command":"echo","max_output_bytes":100.0}`},
		{"exec_command", `{"command":"echo","max_output_bytes":1e2}`},
		{"exec_command", `{"command":"echo","max_output_bytes":"100"}`},
		{"start_job", `{"kind":"exec_command","args":{"command":"echo"},"extra":1}`},
		{"start_job", `{"kind":"exec_command","args":{"command":"echo","extra":1}}`},
		{"start_job", `{"kind":"exec_command","args":{"command":"echo","timeout_sec":1e1}}`},
		{"job_status", `{"job_id":1.0}`},
		{"job_status", `{"job_id":1e0}`},
		{"job_status", `{"job_id":"1"}`},
		{"job_status", `{"job_id":1,"extra":1}`},
		{"stop_job", `{"job_id":1.0}`},
		{"stop_job", `{"job_id":"1"}`},
		{"stop_job", `{"job_id":1,"extra":1}`},
	}
	for i, c := range cases {
		code, b := e.post(t, testToken, fmt.Sprintf(`{"id":"c%d","tool":%q,"arguments":%s}`, i, c.tool, c.args))
		if code != 202 {
			t.Errorf("%s %s：%d %s", c.tool, c.args, code, b)
			continue
		}
		e.waitSink(t)
		g := e.sink.envs[len(e.sink.envs)-1].body(t)
		if g.OK || g.Error == nil || g.Error.Code != "invalid_argument" || g.Error.Message == "" {
			t.Errorf("%s %s：%+v", c.tool, c.args, g)
		}
	}
	if len(e.s().clicks) != 0 || len(e.s().keys) != 0 {
		t.Error("引数が不正なのに入力を送った")
	}
}

// 整数は 100 のような書き方だけを受ける（負の数も受ける）。
func TestRestIntegerArgsAccepted(t *testing.T) {
	e := newRestEnv(t, []string{"127.0.0.1"})
	defer e.close()
	for i, a := range []string{`{"x":100,"y":-200}`, `{"x":-1,"y":0}`} {
		c, b := e.post(t, testToken, fmt.Sprintf(`{"id":"i%d","tool":"click","arguments":%s}`, i, a))
		if c != 202 {
			t.Fatalf("%d %s", c, b)
		}
		e.waitSink(t)
		if g := e.sink.envs[len(e.sink.envs)-1].body(t); !g.OK {
			t.Errorf("%s：%+v", a, g)
		}
	}
	if got := e.s().clicks; len(got) != 2 || got[0] != [2]int{100, -200} || got[1] != [2]int{-1, 0} {
		t.Errorf("clicks=%v", got)
	}
}
