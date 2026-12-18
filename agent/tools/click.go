package tools

// Click は tool click。座標の範囲の判定は入力側（Input）。
func Click(in Input, args []byte) Out {
	var a struct {
		X *JSONInt `json:"x"`
		Y *JSONInt `json:"y"`
	}
	if err := DecodeArgs(args, &a); err != nil || a.X == nil || a.Y == nil {
		return Invalid("click には整数の x, y が要る（未知のキー・小数・文字列は不可）")
	}
	if !FitsInt32(*a.X) || !FitsInt32(*a.Y) {
		return Invalid("click の x, y が大きすぎる")
	}
	x, y := int(*a.X), int(*a.Y)
	if err := in.Click(x, y); err != nil {
		return FromErr("click に失敗：", err)
	}
	return OK(nil)
}
