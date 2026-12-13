// botler の Agent。stdio で MCP（JSON-RPC 2.0、1 行 1 メッセージ）を話し、
// Windows の入力を SendInput で送る。
package main

import (
	"bufio"
	"fmt"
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
