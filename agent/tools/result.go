package tools

import (
	"fmt"
	"time"
)

// エラーの code（docs/agent/rest/README.md の表）。
const (
	CodeInvalidArgument  = "invalid_argument"
	CodeInternal         = "internal"
	CodeNotFound         = "not_found"
	CodeFailedPrecond    = "failed_precondition"
	CodeDeadlineExceeded = "deadline_exceeded"
	TimeLayoutMs         = "2006-01-02T15:04:05.000-07:00" // RFC 3339・ローカル時刻・ミリ秒まで
	ShotFileNameLayout   = "20060102-150405.000"
)

// Out は tool 1 回の結果。OK なら Data、そうでなければ Code・Message（と ErrData）を持つ。
type Out struct {
	OK      bool
	Data    map[string]interface{}
	Code    string
	Message string
	ErrData map[string]interface{} // 失敗でも返す部分的な結果（exec_command のタイムアウト）

	// screenshot のときだけ。送れなかったときにファイルへ書くために持つ（Data["png"] は送る直前に入れる）
	PNG     []byte
	TakenAt time.Time
}

// OK は成功の結果を作る。data が nil なら {} にする。
func OK(data map[string]interface{}) Out {
	if data == nil {
		data = map[string]interface{}{}
	}
	return Out{OK: true, Data: data}
}

func Fail(code, msg string) Out { return Out{Code: code, Message: msg} }

func Invalid(msg string) Out { return Fail(CodeInvalidArgument, msg) }

func Internal(msg string) Out { return Fail(CodeInternal, msg) }

// CodedError は、REST のエラーコードを持つエラー。持たないエラーは internal として扱う。
type CodedError struct {
	Code string
	Msg  string
}

func (e *CodedError) Error() string { return e.Msg }

func NewCodedError(code, format string, a ...interface{}) error {
	return &CodedError{Code: code, Msg: fmt.Sprintf(format, a...)}
}

// FromErr は err を tool の失敗にする。CodedError ならそのコード、そうでなければ internal。
func FromErr(prefix string, err error) Out {
	if ce, ok := err.(*CodedError); ok {
		return Fail(ce.Code, prefix+ce.Msg)
	}
	return Internal(prefix + err.Error())
}
