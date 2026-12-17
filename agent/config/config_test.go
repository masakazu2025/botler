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
	data, err := ioutil.ReadFile("../botler.example.json")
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
		"exec_command":{"default_timeout_sec":5,"max_timeout_sec":50,"default_max_output_bytes":0,"max_max_output_bytes":1000},
		"jobs":{"max_running":1,"max_finished":2,"default_timeout_sec":7,"max_timeout_sec":70,"default_max_output_bytes":8,"max_max_output_bytes":80},
		"screenshot":{"dir":"x"}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		ExecCommand{5, 50, 0, 1000},
		Jobs{1, 2, 7, 70, 8, 80},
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

func TestRestExampleConfig(t *testing.T) {
	data, err := ioutil.ReadFile("../botler.rest.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if c, err := Parse(data); err != nil || c.Rest == nil {
		t.Errorf("REST のサンプルが読めない：%v", err)
	}
}
