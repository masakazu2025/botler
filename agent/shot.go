package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"time"
)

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

// encodeShot は raw を PNG にしてメモリに入れる。
func encodeShot(sh shooter, raw *rawShot) ([]byte, error) {
	var buf bytes.Buffer
	if err := sh.Encode(raw, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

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

// screenshot は tool screenshot。撮った PNG はファイルにせず結果に持たせる（送れなかったときだけ deliver が書く）。
func (s *server) screenshot() toolOut {
	at := time.Now()
	sh := s.shooterOrReal()
	raw, err := sh.Grab()
	if err != nil {
		return toolInternal("screenshot に失敗：" + err.Error())
	}
	data, err := encodeShot(sh, raw)
	if err != nil {
		return toolInternal("screenshot に失敗：" + err.Error())
	}
	out := toolOK(map[string]interface{}{"taken_at": at.Format(timeLayoutMs)})
	out.png, out.takenAt = data, at
	return out
}
