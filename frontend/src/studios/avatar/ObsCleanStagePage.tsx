import { useEffect, useRef, useState } from 'react'
import { useParams, useSearchParams } from 'react-router-dom'
import { isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import { useI18n } from '../../i18n'

interface ObsLivePayload {
  portraitUrl?: string
  scriptText?: string
  takeover?: boolean
  updatedAt?: string
}

function readStoredObsState(sessionId: string): ObsLivePayload {
  try {
    const raw = window.localStorage.getItem(`studio.obs.state.${sessionId}`)
    if (raw) return JSON.parse(raw) as ObsLivePayload
  } catch {
    // ignore unavailable localStorage
  }
  return {}
}

/**
 * Chromeless full-viewport broadcast stage designed for OBS Browser Source capture.
 * Subscribes to BroadcastChannel / localStorage live updates from AvatarStudioPage.
 */
export function ObsCleanStagePage() {
  const { t } = useI18n()
  const { sessionId = 'live_default' } = useParams()
  const [searchParams] = useSearchParams()
  const darkBg = searchParams.get('bg') === 'dark'
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const [liveState, setLiveState] = useState<ObsLivePayload>(() => readStoredObsState(sessionId))

  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.key === `studio.obs.state.${sessionId}` && event.newValue) {
        try {
          setLiveState(JSON.parse(event.newValue) as ObsLivePayload)
        } catch {
          // ignore malformed payload
        }
      }
    }
    window.addEventListener('storage', onStorage)
    let channel: BroadcastChannel | null = null
    if (typeof BroadcastChannel !== 'undefined') {
      channel = new BroadcastChannel(`studio-obs-${sessionId}`)
      channel.onmessage = (ev) => {
        if (ev.data && typeof ev.data === 'object') {
          setLiveState(ev.data as ObsLivePayload)
        }
      }
    }
    return () => {
      window.removeEventListener('storage', onStorage)
      channel?.close()
    }
  }, [sessionId])

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    ctx.fillStyle = darkBg ? '#0b1220' : '#00b140'
    ctx.fillRect(0, 0, canvas.width, canvas.height)

    // Avatar silhouette guide when no live portrait image is pushed
    ctx.fillStyle = 'rgba(15, 23, 42, 0.72)'
    ctx.beginPath()
    ctx.arc(canvas.width / 2, canvas.height / 2 - 40, 120, 0, Math.PI * 2)
    ctx.fill()

    ctx.fillStyle = 'rgba(15, 23, 42, 0.72)'
    ctx.fillRect(canvas.width / 2 - 180, canvas.height / 2 + 100, 360, 150)

    ctx.fillStyle = '#e2e8f0'
    ctx.font = 'bold 26px sans-serif'
    ctx.textAlign = 'center'
    ctx.fillText(`OBS CLEAN STAGE · ${sessionId}`, canvas.width / 2, 72)

    ctx.fillStyle = liveState.takeover ? '#f59e0b' : '#10b981'
    ctx.fillRect(canvas.width / 2 - 160, canvas.height - 96, 320, 12)
  }, [darkBg, liveState.takeover, sessionId])

  const hasPortrait = Boolean(liveState.portraitUrl && isRenderableMediaUrl(liveState.portraitUrl))

  return (
    <div
      data-testid="obs-clean-stage"
      style={{
        minHeight: '100vh',
        width: '100vw',
        margin: 0,
        padding: 0,
        position: 'relative',
        overflow: 'hidden',
        background: darkBg ? '#0b1220' : '#00b140',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
      }}
    >
      <canvas
        ref={canvasRef}
        data-testid="obs-clean-canvas"
        width={1280}
        height={720}
        style={{ width: '100%', height: '100%', maxHeight: '100vh', objectFit: 'contain' }}
      />

      {hasPortrait && (
        <img
          src={resolveMediaUrl(liveState.portraitUrl!)}
          alt="Avatar live feed"
          style={{
            position: 'fixed',
            bottom: 84,
            left: '50%',
            transform: 'translateX(-50%)',
            maxHeight: '68vh',
            maxWidth: '60vw',
            objectFit: 'contain',
            borderRadius: 12,
          }}
        />
      )}

      <div
        style={{
          position: 'fixed',
          top: 16,
          right: 20,
          padding: '6px 12px',
          borderRadius: 6,
          background: 'rgba(15, 23, 42, 0.82)',
          color: '#fbbf24',
          fontSize: 12,
          fontWeight: 700,
          letterSpacing: '0.06em',
        }}
      >
        {liveState.takeover ? 'HUMAN TAKEOVER · AI WATERMARK' : 'AI GENERATED · COMPLIANCE WATERMARK'}
      </div>

      {liveState.scriptText && (
        <div
          style={{
            position: 'fixed',
            bottom: 72,
            left: '50%',
            transform: 'translateX(-50%)',
            maxWidth: '78vw',
            padding: '10px 20px',
            borderRadius: 8,
            background: 'rgba(15, 23, 42, 0.88)',
            color: '#ffffff',
            fontSize: 20,
            textAlign: 'center',
          }}
        >
          {liveState.scriptText}
        </div>
      )}

      <div
        style={{
          position: 'fixed',
          bottom: 24,
          left: '50%',
          transform: 'translateX(-50%)',
          padding: '8px 18px',
          borderRadius: 8,
          background: 'rgba(15, 23, 42, 0.85)',
          color: '#f8fafc',
          fontSize: 14,
        }}
      >
        {`${t('OBS 浏览器纯净源 (防风控推荐)')} · ${sessionId}`}
      </div>
    </div>
  )
}
