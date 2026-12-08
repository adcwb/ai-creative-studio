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
export function WaveformPreview({ seed, audioUrl, durationMs = 2400 }: WaveformPreviewProps) {
  const { t } = useI18n()
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const audioRef = useRef<HTMLAudioElement | null>(null)
  const ctxRef = useRef<AudioContext | null>(null)
  const oscRef = useRef<OscillatorNode | null>(null)
  const timerRef = useRef<number | null>(null)
  const [playing, setPlaying] = useState(false)

  const bars = useMemo(() => buildWaveformAmplitudes(seed || 'voice_default'), [seed])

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
    try {
      oscRef.current?.stop()
    } catch {
      // ignore stopped oscillator
    }
    oscRef.current = null
    if (ctxRef.current) {
      void ctxRef.current.close().catch(() => {})
      ctxRef.current = null
    }
    setPlaying(false)
  }

  useEffect(() => stopPlayback, [])

  const togglePlayback = () => {
    if (playing) {
      stopPlayback()
      return
    }
    setPlaying(true)

    const resolvedUrl = resolveMediaUrl(audioUrl)
    const isDirectPlayableUrl = isRenderableMediaUrl(audioUrl) && Boolean(resolvedUrl)

    if (isDirectPlayableUrl && typeof Audio !== 'undefined') {
      const audio = new Audio(resolvedUrl)
      audio.crossOrigin = 'use-credentials'
      audioRef.current = audio
      audio.onended = () => setPlaying(false)
      void audio.play().catch(() => {
        setPlaying(false)
      })
      return
    }

    const AudioCtx =
      typeof globalThis !== 'undefined'
        ? (globalThis as { AudioContext?: typeof AudioContext }).AudioContext
        : undefined
    if (AudioCtx) {
      try {
        const audioCtx = new AudioCtx()
        const osc = audioCtx.createOscillator()
        const gain = audioCtx.createGain()
        osc.type = 'triangle'
        osc.frequency.value = 330
        gain.gain.value = 0.04
        osc.connect(gain)
        gain.connect(audioCtx.destination)
        osc.start()
        ctxRef.current = audioCtx
        oscRef.current = osc
      } catch {
        // ignore audio hardware errors in constrained headless environments
      }
    }

    if (typeof window !== 'undefined') {
      timerRef.current = window.setTimeout(() => {
        stopPlayback()
      }, Math.min(3000, Math.max(600, durationMs)))
    }
  }

  return (
    <div
      style={{
        display: 'flex',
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
        style={{ width: 240, height: 34, display: 'block' }}
      />
      <StudioButton size="small" onClick={togglePlayback}>
        {playing ? t('停止试听') : t('试听波形')}
      </StudioButton>
    </div>
  )
}
