package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 設定ファイル botler.json。実行ファイルと同じフォルダーに置く。
// すべての項目は省略できる。省略したものは defaultConfig の値になり、ファイルがなければ全部その値になる。
// 悪い設定（壊れた JSON・知らないキー・型違い・範囲の外）のときは、起動をやめる。

const configFileName = "botler.json"

type execConfig struct {
	DefaultTimeoutSec     int `json:"default_timeout_sec"`
	MaxTimeoutSec         int `json:"max_timeout_sec"`
	DefaultMaxOutputBytes int `json:"default_max_output_bytes"`
	MaxMaxOutputBytes     int `json:"max_max_output_bytes"`
}

type jobsConfig struct {
	MaxRunning            int `json:"max_running"`
	MaxFinished           int `json:"max_finished"`
	DefaultTimeoutSec     int `json:"default_timeout_sec"`
	MaxTimeoutSec         int `json:"max_timeout_sec"`
	DefaultMaxOutputBytes int `json:"default_max_output_bytes"`
	MaxMaxOutputBytes     int `json:"max_max_output_bytes"`
}

type screenshotConfig struct {
	Dir           string `json:"dir"`    // 相対なら実行ファイルのフォルダーから
	Method        string `json:"method"` // "auto" か "gdi"
	MinIntervalMS int    `json:"min_interval_ms"`
	MaxIntervalMS int    `json:"max_interval_ms"`
	MaxDurationS  int    `json:"max_duration_sec"`
	MaxCount      int    `json:"max_count"`
	MemoryLimitMB int    `json:"memory_limit_mib"`
}

type stepsConfig struct {
	MaxSteps  int `json:"max_steps"`
	MaxWaitMS int `json:"max_wait_ms"`
}

type config struct {
	ExecCommand execConfig       `json:"exec_command"`
	Jobs        jobsConfig       `json:"jobs"`
	Screenshot  screenshotConfig `json:"screenshot"`
	RunSteps    stepsConfig      `json:"run_steps"`
	Rest        *restConfig      `json:"rest,omitempty"` // nil なら受け口がないので、起動しない
}

// defaultConfig は設定がないときの値（今までの値）。
func defaultConfig() config {
	return config{
		ExecCommand: execConfig{30, 600, 65536, 1 << 30},
		Jobs:        jobsConfig{3, 16, 600, 3600, 65536, 1 << 20},
		Screenshot:  screenshotConfig{"shots", "auto", 10, 60000, 3600, 600, 256},
		RunSteps:    stepsConfig{100, 10000},
	}
}

// parseConfig は設定の JSON を読み、省略された項目を既定値で埋めて、範囲を確かめる。
// 悪いところは、キーと理由を 1 行ずつにしたエラーで返す。
func parseConfig(data []byte) (config, error) {
	c := defaultConfig()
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
	}{{"exec_command", &c.ExecCommand}, {"jobs", &c.Jobs}, {"screenshot", &c.Screenshot}, {"run_steps", &c.RunSteps}}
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
		rc := &restConfig{}
		gd := json.NewDecoder(bytes.NewReader(raw))
		gd.DisallowUnknownFields()
		if err := gd.Decode(rc); err != nil {
			probs = append(probs, describeGroupError("rest", err))
		} else {
			c.Rest = rc
			probs = append(probs, rc.validate()...)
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
		probs = append(probs, k+"：知らないキー（exec_command・jobs・screenshot・run_steps・rest のどれか）")
	}
	if len(probs) > 0 {
		return c, fmt.Errorf("%s", strings.Join(probs, "\n"))
	}
	if probs := c.validate(); len(probs) > 0 {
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
func (c config) validate() []string {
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
	if s.Method != "auto" && s.Method != "gdi" {
		bad(k+"method", "%q は書けない（\"auto\" か \"gdi\"）", s.Method)
	}
	okMin := atLeast(k+"min_interval_ms", s.MinIntervalMS, 1)
	if atLeast(k+"max_interval_ms", s.MaxIntervalMS, 1) && okMin && s.MaxIntervalMS < s.MinIntervalMS {
		bad(k+"max_interval_ms", "%d は min_interval_ms（%d）より小さい", s.MaxIntervalMS, s.MinIntervalMS)
	}
	atLeast(k+"max_duration_sec", s.MaxDurationS, shotMinDurationS)
	atLeast(k+"max_count", s.MaxCount, 1)
	if atLeast(k+"memory_limit_mib", s.MemoryLimitMB, 1) && s.MemoryLimitMB > 1<<20 {
		bad(k+"memory_limit_mib", "%d は大きすぎる（%d 以下）", s.MemoryLimitMB, 1<<20)
	}

	st := c.RunSteps
	k = "run_steps."
	atLeast(k+"max_steps", st.MaxSteps, 1)
	atLeast(k+"max_wait_ms", st.MaxWaitMS, 0)
	return probs
}

// applyConfig は設定を、コードの中の上限・既定値に入れる。起動のときに 1 回だけ呼ぶ（動き出したあとは変えない）。
func applyConfig(c config) {
	defaultTimeoutSec = c.ExecCommand.DefaultTimeoutSec
	maxTimeoutSec = c.ExecCommand.MaxTimeoutSec
	defaultMaxOutput = c.ExecCommand.DefaultMaxOutputBytes
	maxMaxOutput = c.ExecCommand.MaxMaxOutputBytes
	execCommandLimits = makeExecCommandLimits()

	maxRunningJobs = c.Jobs.MaxRunning
	maxFinishedJobs = c.Jobs.MaxFinished
	jobDefaultTimeout = c.Jobs.DefaultTimeoutSec
	jobMaxTimeout = c.Jobs.MaxTimeoutSec
	jobDefaultMaxOut = c.Jobs.DefaultMaxOutputBytes
	jobMaxMaxOut = c.Jobs.MaxMaxOutputBytes
	jobLimits = makeJobLimits()

	shotDirSetting = c.Screenshot.Dir
	shotMethod = c.Screenshot.Method
	shotMinIntervalMS = c.Screenshot.MinIntervalMS
	shotMaxIntervalMS = c.Screenshot.MaxIntervalMS
	shotMaxDurationS = c.Screenshot.MaxDurationS
	shotMaxCount = c.Screenshot.MaxCount
	shotMemLimit = int64(c.Screenshot.MemoryLimitMB) << 20

	maxSteps = c.RunSteps.MaxSteps
	maxWaitMS = c.RunSteps.MaxWaitMS
}

// loadConfig は path の設定を読む。ファイルがなければ既定値。
func loadConfig(path string) (config, error) {
	data, err := ioutil.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultConfig(), nil
		}
		return defaultConfig(), fmt.Errorf("%s を読めない：%v", path, err)
	}
	c, err := parseConfig(data)
	if err != nil {
		return c, fmt.Errorf("%s が悪い：\n%v", path, err)
	}
	return c, nil
}

// configPath は実行ファイルと同じフォルダーの botler.json。
func configPath() string {
	exe, err := os.Executable()
	if err != nil {
		return configFileName
	}
	return filepath.Join(filepath.Dir(exe), configFileName)
}
