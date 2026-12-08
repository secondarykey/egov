package egov

import (
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"egov/internal/mp4cut"
	"egov/internal/mp4info"
	"egov/internal/vrformat"
)

// videoExts はドロップを受け付ける拡張子。
// ドラッグ&ドロップは Go 側でパスとして受け取るため、
// ブラウザの MIME 判定（file.type）が使えず拡張子で判断する。
var videoExts = map[string]struct{}{
	".mp4": {}, ".m4v": {}, ".mov": {}, ".mkv": {}, ".webm": {},
	".avi": {}, ".wmv": {}, ".flv": {}, ".mpg": {}, ".mpeg": {},
	".m2ts": {}, ".mts": {}, ".ts": {}, ".ogv": {}, ".3gp": {},
}

// imageExts は静止画として開く拡張子。WebView がデコードできる形式に限る。
// フロントエンドの utils.IMAGE_EXTS と揃えること（frontend_consts_test.go が照合する）。
var imageExts = map[string]struct{}{
	".jpg": {}, ".jpeg": {}, ".png": {}, ".gif": {}, ".webp": {},
	".bmp": {}, ".avif": {}, ".apng": {},
}

// IsVideoFile reports whether path looks like a playable video file.
func IsVideoFile(path string) bool {
	_, ok := videoExts[strings.ToLower(filepath.Ext(path))]
	return ok
}

// IsImageFile reports whether path looks like a displayable image file.
func IsImageFile(path string) bool {
	_, ok := imageExts[strings.ToLower(filepath.Ext(path))]
	return ok
}

// IsMediaFile reports whether path can be opened (video or image).
func IsMediaFile(path string) bool {
	return IsVideoFile(path) || IsImageFile(path)
}

type API struct {
	// mu guards initialFile. バインディング呼び出しは並行に実行されうる。
	// 設定は SettingsStore が自前のロックで守る。
	mu          sync.Mutex
	initialFile string
	files       *LocalFiles
	settings    *SettingsStore
	version     string
	anims       *AnimStore
}

// QuitRequested is signaled each time the frontend calls API.Quit(). main
// listens on this channel to save window state and exit. A channel (rather
// than a stored func) is used because the wails3 bindings generator warns
// about any func-typed declaration in this package.
var QuitRequested = make(chan struct{}, 1)

func NewApi(initialFile string, files *LocalFiles, settings *SettingsStore, version string, anims *AnimStore) *API {
	return &API{initialFile: initialFile, files: files, settings: settings, version: version, anims: anims}
}

// GetVersion returns the application version.
func (a *API) GetVersion() string {
	return a.version
}

// GetServerURL returns the base URL of the local file server.
func (a *API) GetServerURL() string {
	return a.files.BaseURL()
}

// GetSettings returns the current settings.
func (a *API) GetSettings() Settings {
	return a.settings.Get()
}

// GetDefaultSettings returns the built-in default settings.
// フロントエンドの「デフォルトに戻す」用。既定値の定義は defaultSettings() に一元化する。
func (a *API) GetDefaultSettings() Settings {
	return *defaultSettings()
}

// update applies fn to the settings and persists them. 保存失敗は致命的ではない
// （次回起動時にデフォルト値になるだけ）ため、警告ログのみ残して続行する。
func (a *API) update(fn func(s *Settings)) {
	if err := a.settings.update(fn); err != nil {
		slog.Warn("settings save error", "err", err)
	}
}

// UpdatePlaybackSettings saves volume, mute, thumbnail state and language to disk.
func (a *API) UpdatePlaybackSettings(volume float64, muted bool, thumbnailEnabled bool, language string) {
	a.update(func(s *Settings) {
		s.Playback.Volume = volume
		s.Playback.Muted = muted
		s.Playback.ThumbnailEnabled = thumbnailEnabled
		s.Playback.Language = language
	})
}

// UpdateAudioOutput saves the audio output device (empty id = OS default).
func (a *API) UpdateAudioOutput(id string, label string) {
	a.update(func(s *Settings) {
		s.Playback.AudioOutputID = id
		s.Playback.AudioOutputLabel = label
	})
}

// UpdateVRSettings replaces the VR configuration and saves to disk.
func (a *API) UpdateVRSettings(vr VRSettings) {
	a.update(func(s *Settings) { s.VR = vr })
}

// UpdateAlwaysOnTop saves the always-on-top state to disk.
func (a *API) UpdateAlwaysOnTop(enabled bool) {
	a.update(func(s *Settings) { s.App.AlwaysOnTop = enabled })
}

// DialogSettings は設定ダイアログが「保存」で一度に書く項目。
// 音量・言語・ウィンドウ位置など、ダイアログの外で変わる項目は含めない
// （ダイアログを開いた時点の古い値で上書きしないため）。
type DialogSettings struct {
	DefaultMode string            `json:"defaultMode"`
	ActiveColor string            `json:"activeColor"`
	VR          VRSettings        `json:"vr"`
	Controls    ControlSettings   `json:"controls"`
	App         AppSettings       `json:"app"`
	ZoomInset   ZoomInsetSettings `json:"zoomInset"`
}

// UpdateDialogSettings saves everything edited in the settings dialog at once.
// 項目ごとに呼ぶと保存（settings.json の書き出し）がその数だけ走るため、1回にまとめる。
func (a *API) UpdateDialogSettings(d DialogSettings) {
	a.update(func(s *Settings) {
		s.Playback.DefaultMode = d.DefaultMode
		s.Playback.ActiveColor = d.ActiveColor
		s.VR = d.VR
		s.Controls = d.Controls
		s.App = d.App
		s.ZoomInset = d.ZoomInset
	})
}

// Quit signals QuitRequested so main can save the window state and exit.
func (a *API) Quit() {
	select {
	case QuitRequested <- struct{}{}:
	default:
	}
}

// VRFormat は動画ファイルから推定した VR 素材の形式。空文字列／0 の項目は
// 推定できなかったもので、フロントエンドは保存済みの既定値を使う。
type VRFormat struct {
	// Start は "left" / "top" / "full"。
	Start string `json:"start"`
	// Projection は "equirect" / "equidistant"。
	Projection string `json:"projection"`
	// FOV は片目分の水平画角（度）。
	FOV float64 `json:"fov"`
	// Source は判定の根拠（"metadata" / "filename" / "metadata+filename" / ""）。
	Source string `json:"source"`
}

// DetectVRFormat は path のメタデータ（Spherical Video V1/V2）とファイル名から
// VR 素材の形式を推定する。ファイルが開けない場合はファイル名だけで推定する
// （ローカルパスの無い Blob 読み込みでもファイル名を渡せば使える）。
// ユーザーが開いていない path は中身を読まず、ファイル名だけで推定する。
func (a *API) DetectVRFormat(path string) VRFormat {
	var f vrformat.Format
	if a.files.IsAllowed(path) {
		f = vrformat.Detect(path)
	} else {
		f = vrformat.DetectFileName(path)
	}
	return VRFormat{Start: f.Start, Projection: f.Projection, FOV: f.FOV, Source: f.Source}
}

// VideoFrameRate は MP4 / MOV の映像トラックの平均フレームレートを返す。読めない形式
// （MKV・WebM など）や、ユーザーが開いていない path では 0。video 要素からは読めないので、
// フロントが再生中に測れないとき（一時停止中・等速以外）の表示に使う。
func (a *API) VideoFrameRate(path string) float64 {
	if !a.files.IsAllowed(path) {
		return 0
	}
	fps, err := mp4info.FrameRate(path)
	if err != nil {
		return 0
	}
	return fps
}

// checkAllowed はフロントから受け取った path がユーザーの開いたファイルかを確かめる。
// HTTP 配信（fileserver.go）と同じく、binding も許可リストにあるファイルしか扱わない。
func (a *API) checkAllowed(path string) error {
	if !a.files.IsAllowed(path) {
		return fmt.Errorf("開いていないファイルは扱えません: %s", path)
	}
	return nil
}

// extractableExts は無劣化切り出し（ExtractRange）に対応する拡張子。
// いずれも ISOBMFF なのでサンプルのバイトコピーだけで切り出せる。
// mkv/webm/ts などはコンテナ構造が異なるため対象外。
var extractableExts = map[string]struct{}{
	".mp4": {}, ".m4v": {}, ".mov": {},
}

// CanExtract reports whether path can be range-extracted without re-encoding.
// ユーザーが開いていない path は false。
func (a *API) CanExtract(path string) bool {
	if !a.files.IsAllowed(path) {
		return false
	}
	_, ok := extractableExts[strings.ToLower(filepath.Ext(path))]
	return ok
}

// ExtractResult describes the file written by ExtractRange.
// StartSec/EndSec は要求値ではなく、キーフレームにスナップされた実際の範囲。
type ExtractResult struct {
	Path     string  `json:"path"`
	FileName string  `json:"fileName"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
	Size     int64   `json:"size"`
}

// SuggestExtractTarget returns a not-yet-used directory/file name pair for the
// range, used to pre-fill the native save dialog.
func (a *API) SuggestExtractTarget(path string, startSec, endSec float64) (ExtractTarget, error) {
	if path == "" {
		return ExtractTarget{}, fmt.Errorf("切り出し元のファイルが不明です")
	}
	if err := a.checkAllowed(path); err != nil {
		return ExtractTarget{}, err
	}
	dst, err := uniqueExtractPath(path, startSec, endSec)
	if err != nil {
		return ExtractTarget{}, err
	}
	return ExtractTarget{Dir: filepath.Dir(dst), FileName: filepath.Base(dst)}, nil
}

// ExtractTarget is the default location offered in the save dialog.
type ExtractTarget struct {
	Dir      string `json:"dir"`
	FileName string `json:"fileName"`
}

// ExtractRange writes [startSec, endSec) of path to dstPath without
// re-encoding. 開始点は直前のキーフレームまで戻る。
// dstPath はネイティブの保存ダイアログで選ばれたフルパス。空なら自動命名する。
func (a *API) ExtractRange(path string, startSec, endSec float64, dstPath string) (ExtractResult, error) {
	if path == "" {
		return ExtractResult{}, fmt.Errorf("切り出し元のファイルが不明です")
	}
	if err := a.checkAllowed(path); err != nil {
		return ExtractResult{}, err
	}
	if !a.CanExtract(path) {
		return ExtractResult{}, fmt.Errorf("%s は無劣化切り出しに対応していません", filepath.Ext(path))
	}
	dst, err := resolveExtractPath(path, dstPath, startSec, endSec)
	if err != nil {
		return ExtractResult{}, err
	}
	res, err := mp4cut.Cut(path, dst, startSec, endSec)
	if err != nil {
		slog.Error("extract range failed", "src", path, "start", startSec, "end", endSec, "err", err)
		return ExtractResult{}, err
	}
	slog.Info("extracted range", "dst", res.OutputPath, "start", res.StartSec, "end", res.EndSec, "size", res.Size)
	return ExtractResult{
		Path:     res.OutputPath,
		FileName: filepath.Base(res.OutputPath),
		StartSec: res.StartSec,
		EndSec:   res.EndSec,
		Size:     res.Size,
	}, nil
}

// resolveExtractPath validates the destination chosen in the save dialog.
// 既存ファイルの上書き確認はネイティブダイアログ側が済ませているためここでは通すが、
// 読み込み中の元ファイルを潰すのは復旧不能なので必ず弾く。
func resolveExtractPath(src, dstPath string, startSec, endSec float64) (string, error) {
	dstPath = strings.TrimSpace(dstPath)
	if dstPath == "" {
		return uniqueExtractPath(src, startSec, endSec)
	}
	dst := filepath.Clean(dstPath)
	if !filepath.IsAbs(dst) {
		return "", fmt.Errorf("保存先はフルパスで指定してください: %s", dstPath)
	}
	// ダイアログのフィルタで拡張子が省かれることがあるため補う
	if filepath.Ext(dst) == "" {
		dst += filepath.Ext(src)
	}
	if sameFile(dst, src) {
		return "", fmt.Errorf("元のファイルには上書きできません")
	}
	dir := filepath.Dir(dst)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("保存先のフォルダがありません: %s", dir)
	}
	return dst, nil
}

// sameFile reports whether two paths point at the same file. Windows/macOS の
// 既定のファイルシステムは大文字小文字を区別しないため、まず os.SameFile で
// 実体を比較し、宛先がまだ存在しない場合のみ文字列比較にフォールバックする。
func sameFile(a, b string) bool {
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	if errA == nil && errB == nil {
		return os.SameFile(fa, fb)
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// uniqueExtractPath builds "<name>_<start>-<end><ext>" next to src, adding a
// numeric suffix until the name is free.
func uniqueExtractPath(src string, startSec, endSec float64) (string, error) {
	ext := filepath.Ext(src)
	base := strings.TrimSuffix(src, ext)
	stem := fmt.Sprintf("%s_%s-%s", base, timeTag(startSec), timeTag(endSec))
	for i := 0; i < 1000; i++ {
		candidate := stem + ext
		if i > 0 {
			candidate = fmt.Sprintf("%s_%d%s", stem, i+1, ext)
		}
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("出力ファイル名を決められませんでした: %s", stem+ext)
}

// timeTag formats seconds as a filename-safe tag (e.g. 1h02m03s / 02m03s).
// シークバーのマーカー表示（フロントの fmt()）と同じく切り捨てる。
// 四捨五入すると 54.6秒 のマーカーが 0:54 なのにファイル名は 55s になり食い違う。
func timeTag(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(math.Floor(sec))
	h, m, s := total/3600, (total/60)%60, total%60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm%02ds", h, m, s)
	}
	return fmt.Sprintf("%02dm%02ds", m, s)
}

// GetInitialFile returns a playable URL for the startup file, then clears it.
func (a *API) GetInitialFile() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initialFile == "" {
		return ""
	}
	path := a.initialFile
	a.initialFile = ""
	return a.files.Allow(path)
}
