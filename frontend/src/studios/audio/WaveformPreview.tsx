import { useEffect, useMemo, useRef, useState } from 'react'
import { isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import { StudioButton } from '../../design-system/components/StudioButton'
import { useI18n } from '../../i18n'

interface WaveformPreviewProps {
  seed: string
  audioUrl?: string
  durationMs?: number
}

const BAR_COUNT = 48

function buildWaveformAmplitudes(seed: string): number[] {
  let hash = 2166136261
  for (let i = 0; i < seed.length; i += 1) {
    hash ^= seed.charCodeAt(i)
    hash = Math.imul(hash, 16777619)
  }
  const bars: number[] = []
  for (let i = 0; i < BAR_COUNT; i += 1) {
    hash ^= (i + 1) * 2654435761
    hash = Math.imul(hash, 16777619)
    const normalized = ((hash >>> 0) % 75) / 100 + 0.2
    bars.push(normalized)
  }
  return bars
}

/**
 * Renders a deterministic 48-bar audio waveform canvas with optional WebAudio or HTML5 Audio playback.
 */
export function WaveformPreview({ seed, audioUrl }: WaveformPreviewProps) {
  const { t } = useI18n()
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const audioRef = useRef<HTMLAudioElement | null>(null)
  const timerRef = useRef<number | null>(null)
  const [playing, setPlaying] = useState(false)
  const [playError, setPlayError] = useState('')

  const bars = useMemo(() => buildWaveformAmplitudes(seed || 'voice_default'), [seed])
  const resolvedUrl = resolveMediaUrl(audioUrl)
  const isDirectPlayableUrl = Boolean(audioUrl && isRenderableMediaUrl(audioUrl) && resolvedUrl)

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    ctx.clearRect(0, 0, canvas.width, canvas.height)
    const step = canvas.width / BAR_COUNT
    const barWidth = Math.max(2, step - 2)
    ctx.fillStyle = playing ? '#10b981' : '#38bdf8'

    bars.forEach((amp, index) => {
      const barHeight = Math.max(4, Math.round(amp * (canvas.height - 6)))
      const x = Math.round(index * step)
      const y = Math.round((canvas.height - barHeight) / 2)
      ctx.fillRect(x, y, barWidth, barHeight)
    })
  }, [bars, playing])

  const stopPlayback = () => {
    if (timerRef.current !== null && typeof window !== 'undefined') {
      window.clearTimeout(timerRef.current)
      timerRef.current = null
    }
    if (audioRef.current) {
      audioRef.current.pause()
      audioRef.current = null
    }
    setPlaying(false)
  }

  useEffect(() => stopPlayback, [])

  const togglePlayback = () => {
    if (playing) {
      stopPlayback()
      return
    }
    if (!isDirectPlayableUrl || typeof Audio === 'undefined') {
      setPlayError(t('暂无可播放音频，请先合成配音'))
      return
    }
    setPlayError('')
    setPlaying(true)
    const audio = new Audio(resolvedUrl)
    audio.crossOrigin = 'use-credentials'
    audioRef.current = audio
    audio.onended = () => setPlaying(false)
    audio.onerror = () => {
      setPlaying(false)
      setPlayError(t('音频加载失败'))
    }
    void audio.play().catch(() => {
      setPlaying(false)
      setPlayError(t('浏览器阻止播放或音频格式不可用'))
    })
  }

  return (
    <div
      style={{
        display: 'flex',
        flexWrap: 'wrap',
        alignItems: 'center',
        gap: 10,
        padding: '6px 8px',
        borderRadius: 6,
        background: 'var(--studio-canvas)',
        border: '1px solid var(--studio-hairline)',
      }}
    >
      <canvas
        ref={canvasRef}
        data-testid="audio-waveform-canvas"
        width={320}
        height={44}
        style={{ width: 220, height: 34, display: 'block' }}
      />
      <StudioButton size="small" disabled={!isDirectPlayableUrl} onClick={togglePlayback}>
        {playing ? t('停止试听') : t('试听波形')}
      </StudioButton>
      {!isDirectPlayableUrl && (
        <span style={{ fontSize: 11, color: 'var(--studio-muted)' }}>
          {t('待合成真实音频后可试听')}
        </span>
      )}
      {playError && (
        <span style={{ fontSize: 11, color: 'var(--studio-danger)' }}>
          {playError}
        </span>
      )}
    </div>
  )
}
