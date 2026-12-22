package animimage

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/gif"
	"image/png"
	"io"
	"math"

	"golang.org/x/image/riff"
	"golang.org/x/image/webp"
)

// --- WebP ---------------------------------------------------------------
// デコードは golang.org/x/image の fork（webp.DecodeAnimated）。全フレームをまとめて
// 返す関数なので、1フレームだけの WebP に組み直して1枚ずつ渡す。

var webpFormat = format{
	name: "webp",
	sniff: func(h []byte) bool {
		return len(h) >= 12 && bytes.Equal(h[0:4], []byte("RIFF")) && bytes.Equal(h[8:12], []byte("WEBP"))
	},
	// 拡張 WebP（VP8X）の flags のビット1（0x02）がアニメーション
	animated: func(r *bufio.Reader) bool {
		h, err := r.Peek(21)
		return err == nil && bytes.Equal(h[12:16], []byte("VP8X")) && h[20]&0x02 != 0
	},
	open: openWebP,
}

func openWebP(data []byte) (*source, error) {
	_, chunks, err := riff.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var vp8x []byte
	var anmf [][]byte // 各フレーム（ANMF チャンクの中身、圧縮されたまま）
	for {
		id, _, r, err := chunks.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch string(id[:]) {
		case "VP8X":
			if vp8x, err = io.ReadAll(r); err != nil {
				return nil, err
			}
		case "ANMF":
			body, err := io.ReadAll(r)
			if err != nil {
				return nil, err
			}
			anmf = append(anmf, body)
		}
	}
	if len(vp8x) != 10 {
		return nil, errors.New("missing VP8X")
	}
	vp8x[0] &^= 0x20 // ICC プロファイルは組み直した WebP に入れない
	u24 := func(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }
	return &source{
		w: u24(vp8x[4:]) + 1,
		h: u24(vp8x[7:]) + 1,
		n: len(anmf),
		frame: func(i int) (frame, error) {
			awp, err := webp.DecodeAnimated(singleFrameWebP(vp8x, anmf[i]))
			if err != nil {
				return frame{}, err
			}
			if len(awp.Frames) != 1 {
				return frame{}, errors.New("no image in ANMF")
			}
			f := awp.Frames[0]
			d := disposeNone
			if f.Dispose {
				d = disposeClear
			}
			return frame{
				img:     f.Image,
				rect:    image.Rect(f.OffsetX, f.OffsetY, f.OffsetX+f.Width, f.OffsetY+f.Height),
				blend:   f.Blend,
				dispose: d,
				ms:      f.Duration,
			}, nil
		},
	}, nil
}

// singleFrameWebP は VP8X と1つの ANMF から、1フレームだけのアニメーション WebP を作る。
func singleFrameWebP(vp8x, anmf []byte) io.Reader {
	chunk := func(b []byte, id string, size int) []byte {
		return binary.LittleEndian.AppendUint32(append(b, id...), uint32(size))
	}
	body := append(chunk([]byte("WEBP"), "VP8X", len(vp8x)), vp8x...)
	body = append(chunk(body, "ANIM", 6), make([]byte, 6)...) // 背景色とループ回数。使わない
	body = chunk(body, "ANMF", len(anmf))
	pad := make([]byte, len(anmf)&1) // チャンクは偶数バイトに揃える
	head := append(chunk(nil, "RIFF", len(body)+len(anmf)+len(pad)), body...)
	return io.MultiReader(bytes.NewReader(head), bytes.NewReader(anmf), bytes.NewReader(pad))
}

// --- GIF ----------------------------------------------------------------
// 標準ライブラリの image/gif。透過色はパレット上でアルファ0なので常にアルファ合成でよい。
// 画素は1バイト（合成後の 1/4）なので、GIF だけは全フレームをまとめてデコードする。

var gifFormat = format{
	name: "gif",
	sniff: func(h []byte) bool {
		return bytes.HasPrefix(h, []byte("GIF87a")) || bytes.HasPrefix(h, []byte("GIF89a"))
	},
	animated: func(r *bufio.Reader) bool { return countGIFImages(r, 2) >= 2 },
	open:     openGIF,
}

func openGIF(data []byte) (*source, error) {
	if len(data) < 13 {
		return nil, io.ErrUnexpectedEOF
	}
	var g *gif.GIF
	return &source{
		w: int(binary.LittleEndian.Uint16(data[6:])),
		h: int(binary.LittleEndian.Uint16(data[8:])),
		n: countGIFImages(bufio.NewReader(bytes.NewReader(data)), math.MaxInt),
		frame: func(i int) (frame, error) {
			if g == nil {
				var err error
				if g, err = gif.DecodeAll(bytes.NewReader(data)); err != nil {
					return frame{}, err
				}
			}
			if i >= len(g.Image) {
				return frame{}, io.ErrUnexpectedEOF
			}
			d := disposeNone
			if i < len(g.Disposal) {
				switch g.Disposal[i] {
				case gif.DisposalBackground:
					d = disposeClear
				case gif.DisposalPrevious:
					d = disposePrevious
				}
			}
			img := g.Image[i]
			g.Image[i] = nil // 合成し終えたものから解放する
			return frame{
				img:     img,
				rect:    img.Bounds(),
				blend:   true,
				dispose: d,
				ms:      g.Delay[i] * 10, // 1/100 秒単位
			}, nil
		},
	}, nil
}

// countGIFImages はブロックを読み飛ばしながら画像記述子（0x2C）を数える。
// limit 個見つかった時点で打ち切る。画素（LZW）は展開しない。
func countGIFImages(r *bufio.Reader, limit int) int {
	var hdr [13]byte // シグネチャ(6) + 論理画面記述子(7)
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0
	}
	if !skipColorTable(r, hdr[10]) {
		return 0
	}
	images := 0
	for {
		b, err := r.ReadByte()
		if err != nil {
			return images
		}
		switch b {
		case 0x21: // 拡張ブロック: ラベル + サブブロック列
			if _, err := r.ReadByte(); err != nil || !skipSubBlocks(r) {
				return images
			}
		case 0x2C: // 画像記述子
			images++
			if images >= limit {
				return images
			}
			var desc [9]byte
			if _, err := io.ReadFull(r, desc[:]); err != nil || !skipColorTable(r, desc[8]) {
				return images
			}
			if _, err := r.ReadByte(); err != nil || !skipSubBlocks(r) { // LZW 最小符号長 + データ
				return images
			}
		default: // 0x3B（終端）や壊れたデータ
			return images
		}
	}
}

// skipColorTable は flags の最上位ビットが立っていれば色テーブルを読み飛ばす。
func skipColorTable(r *bufio.Reader, flags byte) bool {
	if flags&0x80 == 0 {
		return true
	}
	_, err := r.Discard(3 * (1 << (int(flags&0x07) + 1)))
	return err == nil
}

func skipSubBlocks(r *bufio.Reader) bool {
	for {
		n, err := r.ReadByte()
		if err != nil {
			return false
		}
		if n == 0 {
			return true
		}
		if _, err := r.Discard(int(n)); err != nil {
			return false
		}
	}
}

// --- APNG ---------------------------------------------------------------
// フレームごとに1枚の PNG へ組み直し、標準の image/png でデコードする。

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

var apngFormat = format{
	name:  "apng",
	sniff: func(h []byte) bool { return bytes.HasPrefix(h, pngSignature) },
	// acTL チャンクが IDAT より前にあれば APNG（仕様上 acTL は IDAT の前に置く）
	animated: func(r *bufio.Reader) bool {
		if _, err := r.Discard(len(pngSignature)); err != nil {
			return false
		}
		var ch [8]byte // 長さ(4) + 種類(4)
		for {
			if _, err := io.ReadFull(r, ch[:]); err != nil {
				return false
			}
			switch string(ch[4:8]) {
			case "acTL":
				return true
			case "IDAT", "IEND":
				return false
			}
			if _, err := r.Discard(int(binary.BigEndian.Uint32(ch[0:4])) + 4); err != nil { // データ + CRC
				return false
			}
		}
	},
	open: openAPNG,
}

// apngFrame は fcTL の中身と、そのフレームの圧縮データ（IDAT、または連番を除いた fdAT）。
type apngFrame struct {
	fcTL []byte
	data [][]byte
}

func openAPNG(data []byte) (*source, error) {
	var ihdr []byte
	var shared []byte // 全フレームに要るチャンク（パレットと透過色）。そのまま写す
	var frames []apngFrame
	for rest := data[len(pngSignature):]; ; {
		if len(rest) < 12 { // 長さ(4) + 種類(4) + CRC(4)
			return nil, io.ErrUnexpectedEOF
		}
		size := uint64(binary.BigEndian.Uint32(rest))
		if size > uint64(len(rest)-12) {
			return nil, io.ErrUnexpectedEOF
		}
		typ, body, raw := string(rest[4:8]), rest[8:8+size], rest[:12+size]
		rest = rest[12+size:]

		if typ == "IEND" {
			break
		}
		switch typ {
		case "IHDR":
			if len(body) != 13 {
				return nil, errors.New("bad IHDR length")
			}
			ihdr = body
		case "PLTE", "tRNS":
			shared = append(shared, raw...)
		case "fcTL":
			if len(body) != 26 {
				return nil, errors.New("bad fcTL length")
			}
			frames = append(frames, apngFrame{fcTL: body})
		case "IDAT":
			// fcTL より前の IDAT は既定画像で、アニメーションに含めない
			if n := len(frames); n > 0 {
				frames[n-1].data = append(frames[n-1].data, body)
			}
		case "fdAT":
			if len(body) < 4 || len(frames) == 0 {
				return nil, errors.New("bad fdAT")
			}
			f := &frames[len(frames)-1]
			f.data = append(f.data, body[4:])
		}
	}
	if ihdr == nil {
		return nil, errors.New("missing IHDR")
	}
	return &source{
		w: int(binary.BigEndian.Uint32(ihdr)),
		h: int(binary.BigEndian.Uint32(ihdr[4:])),
		n: len(frames),
		frame: func(i int) (frame, error) {
			img, err := png.Decode(bytes.NewReader(frames[i].png(ihdr, shared)))
			if err != nil {
				return frame{}, err
			}
			c := frames[i].fcTL // 連番(4) 幅(4) 高さ(4) x(4) y(4) 表示時間の分子(2) 分母(2) 消し方(1) 重ね方(1)
			x, y := int(binary.BigEndian.Uint32(c[12:])), int(binary.BigEndian.Uint32(c[16:]))
			num, den := binary.BigEndian.Uint16(c[20:]), binary.BigEndian.Uint16(c[22:])
			if den == 0 {
				den = 100 // 仕様: 分母 0 は 1/100 秒単位
			}
			d := disposeNone
			switch c[24] {
			case 1: // APNG_DISPOSE_OP_BACKGROUND
				d = disposeClear
			case 2: // APNG_DISPOSE_OP_PREVIOUS
				// 仕様: 最初のフレームの PREVIOUS は BACKGROUND として扱う
				d = disposePrevious
				if i == 0 {
					d = disposeClear
				}
			}
			b := img.Bounds()
			return frame{
				img:     img,
				rect:    image.Rect(x, y, x+b.Dx(), y+b.Dy()),
				blend:   c[25] == 1, // APNG_BLEND_OP_OVER
				dispose: d,
				ms:      int(math.Round(float64(num) * 1000 / float64(den))),
			}, nil
		},
	}, nil
}

// png はこのフレームだけの PNG を作る。IHDR は大きさだけをフレームのものに替える。
func (f apngFrame) png(ihdr, shared []byte) []byte {
	hdr := append(bytes.Clone(f.fcTL[4:12]), ihdr[8:]...)
	out := appendPNGChunk(bytes.Clone(pngSignature), "IHDR", hdr)
	out = append(out, shared...)
	for _, d := range f.data {
		out = appendPNGChunk(out, "IDAT", d)
	}
	return appendPNGChunk(out, "IEND", nil)
}

func appendPNGChunk(b []byte, typ string, body []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(body)))
	start := len(b)
	b = append(append(b, typ...), body...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
}
