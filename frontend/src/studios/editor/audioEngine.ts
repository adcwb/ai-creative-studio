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
      const levels = clip.keyframes?.filter((key) => key.property === 'volume')
      if (levels?.length ? !levels.some((key) => key.value > 0) : clip.volume === 0) continue
      const trimmed = clip.trim_out_ms - clip.trim_in_ms
      const duration = trimmed > 0 ? Math.min(clip.duration_ms, trimmed) : clip.duration_ms
      const start = Math.max(0, clip.start_ms - ducking.attack_ms)
      const end = clip.start_ms + duration + ducking.release_ms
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

export function keyed(clip: TimelineClip, property: string, offset: number, fallback: number) {
  let left, right
  for (const key of clip.keyframes ?? []) {
    if (key.property !== property) continue
    if (key.time_ms <= offset && (!left || key.time_ms >= left.time_ms)) left = key
    if (key.time_ms > offset && (!right || key.time_ms < right.time_ms)) right = key
  }
  if (!left) return right?.value ?? fallback
  if (!right) return left.value
  return left.value + (right.value - left.value) * (offset - left.time_ms) / (right.time_ms - left.time_ms)
}

export function timelineSrt(tracks: TimelineTrack[]) {
  const stamp = (ms: number) => {
    const pad = (n: number, width = 2) => String(Math.floor(n)).padStart(width, '0')
    return [pad(ms / 3600000), pad(ms / 60000 % 60), pad(ms / 1000 % 60)].join(':') + ',' + pad(ms % 1000, 3)
  }
  return tracks.filter((track) => track.kind === 'subtitle' && !track.muted)
    .flatMap((track) => track.clips).filter((clip) => clip.text?.trim())
    .sort((a, b) => a.start_ms - b.start_ms)
    .map((clip, index) => [index + 1, stamp(clip.start_ms) + ' --> ' + stamp(clip.start_ms + clip.duration_ms), clip.text?.trim(), ''].join('\n'))
    .join('\n')
}

export function findActivePreviewAtTime(playheadMs: number, tracks: TimelineTrack[], ducking: DuckingConfig) {
  const videos: TimelineClip[] = []
  const subtitles: TimelineClip[] = []
  const sounds: { clip: TimelineClip; gain: number }[] = []
  const bgmGain = computeDuckingGain(playheadMs, tracks, ducking)
  for (const track of tracks) {
    if (track.muted) continue
    for (const clip of track.clips) {
      const elapsed = playheadMs - clip.start_ms
      if (elapsed < 0 || elapsed >= clip.duration_ms) continue
      if (track.kind === 'subtitle') {
        subtitles.push(clip)
        continue
      }
      if (clip.trim_out_ms > clip.trim_in_ms && elapsed >= clip.trim_out_ms - clip.trim_in_ms) continue
      if (track.kind === 'video' || track.kind === 'overlay') videos.push(clip)
      else sounds.push({ clip, gain: track.kind === 'bgm' ? bgmGain : 1 })
    }
  }
  return { videos, subtitles, sounds, videoClip: videos.at(-1), subtitleClip: subtitles.at(-1), ducked: bgmGain < 1, bgmGain }
}

type ActivePreviewFrame = ReturnType<typeof findActivePreviewAtTime>

export class TimelinePreviewAudioEngine {
  private channels = new Map<string, { audio: HTMLAudioElement; src: string }>()
  private running = false
  private context: AudioContext | null = null
  private gains = new WeakMap<HTMLMediaElement, GainNode>()

  start(): void {
    if (!this.running && this.context?.state === 'suspended') void this.context.resume().catch(() => {})
    this.running = true
  }

  setLevel(el: HTMLMediaElement, volume: number, multiplier = 1) {
    const level = Math.max(0, Math.min(2, volume)) * multiplier
    let gain = this.gains.get(el)
    // Native element volume stops at unity. Avoid routing opaque remote media through Web Audio.
    if (!gain && level > 1 && this.running && typeof AudioContext !== 'undefined' &&
        (el.crossOrigin || new URL(el.src, location.href).origin === location.origin)) {
      try {
        const context = this.context ??= new AudioContext()
        if (context.state === 'suspended') void context.resume().catch(() => {})
        gain = context.createGain()
        gain.connect(context.destination)
        context.createMediaElementSource(el).connect(gain)
        this.gains.set(el, gain)
      } catch {
        gain?.disconnect()
        gain = undefined
      }
    }
    el.volume = gain ? 1 : Math.min(1, level)
    if (gain) gain.gain.value = level
  }

  dispose() {
    this.stop()
    if (this.context) void this.context.close().catch(() => {})
    this.context = null
    this.gains = new WeakMap()
  }

  private syncChannel(
    current: HTMLAudioElement | null,
    currentSrc: string,
    clip: TimelineClip | null,
    volumeMultiplier: number,
    playheadMs: number,
    playbackRate: number,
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
    el.playbackRate = playbackRate
    this.setLevel(el, keyed(clip, 'volume', playheadMs - clip.start_ms, clip.volume ?? 1), volumeMultiplier)
    const targetSec = Math.max(0, (playheadMs - clip.start_ms + (clip.trim_in_ms ?? 0)) / 1000)
    if (Number.isFinite(el.currentTime) && Math.abs(el.currentTime - targetSec) > 0.08) {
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

  updateMix(frame: ActivePreviewFrame | null, playheadMs = 0, rate = 1) {
    if (!this.running) return
    const active = new Set<string>()
    for (const { clip, gain } of frame?.sounds ?? []) {
      const prev = this.channels.get(clip.id)
      const channel = this.syncChannel(prev?.audio ?? null, prev?.src ?? '', clip, gain, playheadMs, rate)
      if (channel.audio) {
        active.add(clip.id)
        this.channels.set(clip.id, { audio: channel.audio, src: channel.src })
      }
    }
    for (const [id, channel] of this.channels) {
      if (active.has(id)) continue
      channel.audio.pause()
      this.channels.delete(id)
    }
  }

  stop() {
    this.running = false
    for (const channel of this.channels.values()) channel.audio.pause()
    this.channels.clear()
  }
}
