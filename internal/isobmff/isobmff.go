// Package isobmff は ISOBMFF（MP4 / MOV / AVIF / HEIF）の box を読む最小限の処理。
//
// VR 素材の形式の推定（internal/vrformat）と、アニメーション AVIF の判定・配信
// （internal/animimage）が使う。どちらも最上位の box と、メモリに読んだ box の入れ子を
// 辿れれば足りる。サンプルテーブルまで解釈する無劣化切り出し（internal/mp4cut）は
// mp4ff を使っていて、ここは通らない。
package isobmff

import (
	"encoding/binary"
	"errors"
	"io"
)

// MaxMoovSize は読み込む moov の上限。moov はサンプルテーブルなので数時間の
// 動画でも数十MB程度に収まる。壊れたサイズ値で巨大な確保をしないための保険。
const MaxMoovSize = 512 << 20

// ErrNotFound は探した box が最上位に無かったことを表す。
var ErrNotFound = errors.New("isobmff: box not found")

// ErrInvalidSize は box のサイズがヘッダより小さい（壊れている）ことを表す。
var ErrInvalidSize = errors.New("isobmff: invalid box size")

// Header は box の頭（サイズと型）。
type Header struct {
	// Offset は box の先頭（サイズ欄）の位置。ReadHeader では 0。
	Offset int64
	Type   string
	// Size はヘッダを含む box 全体の長さ。0 は「ファイル末尾まで」。
	Size uint64
	// HeaderLen はヘッダの長さ。8、64bit の largesize を持つときは 16。
	HeaderLen int
}

// TypeOffset は型（4文字）の位置。
func (h Header) TypeOffset() int64 { return h.Offset + 4 }

// ReadHeader は r の今の位置から box の頭を読む。r の先頭に何も無ければ io.EOF を返す。
func ReadHeader(r io.Reader) (Header, error) {
	var b [16]byte
	if _, err := io.ReadFull(r, b[:8]); err != nil {
		return Header{}, err
	}
	h := Header{
		Type:      string(b[4:8]),
		Size:      uint64(binary.BigEndian.Uint32(b[:4])),
		HeaderLen: 8,
	}
	if h.Size == 1 {
		if _, err := io.ReadFull(r, b[8:16]); err != nil {
			return Header{}, err
		}
		h.Size = binary.BigEndian.Uint64(b[8:16])
		h.HeaderLen = 16
	}
	if h.Size != 0 && h.Size < uint64(h.HeaderLen) {
		return Header{}, ErrInvalidSize
	}
	return h, nil
}

// FindTopLevel はファイル先頭から最上位の box を順に辿り、typ の最初の box の頭を返す。
// 途中の box の中身（mdat など）は読み飛ばす。無いとき、または途中に「末尾まで」の
// box があってその先を辿れないときは ErrNotFound。
func FindTopLevel(r io.ReadSeeker, typ string) (Header, error) {
	var off int64
	for {
		if _, err := r.Seek(off, io.SeekStart); err != nil {
			return Header{}, err
		}
		h, err := ReadHeader(r)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return Header{}, ErrNotFound
			}
			return Header{}, err
		}
		h.Offset = off
		if h.Type == typ {
			return h, nil
		}
		if h.Size == 0 {
			return Header{}, ErrNotFound
		}
		off += int64(h.Size)
	}
}

// ReadTopLevel は最上位の typ の box の本体を読む。本体が max バイトを超えるときと、
// 大きさの分からない「末尾まで」の box のときはエラー（壊れたサイズ値で巨大な確保をしない）。
func ReadTopLevel(r io.ReadSeeker, typ string, max uint64) ([]byte, error) {
	h, err := FindTopLevel(r, typ)
	if err != nil {
		return nil, err
	}
	if h.Size == 0 {
		return nil, errors.New("isobmff: " + typ + " extends to end of file")
	}
	body := h.Size - uint64(h.HeaderLen)
	if body > max {
		return nil, errors.New("isobmff: " + typ + " too large")
	}
	buf := make([]byte, body)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// Box はメモリに読んだ box の型と本体。
type Box struct {
	Type string
	Body []byte
}

// Parse は data を box の並びとして分解する。壊れていたらそこで打ち切る。
func Parse(data []byte) []Box {
	var out []Box
	for len(data) >= 8 {
		size := uint64(binary.BigEndian.Uint32(data[:4]))
		typ := string(data[4:8])
		hlen := uint64(8)
		switch size {
		case 1:
			if len(data) < 16 {
				return out
			}
			size = binary.BigEndian.Uint64(data[8:16])
			hlen = 16
		case 0:
			size = uint64(len(data))
		}
		if size < hlen || size > uint64(len(data)) {
			return out
		}
		out = append(out, Box{typ, data[hlen:size]})
		data = data[size:]
	}
	return out
}

// Children は data 直下の typ の box の本体をすべて返す。
func Children(data []byte, typ string) [][]byte {
	var out [][]byte
	for _, b := range Parse(data) {
		if b.Type == typ {
			out = append(out, b.Body)
		}
	}
	return out
}

// Child は data 直下の最初の typ の box の本体を返す。無ければ nil。
func Child(data []byte, typ string) []byte {
	if c := Children(data, typ); len(c) > 0 {
		return c[0]
	}
	return nil
}

// Descend は入れ子の box を順に辿る。途中で無ければ nil。
func Descend(data []byte, types ...string) []byte {
	for _, t := range types {
		if data = Child(data, t); data == nil {
			return nil
		}
	}
	return data
}

// HandlerType は trak の本体から mdia/hdlr の handler_type（"vide" / "soun" / "pict" など）を返す。
// hdlr は FullBox（4バイト）＋ pre_defined（4バイト）の後に handler_type が来る。
func HandlerType(trak []byte) string {
	hdlr := Descend(trak, "mdia", "hdlr")
	if len(hdlr) < 12 {
		return ""
	}
	return string(hdlr[8:12])
}
