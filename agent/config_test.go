package main

import (
	"encoding/json"
	"io/ioutil"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// withConfig は設定を入れて、終わったら既定値に戻す。
func withConfig(t *testing.T, json string) func() {
	t.Helper()
	c, err := parseConfig([]byte(json))
	if err != nil {
		t.Fatalf("設定が読めない：%v", err)
	}
	applyConfig(c)
	return func() { applyConfig(defaultConfig()) }
}

func TestConfigMissingFileIsDefault(t *testing.T) {
	c, err := loadConfig(filepath.Join(os.TempDir(), "botler-no-such-dir", "botler.json"))
	if err != nil || !reflect.DeepEqual(c, defaultConfig()) {
		t.Fatalf("ファイルがなければ既定値：%v %+v", err, c)
	}
}

func TestConfigEmptyObjectIsDefault(t *testing.T) {
	for _, in := range []string{`{}`, " \n{ }\n", "\xef\xbb\xbf{}", `{"exec_command":{}}`} {
		c, err := parseConfig([]byte(in))
		if err != nil || !reflect.DeepEqual(c, defaultConfig()) {
			t.Errorf("%q：%v %+v", in, err, c)
		}
	}
}

func TestConfigExampleIsDefault(t *testing.T) {
	data, err := ioutil.ReadFile("botler.example.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := parseConfig(data)
	if err != nil || !reflect.DeepEqual(c, defaultConfig()) {
		t.Fatalf("サンプルは今の既定値をすべて書いたもの：%v", err)
	}
	// 全部のキーを書いてある（足し忘れを防ぐ）
	var m map[string]map[string]interface{}
	json.Unmarshal(data, &m)
	n := 0
	for _, g := range m {
		n += len(g)
	}
	want := 0
	v := reflect.ValueOf(defaultConfig())
	for i := 0; i < v.NumField(); i++ {
		if v.Field(i).Kind() == reflect.Ptr {
			continue // rest は既定値がなく、別のサンプル（botler.rest.example.json）に書く
		}
		want += v.Field(i).NumField()
	}
	if n != want {
		t.Errorf("サンプルのキーは %d 個、設定の項目は %d 個", n, want)
	}
}

func TestConfigPartial(t *testing.T) {
	c, err := parseConfig([]byte(`{"jobs":{"max_running":5},"screenshot":{"method":"gdi","dir":"D:\\pics","memory_limit_mib":64}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := defaultConfig()
	want.Jobs.MaxRunning = 5
	want.Screenshot.Method = "gdi"
	want.Screenshot.Dir = `D:\pics`
	want.Screenshot.MemoryLimitMB = 64
	if !reflect.DeepEqual(c, want) {
		t.Errorf("一部だけ変える：%+v", c)
	}
}

func TestConfigFull(t *testing.T) {
	c, err := parseConfig([]byte(`{
		"exec_command":{"default_timeout_sec":5,"max_timeout_sec":50,"default_max_output_bytes":0,"max_max_output_bytes":1000},
		"jobs":{"max_running":1,"max_finished":2,"default_timeout_sec":7,"max_timeout_sec":70,"default_max_output_bytes":8,"max_max_output_bytes":80},
		"screenshot":{"dir":"x","method":"gdi","min_interval_ms":20,"max_interval_ms":2000,"max_duration_sec":30,"max_count":50,"memory_limit_mib":16},
		"run_steps":{"max_steps":7,"max_wait_ms":0}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := config{
		execConfig{5, 50, 0, 1000},
		jobsConfig{1, 2, 7, 70, 8, 80},
		screenshotConfig{"x", "gdi", 20, 2000, 30, 50, 16},
		stepsConfig{7, 0},
		nil,
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("全部：%+v", c)
	}
}

func TestConfigBad(t *testing.T) {
	cases := []struct{ in, want string }{
		{``, "空"},
		{`{`, "JSON として読めない"},
		{`{"jobs":`, "JSON として読めない"},
		{`[]`, "最上位はオブジェクト"},
		{`{} {}`, "余分なもの"},
		{`{"nothing":1}`, "nothing：知らないキー"},
		{`{"jobs":{"max_runing":1}}`, "jobs.max_runing：知らないキー"},
		{`{"jobs":{"max_running":"3"}}`, "jobs.max_running：型が違う"},
		{`{"jobs":{"max_running":1.5}}`, "jobs.max_running：型が違う"},
		{`{"jobs":3}`, "jobs：型が違う"},
		{`{"screenshot":{"dir":5}}`, "screenshot.dir：型が違う"},
		{`{"exec_command":{"default_timeout_sec":0}}`, "exec_command.default_timeout_sec：0 は小さすぎる"},
		{`{"exec_command":{"default_timeout_sec":601}}`, "exec_command.default_timeout_sec：601 は上限 max_timeout_sec（600）"},
		{`{"exec_command":{"max_timeout_sec":0}}`, "exec_command.max_timeout_sec：0"},
		{`{"exec_command":{"default_max_output_bytes":-1}}`, "exec_command.default_max_output_bytes：-1"},
		{`{"exec_command":{"max_max_output_bytes":100}}`, "exec_command.default_max_output_bytes：65536 は上限 max_max_output_bytes（100）"},
		{`{"jobs":{"max_running":0}}`, "jobs.max_running：0"},
		{`{"jobs":{"max_finished":0}}`, "jobs.max_finished：0"},
		{`{"jobs":{"default_timeout_sec":3601}}`, "jobs.default_timeout_sec：3601 は上限"},
		{`{"jobs":{"default_max_output_bytes":0}}`, "jobs.default_max_output_bytes：0"},
		{`{"jobs":{"default_max_output_bytes":1048577}}`, "jobs.default_max_output_bytes：1048577 は上限"},
		{`{"screenshot":{"dir":"  "}}`, "screenshot.dir：空"},
		{`{"screenshot":{"method":"dxgi"}}`, `screenshot.method："dxgi"`},
		{`{"screenshot":{"method":""}}`, "screenshot.method"},
		{`{"screenshot":{"min_interval_ms":0}}`, "screenshot.min_interval_ms：0"},
		{`{"screenshot":{"min_interval_ms":70000}}`, "screenshot.max_interval_ms：60000 は min_interval_ms（70000）より小さい"},
		{`{"screenshot":{"max_duration_sec":0}}`, "screenshot.max_duration_sec：0"},
		{`{"screenshot":{"max_count":0}}`, "screenshot.max_count：0"},
		{`{"screenshot":{"memory_limit_mib":0}}`, "screenshot.memory_limit_mib：0"},
		{`{"run_steps":{"max_steps":0}}`, "run_steps.max_steps：0"},
		{`{"run_steps":{"max_wait_ms":-1}}`, "run_steps.max_wait_ms：-1"},
	}
	for _, c := range cases {
		_, err := parseConfig([]byte(c.in))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q：%q を含むエラーのはず：%v", c.in, c.want, err)
		}
	}
	// 悪いキーが複数あれば全部出す
	_, err := parseConfig([]byte(`{"jobs":{"max_running":0,"max_finished":0}}`))
	if err == nil || !strings.Contains(err.Error(), "jobs.max_running") || !strings.Contains(err.Error(), "jobs.max_finished") {
		t.Errorf("悪いキーは全部出す：%v", err)
	}
}

func TestConfigLoadBadFileNamesPath(t *testing.T) {
	dir, _ := ioutil.TempDir("", "cfg")
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "botler.json")
	ioutil.WriteFile(p, []byte(`{"jobs":{"max_running":0}}`), 0666)
	_, err := loadConfig(p)
	if err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "jobs.max_running") {
		t.Errorf("ファイルの名前とキーが出る：%v", err)
	}
}

func TestConfigExecLimitsTakeEffect(t *testing.T) {
	defer withConfig(t, `{"exec_command":{"default_timeout_sec":5,"max_timeout_sec":50,"default_max_output_bytes":1000,"max_max_output_bytes":2000}}`)()
	a, err := parseExecArgs(json.RawMessage(`{"command":"x"}`))
	if err != nil || a.timeoutSec != 5 || a.maxOutput != 1000 {
		t.Errorf("既定値が変わる：%+v %v", a, err)
	}
	for in, ok := range map[string]bool{
		`{"command":"x","timeout_sec":50}`: true, `{"command":"x","timeout_sec":51}`: false,
		`{"command":"x","max_output_bytes":2000}`: true, `{"command":"x","max_output_bytes":2001}`: false,
	} {
		if _, err := parseExecArgs(json.RawMessage(in)); (err == nil) != ok {
			t.Errorf("%s：%v", in, err)
		}
	}
}

func TestConfigJobLimitsTakeEffect(t *testing.T) {
	defer withConfig(t, `{"jobs":{"default_timeout_sec":7,"max_timeout_sec":70,"default_max_output_bytes":8,"max_max_output_bytes":80}}`)()
	a, err := parseExecArgsWith(json.RawMessage(`{"command":"x"}`), jobLimits)
	if err != nil || a.timeoutSec != 7 || a.maxOutput != 8 {
		t.Errorf("job の既定値：%+v %v", a, err)
	}
	for in, ok := range map[string]bool{
		`{"command":"x","timeout_sec":70}`: true, `{"command":"x","timeout_sec":71}`: false,
		`{"command":"x","max_output_bytes":80}`: true, `{"command":"x","max_output_bytes":81}`: false,
	} {
		if _, err := parseExecArgsWith(json.RawMessage(in), jobLimits); (err == nil) != ok {
			t.Errorf("%s：%v", in, err)
		}
	}
	// 連射の job の timeout の既定値と上限も job と同じ
	s, err := parseShotArgs(json.RawMessage(`{"interval_ms":100}`))
	if err != nil || s.timeoutSec != 7 {
		t.Errorf("連射の timeout の既定値：%+v %v", s, err)
	}
	if _, err := parseShotArgs(json.RawMessage(`{"interval_ms":100,"timeout_sec":71}`)); err == nil {
		t.Error("連射の timeout_sec の上限")
	}
}

func TestConfigShotLimitsTakeEffect(t *testing.T) {
	defer withConfig(t, `{"screenshot":{"min_interval_ms":20,"max_interval_ms":500,"max_duration_sec":5,"max_count":11}}`)()
	for in, ok := range map[string]bool{
		`{"interval_ms":20}`: true, `{"interval_ms":19}`: false, `{"interval_ms":500}`: true, `{"interval_ms":501}`: false,
		`{"interval_ms":500,"duration_sec":5}`: true, `{"interval_ms":500,"duration_sec":6}`: false,
		`{"interval_ms":500,"duration_sec":5,"timeout_sec":3600}`: true,
		// 枚数：100ms で 1 秒 = 11 枚はよい、1.1 秒相当の 12 枚は断る
		`{"interval_ms":100,"duration_sec":1}`: true, `{"interval_ms":50,"duration_sec":1}`: false,
	} {
		if _, err := parseShotArgs(json.RawMessage(in)); (err == nil) != ok {
			t.Errorf("%s：%v", in, err)
		}
	}
	if d, hasInt, err := parseStepsShotInterval(json.RawMessage(`{"screenshot_interval_ms":19}`)); err == nil {
		t.Errorf("run_steps の間隔も設定に従う：%v %v", d, hasInt)
	}
	if _, _, err := parseStepsShotInterval(json.RawMessage(`{"screenshot_interval_ms":500}`)); err != nil {
		t.Error(err)
	}
	if shotMemLimit != 256<<20 {
		// 設定に書いていないので既定値
		t.Errorf("memory_limit_mib の既定値：%d", shotMemLimit)
	}
	applyConfig(func() config { c := defaultConfig(); c.Screenshot.MemoryLimitMB = 3; return c }())
	if shotMemLimit != 3<<20 {
		t.Errorf("memory_limit_mib：%d", shotMemLimit)
	}
}

func TestConfigStepsLimitsTakeEffect(t *testing.T) {
	defer withConfig(t, `{"run_steps":{"max_steps":2,"max_wait_ms":50}}`)()
	if _, err := parseSteps(json.RawMessage(`{"steps":[{"wait_ms":50},{"wait_ms":0}]}`)); err != nil {
		t.Error(err)
	}
	if _, err := parseSteps(json.RawMessage(`{"steps":[{"wait_ms":0},{"wait_ms":0},{"wait_ms":0}]}`)); err == nil || !strings.Contains(err.Error(), "2 個まで") {
		t.Errorf("max_steps：%v", err)
	}
	if _, err := parseSteps(json.RawMessage(`{"steps":[{"wait_ms":51}]}`)); err == nil || !strings.Contains(err.Error(), "0〜50") {
		t.Errorf("max_wait_ms：%v", err)
	}
}

func TestConfigShotDir(t *testing.T) {
	defer withConfig(t, `{"screenshot":{"dir":"pics"}}`)()
	s := &server{}
	exe, _ := os.Executable()
	if got, want := s.shotsRoot(), filepath.Join(filepath.Dir(exe), "pics"); got != want {
		t.Errorf("相対は exe のフォルダーから：%s", got)
	}
	abs := filepath.Join(os.TempDir(), "botler-abs")
	applyConfig(func() config { c := defaultConfig(); c.Screenshot.Dir = abs; return c }())
	if got := s.shotsRoot(); got != abs {
		t.Errorf("絶対はそのまま：%s", got)
	}
}
