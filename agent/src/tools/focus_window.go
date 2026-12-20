package tools

import (
	"fmt"
	"strings"

	"botler/agent/src/win"
)

// FocusQuery は focus_window の条件。指定したものはすべて満たす（AND）。nil は指定なし。
type FocusQuery struct {
	Title   *string
	PID     *int
	Process *string
}

// FocusResult は前面に出したウィンドウ。
type FocusResult struct {
	Title   string
	PID     int
	Process string
}

// validate は条件が 1 つ以上あり、title・process が空（空白だけを含む）でないことを確かめる。
func (q FocusQuery) validate() error {
	if q.Title == nil && q.PID == nil && q.Process == nil {
		return NewCodedError(CodeInvalidArgument, "focus_window には title・pid・process のどれか 1 つ以上が要る")
	}
	if q.Title != nil && strings.TrimSpace(*q.Title) == "" {
		return NewCodedError(CodeInvalidArgument, "title が空")
	}
	if q.Process != nil && strings.TrimSpace(*q.Process) == "" {
		return NewCodedError(CodeInvalidArgument, "process が空")
	}
	return nil
}

func (q FocusQuery) matches(w win.Window) bool {
	if q.Title != nil && !strings.Contains(strings.ToLower(w.Title), strings.ToLower(*q.Title)) {
		return false
	}
	if q.PID != nil && w.PID != *q.PID {
		return false
	}
	if q.Process != nil && !strings.EqualFold(w.Process, *q.Process) {
		return false
	}
	return true
}

// matchWindows は、条件をすべて満たすものを、元の順で返す。
// 呼ぶ側は、見えていてタイトルが空でないものだけを渡す。
func matchWindows(wins []win.Window, q FocusQuery) []win.Window {
	var res []win.Window
	for _, w := range wins {
		if q.matches(w) {
			res = append(res, w)
		}
	}
	return res
}

// pickWindow は一致が 1 件のときだけそれを返す。0 件は not_found、2 件以上は failed_precondition。
func pickWindow(wins []win.Window, q FocusQuery) (win.Window, error) {
	if err := q.validate(); err != nil {
		return win.Window{}, err
	}
	m := matchWindows(wins, q)
	switch len(m) {
	case 0:
		return win.Window{}, NewCodedError(CodeNotFound, "見つからない：条件に合う見えているウィンドウはない")
	case 1:
		return m[0], nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d 件が一致したので前面に出さない。条件をもっと絞る（pid・process でも絞れる）。一致したタイトル：", len(m))
	for _, w := range m {
		fmt.Fprintf(&b, "\n- %s（pid %d・%s）", w.Title, w.PID, w.Process)
	}
	return win.Window{}, &CodedError{Code: CodeFailedPrecond, Msg: b.String()}
}

// FocusWindow は tool focus_window。
func FocusWindow(in Input, args []byte) Out {
	var a struct {
		Title   *string  `json:"title"`
		PID     *JSONInt `json:"pid"`
		Process *string  `json:"process"`
	}
	if err := DecodeArgs(args, &a); err != nil {
		return Invalid("focus_window の引数がおかしい（title・process は文字列、pid は整数、未知のキーは不可）")
	}
	q := FocusQuery{Title: a.Title, Process: a.Process}
	if a.PID != nil {
		if !FitsInt32(*a.PID) || *a.PID < 0 {
			return Invalid("focus_window の pid が範囲外")
		}
		p := int(*a.PID)
		q.PID = &p
	}
	if err := q.validate(); err != nil {
		return FromErr("", err)
	}
	r, err := in.FocusWindow(q)
	if err != nil {
		return FromErr("focus_window に失敗：", err)
	}
	return OK(map[string]interface{}{"title": r.Title, "pid": r.PID, "process": r.Process})
}
