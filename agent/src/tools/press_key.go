package tools

// PressKey は tool press_key。
func PressKey(in Input, args []byte) Out {
	var a struct {
		Key *string `json:"key"`
	}
	if err := DecodeArgs(args, &a); err != nil || a.Key == nil {
		return Invalid("press_key には文字列の key が要る")
	}
	k, err := parseKey(*a.Key)
	if err != nil {
		return Invalid(err.Error())
	}
	if err := in.PressKey(k); err != nil {
		return FromErr("press_key に失敗：", err)
	}
	return OK(nil)
}
