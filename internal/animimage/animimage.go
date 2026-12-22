// Package animimage はアニメーション画像（WebP / GIF / APNG）を
// 合成済みのフレーム列へ展開する。
//
// WebView は <img> でならこれらを再生できるが、WebGL へ転送できるのは
// 先頭フレームだけで、シークも一時停止もできない。そこで Go 側で全フレームを
// キャンバスサイズの RGBA へ合成しておき、フロントエンドは1枚ずつ取り寄せて
// 動画と同じ操作系（シーク・コマ送り・ループ）で表示する。
//
// 形式ごとの差（フレームの位置・重ね方・表示後の消し方・表示時間の単位）は
// 各デコーダで frame へ揃え、合成は compose が一手に引き受ける。
//
// 展開後は圧縮時の数十倍の大きさになるので、デコードの前に枚数とキャンバスの大きさから
// 合計を見積もって MaxBytes を超えるものを断り、フレームは1枚ずつデコードして合成する。
package animimage

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"os"
)

// MaxBytes は合成済みフレームの合計サイズの上限。
// フレームは非圧縮の RGBA で保持するので、長尺・高解像度の素材は
// メモリを食い潰す（1920x1080 で 600 フレームなら約 5GB）。
const MaxBytes = 1 << 30

// minFrameMs 以下の表示時間はブラウザと同じく defaultFrameMs として扱う。
// 0ms や 10ms のフレームを持つ素材は多く（GIF では特に）、そのまま再生すると
// Chrome/Firefox で見たときより極端に速くなる。
const (
	minFrameMs     = 10
	defaultFrameMs = 100
)

// ErrTooLarge は合成後のフレームが MaxBytes を超える場合に返る。
var ErrTooLarge = errors.New("animimage: animation is too large to expand in memory")

// ErrNotAnimated は1フレームしか無い素材に返る（静止画として扱うべきもの）。
// APNG はヘッダ（acTL）があってもフレームが1枚のことがある。
var ErrNotAnimated = errors.New("animimage: not animated")

// Animation は合成済みのアニメーション。
type Animation struct {
	Width, Height int
	// Frames は各フレームのキャンバス全体の画素（非乗算 RGBA、行詰め）。
	Frames [][]byte
	// DurationsMs は各フレームの表示時間（ミリ秒、補正済み）。
	DurationsMs []int
}

// disposal はフレームを表示し終えた後にその領域をどうするか。
type disposal int

const (
	disposeNone     disposal = iota // そのまま残す
	disposeClear                    // 透明に戻す（GIF の background / APNG の background / WebP の dispose）
	disposePrevious                 // このフレームを描く前の状態に戻す（GIF / APNG のみ）
)

// frame は形式に依らない1フレームの記述。
type frame struct {
	img     image.Image
	rect    image.Rectangle // キャンバス上の描画先
	blend   bool            // true: アルファ合成 / false: 領域を置き換え
	dispose disposal
	ms      int
}

// format は形式ごとの判定とデコード。
type format struct {
	name string
	// sniff はファイル先頭 sniffLen バイトで形式を判定する
	sniff func(head []byte) bool
	// animated は r（ファイル先頭から）がアニメーションかを軽く判定する
	animated func(r *bufio.Reader) bool
	// open はファイル全体の構造だけを読む。画素のデコードは source.frame まで行わない
	open func(data []byte) (*source, error)
}

// source はデコード前のアニメーション。
type source struct {
	w, h int // キャンバスサイズ
	n    int // フレーム数
	// frame は i 枚目をデコードする。0 から順に1回ずつ呼ぶこと
	frame func(i int) (frame, error)
}

const sniffLen = 32

var formats = []format{webpFormat, gifFormat, apngFormat}

func sniff(head []byte) *format {
	for i := range formats {
		if formats[i].sniff(head) {
			return &formats[i]
		}
	}
	return nil
}

// IsAnimated は path がアニメーション画像かを、全体をデコードせずに判定する。
// 形式は拡張子ではなく中身で見る（.png の APNG や、拡張子違いの GIF があるため）。
func IsAnimated(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	br := bufio.NewReader(f)
	head, _ := br.Peek(sniffLen)
	ft := sniff(head)
	return ft != nil && ft.animated(br)
}

// Load は path のアニメーション画像をデコードし、全フレームを合成する。
func Load(path string) (*Animation, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Decode(data)
}

// Decode はファイルの中身 data のアニメーション画像をデコードし、全フレームを合成する。
// 1フレームしか無い素材はエラーにする（静止画として扱うべきもの）。
func Decode(data []byte) (*Animation, error) {
	ft := sniff(data[:min(len(data), sniffLen)])
	if ft == nil {
		return nil, errors.New("animimage: unsupported format")
	}
	src, err := ft.open(data)
	if err != nil {
		return nil, fmt.Errorf("animimage: %s: %w", ft.name, err)
	}
	if src.w <= 0 || src.h <= 0 {
		return nil, fmt.Errorf("animimage: %s: invalid canvas %dx%d", ft.name, src.w, src.h)
	}
	if src.n < 2 {
		return nil, ErrNotAnimated
	}
	// w*h*4*n > MaxBytes と同じ。壊れたヘッダの大きな値で桁あふれしないよう割り算で比べる
	if int64(src.w) > MaxBytes/4/int64(src.h)/int64(src.n) {
		return nil, ErrTooLarge
	}
	anim, err := compose(src)
	if err != nil {
		return nil, fmt.Errorf("animimage: %s: %w", ft.name, err)
	}
	return anim, nil
}

// compose はフレームを1枚ずつデコードしてキャンバスへ重ね、各時点のキャンバス全体を複製して残す。
// 初期状態と「消す」は透明。GIF の背景色・WebP の BackgroundColor は仕様上ヒントで、
// ブラウザや libwebp の anim_decode も透明で扱うのでそれに倣う。
func compose(src *source) (*Animation, error) {
	anim := &Animation{Width: src.w, Height: src.h}
	canvas := image.NewNRGBA(image.Rect(0, 0, src.w, src.h))
	var saved []byte
	for i := range src.n {
		fr, err := src.frame(i)
		if err != nil {
			return nil, fmt.Errorf("frame %d: %w", i, err)
		}
		rect := fr.rect.Intersect(canvas.Rect)
		if fr.dispose == disposePrevious {
			saved = append(saved[:0], canvas.Pix...)
		}
		op := draw.Src
		if fr.blend {
			op = draw.Over
		}
		draw.Draw(canvas, rect, fr.img, fr.img.Bounds().Min.Add(rect.Min.Sub(fr.rect.Min)), op)

		anim.Frames = append(anim.Frames, bytes.Clone(canvas.Pix))
		ms := fr.ms
		if ms <= minFrameMs {
			ms = defaultFrameMs
		}
		anim.DurationsMs = append(anim.DurationsMs, ms)

		switch fr.dispose {
		case disposeClear:
			draw.Draw(canvas, rect, image.Transparent, image.Point{}, draw.Src)
		case disposePrevious:
			copy(canvas.Pix, saved)
		}
	}
	return anim, nil
}
