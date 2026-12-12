package main

import (
	"encoding/json"
	"fmt"
	"io"
)

// inputSender は入力を送る側。テストでは差し替える。
type inputSender interface {
	Click(x, y int) error
	PressKey(k keyCombo) error
}

type server struct {
	input inputSender
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  interface{}     `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (s *server) serve(r io.Reader, w io.Writer) error {
	sc := newScanner(r)
	enc := json.NewEncoder(w) // Encode は末尾に改行を付ける
	for sc.Scan() {
		line := sc.Bytes()
		if len(trimSpace(line)) == 0 {
			continue
		}
		resp := s.handle(line)
		if resp == nil {
			continue
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

func trimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\r' || b[0] == '\n') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t' || b[len(b)-1] == '\r' || b[len(b)-1] == '\n') {
		b = b[:len(b)-1]
	}
	return b
}

// handle は 1 メッセージを処理する。返事がいらないときは nil。
func (s *server) handle(line []byte) *response {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return &response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}}
	}
	hasID := len(req.ID) > 0 && string(req.ID) != "null"
	fail := func(code int, msg string) *response {
		if !hasID {
			return nil
		}
		return &response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{code, msg}}
	}
	ok := func(result interface{}) *response {
		if !hasID {
			return nil
		}
		return &response{JSONRPC: "2.0", ID: req.ID, Result: result}
	}

	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-03-26"
		}
		return ok(map[string]interface{}{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
			"serverInfo":      map[string]interface{}{"name": "botler-agent", "version": "0.1.0"},
		})
	case "ping":
		return ok(map[string]interface{}{})
	case "tools/list":
		return ok(map[string]interface{}{"tools": toolList()})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return fail(-32602, "invalid params")
		}
		return ok(s.callTool(p.Name, p.Arguments))
	}
	if len(req.Method) >= 14 && req.Method[:14] == "notifications/" {
		return nil
	}
	return fail(-32601, "method not found: "+req.Method)
}

func toolList() []interface{} {
	return []interface{}{
		map[string]interface{}{
			"name":        "click",
			"description": "画面の座標（物理ピクセル）へマウスを動かし、左ボタンを押して離す。",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"x": map[string]interface{}{"type": "integer", "description": "画面の X 座標（ピクセル）"},
					"y": map[string]interface{}{"type": "integer", "description": "画面の Y 座標（ピクセル）"},
				},
				"required": []string{"x", "y"},
			},
		},
		map[string]interface{}{
			"name":        "press_key",
			"description": "キーを 1 回に 1 キー押して離す。key は VK_XX（Windows の仮想キー名。例 VK_F11、VK_RETURN、VK_A）か 16 進（例 0x7A）で書く。+ でつなぐと、最後以外は押しっぱなしにするキーで、最後が押して離すキー（例 VK_CONTROL+VK_A、0x11+0x41）。大文字・小文字は区別しない。名前（Tab、Ctrl など）や 10 進は受けない。VK_A〜VK_Z と VK_0〜VK_9 は公式にはないが受ける。文字を打つのではなくキーを押すので、VK_T は小文字の t になる。大文字は VK_SHIFT+VK_T のように書く。",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"key": map[string]interface{}{"type": "string", "description": "VK_XX か 16 進（0x01〜0xFE）。組み合わせは + でつなぐ（例 VK_CONTROL+VK_A、0x11+0x41）"},
				},
				"required": []string{"key"},
			},
		},
	}
}

func toolResult(text string, isError bool) map[string]interface{} {
	return map[string]interface{}{
		"content": []interface{}{map[string]interface{}{"type": "text", "text": text}},
		"isError": isError,
	}
}

func (s *server) callTool(name string, args json.RawMessage) map[string]interface{} {
	switch name {
	case "click":
		var a struct {
			X *float64 `json:"x"`
			Y *float64 `json:"y"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.X == nil || a.Y == nil {
			return toolResult("click には数値の x, y が要る", true)
		}
		x, y := int(*a.X), int(*a.Y)
		if err := s.input.Click(x, y); err != nil {
			return toolResult("click に失敗："+err.Error(), true)
		}
		return toolResult(fmt.Sprintf("clicked (%d, %d)", x, y), false)
	case "press_key":
		var a struct {
			Key *string `json:"key"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Key == nil {
			return toolResult("press_key には文字列の key が要る", true)
		}
		k, err := parseKey(*a.Key)
		if err != nil {
			return toolResult(err.Error(), true)
		}
		if err := s.input.PressKey(k); err != nil {
			return toolResult("press_key に失敗："+err.Error(), true)
		}
		return toolResult("pressed "+*a.Key, false)
	}
	return toolResult("知らない tool："+name, true)
}
