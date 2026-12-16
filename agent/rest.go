package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// REST の受け口。取り決めは REST.md。tool は callToolMem で動かす（画面の入力の鍵・並列のルールは tools.go）。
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
	retryWait []time.Duration // 送り直しの前の待ち（restSendAttempts-1 個）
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

func restErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (r *restServer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if !r.allowed(req.RemoteAddr) {
		r.logf("断った（IP が allow にない）：%s %s %s", req.RemoteAddr, req.Method, req.URL.Path)
		restErr(w, http.StatusForbidden, "forbidden")
		return
	}
	if !r.tokenOK(req.Header.Get("Authorization")) {
		r.logf("断った（トークンが違う・ない）：%s %s %s", req.RemoteAddr, req.Method, req.URL.Path)
		restErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch {
	case req.URL.Path == "/commands":
		if req.Method != http.MethodPost {
			restErr(w, http.StatusMethodNotAllowed, "POST only")
			return
		}
		r.handleCommand(w, req)
	default:
		restErr(w, http.StatusNotFound, "not found")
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
		restErr(w, http.StatusBadRequest, "body unreadable or too large")
		return
	}
	var c struct {
		ID        string          `json:"id"`
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(body, &c); err != nil {
		r.logf("断った（JSON でない）：%s", req.RemoteAddr)
		restErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if !restIDOK(c.ID) {
		r.logf("断った（id が使えない）：%s", req.RemoteAddr)
		restErr(w, http.StatusBadRequest, "id must be 1-128 chars of A-Z a-z 0-9 . _ - :")
		return
	}
	if !knownTool(c.Tool) {
		r.logf("断った（知らない tool %q）：id=%s", c.Tool, c.ID)
		restErr(w, http.StatusBadRequest, "unknown tool")
		return
	}
	args := bytes.TrimSpace(c.Arguments)
	if len(args) == 0 || string(args) == "null" {
		args = []byte("{}")
	}
	r.mu.Lock()
	if r.running[c.ID] {
		r.mu.Unlock()
		r.logf("断った（id が実行中）：id=%s", c.ID)
		restErr(w, http.StatusConflict, "id is running")
		return
	}
	r.running[c.ID] = true
	r.wg.Add(1)
	r.mu.Unlock()
	r.logf("受けた：id=%s tool=%s from=%s", c.ID, c.Tool, req.RemoteAddr)
	go r.run(c.ID, c.Tool, args)
	writeJSON(w, http.StatusAccepted, map[string]string{"id": c.ID, "state": "accepted"})
}

type restResult struct {
	ID      string   `json:"id"`
	Tool    string   `json:"tool"`
	IsError bool     `json:"is_error"`
	Text    string   `json:"text"`
	Shots   []string `json:"shots"`
}

func (r *restServer) run(id, tool string, args []byte) {
	defer r.wg.Done()
	mem := &memShots{}
	res := r.s.callToolMem(tool, args, mem)
	r.mu.Lock()
	delete(r.running, id)
	r.mu.Unlock()
	out := restResult{ID: id, Tool: tool, Shots: []string{}}
	out.IsError, _ = res["isError"].(bool)
	if cs, ok := res["content"].([]interface{}); ok && len(cs) > 0 {
		if m, ok := cs[0].(map[string]interface{}); ok {
			out.Text, _ = m["text"].(string)
		}
	}
	shots := mem.list()
	for _, sh := range shots {
		out.Shots = append(out.Shots, sh.name)
	}
	r.deliver(out, shots)
	mem.free()
}

// notifyStarted は起動の知らせ（tool が agent_started の結果）を裏で 1 回送る。命令の受け付けは待たせない。
// 送り方は結果と同じ（deliver）。届かなくても Agent は動き続ける。
func (r *restServer) notifyStarted(now time.Time) {
	out := restResult{
		ID:    "agent-started-" + now.Format("20060102-150405.000"),
		Tool:  "agent_started",
		Text:  "started",
		Shots: []string{},
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		r.deliver(out, nil)
	}()
}

// deliver は結果を result_url に multipart/form-data で送る。1 つ目のパート "result" が JSON、
// 続けて画像ごとに "shot" のパート（メモリの PNG をそのまま流す）。
// 2xx でなければ間をあけて送り直す。全部だめなら結果は捨て、画像を shots にファイルで書いて stderr に出す。
func (r *restServer) deliver(out restResult, shots []memShot) {
	var last string
	for i := 0; i < restSendAttempts; i++ {
		if i > 0 {
			time.Sleep(r.retryWait[i-1])
		}
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func() { pw.CloseWithError(writeResultParts(mw, out, shots)) }()
		req, err := http.NewRequest("POST", r.resultURL, pr)
		if err != nil {
			pr.Close()
			last = err.Error()
			break
		}
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+r.rawToken)
		resp, err := r.client.Do(req)
		pr.Close()
		if err != nil {
			last = err.Error()
			r.logf("結果を送れない（%d/%d 回目）：id=%s %v", i+1, restSendAttempts, out.ID, err)
			continue
		}
		io.Copy(ioutil.Discard, io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		if resp.StatusCode/100 == 2 {
			r.logf("結果を送った：id=%s 画像 %d 枚", out.ID, len(shots))
			return
		}
		last = resp.Status
		r.logf("結果を送れない（%d/%d 回目）：id=%s %s", i+1, restSendAttempts, out.ID, resp.Status)
	}
	var written []string
	root := r.s.shotsRoot()
	for _, sh := range shots {
		p := filepath.Join(root, filepath.FromSlash(sh.name))
		if err := os.MkdirAll(filepath.Dir(p), 0777); err == nil {
			if err = ioutil.WriteFile(p, sh.data, 0666); err == nil {
				written = append(written, p)
				continue
			}
		}
		r.logf("画像を書けない：id=%s %s", out.ID, p)
	}
	r.logf("結果を捨てた（送れなかった）：id=%s 理由=%s 書いた画像=%v", out.ID, last, written)
}

func writeResultParts(mw *multipart.Writer, out restResult, shots []memShot) error {
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="result"`)
	h.Set("Content-Type", "application/json; charset=utf-8")
	pw, err := mw.CreatePart(h)
	if err != nil {
		return err
	}
	if _, err := pw.Write(body); err != nil {
		return err
	}
	for _, sh := range shots {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="shot"; filename="%s"`, sh.name))
		h.Set("Content-Type", "image/png")
		pw, err := mw.CreatePart(h)
		if err != nil {
			return err
		}
		if _, err := pw.Write(sh.data); err != nil {
			return err
		}
	}
	return mw.Close()
}
