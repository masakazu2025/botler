package main

import (
	"fmt"
	"strings"
)

// winInfo はトップレベルのウィンドウ 1 つ。hwnd は Windows が付けた番号。
type winInfo struct {
	hwnd    uintptr
	title   string
	pid     int
	process string // 実行ファイル名。分からなければ空
}

// focusQuery は focus_window の条件。指定したものはすべて満たす（AND）。nil は指定なし。
type focusQuery struct {
	Title   *string
	PID     *int
	Process *string
}

// focusResult は前面に出したウィンドウ。
type focusResult struct {
	Title   string
	PID     int
	Process string
}

// validate は条件が 1 つ以上あり、title・process が空（空白だけを含む）でないことを確かめる。
func (q focusQuery) validate() error {
	if q.Title == nil && q.PID == nil && q.Process == nil {
		return newCodedError(codeInvalidArgument, "focus_window には title・pid・process のどれか 1 つ以上が要る")
	}
	if q.Title != nil && strings.TrimSpace(*q.Title) == "" {
		return newCodedError(codeInvalidArgument, "title が空")
	}
	if q.Process != nil && strings.TrimSpace(*q.Process) == "" {
		return newCodedError(codeInvalidArgument, "process が空")
	}
	return nil
}

func (q focusQuery) matches(w winInfo) bool {
	if q.Title != nil && !strings.Contains(strings.ToLower(w.title), strings.ToLower(*q.Title)) {
		return false
	}
	if q.PID != nil && w.pid != *q.PID {
		return false
	}
	if q.Process != nil && !strings.EqualFold(w.process, *q.Process) {
		return false
	}
	return true
}

// matchWindows は、条件をすべて満たすものを、元の順で返す。
// 呼ぶ側は、見えていてタイトルが空でないものだけを渡す。
func matchWindows(wins []winInfo, q focusQuery) []winInfo {
	var res []winInfo
	for _, w := range wins {
		if q.matches(w) {
			res = append(res, w)
		}
	}
	return res
}

// pickWindow は一致が 1 件のときだけそれを返す。0 件は not_found、2 件以上は failed_precondition。
func pickWindow(wins []winInfo, q focusQuery) (winInfo, error) {
	if err := q.validate(); err != nil {
		return winInfo{}, err
	}
	m := matchWindows(wins, q)
	switch len(m) {
	case 0:
		return winInfo{}, newCodedError(codeNotFound, "見つからない：条件に合う見えているウィンドウはない")
	case 1:
		return m[0], nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d 件が一致したので前面に出さない。条件をもっと絞る（pid・process でも絞れる）。一致したタイトル：", len(m))
	for _, w := range m {
		fmt.Fprintf(&b, "\n- %s（pid %d・%s）", w.title, w.pid, w.process)
	}
	return winInfo{}, &codedError{code: codeFailedPrecond, msg: b.String()}
}
