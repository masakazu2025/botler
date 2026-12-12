package main

import (
	"strings"
	"testing"
)

func TestParseKeyFile(t *testing.T) {
	keys, probs := parseKeyFile("\ufeff# コメント\n\nF1 = 0x70\n f2=113 # 後ろのコメント\r\nHome = 0x24\n")
	if len(probs) != 0 {
		t.Fatalf("問題なしのはず：%v", probs)
	}
	want := map[string]uint16{"f1": 0x70, "f2": 113, "home": 0x24}
	if len(keys) != len(want) {
		t.Fatalf("件数：%v", keys)
	}
	for k, v := range want {
		if keys[k] != v {
			t.Errorf("%s = %#x、want %#x", k, keys[k], v)
		}
	}
}

func TestParseKeyFileBadLines(t *testing.T) {
	text := "ok = 0x41\nnoequal\nx = abc\ny = 0x00\nz = 0xFF\nw = 0x1FFFF\n = 5\na+b = 5\nlast = 0xFE\n"
	keys, probs := parseKeyFile(text)
	if len(keys) != 2 || keys["ok"] != 0x41 || keys["last"] != 0xFE {
		t.Fatalf("keys = %v", keys)
	}
	if len(probs) != 7 {
		t.Fatalf("probs = %v", probs)
	}
	for i, n := range []string{"2 行目", "3 行目", "4 行目", "5 行目", "6 行目", "7 行目", "8 行目"} {
		if !strings.HasPrefix(probs[i], n) {
			t.Errorf("probs[%d] = %q、want %q で始まる", i, probs[i], n)
		}
	}
}

func TestParseKeyFileEmptyAndOverride(t *testing.T) {
	keys, probs := parseKeyFile("")
	if len(keys) != 0 || len(probs) != 0 {
		t.Fatalf("空のはず：%v %v", keys, probs)
	}
	// 後の行が先の行を上書きする
	keys, _ = parseKeyFile("a = 1\nA = 2\n")
	if keys["a"] != 2 {
		t.Errorf("a = %d", keys["a"])
	}
}

func TestKeyFileOverridesNamedKeys(t *testing.T) {
	saved := map[string]uint16{}
	for k, v := range namedKeys {
		saved[k] = v
	}
	defer func() { namedKeys = saved }()

	keys, _ := parseKeyFile("F1 = 0x70\nenter = 0x0A\n")
	for k, v := range keys {
		namedKeys[k] = v
	}
	if c, err := parseKey("Ctrl+f1"); err != nil || c.Key != 0x70 {
		t.Errorf("f1：%v %v", c, err)
	}
	if c, err := parseKey("Enter"); err != nil || c.Key != 0x0A {
		t.Errorf("enter 上書き：%v %v", c, err)
	}
	if c, err := parseKey("Tab"); err != nil || c.Key != vkTab {
		t.Errorf("組み込みはそのまま：%v %v", c, err)
	}
}

func TestLoadKeyFileMissing(t *testing.T) {
	// テストの exe の隣に keys.txt はない。落ちず、表も変わらない
	n := len(namedKeys)
	loadKeyFile()
	if len(namedKeys) != n {
		t.Errorf("表が変わった")
	}
}
