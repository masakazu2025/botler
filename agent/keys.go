package main

import (
	"fmt"
	"strings"
)

// keyCombo は修飾キー（押す順）と、押して離す本体のキー。値は仮想キーコード。
type keyCombo struct {
	Mods []uint16
	Key  uint16
}

const (
	vkBack   = 0x08
	vkTab    = 0x09
	vkReturn = 0x0D
	vkShift  = 0x10
	vkCtrl   = 0x11
	vkAlt    = 0x12 // VK_MENU
	vkLWin   = 0x5B // VK_LWIN
	vkEscape = 0x1B
	vkSpace  = 0x20
	vkLeft   = 0x25
	vkUp     = 0x26
	vkRight  = 0x27
	vkDown   = 0x28
	vkDelete = 0x2E
)

var modNames = map[string]uint16{
	"ctrl": vkCtrl, "control": vkCtrl,
	"shift": vkShift,
	"alt":   vkAlt,
	"win":   vkLWin,
}

var namedKeys = map[string]uint16{
	"tab": vkTab, "enter": vkReturn, "return": vkReturn,
	"escape": vkEscape, "esc": vkEscape,
	"backspace": vkBack, "delete": vkDelete, "del": vkDelete,
	"space": vkSpace,
	"left":  vkLeft, "up": vkUp, "right": vkRight, "down": vkDown,
}

// parseKey は "Ctrl+A" のような名前を仮想キーに直す。大文字・小文字は区別しない。
func parseKey(s string) (keyCombo, error) {
	var c keyCombo
	parts := strings.Split(s, "+")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		low := strings.ToLower(p)
		if i < len(parts)-1 {
			m, ok := modNames[low]
			if !ok {
				return c, fmt.Errorf("知らない修飾キー：%q", p)
			}
			c.Mods = append(c.Mods, m)
			continue
		}
		vk, ok := namedKeys[low]
		if !ok && len(low) == 1 {
			ch := low[0]
			switch {
			case ch >= 'a' && ch <= 'z':
				vk, ok = uint16(ch-'a'+'A'), true // VK は大文字の文字コード
			case ch >= '0' && ch <= '9':
				vk, ok = uint16(ch), true
			case ch == ' ':
				vk, ok = vkSpace, true
			}
		}
		if !ok {
			return c, fmt.Errorf("知らないキー：%q", p)
		}
		c.Key = vk
	}
	return c, nil
}
