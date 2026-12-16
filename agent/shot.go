package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const shotMsLayout = "2006-01-02 15:04:05.000"

// 次の値は botler.json（config.go）で変えられる。起動のときに applyConfig が入れる（動き出したあとは変えない）。
var shotDirSetting = "shots"

// rawShot は撮ったままの生のビットマップ（BGRA、上の行から）。
type rawShot struct {
	w, h int
	pix  []byte
}

// shooter は画面を撮る（Grab）のと、PNG にする（Encode）のを分けて持つ。テストでは差し替える。
type shooter interface {
	// Grab は画面全体を生のデータで取る。PNG 化・書き込みはしない。
	Grab() (*rawShot, error)
	// Encode は生のデータを PNG にして w に書く（メモリで渡すときに使う）。raw は書き換えてよい。
	Encode(raw *rawShot, w io.Writer) error
}

// memShot はメモリにある 1 枚の PNG。
type memShot struct {
	name string
	data []byte
}

// memShots は、REST で受けた命令の画像をメモリに集める入れ物。送り終えたら free で手放す。
type memShots struct {
	mu    sync.Mutex
	items []memShot
}

func (m *memShots) add(name string, data []byte) {
	m.mu.Lock()
	m.items = append(m.items, memShot{name, data})
	m.mu.Unlock()
}

// list は名前の順に返す。
func (m *memShots) list() []memShot {
	m.mu.Lock()
	res := append([]memShot(nil), m.items...)
	m.mu.Unlock()
	sort.Slice(res, func(i, j int) bool { return res[i].name < res[j].name })
	return res
}

// free は持っている分を手放す。
func (m *memShots) free() {
	m.mu.Lock()
	m.items = nil
	m.mu.Unlock()
}

// encodeShot は raw を PNG にしてメモリに入れる。
func encodeShot(sh shooter, raw *rawShot) ([]byte, error) {
	var buf bytes.Buffer
	if err := sh.Encode(raw, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func msOf(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

// shotsRoot は保存先のフォルダー。Agent の実行ファイルと同じフォルダーの shots。
func (s *server) shotsRoot() string {
	if s.shotDir != "" {
		return s.shotDir
	}
	return resolveShotDir(shotDirSetting)
}

// resolveShotDir は設定の保存先を絶対のパスにする。相対なら実行ファイルのフォルダーから。
func resolveShotDir(dir string) string {
	if filepath.IsAbs(dir) {
		return dir
	}
	exe, err := os.Executable()
	if err != nil {
		return dir
	}
	return filepath.Join(filepath.Dir(exe), dir)
}

func (s *server) shooterOrReal() shooter {
	if s.shooter != nil {
		return s.shooter
	}
	return theShooter
}

// screenshotMem は tool screenshot。撮った PNG をファイルにせず mem に入れ、結果には名前を書く。
func (s *server) screenshotMem(mem *memShots) map[string]interface{} {
	at := time.Now()
	name := at.Format("20060102-150405.000") + ".png"
	sh := s.shooterOrReal()
	t0 := time.Now()
	raw, err := sh.Grab()
	grab := time.Since(t0)
	if err != nil {
		return toolResult("screenshot に失敗："+err.Error(), true)
	}
	w, h := raw.w, raw.h
	data, err := encodeShot(sh, raw)
	if err != nil {
		return toolResult("screenshot に失敗："+err.Error(), true)
	}
	mem.add(name, data)
	return toolResult(fmt.Sprintf("name: %s\nwidth: %d\nheight: %d\ntime: %s\ngrab_ms: %.1f\n", name, w, h, at.Format(shotMsLayout), msOf(grab)), false)
}
