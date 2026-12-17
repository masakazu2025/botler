package main

import (
	"fmt"
	"strconv"
	"strings"
)

// keyCombo は押しっぱなしにするキー（押す順）と、押して離す本体のキー。値は仮想キーコード。
type keyCombo struct {
	Mods []uint16
	Key  uint16
}

// keyHelp はエラーに添える、受ける書き方。
const keyHelp = "key は VK_XX（例 VK_F11）か 16 進（例 0x7A）で書く。組み合わせは + でつなぎ、最後が押して離すキー（例 VK_CONTROL+VK_A、0x11+0x41）"

// vkNames は Windows の仮想キー名（winuser.h の VK_ 定数のうちキーボードのもの）。
// 名前は大文字で持ち、引くときに大文字にそろえる。
var vkNames = map[string]uint16{
	"VK_ACCEPT":              0x1E,
	"VK_ADD":                 0x6B,
	"VK_APPS":                0x5D,
	"VK_ATTN":                0xF6,
	"VK_BACK":                0x08,
	"VK_BROWSER_BACK":        0xA6,
	"VK_BROWSER_FAVORITES":   0xAB,
	"VK_BROWSER_FORWARD":     0xA7,
	"VK_BROWSER_HOME":        0xAC,
	"VK_BROWSER_REFRESH":     0xA8,
	"VK_BROWSER_SEARCH":      0xAA,
	"VK_BROWSER_STOP":        0xA9,
	"VK_CAPITAL":             0x14,
	"VK_CLEAR":               0x0C,
	"VK_CONTROL":             0x11,
	"VK_CONVERT":             0x1C,
	"VK_CRSEL":               0xF7,
	"VK_DECIMAL":             0x6E,
	"VK_DELETE":              0x2E,
	"VK_DIVIDE":              0x6F,
	"VK_DOWN":                0x28,
	"VK_END":                 0x23,
	"VK_EREOF":               0xF9,
	"VK_ESCAPE":              0x1B,
	"VK_EXECUTE":             0x2B,
	"VK_EXSEL":               0xF8,
	"VK_F1":                  0x70,
	"VK_F10":                 0x79,
	"VK_F11":                 0x7A,
	"VK_F12":                 0x7B,
	"VK_F13":                 0x7C,
	"VK_F14":                 0x7D,
	"VK_F15":                 0x7E,
	"VK_F16":                 0x7F,
	"VK_F17":                 0x80,
	"VK_F18":                 0x81,
	"VK_F19":                 0x82,
	"VK_F2":                  0x71,
	"VK_F20":                 0x83,
	"VK_F21":                 0x84,
	"VK_F22":                 0x85,
	"VK_F23":                 0x86,
	"VK_F24":                 0x87,
	"VK_F3":                  0x72,
	"VK_F4":                  0x73,
	"VK_F5":                  0x74,
	"VK_F6":                  0x75,
	"VK_F7":                  0x76,
	"VK_F8":                  0x77,
	"VK_F9":                  0x78,
	"VK_FINAL":               0x18,
	"VK_HANGUL":              0x15,
	"VK_HANJA":               0x19,
	"VK_HELP":                0x2F,
	"VK_HOME":                0x24,
	"VK_ICO_00":              0xE4,
	"VK_ICO_CLEAR":           0xE6,
	"VK_ICO_HELP":            0xE3,
	"VK_IME_OFF":             0x1A,
	"VK_IME_ON":              0x16,
	"VK_INSERT":              0x2D,
	"VK_JUNJA":               0x17,
	"VK_KANA":                0x15,
	"VK_KANJI":               0x19,
	"VK_LAUNCH_APP1":         0xB6,
	"VK_LAUNCH_APP2":         0xB7,
	"VK_LAUNCH_MAIL":         0xB4,
	"VK_LAUNCH_MEDIA_SELECT": 0xB5,
	"VK_LCONTROL":            0xA2,
	"VK_LEFT":                0x25,
	"VK_LMENU":               0xA4,
	"VK_LSHIFT":              0xA0,
	"VK_LWIN":                0x5B,
	"VK_MEDIA_NEXT_TRACK":    0xB0,
	"VK_MEDIA_PLAY_PAUSE":    0xB3,
	"VK_MEDIA_PREV_TRACK":    0xB1,
	"VK_MEDIA_STOP":          0xB2,
	"VK_MENU":                0x12,
	"VK_MODECHANGE":          0x1F,
	"VK_MULTIPLY":            0x6A,
	"VK_NEXT":                0x22,
	"VK_NONAME":              0xFC,
	"VK_NONCONVERT":          0x1D,
	"VK_NUMLOCK":             0x90,
	"VK_NUMPAD0":             0x60,
	"VK_NUMPAD1":             0x61,
	"VK_NUMPAD2":             0x62,
	"VK_NUMPAD3":             0x63,
	"VK_NUMPAD4":             0x64,
	"VK_NUMPAD5":             0x65,
	"VK_NUMPAD6":             0x66,
	"VK_NUMPAD7":             0x67,
	"VK_NUMPAD8":             0x68,
	"VK_NUMPAD9":             0x69,
	"VK_OEM_1":               0xBA,
	"VK_OEM_102":             0xE2,
	"VK_OEM_2":               0xBF,
	"VK_OEM_3":               0xC0,
	"VK_OEM_4":               0xDB,
	"VK_OEM_5":               0xDC,
	"VK_OEM_6":               0xDD,
	"VK_OEM_7":               0xDE,
	"VK_OEM_8":               0xDF,
	"VK_OEM_ATTN":            0xF0,
	"VK_OEM_AUTO":            0xF3,
	"VK_OEM_AX":              0xE1,
	"VK_OEM_BACKTAB":         0xF5,
	"VK_OEM_CLEAR":           0xFE,
	"VK_OEM_COMMA":           0xBC,
	"VK_OEM_COPY":            0xF2,
	"VK_OEM_CUSEL":           0xEF,
	"VK_OEM_ENLW":            0xF4,
	"VK_OEM_FINISH":          0xF1,
	"VK_OEM_FJ_JISHO":        0x92,
	"VK_OEM_FJ_LOYA":         0x95,
	"VK_OEM_FJ_MASSHOU":      0x93,
	"VK_OEM_FJ_ROYA":         0x96,
	"VK_OEM_FJ_TOUROKU":      0x94,
	"VK_OEM_JUMP":            0xEA,
	"VK_OEM_MINUS":           0xBD,
	"VK_OEM_NEC_EQUAL":       0x92,
	"VK_OEM_PA1":             0xEB,
	"VK_OEM_PA2":             0xEC,
	"VK_OEM_PA3":             0xED,
	"VK_OEM_PERIOD":          0xBE,
	"VK_OEM_PLUS":            0xBB,
	"VK_OEM_RESET":           0xE9,
	"VK_OEM_WSCTRL":          0xEE,
	"VK_PA1":                 0xFD,
	"VK_PACKET":              0xE7,
	"VK_PAUSE":               0x13,
	"VK_PLAY":                0xFA,
	"VK_PRINT":               0x2A,
	"VK_PRIOR":               0x21,
	"VK_PROCESSKEY":          0xE5,
	"VK_RCONTROL":            0xA3,
	"VK_RETURN":              0x0D,
	"VK_RIGHT":               0x27,
	"VK_RMENU":               0xA5,
	"VK_RSHIFT":              0xA1,
	"VK_RWIN":                0x5C,
	"VK_SCROLL":              0x91,
	"VK_SELECT":              0x29,
	"VK_SEPARATOR":           0x6C,
	"VK_SHIFT":               0x10,
	"VK_SLEEP":               0x5F,
	"VK_SNAPSHOT":            0x2C,
	"VK_SPACE":               0x20,
	"VK_SUBTRACT":            0x6D,
	"VK_TAB":                 0x09,
	"VK_UP":                  0x26,
	"VK_VOLUME_DOWN":         0xAE,
	"VK_VOLUME_MUTE":         0xAD,
	"VK_VOLUME_UP":           0xAF,
	"VK_ZOOM":                0xFB,
}

func init() {
	for c := 'A'; c <= 'Z'; c++ { // 公式にはない VK_A〜VK_Z
		vkNames["VK_"+string(c)] = uint16(c)
	}
	for c := '0'; c <= '9'; c++ { // 公式にはない VK_0〜VK_9
		vkNames["VK_"+string(c)] = uint16(c)
	}
}

// parseVK は 1 つの部分（VK_XX か 0xNN）を仮想キーコードに直す。
func parseVK(p string) (uint16, error) {
	up := strings.ToUpper(p)
	switch {
	case strings.HasPrefix(up, "VK_"):
		vk, ok := vkNames[up]
		if !ok {
			return 0, fmt.Errorf("知らない VK 名：%q。%s", p, keyHelp)
		}
		return vk, nil
	case strings.HasPrefix(up, "0X"):
		n, err := strconv.ParseUint(up[2:], 16, 16)
		if err != nil || n < 0x01 || n > 0xFE {
			return 0, fmt.Errorf("16 進は 0x01〜0xFE：%q。%s", p, keyHelp)
		}
		return uint16(n), nil
	}
	return 0, fmt.Errorf("書き方が違う：%q。%s", p, keyHelp)
}

// parseKey は "VK_CONTROL+VK_A" や "0x11+0x41" を仮想キーに直す。大文字・小文字は区別しない。
// 最後の部分が押して離すキーで、それより前は押しっぱなしにするキー。
func parseKey(s string) (keyCombo, error) {
	var c keyCombo
	parts := strings.Split(s, "+")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return keyCombo{}, fmt.Errorf("空の部分がある：%q。%s", s, keyHelp)
		}
		vk, err := parseVK(p)
		if err != nil {
			return keyCombo{}, err
		}
		if i < len(parts)-1 {
			c.Mods = append(c.Mods, vk)
		} else {
			c.Key = vk
		}
	}
	return c, nil
}

// sendCombo はキーの組み合わせを送る。修飾キーを順に押し、本体を押して離し、修飾キーを逆順に離す。
// どこで失敗しても、押したキーのキーアップを逆順で必ず送る。返すのは最初のエラー。
func sendCombo(k keyCombo, send func(vk uint16, up bool) error) error {
	var pressed []uint16
	var first error
	for _, vk := range append(append([]uint16{}, k.Mods...), k.Key) {
		pressed = append(pressed, vk) // 失敗しても押された可能性があるので、離すほうに入れる
		if first = send(vk, false); first != nil {
			break
		}
	}
	for i := len(pressed) - 1; i >= 0; i-- {
		if e := send(pressed[i], true); first == nil {
			first = e
		}
	}
	return first
}

// rect は座標の範囲（左上と大きさ）。
type rect struct{ left, top, width, height int }

// contains は (x, y) が範囲の中か。負の座標も、範囲に入っていれば true。
func (r rect) contains(x, y int) bool {
	return x >= r.left && x < r.left+r.width && y >= r.top && y < r.top+r.height
}
