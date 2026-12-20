package orch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"botler/agent/src/config"
	"botler/agent/src/tools"
)

// withConfig は設定の JSON を読む。設定は Orch に渡して使う（共有の変数は書き換えない）。
func withConfig(t *testing.T, js string) config.Config {
	t.Helper()
	c, err := config.Parse([]byte(js))
	if err != nil {
		t.Fatalf("設定が読めない：%v", err)
	}
	return c
}

// 設定の値が、tool の引数の範囲・job の数・保存先に届く（設定を読むところは config のテスト）。
func TestConfigExecLimitsTakeEffect(t *testing.T) {
	cfg := withConfig(t, `{"exec_command":{"default_timeout_sec":5,"max_timeout_sec":50,"default_max_output_bytes":1000,"max_max_output_bytes":2000}}`)
	a, err := tools.ParseExecArgs(json.RawMessage(`{"command":"x"}`), execCommandLimits(cfg.ExecCommand))
	if err != nil || a.TimeoutSec != 5 || a.MaxOutput != 1000 {
		t.Errorf("既定値が変わる：%+v %v", a, err)
	}
	for in, ok := range map[string]bool{
		`{"command":"x","timeout_sec":50}`: true, `{"command":"x","timeout_sec":51}`: false,
		`{"command":"x","max_output_bytes":2000}`: true, `{"command":"x","max_output_bytes":2001}`: false,
	} {
		if _, err := tools.ParseExecArgs(json.RawMessage(in), execCommandLimits(cfg.ExecCommand)); (err == nil) != ok {
			t.Errorf("%s：%v", in, err)
		}
	}
}

func TestConfigJobLimitsTakeEffect(t *testing.T) {
	cfg := withConfig(t, `{"jobs":{"default_timeout_sec":7,"max_timeout_sec":70,"default_max_output_bytes":8,"max_max_output_bytes":80}}`)
	a, err := tools.ParseExecArgs(json.RawMessage(`{"command":"x"}`), jobLimits(cfg.Jobs))
	if err != nil || a.TimeoutSec != 7 || a.MaxOutput != 8 {
		t.Errorf("job の既定値：%+v %v", a, err)
	}
	for in, ok := range map[string]bool{
		`{"command":"x","timeout_sec":70}`: true, `{"command":"x","timeout_sec":71}`: false,
		`{"command":"x","max_output_bytes":80}`: true, `{"command":"x","max_output_bytes":81}`: false,
	} {
		if _, err := tools.ParseExecArgs(json.RawMessage(in), jobLimits(cfg.Jobs)); (err == nil) != ok {
			t.Errorf("%s：%v", in, err)
		}
	}
}

func TestConfigShotDir(t *testing.T) {
	cfg := withConfig(t, `{"screenshot":{"dir":"pics"}}`)
	s := New(cfg, Deps{})
	exe, _ := os.Executable()
	if got, want := s.ShotsRoot(), filepath.Join(filepath.Dir(exe), "pics"); got != want {
		t.Errorf("相対は exe のフォルダーから：%s", got)
	}
	abs := filepath.Join(os.TempDir(), "botler-abs")
	s.cfg.Screenshot.Dir = abs
	if got := s.ShotsRoot(); got != abs {
		t.Errorf("絶対はそのまま：%s", got)
	}
}
