import { useEffect, useRef } from 'react'
import { describeElement } from './utils'

// ウィンドウ全体のキー操作。
//   Ctrl+Shift+D … 診断オーバーレイの開閉（Escape で閉じる）
//   ← / →       … 再生中はシーク（設定 arrowSeekSecs）、一時停止中はコマ送り/戻し
//
// どちらもマウント時に一度だけ登録する。最新の値は ref から読み、渡された関数
// （doZoneSeek・setDiagOpen）は初回のものを持ち続ける。依存配列に足すと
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

// 返り値の lastArrowKeyRef は、最後の ←/→ がどう扱われたかの記録（診断オーバーレイが読む）。
// 「左右キーが効かなくなる」ときに、キーが届いていないのか、届いて無視したのか、
// シークしたのに位置が進まないのかを見分けるために常に取っておく。
export default function useKeyboardShortcuts({ videoRef, videoElRef, detectedFpsRef, controlSettingsRef, doZoneSeek, setDiagOpen }) {
  const lastArrowKeyRef = useRef(null)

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

    // キャプチャ段で先に記録しておく。範囲ループの印などが stopPropagation すると
    // 下の onKeyDown まで届かないので、結果は「届かず」のまま残る。
    const onKeyDownCapture = (e) => {
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
      lastArrowKeyRef.current = {
        at: Date.now(),
        key: e.key === 'ArrowRight' ? '→' : '←',
        repeat: e.repeat,
        target: describeElement(e.target),
        result: '届かず（途中の要素が止めた）',
      }
    }
    const note = (result) => {
      if (lastArrowKeyRef.current) lastArrowKeyRef.current.result = result
    }
    const fmtT = (t) => (Number.isFinite(t) ? t.toFixed(2) : String(t))

    const onKeyDown = (e) => {
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
      if (ownsArrowKeys(e.target)) { note('譲った（フォーカス中の部品が使う）'); return }
      const media = videoRef.current
      if (!media?.src) { note('無視（src なし）'); return }
      e.preventDefault()
      const forward = e.key === 'ArrowRight'
      if (media.paused && media.stepFrame) {
        // アニメーション画像 はフレームの境界が分かっているのでそれを使う
        media.stepFrame(forward ? 1 : -1)
        note('コマ送り（アニメーション画像）')
      } else if (media.paused) {
        if (frameSeeking) { note('無視（前のコマ送りの seeked 待ち）'); return }
        // メタデータ未取得だと duration が NaN。代入しても seeked は来ない
        if (!Number.isFinite(video.duration)) { note('無視（duration が未取得）'); return }
        const fps = detectedFpsRef.current > 1 ? detectedFpsRef.current : 30
        const step = 1 / fps
        const target = Math.max(0, Math.min(video.duration, video.currentTime + (forward ? step : -step)))
        // 先頭/終端でクランプされると currentTime が変化せず seeked が飛ばない。
        // ここでラッチすると復帰不能になるので、シーク自体を行わない。
        if (Math.abs(target - video.currentTime) < 1e-6) { note('無視（先頭/終端）'); return }
        frameSeeking = true
        // seeked が届かない状況への保険。ラッチが永久に残るのを防ぐ
        frameSeekTimer = setTimeout(() => { frameSeeking = false }, 1000)
        const from = video.currentTime
        // シークで timeupdate が発火し、SeekBarArea 等が追従する
        video.currentTime = target
        note(`コマ送り ${fmtT(from)} → ${fmtT(target)}`)
      } else {
        if (e.repeat) { note('無視（キーリピート）'); return }
        const from = media.currentTime
        const wasSeeking = media.seeking
        try {
          doZoneSeek(controlSettingsRef.current.arrowSeekSecs, forward)
        } catch (err) {
          // duration が NaN のときなどは currentTime への代入が例外になる
          note(`失敗 ${fmtT(from)}: ${err?.name || ''} ${err?.message || err}`)
          return
        }
        note(`シーク ${fmtT(from)} → ${fmtT(media.currentTime)}（押す前の seeking=${wasSeeking}）`)
        // 狙った位置に着地したか、着地後に手前へ戻されていないかを残す。
        // 押すたびに記録は作り直すので、前の押下の seeked は古い記録にだけ書き込む。
        const rec = lastArrowKeyRef.current
        const onLanded = () => {
          rec.landed = `${fmtT(media.currentTime)}（${Date.now() - rec.at}ms）`
          setTimeout(() => { rec.after1s = fmtT(media.currentTime) }, 1000)
        }
        media.addEventListener('seeked', onLanded, { once: true })
      }
    }
    window.addEventListener('keydown', onKeyDownCapture, true)
    window.addEventListener('keydown', onKeyDown)
    return () => {
      window.removeEventListener('keydown', onKeyDownCapture, true)
      window.removeEventListener('keydown', onKeyDown)
      clearTimeout(frameSeekTimer)
      video?.removeEventListener('seeked', clearFrameSeek)
      video?.removeEventListener('emptied', clearFrameSeek)
      video?.removeEventListener('error', clearFrameSeek)
    }
  }, [])

  return { lastArrowKeyRef }
}
