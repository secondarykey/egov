package egov

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestResolveExtractPath(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "movie.mp4")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "taken.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	otherDir := t.TempDir()

	tests := []struct {
		name    string
		input   string
		want    string // 空なら期待はエラー
		wantErr bool
	}{
		{"フルパス指定", filepath.Join(dir, "cut.mp4"), filepath.Join(dir, "cut.mp4"), false},
		{"別フォルダも可", filepath.Join(otherDir, "cut.mp4"), filepath.Join(otherDir, "cut.mp4"), false},
		{"拡張子省略時は元と同じものを補う", filepath.Join(dir, "cut"), filepath.Join(dir, "cut.mp4"), false},
		{"前後の空白は落とす", "  " + filepath.Join(dir, "cut.mp4") + "  ", filepath.Join(dir, "cut.mp4"), false},
		{"空なら自動命名", "", filepath.Join(dir, "movie_00m02s-00m07s.mp4"), false},
		// 既存ファイルの上書き確認はネイティブダイアログ側の責務
		{"既存ファイルは通す", filepath.Join(dir, "taken.mp4"), filepath.Join(dir, "taken.mp4"), false},
		{"元ファイルへの上書きは拒否", src, "", true},
		{"相対パスは拒否", "cut.mp4", "", true},
		{"存在しないフォルダは拒否", filepath.Join(dir, "nope", "cut.mp4"), "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveExtractPath(src, tt.input, 2, 7)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("エラーを期待したが %q が返った", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveExtractPath: %v", err)
			}
			if got != tt.want {
				t.Errorf("= %q, want %q", got, tt.want)
			}
		})
	}
}

// Windows/macOS では大文字小文字が違うだけの指定も元ファイルを指す。
func TestResolveExtractPathRejectsCaseVariantOfSource(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skip("大文字小文字を区別しないファイルシステム向けの確認")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "movie.mp4")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveExtractPath(src, filepath.Join(dir, "MOVIE.MP4"), 2, 7); err == nil {
		t.Error("大文字小文字違いでも元ファイルへの上書きは拒否されるべき")
	}
}

func TestUniqueExtractPathAvoidsCollision(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "movie.mp4")

	first, err := uniqueExtractPath(src, 2, 7)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := uniqueExtractPath(src, 2, 7)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatalf("既存名 %q と同じ名前が返った", first)
	}
	if got, want := filepath.Base(second), "movie_00m02s-00m07s_2.mp4"; got != want {
		t.Errorf("= %q, want %q", got, want)
	}
}

func TestTimeTag(t *testing.T) {
	tests := []struct {
		sec  float64
		want string
	}{
		{0, "00m00s"},
		{2.4, "00m02s"},
		// シークバーのマーカー表示に合わせて切り捨てる（四捨五入すると食い違う）
		{2.6, "00m02s"},
		{54.6, "00m54s"},
		{59.9, "00m59s"},
		{125, "02m05s"},
		{3725, "1h02m05s"},
		{-1, "00m00s"},
	}
	for _, tt := range tests {
		if got := timeTag(tt.sec); got != tt.want {
			t.Errorf("timeTag(%v) = %q, want %q", tt.sec, got, tt.want)
		}
	}
}

func TestIsMediaFile(t *testing.T) {
	tests := []struct {
		path         string
		video, image bool
	}{
		{"a.mp4", true, false},
		{"a.MKV", true, false},
		{"a.jpg", false, true},
		{"a.JPEG", false, true},
		{"a.png", false, true},
		{"a.webp", false, true},
		{"a.txt", false, false},
		{"noext", false, false},
	}
	for _, tt := range tests {
		if got := IsVideoFile(tt.path); got != tt.video {
			t.Errorf("IsVideoFile(%q) = %v, want %v", tt.path, got, tt.video)
		}
		if got := IsImageFile(tt.path); got != tt.image {
			t.Errorf("IsImageFile(%q) = %v, want %v", tt.path, got, tt.image)
		}
		if got := IsMediaFile(tt.path); got != (tt.video || tt.image) {
			t.Errorf("IsMediaFile(%q) = %v", tt.path, got)
		}
	}
}

// パスを受け取る binding は、ユーザーが開いた（許可リストにある）ファイルしか扱わない。
func TestBindingsRequireOpenedFile(t *testing.T) {
	dir := t.TempDir()
	opened := filepath.Join(dir, "opened_SBS_180.mp4")
	other := filepath.Join(dir, "other_SBS_180.mp4")
	for _, p := range []string{opened, other} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := NewLocalFiles(1234, "tok")
	a := NewApi("", files, NewSettingsStore(nil), "", NewAnimStore())
	if _, err := a.OpenLocalFile(opened); err != nil {
		t.Fatal(err)
	}

	if !a.CanExtract(opened) {
		t.Error("CanExtract(opened) = false")
	}
	if a.CanExtract(other) {
		t.Error("CanExtract(other) = true")
	}
	if _, err := a.SuggestExtractTarget(opened, 2, 7); err != nil {
		t.Errorf("SuggestExtractTarget(opened): %v", err)
	}
	if _, err := a.SuggestExtractTarget(other, 2, 7); err == nil {
		t.Error("SuggestExtractTarget(other): expected error")
	}
	if _, err := a.ExtractRange(other, 2, 7, filepath.Join(dir, "cut.mp4")); err == nil {
		t.Error("ExtractRange(other): expected error")
	}
	if _, err := os.Stat(filepath.Join(dir, "cut.mp4")); !os.IsNotExist(err) {
		t.Error("ExtractRange(other) wrote a file")
	}
	if _, err := a.OpenAnimation(other); err == nil {
		t.Error("OpenAnimation(other): expected error")
	}

	// 開いていないファイルは中身を読まず、ファイル名だけで推定する
	want := VRFormat{Start: "left", Projection: "equirect", FOV: 180, Source: "filename"}
	if got := a.DetectVRFormat(other); got != want {
		t.Errorf("DetectVRFormat(other) = %+v, want %+v", got, want)
	}
	if got := a.DetectVRFormat("name_only_SBS_180.mp4"); got != want {
		t.Errorf("DetectVRFormat(name only) = %+v, want %+v", got, want)
	}
}

func TestVideoFrameRate(t *testing.T) {
	sample, err := filepath.Abs(filepath.Join("internal", "mp4cut", "testdata", "sample.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	files := NewLocalFiles(1234, "tok")
	a := NewApi("", files, NewSettingsStore(nil), "", NewAnimStore())

	if got := a.VideoFrameRate(sample); got != 0 {
		t.Errorf("before open = %v, want 0", got)
	}
	if _, err := a.OpenLocalFile(sample); err != nil {
		t.Fatal(err)
	}
	if got := a.VideoFrameRate(sample); got != 30 {
		t.Errorf("= %v, want 30", got)
	}
}
