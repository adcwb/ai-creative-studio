import { useEffect, useRef } from 'react'
import { useParams, useSearchParams } from 'react-router-dom'
import { useI18n } from '../../i18n'

/**
 * Chromeless full-viewport broadcast stage designed for OBS Browser Source capture.
 */
export function ObsCleanStagePage() {
  const { t } = useI18n()
  const { sessionId = 'live_default' } = useParams()
  const [searchParams] = useSearchParams()
  const darkBg = searchParams.get('bg') === 'dark'
  const canvasRef = useRef<HTMLCanvasElement | null>(null)

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    ctx.fillStyle = darkBg ? '#0b1220' : '#00b140'
    ctx.fillRect(0, 0, canvas.width, canvas.height)

    // Avatar silhouette frame & live broadcast stage guide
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

    ctx.fillStyle = '#10b981'
    ctx.fillRect(canvas.width / 2 - 160, canvas.height - 96, 320, 12)
  }, [darkBg, sessionId])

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
        AI GENERATED · COMPLIANCE WATERMARK
      </div>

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
