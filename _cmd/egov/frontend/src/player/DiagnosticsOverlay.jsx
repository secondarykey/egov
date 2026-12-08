import { useCallback, useEffect, useState } from 'react'
import { Box, Button, Typography } from '@mui/material'
import { Clipboard } from '@wailsio/runtime'
import { describeElement } from './utils'

// 再生できない環境（特にLinux/WebKitGTK）の切り分け用オーバーレイ。
// devtoolsの無いプロダクションビルドでも Ctrl+Shift+D で開ける。
//
// 「UIは出るのに映像だけ出ない」ときに詰まりうる箇所は3つあり、
// この画面の数値だけでどれかを判別できるようにしてある：
//   1. HTTP取得/CORS  … fetch(Range) の結果と networkState
//   2. デコード        … readyState / videoWidth / currentTime / 2D drawImage
//   3. WebGLへの転送   … webgl の vendor/renderer と frames/renders カウンタ
//
// 「左右キーでのシークが効かなくなる」切り分け用に、seeking・キーの受け先・
// 最後の ←/→ の扱い（useKeyboardShortcuts の lastArrowKeyRef）も出す。
//   ウィンドウにフォーカスが無い → キーがページに届いていない
//   最後の ←/→ が「届かず」      → 範囲ループの印など途中の要素が取った
//   シークしたのに位置が戻る/進まない、seeking=true のまま → 範囲ループかデコーダの停止
//   着地が狙いより手前、または着地1秒後に手前へ戻る → シークの着地点の問題（素材側の可能性）

const NETWORK_STATE = ['EMPTY', 'IDLE', 'LOADING', 'NO_SOURCE']
const READY_STATE   = ['HAVE_NOTHING', 'HAVE_METADATA', 'HAVE_CURRENT_DATA', 'HAVE_FUTURE_DATA', 'HAVE_ENOUGH_DATA']

const CODECS = [
  ['H.264/AAC', 'video/mp4; codecs="avc1.42E01E, mp4a.40.2"'],
  ['H.265',     'video/mp4; codecs="hev1.1.6.L93.B0"'],
  ['VP9',       'video/webm; codecs="vp9"'],
  ['AV1',       'video/mp4; codecs="av01.0.05M.08"'],
]

// WebGLコンテキストからGPU情報を読む。取得できない場合は理由を返す。
function webglInfo(renderer) {
  if (!renderer) return { ok: false, detail: 'renderer なし（初期化失敗）' }
  const gl = renderer.getContext()
  if (!gl) return { ok: false, detail: 'context なし' }
  const dbg = gl.getExtension('WEBGL_debug_renderer_info')
  return {
    ok: true,
    version: gl.getParameter(gl.VERSION),
    vendor:  dbg ? gl.getParameter(dbg.UNMASKED_VENDOR_WEBGL)   : gl.getParameter(gl.VENDOR),
    device:  dbg ? gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER),
    lost:    gl.isContextLost(),
  }
}

// video の現在フレームを2Dキャンバスへ転写して、黒以外の画素があるか調べる。
// WebGL経路と独立にデコード結果を確認でき、CORS汚染は SecurityError で判別できる。
function decodeProbe(video) {
  if (!video || !video.videoWidth) return 'videoWidth=0（フレーム未取得）'
  try {
    const c = document.createElement('canvas')
    c.width = 32
    c.height = 32
    const ctx = c.getContext('2d')
    ctx.drawImage(video, 0, 0, 32, 32)
    const { data } = ctx.getImageData(0, 0, 32, 32)
    let max = 0
    for (let i = 0; i < data.length; i += 4) {
      max = Math.max(max, data[i], data[i + 1], data[i + 2])
    }
    return max === 0 ? 'OK（ただし全画素が黒）' : `OK（最大輝度 ${max}）`
  } catch (err) {
    // CORS失敗でキャンバスが汚染されると getImageData が SecurityError を投げる
    return `失敗: ${err?.name || ''} ${err?.message || err}`
  }
}

// 音声の出力先を切り替えられるか（HTMLMediaElement.setSinkId）の確認。
// Chromium（WebView2）はマイクの許可を得るまで出力先の名前と ID を返さない。
// マイクを開くとOSの「マイク使用中」表示が出るので、開くのはボタンを押したときだけにする。
const shortId = (id) => (id ? id.slice(0, 8) : '(空)')

function audioSupport() {
  const md = navigator.mediaDevices
  return {
    secure:            window.isSecureContext ? 'はい' : 'いいえ',
    mediaDevices:      md ? 'あり' : 'なし（安全なコンテキストでないと無い）',
    setSinkId:         'setSinkId' in HTMLMediaElement.prototype ? 'あり' : 'なし',
    selectAudioOutput: typeof md?.selectAudioOutput === 'function' ? 'あり' : 'なし',
  }
}

async function listAudioOutputs() {
  if (!navigator.mediaDevices?.enumerateDevices) return { devices: [], text: 'enumerateDevices なし' }
  try {
    const devices = (await navigator.mediaDevices.enumerateDevices()).filter(d => d.kind === 'audiooutput')
    const list = devices.map(d => `${d.label || '(名前なし)'} [${shortId(d.deviceId)}]`).join(' , ')
    return { devices, text: `${devices.length}件${list ? ': ' + list : ''}` }
  } catch (err) {
    return { devices: [], text: `失敗: ${err?.name || ''} ${err?.message || err}` }
  }
}

async function micPermissionState() {
  try {
    return (await navigator.permissions.query({ name: 'microphone' })).state
  } catch (err) {
    return `取得不可: ${err?.name || ''} ${err?.message || err}`
  }
}

// 最後の ←/→ の記録（useKeyboardShortcuts）を1行にする
function arrowKeyText(k) {
  if (!k) return '(まだ押されていない)'
  const ago = ((Date.now() - k.at) / 1000).toFixed(1)
  const landed = k.landed ? ` 着地=${k.landed} 着地1秒後=${k.after1s ?? '…'}` : ''
  return `${k.key}${k.repeat ? '(repeat)' : ''} ${ago}秒前 target=${k.target} 結果=${k.result}${landed}`
}

// クリップボードへ書き込む。Wails ランタイム（ネイティブ）を優先する。
// wails://localhost は secure context 扱いにならないことがあり、
// navigator.clipboard が使えない環境があるため。
async function writeClipboard(text) {
  try {
    await Clipboard.SetText(text)
    return true
  } catch { /* ランタイム未使用時などはブラウザAPIへ続行 */ }
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch { /* secure context でない場合は execCommand へ続行 */ }
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity  = '0'
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(ta)
    return ok
  } catch {
    return false
  }
}

export default function DiagnosticsOverlay({ videoRef, rendererRef, frameCountRef, renderCountRef, renderPathRef, lastPlayErrorRef, lastArrowKeyRef, onClose }) {
  const [info, setInfo]   = useState(null)
  const [fetchResult, setFetchResult] = useState('未実行')
  const [copyStatus, setCopyStatus]   = useState('')
  const [frozen,     setFrozen]       = useState(false)
  const [outputs,    setOutputs]      = useState({ devices: [], text: '取得中...' })
  const [micState,   setMicState]     = useState('取得中...')
  const [micTest,    setMicTest]      = useState('未実行')
  const [sinkTest,   setSinkTest]     = useState('未実行')

  const refreshAudio = useCallback(async () => {
    setOutputs(await listAudioOutputs())
    setMicState(await micPermissionState())
  }, [])

  // 出力先の一覧は開いたときと、機器の抜き差しのときに取り直す
  useEffect(() => {
    refreshAudio()
    const md = navigator.mediaDevices
    if (!md?.addEventListener) return undefined
    md.addEventListener('devicechange', refreshAudio)
    return () => md.removeEventListener('devicechange', refreshAudio)
  }, [refreshAudio])

  const runMicTest = async () => {
    if (!navigator.mediaDevices?.getUserMedia) {
      setMicTest('getUserMedia なし')
      return
    }
    setMicTest('実行中...')
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true })
      stream.getTracks().forEach(t => t.stop())
      setMicTest('許可された')
    } catch (err) {
      setMicTest(`失敗: ${err?.name || ''} ${err?.message || err}`)
    }
    refreshAudio()
  }

  // 出力先を実際に切り替える。アプリを再起動するまで、選んだ出力先のまま
  const runSinkTest = async (deviceId, label) => {
    const video = videoRef.current
    if (typeof video?.setSinkId !== 'function') {
      setSinkTest('setSinkId なし')
      return
    }
    try {
      await video.setSinkId(deviceId)
      setSinkTest(`OK: ${label} [${shortId(deviceId)}]`)
    } catch (err) {
      setSinkTest(`失敗: ${label} ${err?.name || ''} ${err?.message || err}`)
    }
  }

  const copyText = async (text) => {
    const ok = await writeClipboard(text)
    setCopyStatus(ok ? 'コピーしました' : 'コピー失敗')
    setTimeout(() => setCopyStatus(''), 2000)
  }

  const collect = useCallback(() => {
    const video = videoRef.current
    const gl    = webglInfo(rendererRef.current)
    setInfo({
      ua: navigator.userAgent,
      webgl: gl.ok
        ? `${gl.vendor} / ${gl.device} / ${gl.version}${gl.lost ? ' ★CONTEXT LOST' : ''}`
        : `利用不可: ${gl.detail}`,
      hasVideoEl: !!video,
      src: video?.src || '(なし)',
      networkState: video ? `${video.networkState} ${NETWORK_STATE[video.networkState] ?? ''}` : '-',
      readyState:   video ? `${video.readyState} ${READY_STATE[video.readyState] ?? ''}` : '-',
      error: video?.error ? `code=${video.error.code} ${video.error.message || ''}` : 'なし',
      size: video ? `${video.videoWidth}x${video.videoHeight}` : '-',
      time: video ? `${video.currentTime.toFixed(2)} / ${Number.isFinite(video.duration) ? video.duration.toFixed(2) : '?'}` : '-',
      playback: video ? `paused=${video.paused} muted=${video.muted} volume=${video.volume}` : '-',
      seeking: video ? String(video.seeking) : '-',
      // オーバーレイのボタンを押すとそこへ移るので、押す前の値を見ること
      focus: `hasFocus=${document.hasFocus()} activeElement=${describeElement(document.activeElement)}`,
      arrowKey: arrowKeyText(lastArrowKeyRef?.current),
      rvfc: typeof videoRef.current?.requestVideoFrameCallback === 'function' ? 'あり' : 'なし',
      renderPath: renderPathRef?.current === 'raf' ? 'requestAnimationFrame' : 'requestVideoFrameCallback',
      frames: `${frameCountRef.current} frames / ${renderCountRef.current} renders`,
      decode: decodeProbe(video),
      codecs: CODECS.map(([label, type]) => `${label}: ${video?.canPlayType(type) || 'no'}`).join(' , '),
      playError: lastPlayErrorRef?.current || 'なし',
      audio: audioSupport(),
      sinkId: video && 'sinkId' in video ? (video.sinkId ? `[${shortId(video.sinkId)}]` : '(既定)') : '-',
    })
  }, [videoRef, rendererRef, frameCountRef, renderCountRef, renderPathRef, lastPlayErrorRef, lastArrowKeyRef])

  // 1秒ごとの自動更新。値を選択・コピーしている最中に書き換わると
  // 選択が外れるため、停止できるようにしてある。
  useEffect(() => {
    collect()
    if (frozen) return undefined
    const id = setInterval(collect, 1000)
    return () => clearInterval(id)
  }, [collect, frozen])

  // ローカルHTTPサーバへの到達性とCORSを、video要素とは独立に確かめる。
  // Rangeを付けるのは実際の再生と同じ経路（206応答）を通すため。
  const runFetchTest = async () => {
    const src = videoRef.current?.src
    if (!src) {
      setFetchResult('src が未設定')
      return
    }
    setFetchResult('実行中...')
    try {
      const res = await fetch(src, { headers: { Range: 'bytes=0-1023' } })
      const buf = await res.arrayBuffer()
      setFetchResult(`status=${res.status} type=${res.type} bytes=${buf.byteLength} content-type=${res.headers.get('content-type') || '-'}`)
    } catch (err) {
      setFetchResult(`失敗（CORS/接続）: ${err?.name || ''} ${err?.message || err}`)
    }
  }

  if (!info) return null

  // key は共有・貼り付け用に ASCII で固定する（label は画面表示用）
  const rows = [
    ['userAgent',    'UserAgent',      info.ua],
    ['webgl',        'WebGL',          info.webgl],
    ['videoElement', 'video要素',      info.hasVideoEl ? 'あり' : 'なし（Three.js初期化失敗）'],
    ['src',          'src',            info.src],
    ['networkState', 'networkState',   info.networkState],
    ['readyState',   'readyState',     info.readyState],
    ['mediaError',   'MediaError',     info.error],
    ['resolution',   '解像度',         info.size],
    ['currentTime',  '再生位置',       info.time],
    ['playbackState','再生状態',       info.playback],
    ['seeking',      'シーク中',       info.seeking],
    ['focus',        'キーの受け先',   info.focus],
    ['lastArrowKey', '最後の←/→',      info.arrowKey],
    ['playError',    'play()拒否理由', info.playError],
    ['rvfc',         'rVFC',           info.rvfc],
    ['renderPath',   '描画経路',       info.renderPath],
    ['renderCounter','描画カウンタ',   info.frames],
    ['decodeProbe',  '2Dデコード確認', info.decode],
    ['canPlayType',  'canPlayType',    info.codecs],
    ['fetchTest',    'HTTP取得テスト', fetchResult],
    ['secureContext',     '安全なコンテキスト', info.audio.secure],
    ['mediaDevices',      'mediaDevices',       info.audio.mediaDevices],
    ['setSinkId',         'setSinkId',          info.audio.setSinkId],
    ['selectAudioOutput', 'selectAudioOutput',  info.audio.selectAudioOutput],
    ['micPermission',     'マイク権限',         micState],
    ['audioOutputs',      '出力先一覧',         outputs.text],
    ['currentSink',       '現在の出力先',       info.sinkId],
    ['micTest',           'マイク許可テスト',   micTest],
    ['sinkTest',          '出力切替テスト',     sinkTest],
  ]

  const asText = rows.map(([key, , value]) => `${key}=${value}`).join('\n')

  return (
    <Box sx={{
      position: 'absolute', inset: 0, zIndex: 40,
      bgcolor: 'rgba(0,0,0,0.88)', color: 'white',
      overflow: 'auto', p: 2,
      fontFamily: 'monospace', fontSize: 12,
    }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1.5 }}>
        <Typography sx={{ fontSize: 16, fontWeight: 'bold', flexGrow: 1 }}>
          Diagnostics
        </Typography>
        <Button size="small" variant="outlined" onClick={runFetchTest}>HTTP取得テスト</Button>
        <Button size="small" variant="outlined" onClick={runMicTest}>マイク許可テスト</Button>
        <Button size="small" variant="outlined" onClick={() => setFrozen(f => !f)}>
          {frozen ? '更新再開' : '更新停止'}
        </Button>
        <Button size="small" variant="outlined" onClick={() => copyText(asText)}>
          {copyStatus || 'コピー'}
        </Button>
        <Button size="small" variant="outlined" onClick={onClose}>閉じる (Esc)</Button>
      </Box>
      <Box component="table" sx={{ borderCollapse: 'collapse', width: '100%' }}>
        <tbody>
          {rows.map(([key, label, value]) => (
            <tr key={key}>
              <Box component="td" sx={{
                verticalAlign: 'top', pr: 2, py: 0.4, whiteSpace: 'nowrap',
                color: 'rgba(255,255,255,0.55)', borderBottom: '1px solid rgba(255,255,255,0.08)',
              }}>{label}</Box>
              <Box component="td" sx={{
                py: 0.4, wordBreak: 'break-all',
                borderBottom: '1px solid rgba(255,255,255,0.08)',
              }}>{value}</Box>
            </tr>
          ))}
        </tbody>
      </Box>

      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1, mt: 1.5 }}>
        <Typography sx={{ fontSize: 12, fontFamily: 'monospace', color: 'rgba(255,255,255,0.55)' }}>
          出力切替
        </Typography>
        <Button size="small" variant="outlined" onClick={() => runSinkTest('', '(既定)')}>(既定)</Button>
        {outputs.devices.map((d, i) => (
          <Button key={`${d.deviceId}-${i}`} size="small" variant="outlined"
            onClick={() => runSinkTest(d.deviceId, d.label || '(名前なし)')}>
            {d.label || `(名前なし) [${shortId(d.deviceId)}]`}
          </Button>
        ))}
      </Box>

      {/* クリップボードが使えない環境でも手動で選択・コピーできるようにしておく */}
      <Box
        component="textarea"
        readOnly
        value={asText}
        onFocus={(e) => e.target.select()}
        sx={{
          mt: 1.5, width: '100%', minHeight: 120,
          bgcolor: 'rgba(255,255,255,0.06)', color: 'rgba(255,255,255,0.75)',
          border: '1px solid rgba(255,255,255,0.15)', borderRadius: 1,
          fontFamily: 'monospace', fontSize: 11, p: 1, resize: 'vertical',
        }}
      />
    </Box>
  )
}
