// VR始点ごとのSBS切り出し設定（テクスチャUVの repeat / offset）
export const VR_START = {
  left:   { repeat: [0.5, 1],   offset: [0,   0  ] },
  right:  { repeat: [0.5, 1],   offset: [0.5, 0  ] },
  top:    { repeat: [1,   0.5], offset: [0,   0.5] },
  bottom: { repeat: [1,   0.5], offset: [0,   0  ] },
  // モノラル素材（360°正距円筒、変換済みの平面映像など）は切り出さない
  full:   { repeat: [1,   1  ], offset: [0,   0  ] },
}

export const fmt = (s) => {
  if (!isFinite(s)) return '0:00'
  const m   = Math.floor(s / 60)
  const sec = Math.floor(s % 60)
  return `${m}:${sec.toString().padStart(2, '0')}`
}

export const deg2rad = (d) => (d * Math.PI) / 180
export const rad2deg = (r) => (r * 180) / Math.PI

export const clamp = (v, min, max) => Math.max(min, Math.min(max, v))

// el の中にあるフォーカスを外す。操作バーのスライダー（シークバー・音量）は
// 触り終えたらフォーカスを残さない。操作バーは透明にして隠すだけなのでフォーカスが残り、
// ←/→ を MUI Slider が先に受けてしまう（useKeyboardShortcuts の ownsArrowKeys 参照）。
export const blurFocusWithin = (el) => {
  const active = document.activeElement
  if (el && active && active !== document.body && el.contains(active)) active.blur()
}

// 診断表示用に要素を短く書き表す（例: BUTTON[aria-label="Play"]、DIV{range-marker}）。
// MUI のクラス名は生成名で読めないので使わず、data-diag・role・ラベルで見分ける。
export const describeElement = (el) => {
  if (!el) return '(なし)'
  if (el === document.body) return 'BODY'
  let s = el.tagName || String(el)
  if (el.id) s += `#${el.id}`
  const diag  = el.getAttribute?.('data-diag')
  const role  = el.getAttribute?.('role')
  const label = el.getAttribute?.('aria-label') || el.getAttribute?.('title')
  if (diag)  s += `{${diag}}`
  if (role)  s += `[role=${role}]`
  if (label) s += `[aria-label="${label}"]`
  return s
}

// 描画結果の平行移動の上限（1.0 = ウィンドウの半分）。
// 透視投影は画面座標をいくら伸ばしても視線角が90°に漸近するだけなので
// 180°素材なら黒帯は出ないが、Panini/ステレオ投影は有限の画面座標で
// 素材の範囲を超える（fov75 で 300% を過ぎると画が残らない）。そこで切る。
export const VR_SHIFT_LIMIT = 3

// 表示側の垂直画角（度）の範囲。素材が 180° 級である以上 180° は
// 「設定したい値」になりうるので、そこまで届かせる。
// 透視/Panini は tan(fov/2) が 180° ちょうどで発散するが、それは
// projScaleFor() 側で潰す（ステレオ投影なら 180° は普通に使える）。
export const VR_FOV_MIN = 20
export const VR_FOV_MAX = 180

// 小窓ズームの縁を透かす幅の上限（短辺に対する割合）。
// 0.5 で左右（上下）の透けが中央で出会い、不透明な部分がなくなる。
// Go 側 zoomFeatherMax と揃えること。
export const ZOOM_FEATHER_MAX = 0.4

// ウィンドウ枠のリサイズ判定域内か。
// @wailsio/runtime の drag.js は window.outerWidth/outerHeight とマウス座標の
// 比較だけでリサイズ端を決める（既定 5px、角は +10px）。そこで mousedown すると
// canResize が立ち、続く mousemove で resizing に入って以降の mouseup/click は
// capture 段で stopImmediatePropagation される。
//
// つまりリサイズ開始時、こちらの mousedown は届くのに mouseup が届かない。
// 長押しの早送りオーバーレイがそこで開くと、離しても閉じず早送りが続く。
// 映像側のクリック処理はこの領域を最初から無視する。
//
// しきい値は drag.js と揃える（フラグが読めない状況では既定値にフォールバック）。
const resizeFlag = (key, fallback) => {
  try {
    const v = window._wails?.flags?.[key]
    return typeof v === 'number' && v > 0 ? v : fallback
  } catch {
    return fallback
  }
}

export const isResizeEdge = (clientX, clientY) => {
  const hw    = resizeFlag('system.resizeHandleWidth', 5)
  const hh    = resizeFlag('system.resizeHandleHeight', 5)
  const extra = resizeFlag('resizeCornerExtra', 10)

  const right  = window.outerWidth  - clientX
  const bottom = window.outerHeight - clientY

  // 角は判定域が広い。左右いずれかの角領域かつ上下いずれかの角領域なら角。
  const inCornerX = clientX < hw + extra || right  < hw + extra
  const inCornerY = clientY < hh + extra || bottom < hh + extra
  if (inCornerX && inCornerY) return true

  return clientX < hw || right < hw || clientY < hh || bottom < hh
}

// 上下バー・サイドパネル共通の半透明スタイル
export const barStyle = {
  background:     'rgba(0,0,0,0.6)',
  backdropFilter: 'blur(6px)',
  transition:     'opacity 0.3s ease',
  color:          'white',
}

// 静止画として開く拡張子。Go 側 api.go の imageExts と揃えること
// （以下 Go と同じ値を持つ定数は frontend_consts_test.go が照合する）。
// ローカルパス経由（ドロップ・起動引数）では MIME が無いので拡張子で判定する。
export const IMAGE_EXTS = ['.jpg', '.jpeg', '.png', '.gif', '.webp', '.bmp', '.avif', '.apng']

// アニメーションの可能性がある拡張子。実際にアニメーションかは Go 側
// （API.OpenAnimation）が中身で判定し、違えば静止画として表示する。
// AVIF はアニメーションなら video 要素でそのまま再生する（asVideo）。
const ANIM_EXTS = ['.webp', '.gif', '.png', '.apng', '.avif']

const extOf = (path) => {
  const i = path.lastIndexOf('.')
  return i >= 0 ? path.slice(i).toLowerCase() : ''
}

export const isImagePath = (path) => IMAGE_EXTS.includes(extOf(path))
export const mayBeAnimatedPath = (path) => ANIM_EXTS.includes(extOf(path))
