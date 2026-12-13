package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// 次の値は botler.json（config.go）で変えられる。起動のときに applyConfig が入れる（動き出したあとは変えない）。
var (
	maxSteps  = 100
	maxWaitMS = 10000
)

// step は検証を終えた手順 1 つ。kind は click・press_key・focus_window・wait_ms のどれか。
type step struct {
	kind  string
	x, y  int
	key   keyCombo
	text  string // press_key の key の書いたまま、focus_window の title
	waitM int
}

// describe は手順を失敗の知らせに載せる短い形にする。
func (st step) describe() string {
	switch st.kind {
	case "click":
		return fmt.Sprintf(`{"click": {"x": %d, "y": %d}}`, st.x, st.y)
	case "press_key":
		return fmt.Sprintf(`{"press_key": %q}`, st.text)
	case "focus_window":
		return fmt.Sprintf(`{"focus_window": %q}`, st.text)
	}
	return fmt.Sprintf(`{"wait_ms": %d}`, st.waitM)
}

// wholeNumber は JSON の数値 raw を整数として読む。
func wholeNumber(raw json.RawMessage) (int, bool) {
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, false
	}
	if f != float64(int(f)) || f > 1e9 || f < -1e9 {
		return 0, false
	}
	return int(f), true
}

// parseStep は 1 つの手順の形を確かめる。おかしければ理由を err で返す。
func parseStep(raw json.RawMessage) (step, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return step{}, fmt.Errorf("手順はオブジェクト（キーを 1 つだけ持つ）で書く")
	}
	if len(obj) != 1 {
		return step{}, fmt.Errorf("手順のキーは 1 つだけ（click・press_key・focus_window・wait_ms のどれか）。今は %d 個", len(obj))
	}
	for name, v := range obj {
		switch name {
		case "click":
			var a struct {
				X json.RawMessage `json:"x"`
				Y json.RawMessage `json:"y"`
			}
			if err := json.Unmarshal(v, &a); err != nil || a.X == nil || a.Y == nil {
				return step{}, fmt.Errorf("click には数値の x, y を持つオブジェクトが要る（例 {\"x\": 100, \"y\": 200}）")
			}
			x, okx := wholeNumber(a.X)
			y, oky := wholeNumber(a.Y)
			if !okx || !oky {
				return step{}, fmt.Errorf("click の x, y は整数で書く")
			}
			return step{kind: name, x: x, y: y}, nil
		case "press_key":
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return step{}, fmt.Errorf("press_key には文字列のキー名が要る（例 \"VK_CONTROL+VK_A\"）")
			}
			k, err := parseKey(s)
			if err != nil {
				return step{}, err
			}
			return step{kind: name, key: k, text: s}, nil
		case "focus_window":
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return step{}, fmt.Errorf("focus_window には文字列のタイトルが要る")
			}
			if strings.TrimSpace(s) == "" {
				return step{}, fmt.Errorf("focus_window のタイトルが空")
			}
			return step{kind: name, text: s}, nil
		case "wait_ms":
			n, ok := wholeNumber(v)
			if !ok {
				return step{}, fmt.Errorf("wait_ms は整数（ミリ秒）で書く")
			}
			if n < 0 || n > maxWaitMS {
				return step{}, fmt.Errorf("wait_ms は 0〜%d の範囲で書く（今は %d）", maxWaitMS, n)
			}
			return step{kind: name, waitM: n}, nil
		default:
			return step{}, fmt.Errorf("知らない手順 %q（click・press_key・focus_window・wait_ms のどれか）", name)
		}
	}
	return step{}, fmt.Errorf("手順が空")
}

// parseSteps は steps 全体の形を確かめる。1 つでもおかしければ何も実行しない。
func parseSteps(args json.RawMessage) ([]step, error) {
	var a struct {
		Steps json.RawMessage `json:"steps"`
	}
	if err := json.Unmarshal(args, &a); err != nil || a.Steps == nil {
		return nil, fmt.Errorf("run_steps には配列の steps が要る")
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(a.Steps, &raws); err != nil || bytes.Equal(bytes.TrimSpace(a.Steps), []byte("null")) {
		return nil, fmt.Errorf("steps は配列で書く")
	}
	if len(raws) == 0 {
		return nil, fmt.Errorf("steps が空。手順を 1 つ以上入れる")
	}
	if len(raws) > maxSteps {
		return nil, fmt.Errorf("steps が %d 個ある。多くても %d 個まで", len(raws), maxSteps)
	}
	steps := make([]step, 0, len(raws))
	for i, r := range raws {
		st, err := parseStep(r)
		if err != nil {
			return nil, fmt.Errorf("%d 番目の手順がおかしい：%v", i+1, err)
		}
		steps = append(steps, st)
	}
	return steps, nil
}

// runSteps は手順を前から順に実行し、失敗したらそこで止める。
func (s *server) runSteps(args json.RawMessage) map[string]interface{} {
	return s.runStepsMem(args, nil)
}

// runStepsMem は mem が nil でなければ、連射の画像をファイルにせず mem に入れる。
func (s *server) runStepsMem(args json.RawMessage, mem *memShots) map[string]interface{} {
	steps, err := parseSteps(args)
	if err != nil {
		return toolResult("実行していない。"+err.Error(), true)
	}
	interval, withShots, err := parseStepsShotInterval(args)
	if err != nil {
		return toolResult("実行していない。"+err.Error(), true)
	}
	if !withShots {
		text, isErr := s.runStepList(steps)
		return toolResult(text, isErr)
	}
	// 裏で撮り続ける。撮るほうは入力の鍵を取らない。最初の 1 枚は手順を始める前に撮る
	base := filepath.Join(s.shotsRoot(), "run-"+time.Now().Format(shotTimeLayout))
	run, serr := startShotRunTo(s.shooterOrReal(), base, interval, 0, shotMaxCount, mem)
	if serr == nil {
		<-run.first
	}
	text, isErr := s.runStepList(steps)
	if serr != nil {
		return toolResult(text+"\n画面は撮っていない："+serr.Error(), isErr)
	}
	run.kill()
	run.finish()
	return toolResult(text+"\n"+shotSummary(run), isErr)
}

// parseStepsShotInterval は省略可の screenshot_interval_ms を読む。
func parseStepsShotInterval(args json.RawMessage) (time.Duration, bool, error) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(args, &obj) != nil {
		return 0, false, nil
	}
	f, err := numArg(obj, "screenshot_interval_ms")
	if err != nil {
		return 0, false, err
	}
	if f == nil {
		return 0, false, nil
	}
	d, err := parseShotInterval(f, "screenshot_interval_ms")
	return d, err == nil, err
}

// shotSummary は run_steps の結果に足す、保存したフォルダーと枚数と各 1 枚のパス。
func shotSummary(r *shotRun) string {
	shots := r.list()
	var sb strings.Builder
	if r.mem != nil {
		fmt.Fprintf(&sb, "screenshots_prefix: %s\n", r.dir) // メモリのまま結果に添える（フォルダーは作らない）
	} else {
		fmt.Fprintf(&sb, "screenshots_dir: %s\n", r.dir)
	}
	fmt.Fprintf(&sb, "screenshots_count: %d\n%s", len(shots), r.counts())
	if err := r.failure(); err != nil {
		fmt.Fprintf(&sb, "screenshots_error: %v\n", err)
	} else if r.counts().taken >= r.max {
		fmt.Fprintf(&sb, "screenshots_note: %d 枚で撮るのを止めた（手順は続けた）\n", r.max)
	}
	sb.WriteString(shotLines(shots))
	return strings.TrimRight(sb.String(), "\n")
}

// runStepList は手順を前から順に実行し、失敗したらそこで止める。
func (s *server) runStepList(steps []step) (string, bool) {
	sleep := s.sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	var results []string
	for i, st := range steps {
		var res string
		var err error
		switch st.kind {
		case "click":
			if err = s.input.Click(st.x, st.y); err == nil {
				res = fmt.Sprintf("clicked (%d, %d)", st.x, st.y)
			}
		case "press_key":
			if err = s.input.PressKey(st.key); err == nil {
				res = "pressed " + st.text
			}
		case "focus_window":
			var t string
			if t, err = s.input.FocusWindow(st.text); err == nil {
				res = "focused " + t
			}
		case "wait_ms":
			sleep(time.Duration(st.waitM) * time.Millisecond)
			res = fmt.Sprintf("waited %d ms", st.waitM)
		}
		if err != nil {
			return fmt.Sprintf("%d 番目の手順 %s が失敗したので止めた：%v\nそれまでに済んだ手順：%d 個（全部で %d 個）",
				i+1, st.describe(), err, i, len(steps)), true
		}
		results = append(results, fmt.Sprintf("%d. %s", i+1, res))
	}
	return fmt.Sprintf("%d 個の手順をすべて実行した\n%s", len(steps), strings.Join(results, "\n")), false
}
