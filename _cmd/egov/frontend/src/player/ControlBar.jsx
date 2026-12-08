import { useRef, useState } from 'react'
import { Box, Collapse, IconButton, Menu, MenuItem, Slider, Stack, Tooltip, Typography } from '@mui/material'
import CheckIcon          from '@mui/icons-material/Check'
import PlayArrowIcon      from '@mui/icons-material/PlayArrow'
import PauseIcon          from '@mui/icons-material/Pause'
import VolumeUpIcon       from '@mui/icons-material/VolumeUp'
import VolumeOffIcon      from '@mui/icons-material/VolumeOff'
import FullscreenIcon     from '@mui/icons-material/Fullscreen'
import FullscreenExitIcon from '@mui/icons-material/FullscreenExit'
import RepeatIcon         from '@mui/icons-material/Repeat'
import LinearScaleIcon    from '@mui/icons-material/LinearScale'
import HeadphonesIcon     from '@mui/icons-material/Headphones'
import { useTranslation } from 'react-i18next'
import SeekBarArea from './SeekBarArea'
import VideoInfoPanel from './VideoInfoPanel'
import TimeDisplay from './TimeDisplay'
import { PLAYBACK_RATES, barStyle, blurFocusWithin } from './utils'


// 下部コントロールバー（シークバー・再生操作・音量・ファイル名・全画面）。
export default function ControlBar({
  showUI, image, silent, video, duration, paused, onPlayPause,
  muted, onMuteToggle, volume, onVolumeChange, onVolumeCommitted,
  fileName, filePath, fileFps, fullscreen, onFullscreenToggle,
  loop, onLoopToggle, playbackRate, onPlaybackRateChange, rangeLoop, onRangeLoopToggle, activeColor,
  thumbVideoRef, thumbCanvasRef, thumbEnabledRef, modeRef, vrStartRef,
  rangeRef, audioOutput,
}) {
  const { t } = useTranslation()
  const volumeRef = useRef(null)

  return (
    <Box sx={{
      ...barStyle,
      position: 'absolute', bottom: 0, left: 0, right: 0,
      px: 2, pt: 2, pb: 1,
      opacity: showUI ? 1 : 0,
      pointerEvents: showUI ? 'auto' : 'none',
    }}>
      {/* 静止画のときは再生系（シーク・再生・音量・ループ）を出さない */}
      {!image && (<>
      <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
        <SeekBarArea
          video={video}
          thumbVideoRef={thumbVideoRef}
          thumbCanvasRef={thumbCanvasRef}
          thumbEnabledRef={thumbEnabledRef}
          modeRef={modeRef}
          vrStartRef={vrStartRef}
          duration={duration}
          activeColor={activeColor}
          rangeLoop={rangeLoop}
          visible={showUI}
          rangeRef={rangeRef}
        />
      </Stack>
      <Collapse in={rangeLoop}>
        <Box sx={{ mt: 0.25, height: 16 }} />
      </Collapse>
      </>)}
      <Stack direction="row" sx={{ alignItems: 'center', mt: image ? 0 : 1 }} spacing={1}>
        {!image && (<>
        <IconButton onClick={onPlayPause} sx={{ color: 'white', width: 36, height: 36 }}>
          {paused ? <PlayArrowIcon sx={{ fontSize: 28 }} /> : <PauseIcon sx={{ fontSize: 28 }} />}
        </IconButton>
        <TimeDisplay video={video} duration={duration} visible={showUI} />
        {/* 音声の無い素材（アニメーション画像）では音量を出さない */}
        {!silent && (<>
        <IconButton onClick={onMuteToggle} sx={{ color: muted ? 'rgba(255,255,255,0.3)' : 'white', width: 28, height: 28, ml: '20px !important' }}>
          {muted ? <VolumeOffIcon /> : <VolumeUpIcon />}
        </IconButton>
        <Slider
          ref={volumeRef}
          size="small"
          min={0} max={1} step={0.01}
          value={volume}
          onChange={onVolumeChange}
          onChangeCommitted={(e, v) => {
            // マウスで触り終えたらフォーカスを外す。残ると ←/→ で音量も変わってしまう。
            // キー操作（Tab で来たとき）はそのまま音量の操作として残す
            if (e?.type !== 'keydown') blurFocusWithin(volumeRef.current)
            onVolumeCommitted(e, v)
          }}
          valueLabelDisplay="auto"
          valueLabelFormat={v => `${Math.round(v * 100)}%`}
          sx={{
            color: muted ? 'rgba(255,255,255,0.3)' : 'white', width: 160, py: '10px',
            mr: audioOutput ? undefined : '20px !important',
            '& .MuiSlider-track': { height: 9, border: 'none' },
            '& .MuiSlider-rail':  { height: 9 },
            '& .MuiSlider-thumb': { width: 16, height: 16 },
          }}
        />
        {audioOutput && <AudioOutputButton {...audioOutput} activeColor={activeColor} />}
        </>)}
        </>)}
        <Typography noWrap sx={{
          flex: 1, fontSize: '1.2rem', lineHeight: 1,
          color: 'rgba(255,255,255,0.6)',
          userSelect: 'none', ml: '20px', minWidth: 0,
        }}>
          {fileName}
        </Typography>
        {!image && (<>
        <VideoInfoPanel video={video} duration={duration} fileName={fileName} filePath={filePath} fileFps={fileFps} />
        <PlaybackRateButton rate={playbackRate} onChange={onPlaybackRateChange} activeColor={activeColor} />
        <Tooltip title={loop ? t('controls.loopOn') : t('controls.loopOff')} placement="top">
          <IconButton onClick={onLoopToggle} sx={{ color: loop ? activeColor : 'rgba(255,255,255,0.3)', width: 28, height: 28 }}>
            <RepeatIcon fontSize="small" />
          </IconButton>
        </Tooltip>
        <Tooltip title={rangeLoop ? t('controls.rangeLoopOn') : t('controls.rangeLoopOff')} placement="top">
          <IconButton onClick={onRangeLoopToggle} sx={{ color: rangeLoop ? activeColor : 'rgba(255,255,255,0.3)', width: 28, height: 28 }}>
            <LinearScaleIcon fontSize="small" />
          </IconButton>
        </Tooltip>
        </>)}
        <Tooltip title={fullscreen ? t('controls.exitFullscreen') : t('controls.fullscreen')} placement="top">
          <IconButton onClick={onFullscreenToggle} sx={{ color: 'white', width: 28, height: 28, ml: '20px !important' }}>
            {fullscreen
              ? <FullscreenExitIcon fontSize="small" />
              : <FullscreenIcon    fontSize="small" />
            }
          </IconButton>
        </Tooltip>
      </Stack>
    </Box>
  )
}

// 下部バーのボタンから上に開く一覧の共通設定
const menuProps = {
  anchorOrigin:    { vertical: 'top',    horizontal: 'center' },
  transformOrigin: { vertical: 'bottom', horizontal: 'center' },
  slotProps: {
    paper: {
      sx: {
        ...barStyle,
        backgroundImage: 'none',
        border: '1px solid rgba(255,255,255,0.15)',
        borderRadius: 2,
      },
    },
  },
}

// 音声の出力先のボタン（Windows のみ）。押すと上に出力先の一覧が開く。既定以外のときは強調色で出す
function AudioOutputButton({ outputs, activeId, onOpen, onSelect, activeColor }) {
  const { t } = useTranslation()
  const [anchorEl, setAnchorEl] = useState(null)
  const open = Boolean(anchorEl)
  const items = [{ id: '', label: t('controls.audioOutputDefault') }, ...outputs]

  return (
    <>
      <Tooltip title={t('controls.audioOutput')} placement="top">
        <IconButton
          onClick={e => {
            if (open) { setAnchorEl(null); return }
            setAnchorEl(e.currentTarget)
            onOpen()
          }}
          sx={{
            color: activeId ? activeColor : open ? 'white' : 'rgba(255,255,255,0.3)',
            width: 28, height: 28, mr: '20px !important',
          }}
        >
          <HeadphonesIcon fontSize="small" />
        </IconButton>
      </Tooltip>
      <Menu open={open} anchorEl={anchorEl} onClose={() => setAnchorEl(null)} {...menuProps}>
        {items.map(o => (
          <MenuItem
            key={o.id || 'default'}
            selected={o.id === activeId}
            onClick={() => { setAnchorEl(null); onSelect(o) }}
            sx={{ fontSize: '0.9rem', justifyContent: 'space-between', gap: 1.5 }}
          >
            {o.label}
            <CheckIcon fontSize="small" sx={{ visibility: o.id === activeId ? 'visible' : 'hidden' }} />
          </MenuItem>
        ))}
      </Menu>
    </>
  )
}

// 再生速度のボタン。押すと上に速度の一覧が開く。等速以外のときは強調色で出す
function PlaybackRateButton({ rate, onChange, activeColor }) {
  const { t } = useTranslation()
  const [anchorEl, setAnchorEl] = useState(null)
  const open = Boolean(anchorEl)

  return (
    <>
      <Tooltip title={t('controls.playbackRate')} placement="top">
        <IconButton
          onClick={e => setAnchorEl(open ? null : e.currentTarget)}
          sx={{
            color: rate !== 1 ? activeColor : open ? 'white' : 'rgba(255,255,255,0.3)',
            height: 28, minWidth: 40, px: 0.5, borderRadius: 1,
          }}
        >
          <Typography sx={{ fontSize: '0.85rem', fontWeight: 600, lineHeight: 1 }}>{rate}×</Typography>
        </IconButton>
      </Tooltip>
      <Menu open={open} anchorEl={anchorEl} onClose={() => setAnchorEl(null)} {...menuProps}>
        {PLAYBACK_RATES.map(r => (
          <MenuItem
            key={r}
            selected={r === rate}
            onClick={() => { setAnchorEl(null); onChange(r) }}
            sx={{ fontSize: '0.9rem', minWidth: 72, justifyContent: 'space-between', gap: 1.5 }}
          >
            {r}×
            <CheckIcon fontSize="small" sx={{ visibility: r === rate ? 'visible' : 'hidden' }} />
          </MenuItem>
        ))}
      </Menu>
    </>
  )
}
