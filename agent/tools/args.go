package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// JSONInt は引数の整数。100.0・1e2・文字列は受けない（#97 の「仕様に足すこと（仮決め）」）。
type JSONInt int64

func (n *JSONInt) UnmarshalJSON(b []byte) error {
	v, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil {
		return fmt.Errorf("整数でない：%s", b)
	}
	*n = JSONInt(v)
	return nil
}

func FitsInt32(n JSONInt) bool { return n >= -1<<31 && n < 1<<31 }

// DecodeArgs は全 tool に共通の引数の読み方。未知のキーは受けない。
func DecodeArgs(raw []byte, v interface{}) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return fmt.Errorf("引数のあとに余計な文字がある")
	}
	return nil
}
