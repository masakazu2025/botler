// Package config は Agent の設定（botler.json）を読み、確かめる。既定値はここ 1 か所。
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 設定ファイル botler.json。実行ファイルと同じフォルダーに置く。
// すべての項目は省略できる。省略したものは Default の値になり、ファイルがなければ全部その値になる。
// 悪い設定（壊れた JSON・知らないキー・型違い・範囲の外）のときは、起動をやめる。

const fileName = "botler.json"

const restMinTokenLen = 16

type ExecCommand struct {
	DefaultTimeoutSec     int `json:"default_timeout_sec"`
	MaxTimeoutSec         int `json:"max_timeout_sec"`
	DefaultMaxOutputBytes int `json:"default_max_output_bytes"`
	MaxMaxOutputBytes     int `json:"max_max_output_bytes"`
}

type Jobs struct {
	MaxRunning            int `json:"max_running"`
	MaxFinished           int `json:"max_finished"`
	DefaultTimeoutSec     int `json:"default_timeout_sec"`
	MaxTimeoutSec         int `json:"max_timeout_sec"`
	DefaultMaxOutputBytes int `json:"default_max_output_bytes"`
	MaxMaxOutputBytes     int `json:"max_max_output_bytes"`
}

type Screenshot struct {
	Dir string `json:"dir"` // 相対なら実行ファイルのフォルダーから
}

type Config struct {
	ExecCommand ExecCommand `json:"exec_command"`
	Jobs        Jobs        `json:"jobs"`
	Screenshot  Screenshot  `json:"screenshot"`
	Rest        *Rest       `json:"rest,omitempty"` // nil なら REST の設定がないので、起動しない
}

// Default は設定がないときの値（今までの値）。
func Default() Config {
	return Config{
		ExecCommand: ExecCommand{30, 600, 65536, 1 << 30},
		Jobs:        Jobs{3, 16, 600, 3600, 65536, 1 << 20},
		Screenshot:  Screenshot{"shots"},
	}
}

// Parse は設定の JSON を読み、省略された項目を既定値で埋めて、範囲を確かめる。
// 悪いところは、キーと理由を 1 行ずつにしたエラーで返す。
func Parse(data []byte) (Config, error) {
	c := Default()
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // メモ帳の BOM
	dec := json.NewDecoder(bytes.NewReader(data))
	var top map[string]json.RawMessage
	if err := dec.Decode(&top); err != nil {
		if err == io.EOF {
			return c, fmt.Errorf("中身が空。{} か、設定を書いた JSON にする")
		}
		if _, ok := err.(*json.UnmarshalTypeError); ok {
			return c, fmt.Errorf("最上位はオブジェクト（{ ... }）で書く")
		}
		return c, fmt.Errorf("JSON として読めない：%s", describeJSONError(err, data))
	}
	var extra interface{}
	if err := dec.Decode(&extra); err != io.EOF {
		return c, fmt.Errorf("JSON の後ろに余分なものがある（オブジェクトは 1 つだけ）")
	}
	// 話題ごとに読む（エラーに話題の名前を付けるため）
	groups := []struct {
		name string
		dst  interface{}
	}{{"exec_command", &c.ExecCommand}, {"jobs", &c.Jobs}, {"screenshot", &c.Screenshot}}
	var probs []string
	known := map[string]bool{}
	for _, g := range groups {
		known[g.name] = true
		raw, ok := top[g.name]
		if !ok {
			continue
		}
		gd := json.NewDecoder(bytes.NewReader(raw))
		gd.DisallowUnknownFields()
		if err := gd.Decode(g.dst); err != nil {
			probs = append(probs, describeGroupError(g.name, err))
		}
	}
	known["rest"] = true
	if raw, ok := top["rest"]; ok {
		rc := &Rest{}
		gd := json.NewDecoder(bytes.NewReader(raw))
		gd.DisallowUnknownFields()
		if err := gd.Decode(rc); err != nil {
			probs = append(probs, describeGroupError("rest", err))
		} else {
			c.Rest = rc
			probs = append(probs, rc.Validate()...)
		}
	}
	var unknown []string
	for k := range top {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	for _, k := range unknown {
		probs = append(probs, k+"：知らないキー（exec_command・jobs・screenshot・rest のどれか）")
	}
	if len(probs) > 0 {
		return c, fmt.Errorf("%s", strings.Join(probs, "\n"))
	}
	if probs := c.Validate(); len(probs) > 0 {
		return c, fmt.Errorf("%s", strings.Join(probs, "\n"))
	}
	return c, nil
}

func describeJSONError(err error, data []byte) string {
	if e, ok := err.(*json.SyntaxError); ok {
		line := 1 + bytes.Count(data[:minInt(int(e.Offset), len(data))], []byte("\n"))
		return fmt.Sprintf("%v（%d 行目あたり）", e, line)
	}
	return err.Error()
}

// describeGroupError は、話題 1 つを読んだときのエラーを「キー：理由」にする。
func describeGroupError(group string, err error) string {
	switch e := err.(type) {
	case *json.UnmarshalTypeError:
		if e.Field == "" {
			return group + "：型が違う（オブジェクトで書く。" + e.Value + " は書けない）"
		}
		return fmt.Sprintf("%s.%s：型が違う（%s で書く。%s は書けない）", group, e.Field, e.Type, e.Value)
	case *json.SyntaxError:
		return fmt.Sprintf("%s：JSON として読めない（%v）", group, e)
	}
	const pre = `json: unknown field "`
	if msg := err.Error(); strings.HasPrefix(msg, pre) {
		return fmt.Sprintf("%s.%s：知らないキー", group, strings.TrimSuffix(strings.TrimPrefix(msg, pre), `"`))
	}
	return group + "：" + err.Error()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// validate は意味のない値を、キーごとに 1 行にして返す。
func (c Config) Validate() []string {
	var probs []string
	bad := func(key string, format string, a ...interface{}) {
		probs = append(probs, key+"："+fmt.Sprintf(format, a...))
	}
	atLeast := func(key string, v, lo int) bool {
		if v < lo {
			bad(key, "%d は小さすぎる（%d 以上）", v, lo)
			return false
		}
		return true
	}
	// 初期値は 1〜上限（lo〜max）の中。
	within := func(key string, v, lo int, maxKey string, max int) {
		if v >= lo && v > max {
			bad(key, "%d は上限 %s（%d）より大きい", v, maxKey, max)
		}
	}

	e := c.ExecCommand
	k := "exec_command."
	okT := atLeast(k+"max_timeout_sec", e.MaxTimeoutSec, 1)
	okM := atLeast(k+"max_max_output_bytes", e.MaxMaxOutputBytes, 1)
	if atLeast(k+"default_timeout_sec", e.DefaultTimeoutSec, 1) && okT {
		within(k+"default_timeout_sec", e.DefaultTimeoutSec, 1, "max_timeout_sec", e.MaxTimeoutSec)
	}
	if atLeast(k+"default_max_output_bytes", e.DefaultMaxOutputBytes, 0) && okM {
		within(k+"default_max_output_bytes", e.DefaultMaxOutputBytes, 0, "max_max_output_bytes", e.MaxMaxOutputBytes)
	}

	j := c.Jobs
	k = "jobs."
	atLeast(k+"max_running", j.MaxRunning, 1)
	atLeast(k+"max_finished", j.MaxFinished, 1)
	okT = atLeast(k+"max_timeout_sec", j.MaxTimeoutSec, 1)
	okM = atLeast(k+"max_max_output_bytes", j.MaxMaxOutputBytes, 1)
	if atLeast(k+"default_timeout_sec", j.DefaultTimeoutSec, 1) && okT {
		within(k+"default_timeout_sec", j.DefaultTimeoutSec, 1, "max_timeout_sec", j.MaxTimeoutSec)
	}
	if atLeast(k+"default_max_output_bytes", j.DefaultMaxOutputBytes, 1) && okM {
		within(k+"default_max_output_bytes", j.DefaultMaxOutputBytes, 1, "max_max_output_bytes", j.MaxMaxOutputBytes)
	}

	s := c.Screenshot
	k = "screenshot."
	if strings.TrimSpace(s.Dir) == "" {
		bad(k+"dir", "空にはできない（保存先のフォルダー。相対なら exe のフォルダーから）")
	}

	return probs
}

// Load は path の設定を読む。ファイルがなければ既定値。
func Load(path string) (Config, error) {
	data, err := ioutil.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), nil
		}
		return Default(), fmt.Errorf("%s を読めない：%v", path, err)
	}
	c, err := Parse(data)
	if err != nil {
		return c, fmt.Errorf("%s が悪い：\n%v", path, err)
	}
	return c, nil
}

// Path は実行ファイルと同じフォルダーの botler.json。
func Path() string {
	exe, err := os.Executable()
	if err != nil {
		return fileName
	}
	return filepath.Join(filepath.Dir(exe), fileName)
}

// Rest は REST の設定。"rest" の節がなければ nil（Agent は起動しない）。
type Rest struct {
	Listen    string   `json:"listen"`
	Token     string   `json:"token"`
	Allow     []string `json:"allow"`
	ResultURL string   `json:"result_url"`
}

// Validate は欠けているものとおかしいものを、キーごとに 1 行にして返す。
func (rc Rest) Validate() []string {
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
	} else if _, err := ParseAllow(rc.Allow); err != nil {
		bad("allow", "%v", err)
	}
	if rc.ResultURL == "" {
		bad("result_url", "ない（結果の送り先。例 \"http://192.168.1.5:9000/results\"）")
	} else if u, err := url.Parse(rc.ResultURL); err != nil || u.Scheme != "http" || u.Host == "" || u.Hostname() == "" {
		bad("result_url", "%q は書けない（http:// で始まる URL。https は使えない）", rc.ResultURL)
	}
	return probs
}

// ParseAllow は IP か CIDR の一覧を、範囲の一覧にする。
func ParseAllow(list []string) ([]*net.IPNet, error) {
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
