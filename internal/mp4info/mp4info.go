// Package mp4info は MP4 / MOV（ISOBMFF）の moov から、動画の情報を読む。
//
// video 要素からはフレームレートが読めず、フロントは再生中の表示間隔から測っている。
// 一時停止中や等速以外では測れないので、そのときはここで読んだ値を出す。
package mp4info

import (
	"encoding/binary"
	"errors"
	"os"

	"egov/internal/isobmff"
)

// ErrNoVideo は映像トラック（またはそのサンプル）が無いことを表す。
// 断片化 MP4（moof にサンプルを持つもの）も moov の stts が空なのでこれになる。
var ErrNoVideo = errors.New("mp4info: no video samples")

// FrameRate は path の最初の映像トラックの平均フレームレート（サンプル数 ÷ 長さ）を返す。
// 映像トラックは handler_type が vide のもの。アニメーション AVIF の pict も含める。
func FrameRate(path string) (float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	moov, err := isobmff.ReadTopLevel(f, "moov", isobmff.MaxMoovSize)
	if err != nil {
		return 0, err
	}
	for _, trak := range isobmff.Children(moov, "trak") {
		switch isobmff.HandlerType(trak) {
		case "vide", "pict":
			return trakFrameRate(trak)
		}
	}
	return 0, ErrNoVideo
}

func trakFrameRate(trak []byte) (float64, error) {
	timescale := mdhdTimescale(isobmff.Descend(trak, "mdia", "mdhd"))
	if timescale == 0 {
		return 0, errors.New("mp4info: no timescale")
	}
	samples, ticks := sttsTotals(isobmff.Descend(trak, "mdia", "minf", "stbl", "stts"))
	if samples == 0 || ticks == 0 {
		return 0, ErrNoVideo
	}
	return float64(samples) * float64(timescale) / float64(ticks), nil
}

// mdhdTimescale は mdhd の timescale（1秒あたりの刻み数）を返す。
// version 0 は作成・更新時刻が 32bit、version 1 は 64bit で、その後に timescale が来る。
func mdhdTimescale(mdhd []byte) uint32 {
	if len(mdhd) < 4 {
		return 0
	}
	off := 12
	if mdhd[0] == 1 {
		off = 20
	}
	if len(mdhd) < off+4 {
		return 0
	}
	return binary.BigEndian.Uint32(mdhd[off:])
}

// sttsTotals は stts（各サンプルの表示時間の連長表）からサンプル数と合計の刻み数を返す。
// stts は FullBox（4バイト）＋ entry_count（4バイト）の後に (sample_count, sample_delta) が並ぶ。
func sttsTotals(stts []byte) (samples, ticks uint64) {
	if len(stts) < 8 {
		return 0, 0
	}
	n := int(binary.BigEndian.Uint32(stts[4:8]))
	for i, p := 0, 8; i < n && p+8 <= len(stts); i, p = i+1, p+8 {
		count := uint64(binary.BigEndian.Uint32(stts[p:]))
		delta := uint64(binary.BigEndian.Uint32(stts[p+4:]))
		samples += count
		ticks += count * delta
	}
	return samples, ticks
}
