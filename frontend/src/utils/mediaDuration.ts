import { isRenderableMediaUrl, resolveMediaUrl } from '../api'

export function normalizeDurationMS(value: unknown): number | undefined {
  const num = typeof value === 'number' ? value : typeof value === 'string' ? Number(value) : NaN
  if (!Number.isFinite(num) || num <= 0) return undefined
  return Math.max(200, Math.round(num))
}

export async function resolveAudioDurationMS(
  url?: string,
  hintedDurationMS?: number,
  fallbackMS = 2500,
): Promise<number> {
  const hinted = normalizeDurationMS(hintedDurationMS)
  if (hinted !== undefined) return hinted
  if (!url || !isRenderableMediaUrl(url) || typeof Audio === 'undefined') {
    return fallbackMS
  }
  return new Promise<number>((resolve) => {
    const audio = new Audio()
    let settled = false
    const finish = (ms: number) => {
      if (settled) return
      settled = true
      window.clearTimeout(timer)
      audio.onloadedmetadata = null
      audio.onerror = null
      audio.src = ''
      resolve(ms)
    }
    const timer = window.setTimeout(() => finish(fallbackMS), 3000)
    audio.preload = 'metadata'
    audio.onloadedmetadata = () => {
      if (Number.isFinite(audio.duration) && audio.duration > 0) {
        finish(Math.max(200, Math.round(audio.duration * 1000)))
      } else {
        finish(fallbackMS)
      }
    }
    audio.onerror = () => finish(fallbackMS)
    try {
      audio.src = resolveMediaUrl(url)
      audio.load?.()
    } catch {
      finish(fallbackMS)
    }
  })
}
