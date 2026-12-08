import { useEffect } from 'react'
import { stepPlaybackRate } from './utils'

// ウィンドウ全体のキー操作。
//   Ctrl+Shift+D … 診断オーバーレイの開閉（Escape で閉じる）
//   ← / →       … 再生中はシーク（設定 arrowSeekSecs）、一時停止中はコマ送り/戻し
//   [ / ]       … 再生速度を一段遅く / 速く（PLAYBACK_RATES）
//   \           … 再生速度を等速に戻す
//
// どれもマウント時に一度だけ登録する。最新の値は ref から読み、渡された関数
// （doZoneSeek・setDiagOpen・onPlaybackRateChange）は初回のものを持ち続ける。依存配列に足すと
// リスナーの付け外しのたびにコマ送りのラッチ（frameSeeking）が失われる。
//
// ←/→ を自分で使う部品にフォーカスがあるときは譲る（ownsArrowKeys）。
// 譲らないと、設定ダイアログや VR 視点のスライダーを動かすたびに裏で動画までシークする。
// シークバー（data-arrow-seek）はキーではシークしない作りなので、譲らずにこちらで扱う。
const ownsArrowKeys = (el) => {
  if (!el?.closest || el === document.body) return false
  if (el.closest('[data-arrow-seek]')) return false
  if (el.closest('[role="dialog"]')) return true
  return el.matches('input, select, textarea, [contenteditable="true"], [role="slider"]')
}

// 再生速度のキー（e.key で見る。値は一段の向き、または等速に戻す 'reset'）
const RATE_KEYS = { '[': -1, ']': 1, '\\': 'reset' }

// 文字を打つ部品（入力欄など）とダイアログの中では、文字キーのショートカットを使わない
const ownsTextKeys = (el) => {
  if (!el?.closest || el === document.body) return false
  if (el.closest('[role="dialog"]')) return true
  return el.matches('input, select, textarea, [contenteditable="true"]')
}

export default function useKeyboardShortcuts({ videoRef, videoElRef, fileFpsRef, detectedFpsRef, controlSettingsRef, doZoneSeek, setDiagOpen, onPlaybackRateChange }) {
  // 診断オーバーレイの開閉。Three.js の初期化が失敗していても使えるよう、
  // video 要素に依存しない独立した effect にしている。
  useEffect(() => {
    const onKeyDown = (e) => {
      if (e.ctrlKey && e.shiftKey && (e.key === 'D' || e.key === 'd')) {
        e.preventDefault()
        setDiagOpen(o => !o)
      } else if (e.key === 'Escape') {
        setDiagOpen(false)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  // 再生速度。今の速度は video 要素の defaultPlaybackRate から読む（Player が常に揃えている）
  useEffect(() => {
    const onKeyDown = (e) => {
      if (e.ctrlKey || e.altKey || e.metaKey) return
      const action = RATE_KEYS[e.key]
      if (action === undefined) return
      if (ownsTextKeys(e.target)) return
      e.preventDefault()
      if (e.repeat) return
      const current = videoElRef.current?.defaultPlaybackRate ?? 1
      const next = action === 'reset' ? 1 : stepPlaybackRate(current, action)
      if (next !== current) onPlaybackRateChange(next)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  useEffect(() => {
    let frameSeeking = false
    let frameSeekTimer = 0
    // seeked を待つラッチ。解除されないままだと以後のコマ送り/戻しが
    // すべて無視されるため、読み込み直しやエラーでも必ず解除する。
    const clearFrameSeek = () => {
      frameSeeking = false
      clearTimeout(frameSeekTimer)
    }
    // コマ送りのラッチは本物の video 要素の seeked で解除する（AnimPlayer は stepFrame で別処理）
    const video = videoElRef.current
    video?.addEventListener('seeked', clearFrameSeek)
    video?.addEventListener('emptied', clearFrameSeek)
    video?.addEventListener('error', clearFrameSeek)

    const onKeyDown = (e) => {
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
      if (ownsArrowKeys(e.target)) return
      const media = videoRef.current
      if (!media?.src) return
      e.preventDefault()
      const forward = e.key === 'ArrowRight'
      if (media.paused && media.stepFrame) {
        // アニメーション画像 はフレームの境界が分かっているのでそれを使う
        media.stepFrame(forward ? 1 : -1)
      } else if (media.paused) {
        if (frameSeeking) return
        // メタデータ未取得だと duration が NaN。代入しても seeked は来ない
        if (!Number.isFinite(video.duration)) return
        // ファイルから読んだ値（MP4 / MOV）を優先する。再生前から使え、1コマ間隔の実測より揺れない。
        // 読めない形式は再生中の実測値、それも無ければ 30fps とみなす
        const fps = fileFpsRef.current > 1 ? fileFpsRef.current
          : detectedFpsRef.current > 1 ? detectedFpsRef.current : 30
        const step = 1 / fps
        const target = Math.max(0, Math.min(video.duration, video.currentTime + (forward ? step : -step)))
        // 先頭/終端でクランプされると currentTime が変化せず seeked が飛ばない。
        // ここでラッチすると復帰不能になるので、シーク自体を行わない。
        if (Math.abs(target - video.currentTime) < 1e-6) return
        frameSeeking = true
        // seeked が届かない状況への保険。ラッチが永久に残るのを防ぐ
        frameSeekTimer = setTimeout(() => { frameSeeking = false }, 1000)
        // シークで timeupdate が発火し、SeekBarArea 等が追従する
        video.currentTime = target
      } else {
        if (e.repeat) return
        doZoneSeek(controlSettingsRef.current.arrowSeekSecs, forward)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => {
      window.removeEventListener('keydown', onKeyDown)
      clearTimeout(frameSeekTimer)
      video?.removeEventListener('seeked', clearFrameSeek)
      video?.removeEventListener('emptied', clearFrameSeek)
      video?.removeEventListener('error', clearFrameSeek)
    }
  }, [])
}
