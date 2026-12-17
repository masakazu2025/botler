package main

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
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// REST の受け口。取り決めは rest/README.md。tool は callTool で動かす（画面の入力の鍵・並列のルールは tools.go）。
// 設定の "rest" の節がなければ起動しない（main.go）。

const (
	restMinTokenLen  = 16
	restMaxBodyBytes = 1 << 20
	restMaxIDLen     = 128
	restSendAttempts = 3
)

type restConfig struct {
	Listen    string   `json:"listen"`
	Token     string   `json:"token"`
	Allow     []string `json:"allow"`
	ResultURL string   `json:"result_url"`
}

// validate は欠けているものとおかしいものを、キーごとに 1 行にして返す。
func (rc restConfig) validate() []string {
	var probs []string
	bad := func(key, format string, a ...interface{}) {
		probs = append(probs, "rest."+key+"："+fmt.Sprintf(format, a...))
	}
	if rc.Listen == "" {
		bad("listen", "ない（受けるアドレス。例 \"192.168.1.10:8750\"）")
	} else if host, port, err := net.SplitHostPort(rc.Listen); err != nil || net.ParseIP(host) == nil || port == "" {
		bad("listen", "%q は書けない（IP アドレスとポート。例 \"192.168.1.10:8750\"）", rc.Listen)
	} else if n, err := net.LookupPort("tcp", port); err != nil || n < 1 {
		bad("listen", "ポート %q が使えない", port)
	}
	if rc.Token == "" {
		bad("token", "ない（%d 文字以上の長いランダムな文字列）", restMinTokenLen)
	} else if len(rc.Token) < restMinTokenLen {
		bad("token", "短すぎる（%d 文字以上）", restMinTokenLen)
	} else if strings.ContainsAny(rc.Token, " \t\r\n") {
		bad("token", "空白は含められない")
	}
	if len(rc.Allow) == 0 {
		bad("allow", "ない、または空（受け付ける相手の IP か CIDR の配列）")
	} else if _, err := parseAllow(rc.Allow); err != nil {
		bad("allow", "%v", err)
	}
	if rc.ResultURL == "" {
		bad("result_url", "ない（結果の送り先。例 \"http://192.168.1.5:9000/results\"）")
	} else if u, err := url.Parse(rc.ResultURL); err != nil || u.Scheme != "http" || u.Host == "" || u.Hostname() == "" {
		bad("result_url", "%q は書けない（http:// で始まる URL。https は使えない）", rc.ResultURL)
	}
	return probs
}

// parseAllow は IP か CIDR の一覧を、範囲の一覧にする。
func parseAllow(list []string) ([]*net.IPNet, error) {
	var nets []*net.IPNet
	for _, a := range list {
		a = strings.TrimSpace(a)
		if strings.Contains(a, "/") {
			_, n, err := net.ParseCIDR(a)
			if err != nil {
				return nil, fmt.Errorf("%q は CIDR として読めない", a)
			}
			nets = append(nets, n)
			continue
		}
		ip := net.ParseIP(a)
		if ip == nil {
			return nil, fmt.Errorf("%q は IP でも CIDR でもない", a)
		}
		bits := 128
		if ip4 := ip.To4(); ip4 != nil {
			ip, bits = ip4, 32
		}
		nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return nets, nil
}

type restServer struct {
	s         *server
	token     [sha256.Size]byte
	allow     []*net.IPNet
	resultURL string
	rawToken  string
	client    *http.Client
	retryWait []time.Duration  // 送り直しの前の待ち（restSendAttempts-1 個）
	now       func() time.Time // sent_at の時刻。テストでは差し替える
	logf      func(format string, a ...interface{})

	mu      sync.Mutex
	running map[string]bool
	wg      sync.WaitGroup // 実行・送信中のもの（テストが待つ）
}

func newRestServer(s *server, rc restConfig) (*restServer, error) {
	if probs := rc.validate(); len(probs) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(probs, "\n"))
	}
	nets, _ := parseAllow(rc.Allow)
	return &restServer{
		s:         s,
		token:     sha256.Sum256([]byte(rc.Token)),
		rawToken:  rc.Token,
		allow:     nets,
		resultURL: rc.ResultURL,
		client:    &http.Client{Timeout: 30 * time.Second},
		retryWait: []time.Duration{2 * time.Second, 10 * time.Second},
		now:       time.Now,
		logf: func(format string, a ...interface{}) {
			fmt.Fprintf(os.Stderr, "botler agent: rest: "+format+"\n", a...)
		},
		running: map[string]bool{},
	}, nil
}

// httpServer は時間切れを付けた http.Server。
func (r *restServer) httpServer(addr string) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}

func (r *restServer) allowed(remote string) bool {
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

func (r *restServer) tokenOK(h string) bool {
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

// restErr は受信の拒否。{"error":{"code":...,"message":...}} を返す。code は rest/README.md の表。
func restErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]interface{}{"error": map[string]string{"code": code, "message": msg}})
}

func (r *restServer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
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

// restIDOK は ID に使える文字だけで、1〜restMaxIDLen 文字かを見る。
func restIDOK(id string) bool {
	if id == "" || len(id) > restMaxIDLen {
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
	for _, t := range toolNames {
		if t == name {
			return true
		}
	}
	return false
}

func (r *restServer) handleCommand(w http.ResponseWriter, req *http.Request) {
	body, err := ioutil.ReadAll(http.MaxBytesReader(w, req.Body, restMaxBodyBytes))
	if err != nil {
		r.logf("断った（本文が読めない・大きすぎる）：%s", req.RemoteAddr)
		restErr(w, http.StatusBadRequest, "invalid_argument", "本文が読めない、または 1 MiB を超えている")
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
	if !restIDOK(c.ID) {
		r.logf("断った（id が使えない）：%s", req.RemoteAddr)
		restErr(w, http.StatusBadRequest, "invalid_argument", "id は 1〜128 文字の A-Z a-z 0-9 . _ - : だけ")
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

// envelope は送信の共通の包み（rest/README.md「エンベロープ」）。body は started のとき省く。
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
func (o toolOut) toBody(id, tool string) resultBody {
	b := resultBody{ID: id, Tool: tool, OK: o.ok}
	if !o.ok {
		e := &resultError{Code: o.code, Message: o.message}
		if o.errData != nil {
			e.Data = o.errData
		}
		b.Error = e
		return b
	}
	data := make(map[string]interface{}, len(o.data)+1)
	for k, v := range o.data {
		data[k] = v
	}
	if o.png != nil {
		data["png"] = base64.StdEncoding.EncodeToString(o.png)
	}
	b.Data = data
	return b
}

func (r *restServer) run(id, tool string, args []byte) {
	defer r.wg.Done()
	out := r.s.callTool(tool, args)
	r.mu.Lock()
	delete(r.running, id)
	r.mu.Unlock()
	body := out.toBody(id, tool)
	out.data = nil // base64 を作ったあとは、生の PNG だけ持てばよい
	r.deliver(id, "result", body, out.png, out.takenAt)
}

// notifyStarted は起動通知（type: started）を裏で 1 回送る。命令の受け付けは待たせない。
// 送り方は結果と同じ（deliver）。届かなくても Agent は動き続ける。
func (r *restServer) notifyStarted() {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		r.deliver("started", "started", nil, nil, time.Time{})
	}()
}

// deliver は envelope を result_url に JSON 1 つで POST する。body は started のとき nil。
// 2xx でなければ間をあけて送り直す。全部だめなら結果は捨て、画像（png）をキャプチャ時刻の名前で shots に書き、stderr に 1 行出す。
func (r *restServer) deliver(label, typ string, body interface{}, png []byte, takenAt time.Time) {
	var last string
	for i := 0; i < restSendAttempts; i++ {
		if i > 0 {
			time.Sleep(r.retryWait[i-1])
		}
		env := envelope{Type: typ, SentAt: r.now().Format(timeLayoutMs), Agent: agentInfo{Version: version}, Body: body}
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
			r.logf("%sを送れない（%d/%d 回目）：id=%s %v", typ, i+1, restSendAttempts, label, err)
			continue
		}
		io.Copy(ioutil.Discard, io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		if resp.StatusCode/100 == 2 {
			r.logf("%sを送った：id=%s", typ, label)
			return
		}
		last = resp.Status
		r.logf("%sを送れない（%d/%d 回目）：id=%s %s", typ, i+1, restSendAttempts, label, resp.Status)
	}
	var written []string
	if png != nil {
		p := filepath.Join(r.s.shotsRoot(), takenAt.Format(shotFileNameLayout)+".png")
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
