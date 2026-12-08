package mp4info

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestFrameRateTestdata(t *testing.T) {
	tests := []struct {
		path string
		want float64
	}{
		// ffmpeg で生成した 30fps の合成クリップ（_docs/range-extract.md）
		{filepath.Join("..", "mp4cut", "testdata", "sample.mp4"), 30},
		// アニメーション AVIF（ハンドラ pict、10fps × 6 フレーム）
		{filepath.Join("..", "animimage", "testdata", "anim.avif"), 10},
	}
	for _, tt := range tests {
		got, err := FrameRate(tt.path)
		if err != nil || math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("FrameRate(%s) = %v, %v; want %v", tt.path, got, err, tt.want)
		}
	}
	// 静止画の AVIF は moov を持たない
	if _, err := FrameRate(filepath.Join("..", "animimage", "testdata", "still.avif")); err == nil {
		t.Error("still.avif: expected error")
	}
}

func mk(typ string, body ...[]byte) []byte {
	b := bytes.Join(body, nil)
	out := make([]byte, 8, 8+len(b))
	binary.BigEndian.PutUint32(out, uint32(8+len(b)))
	copy(out[4:], typ)
	return append(out, b...)
}

func u32(v uint32) []byte { b := make([]byte, 4); binary.BigEndian.PutUint32(b, v); return b }

func hdlr(typ string) []byte {
	return mk("hdlr", u32(0), u32(0), []byte(typ), make([]byte, 12), []byte{0})
}

// stts は (sample_count, sample_delta) の組を並べる。
func stts(pairs ...uint32) []byte {
	parts := [][]byte{u32(0), u32(uint32(len(pairs) / 2))}
	for _, p := range pairs {
		parts = append(parts, u32(p))
	}
	return mk("stts", parts...)
}

func trak(handler string, mdhd, stts []byte) []byte {
	return mk("trak", mk("mdia", mdhd, hdlr(handler), mk("minf", mk("stbl", stts))))
}

func mdhdV0(timescale uint32) []byte {
	return mk("mdhd", u32(0), u32(0), u32(0), u32(timescale), u32(0), make([]byte, 4))
}

func mdhdV1(timescale uint32) []byte {
	return mk("mdhd", []byte{1, 0, 0, 0}, make([]byte, 16), u32(timescale), make([]byte, 8), make([]byte, 4))
}

func writeMP4(t *testing.T, traks ...[]byte) string {
	t.Helper()
	data := append(mk("ftyp", []byte("isom"), u32(0)), mk("mdat", make([]byte, 64))...)
	data = append(data, mk("moov", traks...)...)
	p := filepath.Join(t.TempDir(), "x.mp4")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFrameRate(t *testing.T) {
	tests := []struct {
		name  string
		traks [][]byte
		want  float64
		err   bool
	}{
		// 29.97fps: timescale 30000、1コマ 1001 刻み
		{"NTSC", [][]byte{trak("vide", mdhdV0(30000), stts(300, 1001))}, 30000.0 / 1001, false},
		{"mdhd version 1", [][]byte{trak("vide", mdhdV1(90000), stts(120, 1500))}, 60, false},
		// 可変フレームレートは平均を返す: 10コマ×100 + 10コマ×300 刻み（timescale 1000）→ 20 / 4秒
		{"VFR は平均", [][]byte{trak("vide", mdhdV0(1000), stts(10, 100, 10, 300))}, 5, false},
		{"音声トラックは飛ばす", [][]byte{
			trak("soun", mdhdV0(48000), stts(100, 1024)),
			trak("vide", mdhdV0(25), stts(50, 1)),
		}, 25, false},
		{"映像トラックが無い", [][]byte{trak("soun", mdhdV0(48000), stts(100, 1024))}, 0, true},
		// 断片化 MP4 は moov の stts が空
		{"サンプルが無い", [][]byte{trak("vide", mdhdV0(30000), stts())}, 0, true},
		{"timescale が 0", [][]byte{trak("vide", mdhdV0(0), stts(300, 1001))}, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FrameRate(writeMP4(t, tt.traks...))
			if tt.err {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil || math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("= %v, %v; want %v", got, err, tt.want)
			}
		})
	}

	if _, err := FrameRate(writeMP4(t, trak("soun", mdhdV0(1), stts(1, 1)))); !errors.Is(err, ErrNoVideo) {
		t.Errorf("audio only: err = %v, want ErrNoVideo", err)
	}
}
