package isobmff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func mk(typ string, body ...[]byte) []byte {
	b := bytes.Join(body, nil)
	out := make([]byte, 8, 8+len(b))
	binary.BigEndian.PutUint32(out, uint32(8+len(b)))
	copy(out[4:], typ)
	return append(out, b...)
}

// mkLarge は 64bit の largesize を使う box を作る。
func mkLarge(typ string, body []byte) []byte {
	out := make([]byte, 16, 16+len(body))
	binary.BigEndian.PutUint32(out, 1)
	copy(out[4:], typ)
	binary.BigEndian.PutUint64(out[8:], uint64(16+len(body)))
	return append(out, body...)
}

func TestFindTopLevel(t *testing.T) {
	ftyp := mk("ftyp", []byte("isom"), make([]byte, 4))
	mdat := mkLarge("mdat", make([]byte, 100))
	moov := mk("moov", mk("trak"))
	data := bytes.Join([][]byte{ftyp, mdat, moov}, nil)

	h, err := FindTopLevel(bytes.NewReader(data), "moov")
	if err != nil {
		t.Fatal(err)
	}
	want := Header{Offset: int64(len(ftyp) + len(mdat)), Type: "moov", Size: uint64(len(moov)), HeaderLen: 8}
	if h != want {
		t.Errorf("moov = %+v, want %+v", h, want)
	}
	if got := data[h.TypeOffset() : h.TypeOffset()+4]; string(got) != "moov" {
		t.Errorf("TypeOffset points at %q", got)
	}

	h, err = FindTopLevel(bytes.NewReader(data), "mdat")
	if err != nil || h.HeaderLen != 16 || h.Size != uint64(len(mdat)) {
		t.Errorf("mdat = %+v, %v", h, err)
	}

	if _, err := FindTopLevel(bytes.NewReader(data), "meta"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing box: err = %v, want ErrNotFound", err)
	}

	// 「末尾まで」の box の先は辿れない
	toEnd := append(append([]byte{}, ftyp...), 0, 0, 0, 0, 'm', 'd', 'a', 't', 1, 2, 3)
	if _, err := FindTopLevel(bytes.NewReader(toEnd), "moov"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after size-0 box: err = %v, want ErrNotFound", err)
	}
	if h, err := FindTopLevel(bytes.NewReader(toEnd), "mdat"); err != nil || h.Size != 0 {
		t.Errorf("size-0 box itself: %+v, %v", h, err)
	}

	broken := append(append([]byte{}, ftyp...), 0, 0, 0, 4, 'f', 'r', 'e', 'e')
	if _, err := FindTopLevel(bytes.NewReader(broken), "moov"); !errors.Is(err, ErrInvalidSize) {
		t.Errorf("broken size: err = %v, want ErrInvalidSize", err)
	}
}

func TestReadTopLevel(t *testing.T) {
	trak := mk("trak", mk("mdia"))
	data := append(mk("ftyp", []byte("isom"), make([]byte, 4)), mk("moov", trak)...)

	got, err := ReadTopLevel(bytes.NewReader(data), "moov", 1<<10)
	if err != nil || !bytes.Equal(got, trak) {
		t.Errorf("ReadTopLevel = %x, %v; want %x", got, err, trak)
	}
	if _, err := ReadTopLevel(bytes.NewReader(data), "moov", uint64(len(trak)-1)); err == nil {
		t.Error("over max: expected error")
	}
	toEnd := append(append([]byte{}, data[:16]...), 0, 0, 0, 0, 'm', 'o', 'o', 'v', 1, 2)
	if _, err := ReadTopLevel(bytes.NewReader(toEnd), "moov", 1<<10); err == nil {
		t.Error("size-0 moov: expected error")
	}
}

func TestParseAndDescend(t *testing.T) {
	stsd := mk("stsd", []byte{1, 2, 3})
	data := mk("mdia", mk("hdlr", []byte("vide")), mk("minf", mk("stbl", stsd)))
	mdia := Parse(data)[0].Body

	if got := Descend(mdia, "minf", "stbl", "stsd"); !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Errorf("Descend = %v", got)
	}
	if got := Descend(mdia, "minf", "nope"); got != nil {
		t.Errorf("Descend(missing) = %v, want nil", got)
	}

	two := append(mk("uuid", []byte("a")), mk("uuid", []byte("b"))...)
	if c := Children(two, "uuid"); len(c) != 2 || string(c[1]) != "b" {
		t.Errorf("Children = %q", c)
	}

	// 壊れた box の手前までは返す
	broken := append(mk("free", []byte("ok")), 0, 0, 0, 99, 'b', 'a', 'd', '!')
	if b := Parse(broken); len(b) != 1 || b[0].Type != "free" {
		t.Errorf("Parse(broken) = %+v", b)
	}
	// largesize と「末尾まで」
	tail := append(mkLarge("mdat", []byte("xy")), 0, 0, 0, 0, 'f', 'r', 'e', 'e', 'z')
	if b := Parse(tail); len(b) != 2 || string(b[0].Body) != "xy" || string(b[1].Body) != "z" {
		t.Errorf("Parse(large/to-end) = %+v", b)
	}
}
