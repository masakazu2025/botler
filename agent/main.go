// botler の Agent。stdio で MCP（JSON-RPC 2.0、1 行 1 メッセージ）を話し、
// Windows の入力を SendInput で送る。
package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
)

func main() {
	cfg, err := loadConfig(configPath())
	if err != nil {
		fmt.Fprintln(os.Stderr, "botler agent: 設定が使えない。"+err.Error())
		os.Exit(1)
	}
	applyConfig(cfg)
	initInput()
	s := &server{input: realInput{}}
	if cfg.Rest != nil {
		rs, err := newRestServer(s, *cfg.Rest)
		if err != nil {
			fmt.Fprintln(os.Stderr, "botler agent: 設定が使えない。"+err.Error())
			os.Exit(1)
		}
		ln, err := net.Listen("tcp", cfg.Rest.Listen)
		if err != nil {
			fmt.Fprintln(os.Stderr, "botler agent: REST を開けない：", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "botler agent: rest: 開いた", cfg.Rest.Listen)
		go func() {
			err := rs.httpServer(cfg.Rest.Listen).Serve(ln)
			fmt.Fprintln(os.Stderr, "botler agent: rest: 止まった：", err)
			os.Exit(1)
		}()
		// REST が開いているときは、stdin が閉じても終わらない（リモートの端末で裏で動かす）
		if err := s.serve(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "botler agent: mcp:", err)
		}
		select {}
	}
	if err := s.serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "botler agent:", err)
		os.Exit(1)
	}
}

// 1 行が長くても読めるよう、バッファを大きくする。
func newScanner(r interface {
	Read([]byte) (int, error)
}) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	return sc
}
