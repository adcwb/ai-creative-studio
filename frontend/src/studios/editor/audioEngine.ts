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
        (c) => playheadMs >= c.start_ms && playheadMs <= c.start_ms + c.duration_ms,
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
 * Lightweight WebAudio monitor engine synchronizing voice presence and BGM ducking gain in real time.
 */
export class TimelinePreviewAudioEngine {
  private ctx: AudioContext | null = null
  private voiceGain: GainNode | null = null
  private bgmGain: GainNode | null = null
  private voiceOsc: OscillatorNode | null = null
  private bgmOsc: OscillatorNode | null = null
  private running = false

  start(): void {
    if (this.running) return
    const AudioCtx =
      typeof globalThis !== 'undefined'
        ? (globalThis as { AudioContext?: typeof AudioContext }).AudioContext
        : undefined
    if (!AudioCtx) {
      this.running = true
      return
    }
    try {
      const ctx = new AudioCtx()
      if (ctx.state === 'suspended') {
        void ctx.resume().catch(() => {})
      }
      const voiceGain = ctx.createGain()
      const bgmGain = ctx.createGain()
      voiceGain.gain.value = 0
      bgmGain.gain.value = 0

      const voiceOsc = ctx.createOscillator()
      voiceOsc.type = 'sine'
      voiceOsc.frequency.value = 260
      voiceOsc.connect(voiceGain)
      voiceGain.connect(ctx.destination)

      const bgmOsc = ctx.createOscillator()
      bgmOsc.type = 'triangle'
      bgmOsc.frequency.value = 165
      bgmOsc.connect(bgmGain)
      bgmGain.connect(ctx.destination)

      voiceOsc.start()
      bgmOsc.start()

      this.ctx = ctx
      this.voiceGain = voiceGain
      this.bgmGain = bgmGain
      this.voiceOsc = voiceOsc
      this.bgmOsc = bgmOsc
      this.running = true
    } catch {
      this.running = false
    }
  }

  updateMix(frame: ActivePreviewFrame | null): void {
    if (!this.running || !this.ctx || !this.voiceGain || !this.bgmGain || !frame) return
    const now = this.ctx.currentTime
    const targetVoice = frame.voiceClip ? 0.035 : 0
    const targetBgm = frame.bgmClip ? 0.03 * frame.bgmGain : 0
    this.voiceGain.gain.setTargetAtTime(targetVoice, now, 0.03)
    this.bgmGain.gain.setTargetAtTime(targetBgm, now, 0.04)
  }

  stop(): void {
    this.running = false
    try {
      this.voiceOsc?.stop()
      this.bgmOsc?.stop()
    } catch {
      // ignore already stopped oscillators
    }
    this.voiceOsc = null
    this.bgmOsc = null
    this.voiceGain = null
    this.bgmGain = null
    if (this.ctx) {
      void this.ctx.close().catch(() => {})
      this.ctx = null
    }
  }
}
