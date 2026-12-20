package rest

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"botler/agent/src/config"
	"botler/agent/src/orch"
	"botler/agent/src/tools"
)

// REST の API。取り決めは docs/api/README.md。tool は Orch.CallTool で動かす（画面の入力の排他ロック・並列のルールは orch/orch.go）。
// 設定の "rest" の節がなければ起動しない（main.go）。

type Handler struct {
	s         *orch.Orch
	version   string
	token     [sha256.Size]byte
	allow     []*net.IPNet
	resultURL string
	rawToken  string
	client    *http.Client
	cfg       config.Rest
	attempts  int
	retryWait []time.Duration  // 送り直しの前の待ち（attempts-1 個）
	now       func() time.Time // sent_at の時刻。テストでは差し替える
	logf      func(format string, a ...interface{})

	mu      sync.Mutex
	running map[string]bool
	wg      sync.WaitGroup // 実行・送信中のもの（テストが待つ）
}

// New は REST のハンドラーを作る。version は started と結果の agent.version に載せる。
func New(s *orch.Orch, rc config.Rest, version string) (*Handler, error) {
	if probs := rc.Validate(); len(probs) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(probs, "\n"))
	}
	nets, _ := config.ParseAllow(rc.Allow)
	secs := func(n int) time.Duration { return time.Duration(n) * time.Second }
	var retryWait []time.Duration
	for i := 0; i < rc.SendAttempts-1; i++ {
		w := rc.SendRetryWaitSec
		retryWait = append(retryWait, secs(w[minInt(i, len(w)-1)]))
	}
	return &Handler{
		s:         s,
		version:   version,
		token:     sha256.Sum256([]byte(rc.Token)),
		rawToken:  rc.Token,
		allow:     nets,
		resultURL: rc.ResultURL,
		client:    &http.Client{Timeout: secs(rc.SendTimeoutSec)},
		cfg:       rc,
		attempts:  rc.SendAttempts,
		retryWait: retryWait,
		now:       time.Now,
		logf: func(format string, a ...interface{}) {
			fmt.Fprintf(os.Stderr, "botler agent: rest: "+format+"\n", a...)
		},
		running: map[string]bool{},
	}, nil
}

// HTTPServer は時間切れを付けた http.Server。
func (r *Handler) HTTPServer(addr string) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: time.Duration(r.cfg.ReadHeaderTimeoutSec) * time.Second,
		ReadTimeout:       time.Duration(r.cfg.ReadTimeoutSec) * time.Second,
		WriteTimeout:      time.Duration(r.cfg.WriteTimeoutSec) * time.Second,
		IdleTimeout:       time.Duration(r.cfg.IdleTimeoutSec) * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (r *Handler) allowed(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, n := range r.allow {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (r *Handler) tokenOK(h string) bool {
	const pre = "Bearer "
	if len(h) < len(pre) || !strings.EqualFold(h[:len(pre)], pre) {
		return false
	}
	got := sha256.Sum256([]byte(h[len(pre):]))
	return subtle.ConstantTimeCompare(got[:], r.token[:]) == 1
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// restErr は受信の拒否。{"error":{"code":...,"message":...}} を返す。code は docs/api/README.md の表。
func restErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]interface{}{"error": map[string]string{"code": code, "message": msg}})
}

func (r *Handler) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if !r.allowed(req.RemoteAddr) {
		r.logf("断った（IP が allow にない）：%s %s %s", req.RemoteAddr, req.Method, req.URL.Path)
		restErr(w, http.StatusForbidden, "permission_denied", "送信元 IP が allow にない")
		return
	}
	if !r.tokenOK(req.Header.Get("Authorization")) {
		r.logf("断った（トークンが違う・ない）：%s %s %s", req.RemoteAddr, req.Method, req.URL.Path)
		restErr(w, http.StatusUnauthorized, "unauthenticated", "トークンが違う、または Authorization ヘッダーがない")
		return
	}
	switch {
	case req.URL.Path == "/commands":
		if req.Method != http.MethodPost {
			restErr(w, http.StatusMethodNotAllowed, "unimplemented", "POST だけ受ける")
			return
		}
		r.handleCommand(w, req)
	default:
		restErr(w, http.StatusNotFound, "not_found", "知らないパス")
	}
}

// restIDOK は ID に使える文字だけで、1〜maxLen 文字かを見る。
func restIDOK(id string, maxLen int) bool {
	if id == "" || len(id) > maxLen {
		return false
	}
	for _, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-', c == ':':
		default:
			return false
		}
	}
	return true
}

func knownTool(name string) bool {
	for _, t := range orch.ToolNames {
		if t == name {
			return true
		}
	}
	return false
}

func (r *Handler) handleCommand(w http.ResponseWriter, req *http.Request) {
	body, err := ioutil.ReadAll(http.MaxBytesReader(w, req.Body, int64(r.cfg.MaxBodyBytes)))
	if err != nil {
		r.logf("断った（本文が読めない・大きすぎる）：%s", req.RemoteAddr)
		restErr(w, http.StatusBadRequest, "invalid_argument", fmt.Sprintf("本文が読めない、または %d バイトを超えている", r.cfg.MaxBodyBytes))
		return
	}
	var c struct {
		ID        string          `json:"id"`
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(body, &c); err != nil {
		r.logf("断った（JSON でない）：%s", req.RemoteAddr)
		restErr(w, http.StatusBadRequest, "invalid_argument", "JSON として読めない")
		return
	}
	if !restIDOK(c.ID, r.cfg.MaxIDLen) {
		r.logf("断った（id が使えない）：%s", req.RemoteAddr)
		restErr(w, http.StatusBadRequest, "invalid_argument", fmt.Sprintf("id は 1〜%d 文字の A-Z a-z 0-9 . _ - : だけ", r.cfg.MaxIDLen))
		return
	}
	if !knownTool(c.Tool) {
		r.logf("断った（知らない tool %q）：id=%s", c.Tool, c.ID)
		restErr(w, http.StatusBadRequest, "invalid_argument", "知らない tool："+c.Tool)
		return
	}
	args := bytes.TrimSpace(c.Arguments)
	if len(args) == 0 || string(args) == "null" {
		args = []byte("{}")
	}
	if args[0] != '{' {
		r.logf("断った（arguments がオブジェクトでない）：id=%s", c.ID)
		restErr(w, http.StatusBadRequest, "invalid_argument", "arguments はオブジェクトで書く")
		return
	}
	r.mu.Lock()
	if r.running[c.ID] {
		r.mu.Unlock()
		r.logf("断った（id が実行中）：id=%s", c.ID)
		restErr(w, http.StatusConflict, "already_exists", "id "+c.ID+" は実行中")
		return
	}
	r.running[c.ID] = true
	r.wg.Add(1)
	r.mu.Unlock()
	r.logf("受けた：id=%s tool=%s from=%s", c.ID, c.Tool, req.RemoteAddr)
	go r.run(c.ID, c.Tool, args)
	writeJSON(w, http.StatusAccepted, map[string]string{"id": c.ID, "state": "accepted"})
}

// envelope は送信の共通の包み（docs/api/README.md「エンベロープ」）。body は started のとき省く。
type envelope struct {
	Type   string      `json:"type"`
	SentAt string      `json:"sent_at"`
	Agent  agentInfo   `json:"agent"`
	Body   interface{} `json:"body,omitempty"`
}

type agentInfo struct {
	Version string `json:"version"`
}

// resultBody は type が result の body。ok なら data、そうでなければ error を持つ。
type resultBody struct {
	ID    string       `json:"id"`
	Tool  string       `json:"tool"`
	OK    bool         `json:"ok"`
	Data  interface{}  `json:"data,omitempty"`
	Error *resultError `json:"error,omitempty"`
}

type resultError struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// toBody は tool の結果を送る body にする。screenshot の PNG はここで base64 にする。
func toBody(o tools.Out, id, tool string) resultBody {
	b := resultBody{ID: id, Tool: tool, OK: o.OK}
	if !o.OK {
		e := &resultError{Code: o.Code, Message: o.Message}
		if o.ErrData != nil {
			e.Data = o.ErrData
		}
		b.Error = e
		return b
	}
	data := make(map[string]interface{}, len(o.Data)+1)
	for k, v := range o.Data {
		data[k] = v
	}
	if o.PNG != nil {
		data["png"] = base64.StdEncoding.EncodeToString(o.PNG)
	}
	b.Data = data
	return b
}

func (r *Handler) run(id, tool string, args []byte) {
	defer r.wg.Done()
	out := r.s.CallTool(tool, args)
	r.mu.Lock()
	delete(r.running, id)
	r.mu.Unlock()
	body := toBody(out, id, tool)
	out.Data = nil // base64 を作ったあとは、生の PNG だけ持てばよい
	r.deliver(id, "result", body, out.PNG, out.TakenAt)
}

// NotifyStarted は起動通知（type: started）を裏で 1 回送る。命令の受け付けは待たせない。
// 送り方は結果と同じ（deliver）。届かなくても Agent は動き続ける。
func (r *Handler) NotifyStarted() {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		r.deliver("started", "started", nil, nil, time.Time{})
	}()
}

// deliver は envelope を result_url に JSON 1 つで POST する。body は started のとき nil。
// 2xx でなければ間をあけて送り直す。全部だめなら結果は捨て、画像（png）をキャプチャ時刻の名前で shots に書き、stderr に 1 行出す。
func (r *Handler) deliver(label, typ string, body interface{}, png []byte, takenAt time.Time) {
	var last string
	for i := 0; i < r.attempts; i++ {
		if i > 0 {
			time.Sleep(r.retryWait[i-1])
		}
		env := envelope{Type: typ, SentAt: r.now().Format(tools.TimeLayoutMs), Agent: agentInfo{Version: r.version}, Body: body}
		buf, err := json.Marshal(env)
		if err != nil {
			last = err.Error()
			break
		}
		req, err := http.NewRequest("POST", r.resultURL, bytes.NewReader(buf))
		if err != nil {
			last = err.Error()
			break
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+r.rawToken)
		resp, err := r.client.Do(req)
		if err != nil {
			last = err.Error()
			r.logf("%sを送れない（%d/%d 回目）：id=%s %v", typ, i+1, r.attempts, label, err)
			continue
		}
		io.Copy(ioutil.Discard, io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		if resp.StatusCode/100 == 2 {
			r.logf("%sを送った：id=%s", typ, label)
			return
		}
		last = resp.Status
		r.logf("%sを送れない（%d/%d 回目）：id=%s %s", typ, i+1, r.attempts, label, resp.Status)
	}
	var written []string
	if png != nil {
		p := filepath.Join(r.s.ShotsRoot(), takenAt.Format(tools.ShotFileNameLayout)+".png")
		if err := os.MkdirAll(filepath.Dir(p), 0777); err == nil {
			if err = ioutil.WriteFile(p, png, 0666); err == nil {
				written = append(written, p)
			}
		}
		if written == nil {
			r.logf("画像を書けない：id=%s %s", label, p)
		}
	}
	r.logf("%sを捨てた（送れなかった）：id=%s 理由=%s 書いた画像=%v", typ, label, last, written)
}
