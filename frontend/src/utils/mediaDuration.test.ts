import { afterEach, describe, expect, it, vi } from 'vitest'
import { normalizeDurationMS, resolveAudioDurationMS } from './mediaDuration'

describe('mediaDuration', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('prefers hinted duration and clamps to at least 200ms', async () => {
    expect(normalizeDurationMS(4321.6)).toBe(4322)
    expect(normalizeDurationMS(80)).toBe(200)
    expect(normalizeDurationMS(0)).toBeUndefined()
    await expect(resolveAudioDurationMS('/api/v1/media/outputs/a.wav', 6400)).resolves.toBe(6400)
  })

  it('falls back to Audio metadata when hinted duration is absent', async () => {
    class MockAudio {
      preload = ''
      duration = 4.25
      onloadedmetadata: (() => void) | null = null
      onerror: (() => void) | null = null
      private _src = ''
      set src(val: string) {
        this._src = val
      }
      get src() {
        return this._src
      }
      load() {
        queueMicrotask(() => this.onloadedmetadata?.())
      }
    }
    vi.stubGlobal('Audio', MockAudio)
    await expect(resolveAudioDurationMS('/api/v1/media/outputs/voice.wav')).resolves.toBe(4250)
  })

  it('returns fallback on non-renderable URL', async () => {
    await expect(resolveAudioDurationMS('s3://legacy/voice.wav', undefined, 2500)).resolves.toBe(2500)
  })
})
