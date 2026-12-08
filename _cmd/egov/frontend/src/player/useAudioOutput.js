import { useEffect, useRef, useState } from 'react'
import { UpdateAudioOutput } from '../../bindings/egov/api'

// 音声の出力先の切り替え（Windows のみ）。WebView2 の setSinkId で本物の <video> の出力先を変える。
// macOS（WKWebView）は mediaDevices が無く一覧が取れず、Linux（WebKitGTK）は setSinkId が無い。
//
// 出力先の名前と ID は、マイクの許可を得るまで返ってこない。許可を得るには getUserMedia で
// 一瞬マイクを開くしかなく、OS の「マイク使用中」表示が出る。そこで開くのは
// 「一覧を開いたとき」と「既定以外を保存しているときの起動時」だけにする。
export const AUDIO_OUTPUT_SUPPORTED =
  navigator.userAgent.includes('Windows') &&
  'setSinkId' in HTMLMediaElement.prototype &&
  typeof navigator.mediaDevices?.enumerateDevices === 'function'

// Chromium が一覧に混ぜる仮の項目（既定・通信用の既定）。既定はこちらで別に出す
const PSEUDO_IDS = new Set(['default', 'communications'])

async function enumerateOutputs() {
  try {
    return (await navigator.mediaDevices.enumerateDevices()).filter(d => d.kind === 'audiooutput')
  } catch {
    return []
  }
}

// 名前つきの出力先一覧。名前が取れていなければ、askPermission のときだけマイクの許可を得て取り直す
async function listOutputs(askPermission) {
  let devices = await enumerateOutputs()
  // 許可が無いと、名前の無い項目だけか、項目そのものが返らない
  if (askPermission && !devices.some(d => d.label)) {
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true })
      stream.getTracks().forEach(t => t.stop())
    } catch { /* マイクが無い・拒否された。名前の無いまま返す */ }
    devices = await enumerateOutputs()
  }
  return devices
    .filter(d => d.label && !PSEUDO_IDS.has(d.deviceId))
    .map(d => ({ id: d.deviceId, label: d.label }))
}

// wanted（{ id, label }）を出力先一覧から探す。ID が変わっていたら名前で探す
const findOutput = (outputs, wanted) =>
  outputs.find(o => o.id === wanted.id) || outputs.find(o => o.label === wanted.label)

export default function useAudioOutput({ videoElRef }) {
  const [outputs,  setOutputs]  = useState([])
  // 今鳴っている出力先の ID（'' は既定）
  const [activeId, setActiveId] = useState('')
  // ユーザーが選んだ出力先。抜かれている間も覚えておき、挿し直されたら戻す
  const wantedRef = useRef({ id: '', label: '' })

  // wanted を video 要素へ反映する。見つからなければ既定で鳴らす
  const apply = async (askPermission) => {
    const el = videoElRef.current
    if (!AUDIO_OUTPUT_SUPPORTED || !el) return
    const wanted = wantedRef.current
    let target = ''
    if (wanted.id) {
      const list = await listOutputs(askPermission)
      if (wantedRef.current !== wanted) return   // 待っている間に選び直された
      target = findOutput(list, wanted)?.id ?? ''
    }
    try {
      if (el.sinkId !== target) await el.setSinkId(target)
    } catch {
      target = ''
      await el.setSinkId('').catch(() => {})
    }
    setActiveId(target)
  }

  // 機器の抜き差し: 選んだ出力先が消えたら既定へ、戻ってきたらそちらへ
  useEffect(() => {
    if (!AUDIO_OUTPUT_SUPPORTED) return undefined
    const md = navigator.mediaDevices
    const onChange = () => { if (wantedRef.current.id) apply(false) }
    md.addEventListener('devicechange', onChange)
    return () => md.removeEventListener('devicechange', onChange)
    // apply は ref と setter しか読まないので、初回のものを使い続けてよい
  }, [])

  // 起動時に設定の出力先を戻す
  const restoreAudioOutput = (playback) => {
    wantedRef.current = { id: playback.audioOutputId, label: playback.audioOutputLabel }
    if (wantedRef.current.id) apply(true)
  }

  // 一覧を開いたとき
  const refreshAudioOutputs = async () => {
    setOutputs(await listOutputs(true))
  }

  // 一覧から選んだとき（id が '' なら既定）
  const selectAudioOutput = (output) => {
    wantedRef.current = output
    apply(false)
    UpdateAudioOutput(output.id, output.label)
  }

  return { outputs, activeId, restoreAudioOutput, refreshAudioOutputs, selectAudioOutput }
}
