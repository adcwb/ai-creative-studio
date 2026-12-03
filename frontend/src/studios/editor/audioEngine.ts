import { isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import type { DuckingConfig, TimelineClip, TimelineTrack } from '../../services/editor'

export function computeTotalDurationMS(tracks: TimelineTrack[]): number {
  let maxEnd = 0
  for (const tr of tracks) {
    for (const clip of tr.clips) {
      const end = clip.start_ms + clip.duration_ms
      if (end > maxEnd) maxEnd = end
    }
  }
  return maxEnd
}

export function isVoiceActiveAtTime(playheadMs: number, tracks: TimelineTrack[], ducking: DuckingConfig): boolean {
  if (!ducking.enabled) return false
  for (const tr of tracks) {
    if (tr.kind !== 'voice' || tr.muted) continue
    for (const clip of tr.clips) {
      const start = Math.max(0, clip.start_ms - ducking.attack_ms)
      const end = clip.start_ms + clip.duration_ms + ducking.release_ms
      if (playheadMs >= start && playheadMs <= end) {
        return true
      }
    }
  }
  return false
}

export function computeDuckingGain(playheadMs: number, tracks: TimelineTrack[], ducking: DuckingConfig): number {
  if (!isVoiceActiveAtTime(playheadMs, tracks, ducking)) {
    return 1
  }
  return Math.min(1, Math.max(0.05, Math.pow(10, ducking.target_db / 20)))
}

export interface ActivePreviewFrame {
  videoClip: TimelineClip | null
  voiceClip: TimelineClip | null
  bgmClip: TimelineClip | null
  subtitleClip: TimelineClip | null
  ducked: boolean
  bgmGain: number
}

export function findActivePreviewAtTime(
  playheadMs: number,
  tracks: TimelineTrack[],
  ducking: DuckingConfig,
): ActivePreviewFrame {
  const findFirst = (kind: TimelineTrack['kind']): TimelineClip | null => {
    for (const tr of tracks) {
      if (tr.kind !== kind || tr.muted) continue
      const match = tr.clips.find(
        (c) => playheadMs >= c.start_ms && playheadMs < c.start_ms + c.duration_ms,
      )
      if (match) return match
    }
    return null
  }

  const ducked = isVoiceActiveAtTime(playheadMs, tracks, ducking)
  return {
    videoClip: findFirst('video'),
    voiceClip: findFirst('voice'),
    bgmClip: findFirst('bgm'),
    subtitleClip: findFirst('subtitle'),
    ducked,
    bgmGain: computeDuckingGain(playheadMs, tracks, ducking),
  }
}

/**
 * Real HTML5 Audio monitor engine playing voice/bgm track URLs with trim offset and BGM ducking gain.
 */
export class TimelinePreviewAudioEngine {
  private voiceAudio: HTMLAudioElement | null = null
  private voiceSrc = ''
  private bgmAudio: HTMLAudioElement | null = null
  private bgmSrc = ''
  private running = false

  start(): void {
    this.running = true
  }

  private syncChannel(
    current: HTMLAudioElement | null,
    currentSrc: string,
    clip: TimelineClip | null,
    volumeMultiplier: number,
    playheadMs: number,
  ): { audio: HTMLAudioElement | null; src: string } {
    if (!this.running || !clip || !isRenderableMediaUrl(clip.media_url) || typeof Audio === 'undefined') {
      if (current) {
        current.pause()
      }
      return { audio: null, src: '' }
    }
    const url = resolveMediaUrl(clip.media_url)
    let el = current
    let src = currentSrc
    if (!el || src !== url) {
      if (el) el.pause()
      el = new Audio()
      if (clip.media_url?.startsWith('/api/v1/media/')) el.crossOrigin = 'use-credentials'
      el.preload = 'metadata'
      el.src = url
      src = url
    }
    el.volume = Math.max(0, Math.min(1, (clip.volume ?? 1) * volumeMultiplier))
    const targetSec = Math.max(0, (playheadMs - clip.start_ms + (clip.trim_in_ms ?? 0)) / 1000)
    if (Number.isFinite(el.currentTime) && Math.abs(el.currentTime - targetSec) > 0.35) {
      try {
        el.currentTime = targetSec
      } catch {
        // ignore seek before metadata loaded
      }
    }
    if (el.paused) {
      void el.play().catch(() => {})
    }
    return { audio: el, src }
  }

  updateMix(frame: ActivePreviewFrame | null, playheadMs = 0): void {
    if (!this.running || !frame) return
    const v = this.syncChannel(this.voiceAudio, this.voiceSrc, frame.voiceClip, 1, playheadMs)
    this.voiceAudio = v.audio
    this.voiceSrc = v.src

    const b = this.syncChannel(this.bgmAudio, this.bgmSrc, frame.bgmClip, frame.bgmGain, playheadMs)
    this.bgmAudio = b.audio
    this.bgmSrc = b.src
  }

  stop(): void {
    this.running = false
    if (this.voiceAudio) {
      this.voiceAudio.pause()
      this.voiceAudio = null
      this.voiceSrc = ''
    }
    if (this.bgmAudio) {
      this.bgmAudio.pause()
      this.bgmAudio = null
      this.bgmSrc = ''
    }
  }
}
