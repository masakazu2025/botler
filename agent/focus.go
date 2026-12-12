package main

import (
	"fmt"
	"strings"
)

// winInfo はトップレベルのウィンドウ 1 つ。hwnd は Windows が付けた番号。
type winInfo struct {
	hwnd  uintptr
	title string
}

// matchWindows は、タイトルに query を含むもの（大文字・小文字は区別しない）を、元の順で返す。
// 呼ぶ側は、見えていてタイトルが空でないものだけを渡す。
func matchWindows(wins []winInfo, query string) []winInfo {
	q := strings.ToLower(query)
	var res []winInfo
	for _, w := range wins {
		if strings.Contains(strings.ToLower(w.title), q) {
			res = append(res, w)
		}
	}
	return res
}

// pickWindow は一致が 1 件のときだけそれを返す。0 件・2 件以上は、断る理由を err で返す。
func pickWindow(wins []winInfo, query string) (winInfo, error) {
	if strings.TrimSpace(query) == "" {
		return winInfo{}, fmt.Errorf("title が空")
	}
	m := matchWindows(wins, query)
	switch len(m) {
	case 0:
		return winInfo{}, fmt.Errorf("見つからない：タイトルに %q を含む見えているウィンドウはない", query)
	case 1:
		return m[0], nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d 件が一致したので前面に出さない。title をもっと絞る。一致したタイトル：", len(m))
	for _, w := range m {
		fmt.Fprintf(&b, "\n- %s", w.title)
	}
	return winInfo{}, fmt.Errorf("%s", b.String())
}
