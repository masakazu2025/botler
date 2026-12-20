// botler の Agent。REST で命令を受け、Windows の入力を SendInput で送る。
// 取り決めは docs/api/README.md。botler.json に "rest" の節がなければ、REST の設定がないので理由を出して終わる。
package main

import (
	"fmt"
	"net"
	"os"
	"time"

	"botler/agent/src/config"
	"botler/agent/src/orch"
	"botler/agent/src/rest"
	"botler/agent/src/tools"
	"botler/agent/src/win"
)

// inputWaits は設定の入力の待ちを、tools に渡す形にする。
func inputWaits(c config.Input) tools.InputWaits {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	return tools.InputWaits{ClickWait: ms(c.ClickWaitMs), KeyWait: ms(c.KeyWaitMs),
		ForegroundTries: c.ForegroundTries, ForegroundTryWait: ms(c.ForegroundTryWaitMs)}
}

// version は Agent のバージョン。ビルドのとき -ldflags "-X main.version=..." で埋め込む。
var version = "dev"

func main() {
	if !win.AcquireSingle() {
		fmt.Fprintln(os.Stderr, "botler agent: もう 1 つ動いている。2 つ目は起動しない")
		os.Exit(1)
	}
	cfg, err := config.Load(config.Path())
	if err != nil {
		fmt.Fprintln(os.Stderr, "botler agent: 設定が使えない。"+err.Error())
		os.Exit(1)
	}
	if cfg.Rest == nil {
		fmt.Fprintln(os.Stderr, "botler agent: REST の設定がない。botler.json に \"rest\" の節を書く（docs/config.md）")
		os.Exit(1)
	}
	win.Init()
	s := orch.New(cfg, orch.Deps{Input: tools.NewInput(inputWaits(cfg.Input))})
	rs, err := rest.New(s, *cfg.Rest, version)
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
	rs.NotifyStarted()
	err = rs.HTTPServer(cfg.Rest.Listen).Serve(ln)
	fmt.Fprintln(os.Stderr, "botler agent: rest: 止まった：", err)
	os.Exit(1)
}
