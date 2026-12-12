package main

import (
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// parseKeyFile は keys.txt の中身を読み、名前（小文字）と仮想キーの表と、
// 飛ばした行の理由（行番号つき）を返す。書き間違いの行だけを飛ばし、ほかは読む。
// 形は 1 行に「名前 = 0x70」。値は 16 進（0x）か 10 進。# から行末はコメント、空行は無視。
func parseKeyFile(text string) (keys map[string]uint16, problems []string) {
	keys = map[string]uint16{}
	text = strings.TrimPrefix(text, "\ufeff")
	for i, line := range strings.Split(text, "\n") {
		if p := strings.Index(line, "#"); p >= 0 {
			line = line[:p]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		bad := func(why string) {
			problems = append(problems, fmt.Sprintf("%d 行目：%s", i+1, why))
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			bad("= がない")
			continue
		}
		name := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])
		if name == "" {
			bad("名前がない")
			continue
		}
		if strings.ContainsAny(name, "+ \t") {
			bad("名前に + や空白は使えない")
			continue
		}
		n, err := strconv.ParseUint(val, 0, 16)
		if err != nil {
			bad(fmt.Sprintf("値が数でない：%q", val))
			continue
		}
		if n < 0x01 || n > 0xFE {
			bad(fmt.Sprintf("値が 0x01〜0xFE の外：%q", val))
			continue
		}
		keys[name] = uint16(n)
	}
	return keys, problems
}

// loadKeyFile は exe と同じフォルダーの keys.txt を読み、namedKeys に足す・上書きする。
// ファイルがなければ何もしない。結果は stderr に出す（stdout は MCP）。
func loadKeyFile() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	path := filepath.Join(filepath.Dir(exe), "keys.txt")
	b, err := ioutil.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "botler agent: %s を読めない：%v\n", path, err)
		}
		return
	}
	keys, problems := parseKeyFile(string(b))
	for k, v := range keys {
		namedKeys[k] = v
	}
	for _, p := range problems {
		fmt.Fprintf(os.Stderr, "botler agent: keys.txt %s\n", p)
	}
	fmt.Fprintf(os.Stderr, "botler agent: keys.txt 読み込み %d 件・飛ばし %d 行\n", len(keys), len(problems))
}
