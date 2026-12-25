package animimage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// 上限を超える素材は、画素をデコードする前に断る。
// キャンバスの大きさだけを書き換え、フレームの圧縮データは壊しておくので、
// 先にデコードしていれば ErrTooLarge ではなくデコードエラーになる。
func TestTooLargeIsRejectedBeforeDecoding(t *testing.T) {
	const side = 16000 // 16000x16000x4 で約 1GB。2フレームで上限を超える
	read := func(file string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// corrupt は marker の後ろ skip バイト目から8バイトを潰す（最初の1か所だけ）
	corrupt := func(b []byte, marker string, skip int) {
		i := bytes.Index(b, []byte(marker))
		if i < 0 {
			t.Fatalf("%q not found", marker)
		}
		copy(b[i+len(marker)+skip:], bytes.Repeat([]byte{0xff}, 8))
	}

	webp := read("anim_lossless.webp")
	i := bytes.Index(webp, []byte("VP8X")) + 8 + 4 // 識別子(4) 長さ(4) フラグ(4)
	copy(webp[i:], []byte{(side - 1) & 0xff, (side - 1) >> 8, 0, (side - 1) & 0xff, (side - 1) >> 8, 0})
	corrupt(webp, "VP8L", 4)

	gif := read("anim.gif")
	binary.LittleEndian.PutUint16(gif[6:], side)
	binary.LittleEndian.PutUint16(gif[8:], side)

	apng := read("anim.apng")
	i = bytes.Index(apng, []byte("IHDR")) + 4
	binary.BigEndian.PutUint32(apng[i:], side)
	binary.BigEndian.PutUint32(apng[i+4:], side)
	corrupt(apng, "IDAT", 0)

	for name, data := range map[string][]byte{"webp": webp, "gif": gif, "apng": apng} {
		if _, err := Decode(data); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: err = %v, want ErrTooLarge", name, err)
		}
	}
}

// 途中で切れたファイルはエラーにする（panic させない）。
func TestTruncatedIsError(t *testing.T) {
	for _, file := range []string{"anim_lossless.webp", "anim_lossy.webp", "anim.gif", "anim.apng"} {
		data, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		for n := 0; n < len(data)-1; n += 97 {
			if _, err := Decode(data[:n:n]); err == nil {
				t.Errorf("%s: 先頭 %d / %d バイトだけなのにエラーにならない", file, n, len(data))
			}
		}
	}
}
