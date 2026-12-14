import type { TimelineClip, TimelineTrack } from '../../services/editor'

export const MIN_CLIP_DURATION_MS = 100
export const SNAP_THRESHOLD_MS = 200

export function formatTimecode(ms: number, fps = 25): string {
  const safeMs = Math.max(0, Math.round(ms))
  const safeFps = Math.max(1, fps)
  const totalSeconds = Math.floor(safeMs / 1000)
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60
  const frames = Math.floor(((safeMs % 1000) / 1000) * safeFps)
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}.${String(frames).padStart(2, '0')}`
}

export function cloneTracks(tracks: TimelineTrack[]): TimelineTrack[] {
  return tracks.map((tr) => ({
    ...tr,
    clips: tr.clips.map((c) => ({
      ...c,
      transition: c.transition ? { ...c.transition } : undefined,
      keyframes: c.keyframes ? c.keyframes.map((k) => ({ ...k })) : undefined,
    })),
  }))
}

export function findSplitTarget(
  tracks: TimelineTrack[],
  selected: { trackId: string; clipId: string } | null,
  playheadMs: number,
  lockedIds: ReadonlySet<string>,
): { trackId: string; clipId: string } | null {
  if (selected && !lockedIds.has(selected.trackId)) {
    const tr = tracks.find((t) => t.id === selected.trackId)
    const clip = tr?.clips.find((c) => c.id === selected.clipId)
    if (
      clip &&
      playheadMs >= clip.start_ms + MIN_CLIP_DURATION_MS &&
      playheadMs <= clip.start_ms + clip.duration_ms - MIN_CLIP_DURATION_MS
    ) {
      return selected
    }
  }
  for (const tr of tracks) {
    if (lockedIds.has(tr.id)) continue
    for (const clip of tr.clips) {
      if (
        playheadMs >= clip.start_ms + MIN_CLIP_DURATION_MS &&
        playheadMs <= clip.start_ms + clip.duration_ms - MIN_CLIP_DURATION_MS
      ) {
        return { trackId: tr.id, clipId: clip.id }
      }
    }
  }
  return null
}

export function splitClipAtTime(
  tracks: TimelineTrack[],
  trackId: string,
  clipId: string,
  splitMs: number,
  idSuffix = Date.now(),
): { tracks: TimelineTrack[]; rightClipId: string } | null {
  let rightClipId = ''
  let changed = false
  const nextTracks = tracks.map((tr) => {
    if (tr.id !== trackId) return tr
    const nextClips: TimelineClip[] = []
    for (const clip of tr.clips) {
      if (clip.id !== clipId) {
        nextClips.push(clip)
        continue
      }
      const leftDur = Math.round(splitMs - clip.start_ms)
      const rightDur = Math.round(clip.start_ms + clip.duration_ms - splitMs)
      if (leftDur < MIN_CLIP_DURATION_MS || rightDur < MIN_CLIP_DURATION_MS) {
        return tr
      }
      const trimIn = clip.trim_in_ms ?? 0
      const splitSourceOffset = trimIn + leftDur
      rightClipId = `${clip.id}_r${idSuffix}`
      changed = true
      nextClips.push(
        {
          ...clip,
          duration_ms: leftDur,
          trim_in_ms: trimIn,
          trim_out_ms: splitSourceOffset,
        },
        {
          ...clip,
          id: rightClipId,
          label: `${clip.label} (2)`,
          start_ms: Math.round(splitMs),
          duration_ms: rightDur,
          trim_in_ms: splitSourceOffset,
          trim_out_ms: trimIn + clip.duration_ms,
        },
      )
    }
    return { ...tr, clips: nextClips }
  })
  if (!changed) return null
  return { tracks: nextTracks, rightClipId }
}

export function duplicateClipInTrack(
  tracks: TimelineTrack[],
  trackId: string,
  clipId: string,
  idSuffix = Date.now(),
): { tracks: TimelineTrack[]; copyId: string } | null {
  let copyId = ''
  let changed = false
  const nextTracks = tracks.map((tr) => {
    if (tr.id !== trackId) return tr
    const target = tr.clips.find((c) => c.id === clipId)
    if (!target) return tr
    const trackMaxEnd = tr.clips.reduce((acc, c) => Math.max(acc, c.start_ms + c.duration_ms), 0)
    copyId = `${target.id}_dup${idSuffix}`
    changed = true
    return {
      ...tr,
      clips: [
        ...tr.clips,
        {
          ...target,
          id: copyId,
          label: `${target.label} 副本`,
          start_ms: Math.max(target.start_ms + target.duration_ms, trackMaxEnd),
          transition: target.transition ? { ...target.transition } : undefined,
        },
      ],
    }
  })
  if (!changed) return null
  return { tracks: nextTracks, copyId }
}

export function closeGapsInTrack(tracks: TimelineTrack[], trackId: string): TimelineTrack[] {
  return tracks.map((tr) => {
    if (tr.id !== trackId) return tr
    const sorted = [...tr.clips].sort((a, b) => a.start_ms - b.start_ms)
    let cursor = 0
    const packed = sorted.map((clip) => {
      const next = { ...clip, start_ms: cursor }
      cursor += Math.max(MIN_CLIP_DURATION_MS, clip.duration_ms)
      return next
    })
    return { ...tr, clips: packed }
  })
}

export function snapTimeMs(
  candidateMs: number,
  playheadMs: number,
  tracks: TimelineTrack[],
  ignoreClipId: string,
  thresholdMs = SNAP_THRESHOLD_MS,
): number {
  const safe = Math.max(0, Math.round(candidateMs))
  let best = safe
  let bestDist = thresholdMs + 1
  const points = [0, playheadMs]
  for (const tr of tracks) {
    for (const c of tr.clips) {
      if (c.id === ignoreClipId) continue
      points.push(c.start_ms, c.start_ms + c.duration_ms)
    }
  }
  for (const p of points) {
    const d = Math.abs(safe - p)
    if (d < bestDist) {
      bestDist = d
      best = Math.round(p)
    }
  }
  return best
}
