package tools

// Input は入力を送る側。テストでは差し替える。
type Input interface {
	Click(x, y int) error
	PressKey(k KeyCombo) error
	// FocusWindow は条件（AND）で 1 つに決めたウィンドウを前面に出し、そのタイトル・pid・実行ファイル名を返す。
	// 失敗は CodedError で返してよい（なければ internal）。
	FocusWindow(q FocusQuery) (FocusResult, error)
}

// NewInput は Windows に入力を送る本物の Input。
func NewInput(w InputWaits) Input { return realInput{w: winReal{}, waits: w} }
