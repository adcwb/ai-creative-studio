import { describe, expect, it, vi } from 'vitest'
import type { TimelineClip, TimelineTrack } from '../../services/editor'
import { computeTotalDurationMS, findActivePreviewAtTime, keyed, timelineSrt, TimelinePreviewAudioEngine } from './audioEngine'

const duck = { enabled: true, target_db: -12, attack_ms: 100, release_ms: 200 }
function clip(id: string, start = 0): TimelineClip {
  return { id, label: id, text: id, start_ms: start, duration_ms: 1000, volume: 1, trim_in_ms: 0, trim_out_ms: 1000 }
}
function track(kind: TimelineTrack['kind'], ...clips: TimelineClip[]): TimelineTrack {
  return { id: kind, name: kind, kind, muted: false, clips }
}

describe('Timeline preview and subtitle export', () => {
  it('keeps all simultaneous layers and mixes effects independently of voice ducking', () => {
    const tracks = [
      track('video', clip('a'), clip('b', 200)),
      track('voice', clip('narration', 400), clip('dialogue', 450)),
      track('bgm', clip('music')),
      track('sfx', clip('wind')),
      { ...track('voice', clip('muted')), muted: true },
    ]
    const start = findActivePreviewAtTime(100, tracks, duck)
    expect(start.ducked).toBe(false)
    const frame = findActivePreviewAtTime(500, tracks, duck)
    expect(frame.videos.map((c) => c.id)).toEqual(['a', 'b'])
    expect(frame.sounds.map(({ clip }) => clip.id)).toEqual(['narration', 'dialogue', 'music', 'wind'])
    expect(frame.sounds[2].gain).toBeCloseTo(0.251, 3)
    expect(frame.sounds[3].gain).toBe(1)
    expect(findActivePreviewAtTime(1200, tracks, duck).videos).toHaveLength(0)
    expect(computeTotalDurationMS(tracks)).toBe(1450)
  })

  it('uses the trimmed speech interval and volume keys to duck music', () => {
    const voice = { ...clip('speaker', 500), trim_in_ms: 200, trim_out_ms: 700, volume: 0,
      keyframes: [{ property: 'volume', time_ms: 0, value: 1.5 }] }
    const tracks = [track('voice', voice)]
    expect(findActivePreviewAtTime(500, tracks, duck).ducked).toBe(true)
    expect(findActivePreviewAtTime(1201, tracks, duck).ducked).toBe(false)
    voice.volume = 1
    voice.keyframes[0].value = 0
    expect(findActivePreviewAtTime(500, tracks, duck).ducked).toBe(false)
  })

  it('reuses one gain node for amplification, ducking and pause/resume', () => {
    const gain = { gain: { value: 1 }, connect: vi.fn() }
    const source = vi.fn(() => ({ connect: vi.fn() }))
    const close = vi.fn(async () => {})
    vi.stubGlobal('AudioContext', class {
      createGain = () => gain
      createMediaElementSource = source
      close = close
    })
    const engine = new TimelinePreviewAudioEngine()
    try {
      const el = document.createElement('video')
      el.src = '/media/test.mp4'
      engine.start()
      engine.setLevel(el, 1.6)
      expect(gain.gain.value).toBe(1.6)
      engine.stop()
      engine.start()
      engine.setLevel(el, 2, 0.25)
      expect(gain.gain.value).toBe(0.5)
      expect(el.volume).toBe(1)
      expect(source).toHaveBeenCalledTimes(1)
    } finally {
      engine.dispose()
      vi.unstubAllGlobals()
    }
    expect(close).toHaveBeenCalledOnce()
  })

  it('interpolates clip-local keyframes and holds the endpoints', () => {
    const c = clip('keyed', 1200)
    c.keyframes = [{ property: 'opacity', time_ms: 900, value: 1 }, { property: 'opacity', time_ms: 100, value: 0 }]
    expect(keyed(c, 'opacity', 0, 1)).toBe(0)
    expect(keyed(c, 'opacity', 500, 1)).toBe(.5)
    expect(keyed(c, 'opacity', 950, 1)).toBe(1)
  })

  it('exports active subtitles in chronological order at their timeline offsets', () => {
    const result = timelineSrt([
      track('subtitle', clip('late', 3600250), clip('early', 1500)),
      { ...track('subtitle', clip('hidden')), muted: true },
    ])
    expect(result).toBe('1\n00:00:01,500 --> 00:00:02,500\nearly\n\n2\n01:00:00,250 --> 01:00:01,250\nlate\n')
  })
})
