package tools

import "botler/agent/src/win"

// winAPI は Windows に触る一番小さな操作の集まり。判断（順番・待ち・やり直し・範囲の確かめ）はこの上の側に置く。
// テストでは偽物に差し替える。本物は winReal（package win の関数を呼ぶだけ）。
type winAPI interface {
	VirtualScreen() (win.Rect, error)
	OnMonitor(x, y int) bool
	SetCursorPos(x, y int) error
	MouseLeft(up bool) error
	SendKey(vk uint16, up bool) error

	ListWindows() ([]win.Window, error)
	IsIconic(h uintptr) bool
	Restore(h uintptr)
	SetForeground(h uintptr)
	BringToTop(h uintptr)
	IsForeground(h uintptr) bool
}

type winReal struct{}

func (winReal) VirtualScreen() (win.Rect, error)   { return win.VirtualScreen() }
func (winReal) OnMonitor(x, y int) bool            { return win.OnMonitor(x, y) }
func (winReal) SetCursorPos(x, y int) error        { return win.SetCursorPos(x, y) }
func (winReal) MouseLeft(up bool) error            { return win.MouseLeft(up) }
func (winReal) SendKey(vk uint16, up bool) error   { return win.SendKey(vk, up) }
func (winReal) ListWindows() ([]win.Window, error) { return win.ListWindows() }
func (winReal) IsIconic(h uintptr) bool            { return win.IsIconic(h) }
func (winReal) Restore(h uintptr)                  { win.Restore(h) }
func (winReal) SetForeground(h uintptr)            { win.SetForeground(h) }
func (winReal) BringToTop(h uintptr)               { win.BringToTop(h) }
func (winReal) IsForeground(h uintptr) bool        { return win.IsForeground(h) }
