package animimage

import (
	"bytes"
	"errors"
	"io"
	"os"

	"egov/internal/isobmff"
)

// IsAVIFSequence は path がアニメーション AVIF（AVIF 画像シーケンス）かを判定する。
//
// AVIF シーケンスの中身は ISOBMFF の moov/trak（ハンドラ 'pict'）＋ AV1 サンプルで、
// MP4 と同じ構造をしている。Chromium（WebView2）の <video> はこれを動画として
// 再生できるので、フレームを Go で展開する WebP / GIF / APNG と違い、動画と同じ経路へ流す。
// ただしそのままでは再生できない。配信時の加工は OpenAVIFForVideo を参照。
//
// 判定は ftyp のブランドだけで行う。'avis' はシーケンスを含むことを示すブランドで、
// 静止画だけの AVIF は 'avif' しか持たない。
func IsAVIFSequence(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return isAVIFSequence(f)
}

func isAVIFSequence(r io.Reader) bool {
	h, err := isobmff.ReadHeader(r)
	// ftyp は major(4) + minor(4) + compatible(4*n)。巨大な値は壊れたファイルとみなす
	if err != nil || h.Type != "ftyp" || h.HeaderLen != 8 || h.Size < 16 || h.Size > 1024 {
		return false
	}
	body := make([]byte, h.Size-8)
	if _, err := io.ReadFull(r, body); err != nil {
		return false
	}
	avis := []byte("avis")
	if bytes.Equal(body[0:4], avis) {
		return true
	}
	for i := 8; i+4 <= len(body); i += 4 {
		if bytes.Equal(body[i:i+4], avis) {
			return true
		}
	}
	return false
}

// AVIFVideo は AVIF シーケンスを video 要素向けに読ませる io.ReadSeeker。
//
// AVIF シーケンスはトップレベルの meta に「静止画としての代表画像」（1フレーム）を
// 持っている。Chromium のデマクサ（FFmpeg）はこれを moov のトラックより前の
// 映像ストリームとして見せ、video 要素はその1フレームしかない方を選ぶため、
// 読み込み直後に末尾まで飛んで ended になる（WebView2 153 で確認）。
//
// meta の box type を同じ長さの 'free' に読み替えて見せれば代表画像のストリームが消え、
// moov のトラックが選ばれる。サイズが変わらないので stco のオフセットは直さなくてよい。
// ファイル自体は書き換えず、読み出し時に4バイトだけ差し替える。
type AVIFVideo struct {
	f        *os.File
	pos      int64
	patchOff int64 // 'meta' の4文字の位置（-1 なら差し替えなし）
}

// OpenAVIFForVideo は path を開き、トップレベルの meta を無効化して読ませる。
func OpenAVIFForVideo(path string) (*AVIFVideo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	off := int64(-1)
	switch h, err := isobmff.FindTopLevel(f, "meta"); {
	case err == nil:
		off = h.TypeOffset()
	case !errors.Is(err, isobmff.ErrNotFound):
		f.Close()
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		return nil, err
	}
	return &AVIFVideo{f: f, patchOff: off}, nil
}

var freeType = []byte("free")

func (a *AVIFVideo) Read(p []byte) (int, error) {
	n, err := a.f.Read(p)
	if a.patchOff >= 0 && n > 0 {
		// 読んだ範囲 [pos, pos+n) と差し替え範囲 [patchOff, patchOff+4) の重なりを上書き
		for i := int64(0); i < 4; i++ {
			if at := a.patchOff + i - a.pos; at >= 0 && at < int64(n) {
				p[at] = freeType[i]
			}
		}
	}
	a.pos += int64(n)
	return n, err
}

func (a *AVIFVideo) Seek(offset int64, whence int) (int64, error) {
	pos, err := a.f.Seek(offset, whence)
	if err == nil {
		a.pos = pos
	}
	return pos, err
}

func (a *AVIFVideo) Close() error { return a.f.Close() }

// Stat は http.ServeContent に渡す更新時刻を取るために使う。
func (a *AVIFVideo) Stat() (os.FileInfo, error) { return a.f.Stat() }
