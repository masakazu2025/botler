package main

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"time"

	"botler/agent/win"
)

// shooter は画面を撮る（Grab）のと、PNG にする（Encode）のを分けて持つ。テストでは差し替える。
type shooter interface {
	// Grab は画面全体を生のデータで取る。PNG 化・書き込みはしない。
	Grab() (*win.Shot, error)
	// Encode は生のデータを PNG にして w に書く（メモリで渡すときに使う）。raw は書き換えてよい。
	Encode(raw *win.Shot, w io.Writer) error
}

// encodeShot は raw を PNG にしてメモリに入れる。
func encodeShot(sh shooter, raw *win.Shot) ([]byte, error) {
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
	return resolveShotDir(s.cfg.Screenshot.Dir)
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

// realShooter は win.Shooter（GDI）で撮り、PNG にするのはここ（純粋な Go）。
type realShooter struct{ *win.Shooter }

var theShooter = &realShooter{&win.Shooter{}}

// Encode は生のデータを PNG にして w に書く。raw は書き換える。
func (*realShooter) Encode(raw *win.Shot, w io.Writer) error {
	pix := raw.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+2], pix[i+3] = pix[i+2], pix[i], 255
	}
	img := &image.RGBA{Pix: pix, Stride: raw.W * 4, Rect: image.Rect(0, 0, raw.W, raw.H)}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	return enc.Encode(w, img)
}
