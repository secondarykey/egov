package egov

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
)

type VRSettings struct {
	// InitialPitch/InitialYaw/InitialRoll は視聴開始時の頭の向き（度）。
	// Roll は素材の水平が傾いている場合の補正で、首振りでは代替できない。
	InitialPitch float64 `json:"initialPitch"`
	InitialYaw   float64 `json:"initialYaw"`
	InitialRoll  float64 `json:"initialRoll"`
	// SourceProjection は素材の投影方式。"equirect"（正距円筒）のほか、
	// 未変換のデュアル魚眼素材向けに "equidistant"（等距離）/
	// "equisolid"（等立体角）を、普通のカメラ映像向けに "flat"（透視投影の
	// 平面映像を正面に置く）を選べる。方式が合っていないと、
	// 中央は合うのに首を振ると周辺が伸び縮みする。
	SourceProjection string `json:"sourceProjection"`
	// SourceFOV は素材の（片目分の）水平画角（度）。撮影機は 190°/200° が
	// 多く、180°決め打ちだと首振り角と画の動きが一致しない。
	// 縦の画角は切り出し後のアスペクトから求まる（360°モノラル 2:1 なら 180°）。
	// 意味のある範囲は投影方式で変わる（sourceFovRange）。
	SourceFOV float64 `json:"sourceFov"`
	// DisplayProjection は画面への投影方式。"rectilinear"（透視）は画面端が
	// 引き伸ばされるため、"panini" / "stereographic" を選べるようにしている。
	DisplayProjection string `json:"displayProjection"`
	// ShiftX/ShiftY は描画結果の平行移動（ウィンドウの半分を 1.0 とする比率）。
	// 視点そのものは動かさないので歪みは増えない。
	ShiftX float64 `json:"shiftX"`
	ShiftY float64 `json:"shiftY"`

	FOV             float64 `json:"fov"`
	DragSensitivity float64 `json:"dragSensitivity"`
	ScrollSpeed     float64 `json:"scrollSpeed"`
	// DefaultStart はフレームのどこを使うか。"left"/"right"/"top"/"bottom" は
	// ステレオ素材の片目分を切り出す。"full" はモノラル素材で切り出さない。
	DefaultStart string `json:"defaultStart"`
}

type PlaybackSettings struct {
	Volume           float64 `json:"volume"`
	Muted            bool    `json:"muted"`
	DefaultMode      string  `json:"defaultMode"`
	ThumbnailEnabled bool    `json:"thumbnailEnabled"`
	Language         string  `json:"language"`
	ActiveColor      string  `json:"activeColor"`
	// AudioOutputID / AudioOutputLabel は音声の出力先（Windows のみ。WebView2 の setSinkId）。
	// 空なら OS の既定の出力先。ID は WebView のプロファイルを消すと変わるので、
	// 見つからないときは名前で探し直す。
	AudioOutputID    string `json:"audioOutputId"`
	AudioOutputLabel string `json:"audioOutputLabel"`
}

type ControlSettings struct {
	ClickTimeoutMs      int `json:"clickTimeoutMs"`
	DoubleClickSeekSecs int `json:"doubleClickSeekSecs"`
	// DragSeekSecs は長押しコントローラーの内側ゾーン（<< / >>）のシーク秒数。
	DragSeekSecs int `json:"dragSeekSecs"`
	FastSeekSecs int `json:"fastSeekSecs"`
	// ArrowSeekSecs は再生中の ←/→ キーによるシーク秒数（一時停止中はコマ送り）。
	ArrowSeekSecs int `json:"arrowSeekSecs"`
	// ThumbnailGridSize は Normalモードのサムネイル一覧の一辺の分割数（N×N、2..9）。
	ThumbnailGridSize    int `json:"thumbnailGridSize"`
	UIHideDelayMs        int `json:"uiHideDelayMs"`
	UIHideOnLeaveDelayMs int `json:"uiHideOnLeaveDelayMs"`
}

type WindowSettings struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type AppSettings struct {
	SingleInstance      bool `json:"singleInstance"`
	AlwaysOnTop         bool `json:"alwaysOnTop"`
	AcceptInactiveClick bool `json:"acceptInactiveClick"`
	MiniProgressBar     bool `json:"miniProgressBar"`
}

// ZoomInsetSettings は normal / free モードの小窓ズームの見た目。
type ZoomInsetSettings struct {
	// Border は小窓に枠線を出すか。出すときは縁を透かさない。
	Border bool `json:"border"`
	// Feather は枠線なしのときに縁を透かす幅（小窓の短辺に対する割合、0..zoomFeatherMax）。
	// 0 なら縁はくっきり切れる。
	Feather float64 `json:"feather"`
}

type Settings struct {
	App       AppSettings       `json:"app"`
	VR        VRSettings        `json:"vr"`
	Playback  PlaybackSettings  `json:"playback"`
	Controls  ControlSettings   `json:"controls"`
	ZoomInset ZoomInsetSettings `json:"zoomInset"`
	Window    WindowSettings    `json:"window"`
}

// SettingsStore は起動中の設定の唯一の持ち主。API（バインディング）と main
// （終了時のウィンドウ位置）の両方がここを通して読み書きする。
// Wails のバインディング呼び出しはそれぞれ別 goroutine で実行されるため、
// 変更・正規化・保存を1つのロックの中で行い、データ競合と並行保存による
// ファイル破損を防ぐ。
type SettingsStore struct {
	mu sync.Mutex
	s  *Settings
}

// NewSettingsStore は LoadSettings の結果を受け取って保持する。
func NewSettingsStore(s *Settings) *SettingsStore {
	if s == nil {
		s = defaultSettings()
	}
	return &SettingsStore{s: s}
}

// Get は現在の設定のコピーを返す。
func (st *SettingsStore) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return *st.s
}

// update は fn で設定を書き換え、正規化してからディスクへ保存する。
// 正規化をここで必ず通すので、どの経路の更新でも範囲外の値が
// メモリ上やディスクに残らない（次回起動時の LoadSettings を待たない）。
func (st *SettingsStore) update(fn func(s *Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	fn(st.s)
	st.s.normalize()
	return saveSettings(st.s)
}

// SetWindow は通常表示のときのウィンドウ位置・サイズを保存する。
func (st *SettingsStore) SetWindow(ws WindowSettings) error {
	return st.update(func(s *Settings) { s.Window = ws })
}

// saveSettings は settings.json を書き出す。呼び出し側（SettingsStore）で
// ロックを持っていること。
func saveSettings(s *Settings) error {
	dir, err := settingsDir()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	// 一時ファイルに書いてから rename することで、クラッシュ時に
	// settings.json が中途半端な内容になるのを防ぐ。
	path := filepath.Join(dir, "settings.json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func defaultSettings() *Settings {
	return &Settings{
		App: AppSettings{
			SingleInstance: false,
		},
		VR: VRSettings{
			InitialPitch: 0,
			InitialYaw:   0,
			InitialRoll:  0,
			// 既定値は旧実装（180°正距円筒を透視投影）と同じ見え方になる組み合わせ。
			// ここを起点に、素材に合わせて調整する。
			SourceProjection:  "equirect",
			SourceFOV:         180,
			DisplayProjection: "rectilinear",
			ShiftX:            0,
			ShiftY:            0,
			FOV:               75,
			DragSensitivity:   0.004,
			ScrollSpeed:       0.05,
			DefaultStart:      "left",
		},
		Playback: PlaybackSettings{
			Volume:           0.5,
			DefaultMode:      "normal",
			ThumbnailEnabled: true,
			Language:         "en",
			ActiveColor:      "#4fc3f7",
		},
		Controls: ControlSettings{
			ClickTimeoutMs:       300,
			DoubleClickSeekSecs:  10,
			DragSeekSecs:         10,
			FastSeekSecs:         60,
			ArrowSeekSecs:        5,
			ThumbnailGridSize:    4,
			UIHideDelayMs:        1500,
			UIHideOnLeaveDelayMs: 800,
		},
		ZoomInset: ZoomInsetSettings{
			Border:  false,
			Feather: 0.12,
		},
	}
}

// vrShiftLimit は VR の平行移動の上限（ウィンドウの半分を 1.0 とする）。
// 透視投影は視線角が90°に漸近するだけなので 180°素材では画が尽きないが、
// Panini/ステレオ投影は fov75 で 300% を過ぎると画が残らない。
// フロントエンド側の VR_SHIFT_LIMIT と一致させること（frontend_consts_test.go が照合する）。
const vrShiftLimit = 3

// vrFovMin/vrFovMax は表示側の垂直画角（度）の範囲。素材が 180° 級である以上
// 180° は設定したい値になりうるのでそこまで許す。透視/Panini の tan(fov/2) が
// 180° で発散する件はフロントエンドの projScaleFor() が丸めて潰している。
// フロントエンド側の VR_FOV_MIN / VR_FOV_MAX と一致させること（frontend_consts_test.go が照合する）。
const (
	vrFovMin = 20
	vrFovMax = 180
)

// zoomFeatherMax は小窓の縁を透かす幅の上限（短辺に対する割合）。
// 0.5 で左右（上下）の透けが中央で出会い、不透明な部分がなくなる。
// フロントエンド側の ZOOM_FEATHER_MAX と一致させること（frontend_consts_test.go が照合する）。
const zoomFeatherMax = 0.4

// sourceFovRange は素材の水平画角（度）として意味のある範囲と、範囲外のときの値。
// flat は tan で広がるため 180° 未満、正距円筒は 360°モノラルまで。
// フロントエンド側の SRC_FOV_RANGE と一致させること（frontend_consts_test.go が照合する）。
func sourceFovRange(proj string) (lo, hi, def float64) {
	switch proj {
	case "flat":
		return 10, 170, 70
	case "equidistant", "equisolid":
		return 120, 240, 180
	}
	return 60, 360, 180
}

// clampShift は平行移動を上限内へ丸める。NaN は 0 に落とす。
func clampShift(v float64) float64 {
	switch {
	case math.IsNaN(v):
		return 0
	case v < -vrShiftLimit:
		return -vrShiftLimit
	case v > vrShiftLimit:
		return vrShiftLimit
	}
	return v
}

// normalize replaces zero/invalid values with defaults. 手編集や破損した
// settings.json に不正な値（0 の FOV、空のモード名等）が含まれていても、
// 呼び出し側（フロントエンド含む）がガードなしで使えるようにする。
// 既定値の定義は defaultSettings() に一元化されている。
func (s *Settings) normalize() {
	d := defaultSettings()
	if s.VR.FOV < vrFovMin || s.VR.FOV > vrFovMax {
		s.VR.FOV = d.VR.FOV
	}
	if s.VR.DragSensitivity <= 0 {
		s.VR.DragSensitivity = d.VR.DragSensitivity
	}
	if s.VR.ScrollSpeed <= 0 {
		s.VR.ScrollSpeed = d.VR.ScrollSpeed
	}
	s.VR.ShiftX = clampShift(s.VR.ShiftX)
	s.VR.ShiftY = clampShift(s.VR.ShiftY)
	switch s.VR.SourceProjection {
	case "equirect", "equidistant", "equisolid", "flat":
	default:
		s.VR.SourceProjection = d.VR.SourceProjection
	}
	if lo, hi, def := sourceFovRange(s.VR.SourceProjection); s.VR.SourceFOV < lo || s.VR.SourceFOV > hi {
		s.VR.SourceFOV = def
	}
	switch s.VR.DisplayProjection {
	case "rectilinear", "panini", "stereographic":
	default:
		s.VR.DisplayProjection = d.VR.DisplayProjection
	}
	switch s.VR.DefaultStart {
	case "left", "right", "top", "bottom", "full":
	default:
		s.VR.DefaultStart = d.VR.DefaultStart
	}
	switch s.Playback.DefaultMode {
	case "normal", "free", "vr":
	case "fit":
		// 旧内部名からの移行: fit（ウィンドウフィット）は normal に改名された。
		// 旧 normal（自由パン/ズーム）は free に改名されたが、値が新 normal と
		// 衝突するため区別できず、旧設定はウィンドウフィット扱いになる。
		s.Playback.DefaultMode = "normal"
	default:
		s.Playback.DefaultMode = d.Playback.DefaultMode
	}
	if s.Playback.ActiveColor == "" {
		s.Playback.ActiveColor = d.Playback.ActiveColor
	}
	if s.Controls.ClickTimeoutMs <= 0 {
		s.Controls.ClickTimeoutMs = d.Controls.ClickTimeoutMs
	}
	if s.Controls.DoubleClickSeekSecs <= 0 {
		s.Controls.DoubleClickSeekSecs = d.Controls.DoubleClickSeekSecs
	}
	if s.Controls.DragSeekSecs <= 0 {
		// 旧設定からの移行: ドラッグシークは従来ダブルクリックと共用だった
		s.Controls.DragSeekSecs = s.Controls.DoubleClickSeekSecs
	}
	if s.Controls.FastSeekSecs <= 0 {
		s.Controls.FastSeekSecs = d.Controls.FastSeekSecs
	}
	if s.Controls.ArrowSeekSecs <= 0 {
		s.Controls.ArrowSeekSecs = d.Controls.ArrowSeekSecs
	}
	if s.Controls.ThumbnailGridSize < 2 || s.Controls.ThumbnailGridSize > 9 {
		s.Controls.ThumbnailGridSize = d.Controls.ThumbnailGridSize
	}
	if s.Controls.UIHideDelayMs <= 0 {
		s.Controls.UIHideDelayMs = d.Controls.UIHideDelayMs
	}
	if s.Controls.UIHideOnLeaveDelayMs <= 0 {
		s.Controls.UIHideOnLeaveDelayMs = d.Controls.UIHideOnLeaveDelayMs
	}
	switch f := s.ZoomInset.Feather; {
	case math.IsNaN(f):
		s.ZoomInset.Feather = d.ZoomInset.Feather
	case f < 0:
		s.ZoomInset.Feather = 0
	case f > zoomFeatherMax:
		s.ZoomInset.Feather = zoomFeatherMax
	}
}

// LoadSettings loads settings.json. エラー時も nil ではなくデフォルト設定を返すため、
// 呼び出し側はエラーをログするだけでそのまま使える（ゼロ値設定で動くことはない）。
func LoadSettings() (*Settings, error) {
	s := defaultSettings()
	dir, err := settingsDir()
	if err != nil {
		return s, err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return s, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		// 部分的に上書きされた可能性があるため、新しいデフォルトを返す
		return defaultSettings(), err
	}
	s.normalize()
	return s, nil
}

// SettingsDir returns the per-user settings directory ($HOME/.egov).
func SettingsDir() (string, error) {
	return settingsDir()
}

func settingsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".egov"), nil
}
