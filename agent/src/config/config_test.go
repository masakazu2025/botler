package config

import (
	"encoding/json"
	"io/ioutil"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testToken = "0123456789abcdefXYZ"

func TestConfigMissingFileIsDefault(t *testing.T) {
	c, err := Load(filepath.Join(os.TempDir(), "botler-no-such-dir", "botler.json"))
	if err != nil || !reflect.DeepEqual(c, Default()) {
		t.Fatalf("ファイルがなければ既定値：%v %+v", err, c)
	}
}

func TestConfigEmptyObjectIsDefault(t *testing.T) {
	for _, in := range []string{`{}`, " \n{ }\n", "\xef\xbb\xbf{}", `{"exec_command":{}}`} {
		c, err := Parse([]byte(in))
		if err != nil || !reflect.DeepEqual(c, Default()) {
			t.Errorf("%q：%v %+v", in, err, c)
		}
	}
}

func TestConfigExampleIsDefault(t *testing.T) {
	data, err := ioutil.ReadFile("../../examples/botler.example.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(data)
	if err != nil || !reflect.DeepEqual(c, Default()) {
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
	v := reflect.ValueOf(Default())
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
	c, err := Parse([]byte(`{"jobs":{"max_running":5},"screenshot":{"dir":"D:\\pics"}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.Jobs.MaxRunning = 5
	want.Screenshot.Dir = `D:\pics`
	if !reflect.DeepEqual(c, want) {
		t.Errorf("一部だけ変える：%+v", c)
	}
}

func TestConfigFull(t *testing.T) {
	c, err := Parse([]byte(`{
		"exec_command":{"default_timeout_sec":5,"max_timeout_sec":50,"default_max_output_bytes":0,"max_max_output_bytes":1000,"after_kill_wait_sec":4},
		"jobs":{"max_running":1,"max_finished":2,"default_timeout_sec":7,"max_timeout_sec":70,"default_max_output_bytes":8,"max_max_output_bytes":80,"after_kill_wait_sec":6,"stop_wait_sec":9},
		"input":{"click_wait_ms":60,"key_wait_ms":0,"foreground_tries":20,"foreground_try_wait_ms":100},
		"screenshot":{"dir":"x"}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		ExecCommand{5, 50, 0, 1000, 4},
		Jobs{1, 2, 7, 70, 8, 80, 6, 9},
		Input{60, 0, 20, 100},
		Screenshot{"x"},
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
		{`{"exec_command":{"after_kill_wait_sec":0}}`, "exec_command.after_kill_wait_sec：0"},
		{`{"jobs":{"after_kill_wait_sec":0}}`, "jobs.after_kill_wait_sec：0"},
		{`{"jobs":{"stop_wait_sec":0}}`, "jobs.stop_wait_sec：0"},
		{`{"input":{"click_wait_ms":-1}}`, "input.click_wait_ms：-1"},
		{`{"input":{"key_wait_ms":-1}}`, "input.key_wait_ms：-1"},
		{`{"input":{"foreground_tries":0}}`, "input.foreground_tries：0"},
		{`{"input":{"foreground_try_wait_ms":-1}}`, "input.foreground_try_wait_ms：-1"},
		{`{"input":{"foreground_tries":"10"}}`, "input.foreground_tries：型が違う"},
	}
	for _, c := range cases {
		_, err := Parse([]byte(c.in))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q：%q を含むエラーのはず：%v", c.in, c.want, err)
		}
	}
	// 悪いキーが複数あれば全部出す
	_, err := Parse([]byte(`{"jobs":{"max_running":0,"max_finished":0}}`))
	if err == nil || !strings.Contains(err.Error(), "jobs.max_running") || !strings.Contains(err.Error(), "jobs.max_finished") {
		t.Errorf("悪いキーは全部出す：%v", err)
	}
}

func TestConfigLoadBadFileNamesPath(t *testing.T) {
	dir, _ := ioutil.TempDir("", "cfg")
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "botler.json")
	ioutil.WriteFile(p, []byte(`{"jobs":{"max_running":0}}`), 0666)
	_, err := Load(p)
	if err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "jobs.max_running") {
		t.Errorf("ファイルの名前とキーが出る：%v", err)
	}
}

// 消した設定（連射と撮り方の設定）が書かれていたら、知らないキーとして起動をやめる。
func TestConfigRemovedKeysRejected(t *testing.T) {
	for _, k := range []string{"method", "min_interval_ms", "max_interval_ms", "max_duration_sec", "max_count"} {
		_, err := Parse([]byte(`{"screenshot":{"` + k + `":1}}`))
		if err == nil || !strings.Contains(err.Error(), "screenshot."+k+"：知らないキー") {
			t.Errorf("%s：%v", k, err)
		}
	}
}

func TestRestConfig(t *testing.T) {
	good := `{"listen":"192.168.1.10:8750","token":"` + testToken + `","allow":["192.168.1.5","192.168.1.0/24"],"result_url":"http://192.168.1.5:9000/results"}`
	c, err := Parse([]byte(`{"rest":` + good + `}`))
	if err != nil || c.Rest == nil || c.Rest.Listen != "192.168.1.10:8750" {
		t.Fatalf("%v %+v", err, c.Rest)
	}
	if c, err := Parse([]byte(`{}`)); err != nil || c.Rest != nil {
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
		_, err := Parse([]byte(`{"rest":` + tc.body + `}`))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s：%v", tc.body, err)
		}
	}
}

func TestRestOptionalKeys(t *testing.T) {
	req := `"listen":"192.168.1.10:8750","token":"` + testToken + `","allow":["1.2.3.4"],"result_url":"http://a:1/"`
	c, err := Parse([]byte(`{"rest":{` + req + `}}`))
	want := DefaultRest()
	want.Listen, want.Token, want.Allow, want.ResultURL = "192.168.1.10:8750", testToken, []string{"1.2.3.4"}, "http://a:1/"
	if err != nil || !reflect.DeepEqual(c.Rest, want) {
		t.Errorf("省略したら既定値：%v %+v", err, c.Rest)
	}
	c, err = Parse([]byte(`{"rest":{` + req + `,"send_attempts":5,"send_retry_wait_sec":[1],"send_timeout_sec":60,"max_body_bytes":2048,"max_id_len":32,` +
		`"read_header_timeout_sec":1,"read_timeout_sec":2,"write_timeout_sec":3,"idle_timeout_sec":4}}`))
	if err != nil || c.Rest.SendAttempts != 5 || !reflect.DeepEqual(c.Rest.SendRetryWaitSec, []int{1}) || c.Rest.SendTimeoutSec != 60 ||
		c.Rest.MaxBodyBytes != 2048 || c.Rest.MaxIDLen != 32 || c.Rest.ReadHeaderTimeoutSec != 1 || c.Rest.ReadTimeoutSec != 2 ||
		c.Rest.WriteTimeoutSec != 3 || c.Rest.IdleTimeoutSec != 4 {
		t.Errorf("変えられる：%v %+v", err, c.Rest)
	}
	for _, k := range []string{"send_attempts", "send_timeout_sec", "max_body_bytes", "max_id_len", "read_header_timeout_sec", "read_timeout_sec", "write_timeout_sec", "idle_timeout_sec"} {
		_, err := Parse([]byte(`{"rest":{` + req + `,"` + k + `":0}}`))
		if err == nil || !strings.Contains(err.Error(), "rest."+k+"：0 は小さすぎる") {
			t.Errorf("%s：%v", k, err)
		}
	}
	for _, in := range []string{`[]`, `[0]`, `[2,-1]`} {
		_, err := Parse([]byte(`{"rest":{` + req + `,"send_retry_wait_sec":` + in + `}}`))
		if err == nil || !strings.Contains(err.Error(), "rest.send_retry_wait_sec") {
			t.Errorf("%s：%v", in, err)
		}
	}
}

func TestRestExampleConfig(t *testing.T) {
	data, err := ioutil.ReadFile("../../examples/botler.rest.example.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(data)
	if err != nil || c.Rest == nil {
		t.Fatalf("REST のサンプルが読めない：%v", err)
	}
	// 省略できる項目は、既定値をすべて書いてある
	want := DefaultRest()
	want.Listen, want.Token, want.Allow, want.ResultURL = c.Rest.Listen, c.Rest.Token, c.Rest.Allow, c.Rest.ResultURL
	if !reflect.DeepEqual(c.Rest, want) {
		t.Errorf("省略できる項目は既定値のはず：%+v", c.Rest)
	}
	var m map[string]map[string]interface{}
	json.Unmarshal(data, &m)
	if got, all := len(m["rest"]), reflect.TypeOf(Rest{}).NumField(); got != all {
		t.Errorf("サンプルの rest のキーは %d 個、項目は %d 個", got, all)
	}
}
