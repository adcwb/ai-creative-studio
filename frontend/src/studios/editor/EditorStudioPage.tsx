import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent, type PointerEvent as ReactPointerEvent } from 'react'
import { useNavigate, useOutletContext, useSearchParams } from 'react-router-dom'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import { STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../../asset-drawer/AssetDrawer'
import { ConnectorPickerModal } from '../../components/ConnectorPickerModal'
import { ConfirmDialog } from '../../design-system/components/ConfirmDialog'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioInput } from '../../design-system/components/StudioInput'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import { listLibraryAssets, type LibraryAssetRecord } from '../../services/assets'
import { onTaskRetried, getTask } from '../../services/catalog'
import {
  createEditorProject,
  createEditorRoughCut,
  deleteEditorProject,
  exportJianYingDraft,
  getEditorProject,
  getEditorStoryboardSource,
  listEditorProjects,
  triggerEditorRender,
  updateEditorProject,
  type EditorProject,
  type EditorStoryboardSource,
  type TimelineClip,
  type TimelineTrack,
  type SubtitleMode,
  type SubtitleStyle,
  type TransitionSpec,
} from '../../services/editor'
import { useShellStore } from '../../stores/shell'
import '../drama/drama.css'
import { downloadBlob } from '../download'
import {
  keyed, timelineSrt,
  TimelinePreviewAudioEngine,
  computeTotalDurationMS,
  findActivePreviewAtTime,
} from './audioEngine'
import {
  MIN_CLIP_DURATION_MS,
  cloneTracks,
  closeGapsInTrack,
  duplicateClipInTrack,
  findSplitTarget,
  formatTimecode,
  snapTimeMs,
  splitClipAtTime,
} from './timelineOps'

function isImageMediaUrl(url?: string): boolean {
  if (!url) return false
  return /^data:image\//i.test(url) || /\.(png|jpe?g|webp|gif)(\?|#|$)/i.test(url)
}

interface ActiveDragState {
  mode: 'move' | 'trim-left' | 'trim-right'
  trackId: string
  clipId: string
  startX: number
  laneWidth: number
  origStartMs: number
  origDurationMs: number
  origTrimInMs: number
  origTrimOutMs: number
  baselineTracks: TimelineTrack[]
  latestTracks: TimelineTrack[]
}

export function EditorStudioPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const requestedProject = searchParams.get('project')
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const setEditorContext = useShellStore((state) => state.setEditorContext)
  const pendingUiAction = useShellStore((state) => state.pendingUiAction)
  const consumeUiAction = useShellStore((state) => state.consumeUiAction)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [projects, setProjects] = useState<EditorProject[]>([])
  const [activeProject, setActiveProject] = useState<EditorProject | null>(null)
  const [newTitle, setNewTitle] = useState('')
  const [playheadMs, setPlayheadState] = useState(0)
  const playheadRef = useRef(0)
  const setPlayheadMs = useCallback((value: number) => {
    playheadRef.current = value
    setPlayheadState(Math.round(value))
  }, [])
  const [playing, setPlaying] = useState(false)
  const [playbackRate, setPlaybackRate] = useState<number>(1)
  const [zoom, setZoom] = useState<number>(1)
  const [snapEnabled, setSnapEnabled] = useState<boolean>(true)
  const [lockedTrackIds, setLockedTrackIds] = useState<Set<string>>(() => new Set())
  const [soloTrackId, setSoloTrackId] = useState<string | null>(null)
  const [historyPast, setHistoryPast] = useState<TimelineTrack[][]>([])
  const [historyFuture, setHistoryFuture] = useState<TimelineTrack[][]>([])

  const [notice, setNotice] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [roughCutRunning, setRoughCutRunning] = useState(false)
  const [storyboardSource, setStoryboardSource] = useState<{ projectId: string; source: EditorStoryboardSource } | null>(null)
  const [rendering, setRendering] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [mediaDecodeError, setMediaDecodeError] = useState('')
  const [connectorOpen, setConnectorOpen] = useState(false)
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false)

  // Selected clip & inspector fields
  const [workspaceAssets, setWorkspaceAssets] = useState<LibraryAssetRecord[]>([])
  const [polledRenderTaskIds, setPolledRenderTaskIds] = useState<Record<string, boolean>>({})
  const [selectedClipRef, setSelectedClipRef] = useState<{ trackId: string; clipId: string } | null>(null)
  const [clipLabel, setClipLabel] = useState('')
  const [clipMediaUrl, setClipMediaUrl] = useState('')
  const [clipStartMs, setClipStartMs] = useState('0')
  const [clipDurationMs, setClipDurationMs] = useState('3000')
  const [clipTrimInMs, setClipTrimInMs] = useState('0')
  const [clipTrimOutMs, setClipTrimOutMs] = useState('3000')
  const [clipVolume, setClipVolume] = useState('1')
  const [clipSpeed, setClipSpeed] = useState('1')
  const [clipText, setClipText] = useState('')
  const [subtitleMode, setSubtitleMode] = useState<SubtitleMode>('burn')
  const [subFontSize, setSubFontSize] = useState('42')
  const [subPrimaryColor, setSubPrimaryColor] = useState('#FFFFFF')
  const [subOutlineColor, setSubOutlineColor] = useState('#000000')
  const [subAlignment, setSubAlignment] = useState('2')
  const [subMarginV, setSubMarginV] = useState('48')
  const [clipTransitionKind, setClipTransitionKind] = useState<TransitionSpec['kind']>('none')
  const [clipTransitionMs, setClipTransitionMs] = useState('400')

  const videoPreviewRef = useRef(new Map<string, HTMLVideoElement>())
  const [keyProperty, setKeyProperty] = useState('volume')
  const [keyValue, setKeyValue] = useState('1')
  const [newTrack, setNewTrack] = useState<TimelineTrack['kind']>('sfx')
  const [subtitleShiftMs, setSubtitleShiftMs] = useState('0')
  const [beatBpm, setBeatBpm] = useState('120')
  const audioEngineRef = useRef<TimelinePreviewAudioEngine | null>(null)
  const rulerRef = useRef<HTMLDivElement | null>(null)
  const dragStateRef = useRef<ActiveDragState | null>(null)
  const rulerScrubbingRef = useRef(false)
  const workspaceSeqRef = useRef(0)
  const activeRenderTaskIdRef = useRef<string | null>(null)
  const roughCutRef = useRef<() => Promise<void>>(async () => {})

  const resetHistory = useCallback(() => {
    setHistoryPast([])
    setHistoryFuture([])
    setLockedTrackIds(new Set())
    setSoloTrackId(null)
  }, [])

  const selectProject = useCallback(
    async (id: string, seq = workspaceSeqRef.current) => {
      if (!id) {
        setActiveProject(null)
        setSelectedClipRef(null)
        resetHistory()
        return
      }
      setError(null)
      try {
        const p = await getEditorProject(id)
        if (workspaceSeqRef.current !== seq) return
        setActiveProject(p)
        setSelectedClipRef(null)
        setSubFontSize(String(p.subtitle_style?.font_size ?? Math.max(14, Math.round(p.height / 20))))
        setSubPrimaryColor(p.subtitle_style?.primary_color ?? '#FFFFFF')
        setSubOutlineColor(p.subtitle_style?.outline_color ?? '#000000')
        setSubAlignment(String(p.subtitle_style?.alignment ?? 2))
        setSubMarginV(String(p.subtitle_style?.margin_v ?? Math.round(p.height / 14)))
        setPlayheadMs(0)
        setPlaying(false)
        setMediaDecodeError('')
        setNotice('')
        setStoryboardSource(null)
        audioEngineRef.current?.stop()
        resetHistory()
      } catch (err) {
        if (workspaceSeqRef.current === seq) setError(err)
      }
    },
    [resetHistory, setPlayheadMs],
  )

  useEffect(() => {
    const seq = ++workspaceSeqRef.current
    setProjects([])
    setActiveProject(null)
    setSelectedClipRef(null)
    setPlaying(false)
    setPlayheadMs(0)
    setNotice('')
    setError(null)
    setMediaDecodeError('')
    resetHistory()
    audioEngineRef.current?.stop()

    listEditorProjects(workspaceId)
      .then((items) => {
        if (workspaceSeqRef.current !== seq) return
        setProjects(items)
        const target = items.find((project) => project.id === requestedProject) ?? items[0]
        if (target) void selectProject(target.id, seq)
      })
      .catch((err) => {
        if (workspaceSeqRef.current === seq) setError(err)
      })
    listLibraryAssets(workspaceId)
      .then((assetList) => {
        if (workspaceSeqRef.current === seq) setWorkspaceAssets(assetList ?? [])
      })
      .catch(() => {
        if (workspaceSeqRef.current === seq) setWorkspaceAssets([])
      })
  }, [requestedProject, resetHistory, selectProject, setPlayheadMs, workspaceId])

  useEffect(() => {
    return () => {
      setEditorContext(null)
    }
  }, [setEditorContext])

  const effectiveTracks = useMemo(() => {
    if (!activeProject) return []
    if (!soloTrackId) return activeProject.tracks_json
    const hasSolo = activeProject.tracks_json.some((tr) => tr.id === soloTrackId)
    if (!hasSolo) return activeProject.tracks_json
    return activeProject.tracks_json.map((tr) =>
      tr.id === soloTrackId ? { ...tr, muted: false } : { ...tr, muted: true },
    )
  }, [activeProject, soloTrackId])

  const totalMS = useMemo(
    () => (activeProject ? computeTotalDurationMS(activeProject.tracks_json) : 0),
    [activeProject],
  )

  useEffect(() => {
    if (!playing || totalMS <= 0 || typeof window === 'undefined') return
    let lastTs = performance.now()
    let rafId = 0
    const tick = (now: number) => {
      const delta = Math.max(0, now - lastTs) * playbackRate
      lastTs = now
      const next = Math.min(totalMS, playheadRef.current + delta)
      setPlayheadMs(next)
      if (next >= totalMS) {
        setPlaying(false)
        return
      }
      rafId = window.requestAnimationFrame(tick)
    }
    rafId = window.requestAnimationFrame(tick)
    return () => window.cancelAnimationFrame(rafId)
  }, [playbackRate, playing, setPlayheadMs, totalMS])

  const preview = useMemo(() => {
    if (!activeProject) return null
    const sampleTime = Math.min(playheadMs, Math.max(0, totalMS - 1))
    return findActivePreviewAtTime(sampleTime, effectiveTracks, activeProject.ducking_json)
  }, [activeProject, effectiveTracks, playheadMs, totalMS])

  // Sync live project state to the right-side CapabilityInspector
  useEffect(() => {
    if (!activeProject) {
      setEditorContext(null)
      return
    }
    let clipCount = 0
    let renderableVideoClips = 0
    let legacyMediaClips = 0
    let selectedSummary: NonNullable<Parameters<typeof setEditorContext>[0]>['selectedClip'] = null
    for (const tr of activeProject.tracks_json) {
      clipCount += tr.clips.length
      for (const c of tr.clips) {
        if (tr.kind === 'video' && isRenderableMediaUrl(c.media_url)) {
          renderableVideoClips += 1
        }
        if (isLegacyS3Url(c.media_url)) {
          legacyMediaClips += 1
        }
        if (selectedClipRef && selectedClipRef.trackId === tr.id && selectedClipRef.clipId === c.id) {
          selectedSummary = {
            trackName: tr.name,
            trackKind: tr.kind,
            label: c.label,
            startMs: c.start_ms,
            durationMs: c.duration_ms,
            volume: c.volume ?? 1,
            transitionKind: c.transition?.kind,
            hasMedia: Boolean(c.media_url),
          }
        }
      }
    }
    setEditorContext({
      projectId: activeProject.id,
      title: activeProject.title,
      width: activeProject.width,
      height: activeProject.height,
      fps: activeProject.fps,
      totalMs: totalMS,
      playheadMs,
      trackCount: activeProject.tracks_json.length,
      clipCount,
      renderableVideoClips,
      legacyMediaClips,
      duckingEnabled: activeProject.ducking_json.enabled,
      ducked: Boolean(preview?.ducked),
      bgmGain: preview?.bgmGain ?? 1,
      selectedClip: selectedSummary,
    })
  }, [activeProject, playheadMs, preview?.bgmGain, preview?.ducked, selectedClipRef, setEditorContext, totalMS])

  useEffect(() => {
    if (!audioEngineRef.current) {
      audioEngineRef.current = new TimelinePreviewAudioEngine()
    }
    const engine = audioEngineRef.current
    if (playing) {
      engine.start()
      engine.updateMix(preview, playheadMs, playbackRate)
    } else {
      engine.stop()
    }
  }, [playbackRate, playheadMs, playing, preview])

  useEffect(() => {
    for (const clip of preview?.videos ?? []) {
      const video = videoPreviewRef.current.get(clip.id)
      if (!video) continue
      const elapsed = playheadMs - clip.start_ms
      const rawTarget = Math.max(0, (elapsed + clip.trim_in_ms) / 1000)
      const target = Number.isFinite(video.duration) && video.duration > 0.1
        ? Math.min(rawTarget, video.duration - 0.05) : rawTarget
      audioEngineRef.current?.setLevel(video, keyed(clip, 'volume', elapsed, clip.volume ?? 1))
      video.playbackRate = playbackRate
      if (video.readyState >= 1 && Math.abs(video.currentTime - target) > (playing ? 0.08 : 0.025)) {
        video.currentTime = target
      }
      if (playing && video.paused && !video.ended) void video.play().catch(() => {})
      if (!playing && !video.paused) video.pause()
    }
  }, [playbackRate, playheadMs, playing, preview])

  useEffect(() => {
    return () => {
      audioEngineRef.current?.dispose()
      audioEngineRef.current = null
    }
  }, [])

  const syncInspectorFromClip = useCallback((trackId: string, clip: TimelineClip) => {
    setMediaDecodeError('')
    setPlayheadMs(clip.start_ms)
    setSelectedClipRef({ trackId, clipId: clip.id })
    setClipLabel(clip.label)
    setClipMediaUrl(clip.media_url ?? '')
    setClipStartMs(String(clip.start_ms))
    setClipDurationMs(String(clip.duration_ms))
    setClipTrimInMs(String(clip.trim_in_ms ?? 0))
    setClipTrimOutMs(String(clip.trim_out_ms ?? clip.duration_ms))
    setKeyProperty('volume')
    setKeyValue(String(clip.volume ?? 1))
    setClipVolume(String(clip.volume ?? 1))
    setClipSpeed(String(clip.speed && clip.speed > 0 ? clip.speed : 1))
    setClipText(clip.text ?? '')
    setClipTransitionKind(clip.transition?.kind ?? 'none')
    setClipTransitionMs(String(clip.transition?.duration_ms ?? 400))
  }, [setPlayheadMs])

  const persistTracks = useCallback(async (nextTracks: TimelineTrack[], successNotice?: string) => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    setBusy(true)
    setError(null)
    try {
      const updated = await updateEditorProject(activeProject.id, { tracks_json: nextTracks })
      setActiveProject(updated)
      if (successNotice) setNotice(successNotice)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }, [activeProject, workspaceId])

  const commitTracks = useCallback(
    async (nextTracks: TimelineTrack[], successNotice?: string, baseline?: TimelineTrack[]) => {
      if (!activeProject || activeProject.workspace_id !== workspaceId) return
      const snapshot = cloneTracks(baseline ?? activeProject.tracks_json)
      setHistoryPast((prev) => [...prev.slice(-29), snapshot])
      setHistoryFuture([])
      await persistTracks(nextTracks, successNotice)
    },
    [activeProject, persistTracks, workspaceId],
  )

  const handleUndo = useCallback(async () => {
    if (!activeProject || historyPast.length === 0 || busy) return
    const previous = historyPast[historyPast.length - 1]
    const currentSnap = cloneTracks(activeProject.tracks_json)
    setHistoryPast((prev) => prev.slice(0, -1))
    setHistoryFuture((prev) => [currentSnap, ...prev.slice(0, 29)])
    await persistTracks(previous, t('已撤销上一步时间轴操作'))
  }, [activeProject, busy, historyPast, persistTracks, t])

  const handleRedo = useCallback(async () => {
    if (!activeProject || historyFuture.length === 0 || busy) return
    const [next, ...rest] = historyFuture
    const currentSnap = cloneTracks(activeProject.tracks_json)
    setHistoryFuture(rest)
    setHistoryPast((prev) => [...prev.slice(-29), currentSnap])
    await persistTracks(next, t('已重做时间轴操作'))
  }, [activeProject, busy, historyFuture, persistTracks, t])

  const handleCreateProject = async () => {
    if (!newTitle.trim()) return
    setBusy(true)
    setError(null)
    try {
      const created = await createEditorProject({
        workspace_id: workspaceId,
        title: newTitle.trim(),
      })
      setProjects((prev) => [created, ...prev])
      setActiveProject(created)
      setSelectedClipRef(null)
      setNewTitle('')
      resetHistory()
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleDeleteProject = async () => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    const deletingId = activeProject.id
    setBusy(true)
    setError(null)
    try {
      await deleteEditorProject(deletingId)
      const remaining = projects.filter((item) => item.id !== deletingId)
      setProjects(remaining)
      setDeleteConfirmOpen(false)
      setSelectedClipRef(null)
      setPlayheadMs(0)
      setPlaying(false)
      setMediaDecodeError('')
      setStoryboardSource(null)
      audioEngineRef.current?.stop()
      resetHistory()
      const nextProject = remaining[0] ?? null
      setActiveProject(nextProject)
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          if (nextProject) next.set('project', nextProject.id)
          else next.delete('project')
          return next
        },
        { replace: true },
      )
      setNotice(t('已删除剪辑工程'))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleAddSampleClip = async (trackId: string, kind: TimelineTrack['kind']) => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    if (lockedTrackIds.has(trackId)) {
      setNotice(t('该轨道已锁定，请先解锁再编辑'))
      return
    }
    const nextTracks = activeProject.tracks_json.map((tr) => {
      if (tr.id !== trackId) return tr
      const start = tr.clips.reduce((acc, c) => Math.max(acc, c.start_ms + c.duration_ms), 0)
      const clipId = `clip_${Date.now()}`
      return {
        ...tr,
        clips: [
          ...tr.clips,
          {
            id: clipId,
            label: kind === 'bgm' ? '品牌环境音乐' : `${kind}_${tr.clips.length + 1}`,
            media_url: kind === 'subtitle' ? undefined : '',
            start_ms: start,
            duration_ms: 3000,
            trim_in_ms: 0,
            trim_out_ms: 3000,
            volume: 1,
            text: kind === 'subtitle' ? t('实时同步双语字幕示例') : undefined,
          },
        ],
      }
    })
    await commitTracks(nextTracks)
  }

  const handleToggleTrackMute = async (trackId: string) => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    const nextTracks = activeProject.tracks_json.map((tr) =>
      tr.id === trackId ? { ...tr, muted: !tr.muted } : tr,
    )
    await commitTracks(nextTracks)
  }

  const handleToggleTrackLock = (trackId: string) => {
    setLockedTrackIds((prev) => {
      const next = new Set(prev)
      if (next.has(trackId)) next.delete(trackId)
      else next.add(trackId)
      return next
    })
  }

  const handleSaveSelectedClip = async () => {
    if (!activeProject || !selectedClipRef) return
    if (lockedTrackIds.has(selectedClipRef.trackId)) {
      setNotice(t('该轨道已锁定，请先解锁再保存修改'))
      return
    }
    const nextStart = Math.max(0, Number(clipStartMs) || 0)
    const nextDur = Math.max(MIN_CLIP_DURATION_MS, Number(clipDurationMs) || 1000)
    const nextTrimIn = Math.max(0, Number(clipTrimInMs) || 0)
    const nextTrimOut = Math.max(nextTrimIn + MIN_CLIP_DURATION_MS, Number(clipTrimOutMs) || nextTrimIn + nextDur)
    const nextVol = Math.max(0, Math.min(2, Number(clipVolume) || 0))
    const nextSpeed = Math.max(0.25, Math.min(4, Number(clipSpeed) || 1))
    const transDur = Math.max(100, Math.min(3000, Number(clipTransitionMs) || 400))
    const transition: TransitionSpec | undefined =
      clipTransitionKind === 'none'
        ? undefined
        : { kind: clipTransitionKind, duration_ms: transDur }

    const nextTracks = activeProject.tracks_json.map((tr) => {
      if (tr.id !== selectedClipRef.trackId) return tr
      return {
        ...tr,
        clips: tr.clips.map((c) =>
          c.id === selectedClipRef.clipId
            ? {
                ...c,
                label: clipLabel.trim() || c.label,
                media_url: tr.kind === 'subtitle' ? c.media_url : clipMediaUrl.trim(),
                start_ms: nextStart,
                duration_ms: nextDur,
                trim_in_ms: nextTrimIn,
                trim_out_ms: nextTrimOut,
                volume: nextVol,
                speed: nextSpeed,
                transition,
                text: tr.kind === 'subtitle' || c.text !== undefined ? clipText : c.text,
              }
            : c,
        ),
      }
    })
    await commitTracks(nextTracks, t('片段属性已保存'))
  }

  const handleDeleteSelectedClip = useCallback(async () => {
    if (!activeProject || !selectedClipRef) return
    if (lockedTrackIds.has(selectedClipRef.trackId)) {
      setNotice(t('该轨道已锁定，请先解锁再删除片段'))
      return
    }
    const nextTracks = activeProject.tracks_json.map((tr) =>
      tr.id === selectedClipRef.trackId
        ? { ...tr, clips: tr.clips.filter((c) => c.id !== selectedClipRef.clipId) }
        : tr,
    )
    setSelectedClipRef(null)
    await commitTracks(nextTracks, t('已删除选中片段'))
  }, [activeProject, commitTracks, lockedTrackIds, selectedClipRef, t])

  const handleSplitAtPlayhead = useCallback(async () => {
    if (!activeProject) return
    const target = findSplitTarget(activeProject.tracks_json, selectedClipRef, playheadRef.current, lockedTrackIds)
    if (!target) {
      setNotice(t('请将播放指针移至未锁定片段内部（距两端至少 100ms）后再分割'))
      return
    }
    const res = splitClipAtTime(activeProject.tracks_json, target.trackId, target.clipId, playheadRef.current)
    if (!res) return
    await commitTracks(res.tracks, t('已在播放指针处分割片段'))
    const tr = res.tracks.find((item) => item.id === target.trackId)
    const right = tr?.clips.find((c) => c.id === res.rightClipId)
    if (right) syncInspectorFromClip(target.trackId, right)
  }, [activeProject, commitTracks, lockedTrackIds, selectedClipRef, syncInspectorFromClip, t])

  const handleDuplicateSelected = useCallback(async () => {
    if (!activeProject || !selectedClipRef) return
    if (lockedTrackIds.has(selectedClipRef.trackId)) {
      setNotice(t('该轨道已锁定，请先解锁再复制片段'))
      return
    }
    const res = duplicateClipInTrack(activeProject.tracks_json, selectedClipRef.trackId, selectedClipRef.clipId)
    if (!res) return
    await commitTracks(res.tracks, t('已复制选中片段'))
    const tr = res.tracks.find((item) => item.id === selectedClipRef.trackId)
    const copy = tr?.clips.find((c) => c.id === res.copyId)
    if (copy) syncInspectorFromClip(selectedClipRef.trackId, copy)
  }, [activeProject, commitTracks, lockedTrackIds, selectedClipRef, syncInspectorFromClip, t])

  const handleCloseGaps = async () => {
    if (!activeProject) return
    const targetTrack =
      (selectedClipRef && activeProject.tracks_json.find((tr) => tr.id === selectedClipRef.trackId)) ??
      activeProject.tracks_json.find((tr) => tr.kind === 'video' && tr.clips.length > 0) ??
      activeProject.tracks_json[0]
    if (!targetTrack) return
    if (lockedTrackIds.has(targetTrack.id)) {
      setNotice(t('该轨道已锁定，请先解锁再整理空隙'))
      return
    }
    const nextTracks = closeGapsInTrack(activeProject.tracks_json, targetTrack.id)
    await commitTracks(nextTracks, `${t('已顺延对齐轨道片段')}: ${targetTrack.name}`)
  }

  // NLE pointer drag & edge trim on clips + ruler scrubbing
  useEffect(() => {
    if (typeof window === 'undefined') return
    const onPointerMove = (ev: globalThis.PointerEvent) => {
      if (rulerScrubbingRef.current && rulerRef.current && totalMS > 0) {
        const rect = rulerRef.current.getBoundingClientRect()
        if (rect.width > 0) {
          const ratio = Math.max(0, Math.min(1, (ev.clientX - rect.left) / rect.width))
          setMediaDecodeError('')
          setPlayheadMs(ratio * totalMS)
        }
        return
      }
      const drag = dragStateRef.current
      if (!drag || drag.laneWidth <= 0 || totalMS <= 0) return
      const deltaPx = ev.clientX - drag.startX
      const deltaMs = Math.round((deltaPx / drag.laneWidth) * totalMS)

      const updatedTracks = drag.baselineTracks.map((tr) => {
        if (tr.id !== drag.trackId) return tr
        return {
          ...tr,
          clips: tr.clips.map((c) => {
            if (c.id !== drag.clipId) return c
            if (drag.mode === 'move') {
              const rawStart = Math.max(0, drag.origStartMs + deltaMs)
              const finalStart = snapEnabled
                ? snapTimeMs(rawStart, playheadRef.current, drag.baselineTracks, drag.clipId)
                : rawStart
              return { ...c, start_ms: finalStart }
            }
            if (drag.mode === 'trim-left') {
              const origEnd = drag.origStartMs + drag.origDurationMs
              let newStart = Math.max(0, Math.min(origEnd - MIN_CLIP_DURATION_MS, drag.origStartMs + deltaMs))
              if (snapEnabled) {
                newStart = Math.min(
                  origEnd - MIN_CLIP_DURATION_MS,
                  snapTimeMs(newStart, playheadRef.current, drag.baselineTracks, drag.clipId),
                )
              }
              const newDur = origEnd - newStart
              const trimDelta = newStart - drag.origStartMs
              return {
                ...c,
                start_ms: newStart,
                duration_ms: newDur,
                trim_in_ms: Math.max(0, drag.origTrimInMs + trimDelta),
              }
            }
            // trim-right
            const rawEnd = Math.max(drag.origStartMs + MIN_CLIP_DURATION_MS, drag.origStartMs + drag.origDurationMs + deltaMs)
            const finalEnd = snapEnabled
              ? Math.max(
                  drag.origStartMs + MIN_CLIP_DURATION_MS,
                  snapTimeMs(rawEnd, playheadRef.current, drag.baselineTracks, drag.clipId),
                )
              : rawEnd
            const newDur = finalEnd - drag.origStartMs
            return {
              ...c,
              duration_ms: newDur,
              trim_out_ms: drag.origTrimInMs + newDur,
            }
          }),
        }
      })
      drag.latestTracks = updatedTracks
      setActiveProject((prev) => (prev ? { ...prev, tracks_json: updatedTracks } : prev))
    }

    const onPointerUp = () => {
      rulerScrubbingRef.current = false
      const drag = dragStateRef.current
      if (!drag) return
      dragStateRef.current = null
      const moved = JSON.stringify(drag.latestTracks) !== JSON.stringify(drag.baselineTracks)
      if (moved) {
        void commitTracks(drag.latestTracks, undefined, drag.baselineTracks)
      }
    }

    window.addEventListener('pointermove', onPointerMove)
    window.addEventListener('pointerup', onPointerUp)
    return () => {
      window.removeEventListener('pointermove', onPointerMove)
      window.removeEventListener('pointerup', onPointerUp)
    }
  }, [commitTracks, setPlayheadMs, snapEnabled, totalMS])

  // Keyboard shortcuts (Space, S, Ctrl+Z, Ctrl+Shift+Z, Ctrl+D, ArrowLeft/Right, Home/End, Delete)
  useEffect(() => {
    if (typeof window === 'undefined' || !activeProject) return
    const onKeyDown = (ev: KeyboardEvent) => {
      const target = ev.target as HTMLElement | null
      if (
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable)
      ) {
        return
      }
      const mod = ev.metaKey || ev.ctrlKey
      if (mod && ev.key.toLowerCase() === 'z') {
        ev.preventDefault()
        if (ev.shiftKey) void handleRedo()
        else void handleUndo()
        return
      }
      if (mod && ev.key.toLowerCase() === 'd') {
        ev.preventDefault()
        void handleDuplicateSelected()
        return
      }
      if (ev.code === 'Space') {
        ev.preventDefault()
        if (totalMS > 0) {
          if (!playing && playheadRef.current >= totalMS) setPlayheadMs(0)
          setPlaying((p) => !p)
        }
        return
      }
      if (!mod && ev.key.toLowerCase() === 's') {
        ev.preventDefault()
        void handleSplitAtPlayhead()
        return
      }
      if (ev.key === 'ArrowLeft' || ev.key === 'ArrowRight') {
        ev.preventDefault()
        const step = ev.shiftKey ? 1000 : Math.round(1000 / Math.max(1, activeProject.fps || 25))
        const dir = ev.key === 'ArrowRight' ? 1 : -1
        setPlayheadMs(Math.max(0, Math.min(totalMS, playheadRef.current + dir * step)))
        return
      }
      if (ev.key === 'Home') {
        ev.preventDefault()
        setPlayheadMs(0)
        return
      }
      if (ev.key === 'End') {
        ev.preventDefault()
        setPlayheadMs(totalMS)
        return
      }
      if ((ev.key === 'Delete' || ev.key === 'Backspace') && selectedClipRef) {
        ev.preventDefault()
        void handleDeleteSelectedClip()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [
    activeProject,
    handleDeleteSelectedClip,
    handleDuplicateSelected,
    handleRedo,
    handleSplitAtPlayhead,
    handleUndo,
    playing,
    selectedClipRef,
    setPlayheadMs,
    totalMS,
  ])

  const startClipDrag = (
    ev: ReactPointerEvent<HTMLElement>,
    mode: ActiveDragState['mode'],
    trackId: string,
    clip: TimelineClip,
  ) => {
    if (ev.button !== 0 || lockedTrackIds.has(trackId) || !activeProject) return
    ev.preventDefault()
    ev.stopPropagation()
    const lane = (ev.currentTarget.closest('.studio-track-clips-canvas') as HTMLElement | null)
    const laneWidth = lane?.getBoundingClientRect().width || 600
    const baseline = cloneTracks(activeProject.tracks_json)
    dragStateRef.current = {
      mode,
      trackId,
      clipId: clip.id,
      startX: ev.clientX,
      laneWidth,
      origStartMs: clip.start_ms,
      origDurationMs: clip.duration_ms,
      origTrimInMs: clip.trim_in_ms ?? 0,
      origTrimOutMs: clip.trim_out_ms ?? clip.duration_ms,
      baselineTracks: baseline,
      latestTracks: baseline,
    }
  }

  const handleSaveSubtitleStyle = async () => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    setBusy(true)
    setError(null)
    try {
      const style: SubtitleStyle = {
        font_name: activeProject.subtitle_style?.font_name || 'Noto Sans CJK SC',
        font_size: Math.max(12, Math.min(160, Number(subFontSize) || 42)),
        primary_color: subPrimaryColor.trim() || '#FFFFFF',
        outline_color: subOutlineColor.trim() || '#000000',
        alignment: Math.max(1, Math.min(9, Number(subAlignment) || 2)),
        margin_v: Math.max(0, Math.min(activeProject.height, Number(subMarginV) || 48)),
      }
      const updated = await updateEditorProject(activeProject.id, {
        tracks_json: activeProject.tracks_json,
        subtitle_style: style,
      })
      setActiveProject(updated)
      setNotice(t('字幕样式已保存'))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleToggleDucking = async () => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    setBusy(true)
    setError(null)
    try {
      const updated = await updateEditorProject(activeProject.id, {
        tracks_json: activeProject.tracks_json,
        ducking_json: {
          ...activeProject.ducking_json,
          enabled: !activeProject.ducking_json.enabled,
        },
      })
      setActiveProject(updated)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  useEffect(() => onTaskRetried((task) => {
    if (task.id !== activeProject?.last_render_task_id) return
    activeRenderTaskIdRef.current = task.id
    setError(null)
    setPolledRenderTaskIds((prev) => ({ ...prev, [task.id]: false }))
  }), [activeProject?.last_render_task_id])

  const handleRenderMP4 = useCallback(async () => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    setRendering(true)
    setError(null)
    try {
      const res = await triggerEditorRender(activeProject.id, subtitleMode)
      activeRenderTaskIdRef.current = res.task_id
      setActiveProject((current) => current?.id === res.project.id
        ? { ...current, last_render_task_id: res.task_id, last_render_url: '' } : current)
      setNotice(`${t('已提交 FFmpeg 分段 MP4 渲染任务')}: ${res.task_id}`)
    } catch (err) {
      setError(err)
    } finally {
      setRendering(false)
    }
  }, [activeProject, subtitleMode, t, workspaceId])

  useEffect(() => {
    const taskId = activeProject?.last_render_task_id
    const projectId = activeProject?.id
    if (!taskId || !projectId || activeProject?.last_render_url || polledRenderTaskIds[taskId]) {
      return undefined
    }
    let cancelled = false
    const poll = async () => {
      try {
        const task = await getTask(taskId)
        if (cancelled) return
        if (!task || !task.status) {
          setPolledRenderTaskIds((prev) => ({ ...prev, [taskId]: true }))
          return
        }
        if (task.status === 'succeeded') {
          setPolledRenderTaskIds((prev) => ({ ...prev, [taskId]: true }))
          const url = String(task.result_json?.output_url ?? task.result_json?.media_url ?? '').trim()
          if (url) {
            setActiveProject((current) => current?.id === projectId && current.last_render_task_id === taskId
              ? { ...current, last_render_url: url } : current)
            setNotice(t('MP4 成片渲染完成，可直接预览或下载'))
          }
        } else if (task.status === 'failed' || task.status === 'cancelled') {
          setPolledRenderTaskIds((prev) => ({ ...prev, [taskId]: true }))
          if (!cancelled && task.error_message && activeRenderTaskIdRef.current === taskId) {
            setError(new Error(task.error_message))
          }
        }
      } catch {
        // ignore transient polling failure
      }
    }
    void poll()
    const timer = window.setInterval(() => {
      void poll()
    }, 3000)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [activeProject?.id, activeProject?.last_render_task_id, activeProject?.last_render_url, polledRenderTaskIds, t])

  const handleChangeAspectPreset = async (preset: string) => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    const specs: Record<string, { width: number; height: number }> = {
      '16:9': { width: 1920, height: 1080 },
      '9:16': { width: 1080, height: 1920 },
      '1:1': { width: 1080, height: 1080 },
    }
    const target = specs[preset]
    if (!target) return
    setBusy(true)
    setError(null)
    try {
      const updated = await updateEditorProject(activeProject.id, {
        width: target.width,
        height: target.height,
        fps: activeProject.fps || 25,
        tracks_json: activeProject.tracks_json,
      })
      setActiveProject(updated)
      setProjects((prev) => prev.map((p) => (p.id === updated.id ? updated : p)))
      setNotice(`${t('已切换工程画幅')}: ${target.width}x${target.height}`)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleExportJianYing = async () => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    setExporting(true)
    setError(null)
    try {
      const blob = await exportJianYingDraft(activeProject.id)
      const safeTitle = (activeProject.title || activeProject.id).replace(/[^a-zA-Z0-9_\u4e00-\u9fff-]+/g, '_')
      downloadBlob(blob, `${safeTitle}-jianying-draft.zip`)
      setNotice(`${t('已生成剪映专业版草稿压缩包')} (${blob.size} bytes)`)
    } catch (err) {
      setError(err)
    } finally {
      setExporting(false)
    }
  }

  useEffect(() => {
    if (!pendingUiAction || pendingUiAction.kind !== 'editor_action') return
    const p = pendingUiAction.params ?? {}
    const targetProjectId = String(p.project_id ?? '').trim()
    if (targetProjectId && activeProject?.id !== targetProjectId) {
      consumeUiAction(pendingUiAction.id)
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          next.set('project', targetProjectId)
          return next
        },
        { replace: true },
      )
      const seq = workspaceSeqRef.current
      void listEditorProjects(workspaceId)
        .then((items) => {
          if (workspaceSeqRef.current !== seq) return
          setProjects(items)
          return selectProject(targetProjectId, seq)
        })
        .catch(() => {
          void selectProject(targetProjectId, seq)
        })
      setNotice(t('AI 导演已切换目标剪辑工程'))
      return
    }
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    consumeUiAction(pendingUiAction.id)
    const op = String(p.action ?? 'open').trim()
    if (op === 'play') {
      setPlaying(true)
      setNotice(t('AI 导演已开始播放时间轴预览'))
    } else if (op === 'rough_cut') {
      void roughCutRef.current()
    } else if (op === 'render_mp4') {
      void handleRenderMP4()
    } else if (op === 'toggle_ducking') {
      void updateEditorProject(activeProject.id, {
        tracks_json: activeProject.tracks_json,
        ducking_json: {
          ...activeProject.ducking_json,
          enabled: !activeProject.ducking_json.enabled,
        },
      })
        .then((updated) => {
          setActiveProject(updated)
          setNotice(t('AI 导演已切换人声闪避 BGM 状态'))
        })
        .catch((err) => setError(err))
    } else {
      setNotice(t('AI 导演已就位当前剪辑工程'))
    }
  }, [activeProject, consumeUiAction, handleRenderMP4, pendingUiAction, selectProject, setSearchParams, t, workspaceId])

  const appendDroppedAssetToTrack = useCallback(async (dropped: StudioAssetItem, targetTrackId: string) => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    if (lockedTrackIds.has(targetTrackId)) {
      setNotice(t('该轨道已锁定，请先解锁再拖入资产'))
      return
    }
    const nextTracks = activeProject.tracks_json.map((tr) => {
      if (tr.id !== targetTrackId) return tr
      const start = tr.clips.reduce((acc, c) => Math.max(acc, c.start_ms + c.duration_ms), 0)
      return {
        ...tr,
        clips: [
          ...tr.clips,
          {
            id: `ast_${dropped.id}_${Date.now()}`,
            label: dropped.name,
            media_url: dropped.media_url,
            start_ms: start,
            duration_ms: 3000,
            trim_in_ms: 0,
            trim_out_ms: 3000,
            volume: 1,
          },
        ],
      }
    })
    await commitTracks(nextTracks, `${t('已将资产插入时间轴')}: ${dropped.name}`)
  }, [activeProject, commitTracks, lockedTrackIds, t, workspaceId])

  useEffect(() => {
    const onInsertAsset = (event: Event) => {
      const asset = (event as CustomEvent<StudioAssetItem>).detail
      if (!activeProject) return
      if (!asset?.media_url) {
        setNotice(t('该资产缺少有效媒体地址，无法引用'))
        return
      }
      const targetKind: TimelineTrack['kind'] = asset.kind === 'audio' ? 'voice' : 'video'
      const selectedTrack = selectedClipRef
        ? activeProject.tracks_json.find((tr) => tr.id === selectedClipRef.trackId)
        : undefined
      const targetTrack =
        (selectedTrack && (selectedTrack.kind === targetKind || (targetKind === 'voice' && ['bgm', 'sfx'].includes(selectedTrack.kind))))
          ? selectedTrack
          : activeProject.tracks_json.find((tr) => tr.kind === targetKind)
      if (!targetTrack) {
        setNotice(t('当前工程缺少匹配的轨道，请先新建轨道'))
        return
      }
      void appendDroppedAssetToTrack(asset, targetTrack.id)
    }
    window.addEventListener('studio-asset-insert', onInsertAsset)
    return () => window.removeEventListener('studio-asset-insert', onInsertAsset)
  }, [activeProject, appendDroppedAssetToTrack, selectedClipRef, t])

  const handleDropOnTrack = async (event: DragEvent<HTMLDivElement>, trackId: string) => {
    const raw = event.dataTransfer?.getData(STUDIO_ASSET_DRAG_MIME)
    if (!raw || !activeProject) return
    event.preventDefault()
    event.stopPropagation()
    try {
      const dropped = JSON.parse(raw) as StudioAssetItem
      if (!dropped.media_url) {
        setNotice(t('该资产缺少有效媒体地址，无法引用'))
        return
      }
      await appendDroppedAssetToTrack(dropped, trackId)
    } catch (err) {
      setError(err)
    }
  }

  const handleRootDrop = async (event: DragEvent<HTMLDivElement>) => {
    const raw = event.dataTransfer?.getData(STUDIO_ASSET_DRAG_MIME)
    if (!raw || !activeProject) return
    event.preventDefault()
    try {
      const dropped = JSON.parse(raw) as StudioAssetItem
      if (!dropped.media_url) {
        setNotice(t('该资产缺少有效媒体地址，无法引用'))
        return
      }
      const targetKind: TimelineTrack['kind'] = dropped.kind === 'audio' ? 'voice' : 'video'
      const firstTrack = activeProject.tracks_json.find((tr) => tr.kind === targetKind)
      if (!firstTrack) return
      await appendDroppedAssetToTrack(dropped, firstTrack.id)
    } catch (err) {
      setError(err)
    }
  }

  const activeVideoClip = preview?.videoClip ?? null
  const activeVideoUrl = activeVideoClip?.media_url
  const activeVideoIsLegacy = isLegacyS3Url(activeVideoUrl)
  const activeVideos = preview?.videos.filter((clip) => isRenderableMediaUrl(clip.media_url)) ?? []
  const srt = useMemo(() => timelineSrt(activeProject?.tracks_json ?? []), [activeProject])
  const canRoughCut = activeProject?.tracks_json.some((track) =>
    track.kind === 'video' && !track.muted && track.clips.some((clip) => isRenderableMediaUrl(clip.media_url)),
  )
  const projectID = activeProject?.id
  const hasUnfilledStoryboardClips = activeProject?.tracks_json.some((track) =>
    track.kind === 'video' && track.clips.some((clip) =>
      /^v_.+_\d+$/.test(clip.id) && !isRenderableMediaUrl(clip.media_url)),
  )
  const source = storyboardSource?.projectId === projectID ? storyboardSource?.source : null
  const hasMutedMedia = activeProject?.tracks_json.some((track) =>
    track.kind === 'video' && track.muted && track.clips.some((clip) => isRenderableMediaUrl(clip.media_url)),
  )

  useEffect(() => {
    if (!projectID || !hasUnfilledStoryboardClips) return
    const controller = new AbortController()
    void getEditorStoryboardSource(projectID, controller.signal).then(({ source }) => {
      if (!controller.signal.aborted) setStoryboardSource(source ? { projectId: projectID, source } : null)
    }).catch(() => {
      if (!controller.signal.aborted) setStoryboardSource(null)
    })
    return () => controller.abort()
  }, [hasUnfilledStoryboardClips, projectID])

  const handleRoughCut = async () => {
    if (!activeProject || !canRoughCut || roughCutRunning) return
    const seq = workspaceSeqRef.current
    setRoughCutRunning(true)
    setError(null)
    try {
      const draft = await createEditorRoughCut(activeProject.id)
      if (workspaceSeqRef.current !== seq) return
      setProjects((current) => [draft, ...current])
      setActiveProject(draft)
      setSelectedClipRef(null)
      setPlaying(false)
      setPlayheadMs(0)
      setMediaDecodeError('')
      resetHistory()
      setNotice(t('AI 粗剪已保存，可播放预览'))
    } catch (err) {
      if (workspaceSeqRef.current === seq) setError(err)
    } finally {
      setRoughCutRunning(false)
    }
  }
  roughCutRef.current = handleRoughCut

  const rulerTicks = useMemo(() => {
    if (totalMS <= 0) return [0]
    const segments = Math.max(4, Math.min(16, Math.round(6 * zoom)))
    const ticks: number[] = []
    for (let i = 0; i <= segments; i++) {
      ticks.push(Math.round((totalMS * i) / segments))
    }
    return ticks
  }, [totalMS, zoom])

  const selectedTrack = activeProject?.tracks_json.find((track) => track.id === selectedClipRef?.trackId)
  const keyClip = selectedTrack?.clips.find((clip) => clip.id === selectedClipRef?.clipId)
  const keyOffset = keyClip ? Math.round(playheadMs - keyClip.start_ms) : -1
  const updateKey = (remove: boolean) => {
    if (!activeProject || !keyClip || !selectedTrack || lockedTrackIds.has(selectedTrack.id)) return
    const keys = (keyClip.keyframes ?? []).filter((key) => key.property !== keyProperty || key.time_ms !== keyOffset)
    if (!remove) keys.push({ time_ms: keyOffset, property: keyProperty, value: Number(keyValue) })
    void commitTracks(activeProject.tracks_json.map((track) => track !== selectedTrack ? track : {
      ...track, clips: track.clips.map((clip) => clip === keyClip ? { ...clip, keyframes: keys } : clip),
    }))
  }

  const fps = activeProject?.fps || 25
  const frameStepMs = Math.max(1, Math.round(1000 / fps))
  const splitAvailable = Boolean(
    activeProject && findSplitTarget(activeProject.tracks_json, selectedClipRef, playheadMs, lockedTrackIds),
  )

  return (
    <div
      className="studio-editor-page"
      data-testid="editor-drop-zone"
      onDragOver={(e) => {
        if (e.dataTransfer?.types?.includes(STUDIO_ASSET_DRAG_MIME)) {
          e.preventDefault()
        }
      }}
      onDrop={(e) => void handleRootDrop(e)}
    >
      <div className="studio-editor-topbar">
        <div className="studio-editor-group">
          <StudioSelect
            disabled={roughCutRunning}
            value={activeProject?.id ?? ''}
            aria-label={t('选择剪辑工程')}
            options={projects.map((p) => ({ label: p.title, value: p.id }))}
            onChange={(id) => {
              setSearchParams(
                (prev) => {
                  const next = new URLSearchParams(prev)
                  if (id) next.set('project', id)
                  else next.delete('project')
                  return next
                },
                { replace: true },
              )
            }}
          />
          <StudioInput
            value={newTitle}
            onChange={setNewTitle}
            placeholder={t('输入新剪辑工程名称')}
            aria-label={t('输入新剪辑工程名称')}
          />
          <StudioButton variant="primary" loading={busy} onClick={() => void handleCreateProject()}>
            {t('新建剪辑工程')}
          </StudioButton>
          <StudioButton
            variant="danger"
            disabled={!activeProject || busy || roughCutRunning}
            onClick={() => setDeleteConfirmOpen(true)}
          >
            {t('删除工程')}
          </StudioButton>
        </div>

        <div className="studio-editor-group">
          <StudioButton variant="primary" disabled={!canRoughCut || busy} loading={roughCutRunning}
            onClick={() => void handleRoughCut()}>{t('一键 AI 剪辑')}</StudioButton>
          <StudioButton
            disabled={!activeProject}
            variant={activeProject?.ducking_json.enabled ? 'primary' : 'default'}
            active={Boolean(activeProject?.ducking_json.enabled)}
            onClick={() => void handleToggleDucking()}
          >
            {activeProject?.ducking_json.enabled ? t('人声闪避 BGM: 开启') : t('人声闪避 BGM: 关闭')}
          </StudioButton>
          <StudioButton disabled={!srt} onClick={() => downloadBlob(
            new Blob([srt], { type: 'text/plain;charset=utf-8' }), (activeProject?.title || 'subtitles') + '.srt',
          )}>{t('导出字幕')} SRT</StudioButton>
          {srt && (
            <div style={{ width: 128 }}>
              <StudioSelect size="small" aria-label={t('成片字幕')} value={subtitleMode}
                onChange={(value) => setSubtitleMode(value as SubtitleMode)}
                options={[
                  { label: t('烧录字幕'), value: 'burn' },
                  { label: t('可开关字幕'), value: 'embedded' },
                  { label: t('不含字幕'), value: 'off' },
                ]} />
            </div>
          )}
          <StudioButton disabled={!activeProject} loading={rendering} onClick={() => void handleRenderMP4()}>
            {t('流式渲染 MP4')}
          </StudioButton>
          <StudioButton
            variant="primary"
            disabled={!activeProject}
            loading={exporting}
            onClick={() => void handleExportJianYing()}
          >
            {t('导出剪映草稿包')}
          </StudioButton>
          <StudioButton
            disabled={!activeProject}
            data-testid="editor-douyin-publish-btn"
            onClick={() => setConnectorOpen(true)}
          >
            {t('抖音发布衔接')}
          </StudioButton>
        </div>
      </div>

      {error ? <StudioError error={error} /> : null}
      {activeProject && (!canRoughCut || (hasUnfilledStoryboardClips && source)) && (
        <div className="studio-callout-bar">
          <span role="status">{hasMutedMedia && !canRoughCut ? t('请开启包含素材的视频轨，再运行 AI 剪辑。')
            : source ? t('部分分镜还没有视频。生成后可将视频补入原时间轴。')
              : t('请向主视频轨添加视频或图像，再运行 AI 剪辑。')}</span>
          {source && hasUnfilledStoryboardClips && (
            <StudioButton size="small" variant="primary" onClick={() => {
              const query = new URLSearchParams({ series: source.series_id, episode: source.episode_id, editor: activeProject.id })
              navigate(`/studio/drama?${query}`)
            }}>{t('去漫剧工坊生成视频')}</StudioButton>
          )}
        </div>
      )}
      {notice && (
        <div>
          <StudioTag tone="success">{notice}</StudioTag>
        </div>
      )}

      {!activeProject ? (
        <StudioEmpty
          title={t('暂无剪辑工程')}
          description={t('在上方创建多轨剪辑工程，或从漫剧工坊一键推送镜头与配音进入时间轴')}
        />
      ) : (
        <>
          <div className="studio-editor-monitor">
            <div className="studio-editor-viewport">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <StudioTag>{`${activeProject.width}x${activeProject.height} @ ${activeProject.fps}fps`}</StudioTag>
                  <div style={{ width: 132 }}>
                    <StudioSelect
                      size="small"
                      aria-label={t('工程画幅规格')}
                      value={
                        activeProject.width === 1080 && activeProject.height === 1920
                          ? '9:16'
                          : activeProject.width === 1080 && activeProject.height === 1080
                            ? '1:1'
                            : '16:9'
                      }
                      onChange={(preset) => void handleChangeAspectPreset(preset)}
                      options={[
                        { label: '16:9 (1080p)', value: '16:9' },
                        { label: '9:16 (竖屏)', value: '9:16' },
                        { label: '1:1 (方形)', value: '1:1' },
                      ]}
                    />
                  </div>
                </div>
                <span className="studio-mono" style={{ fontSize: 12 }}>
                  {`${formatTimecode(playheadMs, fps)} / ${formatTimecode(totalMS, fps)}`}
                </span>
                <span className="studio-mono" style={{ color: 'var(--studio-muted)' }}>
                  {`${playheadMs} / ${totalMS} ms`}
                </span>
              </div>
              <div className="studio-editor-picture" style={{
                aspectRatio: activeProject.width + ' / ' + activeProject.height, position: 'relative',
                width: 'min(100%, ' + 460 * activeProject.width / activeProject.height + 'px)',
                containerType: 'size', background: 'black',
              }}>
                {activeVideos.map((clip) => {
                  const elapsed = playheadMs - clip.start_ms
                  const fade = Math.max(0, Math.min(1, elapsed / Math.max(1, clip.transition?.duration_ms ?? 0)))
                  const style = {
                    position: 'absolute', inset: 0, background: 'black',
                    opacity: Math.min(1, Math.max(0, keyed(clip, 'opacity', elapsed, 1))) *
                      (clip.transition?.kind === 'cross_dissolve' ? fade : 1),
                    clipPath: clip.transition?.kind === 'wipe' ? 'inset(0 ' + (1 - fade) * 100 + '% 0 0)' : undefined,
                    filter: clip.transition?.kind === 'fade_black' ? 'brightness(' + fade + ')' : undefined,
                    transformOrigin: 'top left',
                    transform: 'translate(' + keyed(clip, 'x', elapsed, 0) * 100 / activeProject.width + '%, ' +
                      keyed(clip, 'y', elapsed, 0) * 100 / activeProject.height + '%) scale(' +
                      Math.min(4, Math.max(.01, keyed(clip, 'scale', elapsed, 1))) + ')',
                  } as const
                  const onError = () => setMediaDecodeError(t('无法解码媒体片段') + ' ' + clip.label)
                  const src = resolveMediaUrl(clip.media_url!)
                  return isImageMediaUrl(clip.media_url) ? (
                    <img key={clip.id} src={src} alt={clip.label} onError={onError} style={style} />
                  ) : (
                    <video key={clip.id} src={src} preload="metadata" playsInline style={style}
                      aria-label={clip.label} crossOrigin={clip.media_url?.startsWith('/api/v1/media/') ? 'use-credentials' : undefined}
                      ref={(el) => {
                        if (el) videoPreviewRef.current.set(clip.id, el)
                        else videoPreviewRef.current.delete(clip.id)
                      }}
                      onLoadedMetadata={(event) => {
                        event.currentTarget.currentTime = Math.max(0, (elapsed + clip.trim_in_ms) / 1000)
                        setMediaDecodeError('')
                      }}
                      onError={onError}
                    />
                  )
                })}
                {!activeVideos.length && <div aria-hidden="true" data-testid="editor-preview-canvas"
                  style={{ position: 'absolute', inset: 0, background: 'black' }} />}
                <div style={{ position: 'absolute', left: '2%', bottom: `${Math.round(((activeProject?.subtitle_style?.margin_v ?? 48) / Math.max(1, activeProject?.height ?? 1080)) * 100)}%`, width: '96%', textAlign: 'center', lineHeight: 1.35,
                  font: `${Math.max(2.5, Number((((activeProject?.subtitle_style?.font_size ?? 42) / Math.max(1, activeProject?.height ?? 1080)) * 100).toFixed(2)))}cqh "${activeProject?.subtitle_style?.font_name || 'Noto Sans CJK SC'}", sans-serif`,
                  color: activeProject?.subtitle_style?.primary_color || 'white', whiteSpace: 'pre-wrap',
                  textShadow: `0 0 2px ${activeProject?.subtitle_style?.outline_color || 'black'}, 0 0 3px ${activeProject?.subtitle_style?.outline_color || 'black'}`, overflowWrap: 'anywhere' }}>
                  {preview?.subtitles.map((clip) => <div key={clip.id}>{clip.text}</div>)}
                </div>
              </div>
              {(activeVideoIsLegacy || mediaDecodeError) && (
                <div className="studio-editor-legacy-hint">
                  {mediaDecodeError || t('当前片段媒体为旧版 s3:// 或不可解码地址，无法播放真实画面/音频')}
                </div>
              )}
              <div style={{ textAlign: 'center', margin: '10px 0' }}>
                <div style={{ fontSize: 16, fontWeight: 600 }}>
                  {preview?.videoClip ? preview.videoClip.label : t('等待视频轨画面输入')}
                </div>
                {preview?.videoClip?.transition && preview.videoClip.transition.kind !== 'none' && (
                  <StudioTag tone="warning">{preview.videoClip.transition.kind}</StudioTag>
                )}
              </div>
              <div style={{ textAlign: 'center', minHeight: 24, fontSize: 14 }}>
                {preview?.subtitleClip?.text ?? ''}
              </div>
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div style={{ display: 'flex', gap: 6, alignItems: 'center', flexWrap: 'wrap' }}>
                <StudioButton size="small" disabled={!totalMS} onClick={() => { setPlaying(false); setPlayheadMs(0) }}>
                  {t('跳至开头')}
                </StudioButton>
                <StudioButton size="small" disabled={!totalMS} onClick={() => setPlayheadMs(Math.max(0, playheadMs - frameStepMs))}>
                  {t('上一帧')}
                </StudioButton>
                <StudioButton variant="primary" disabled={!totalMS} onClick={() => {
                  if (!playing && playheadMs >= totalMS) setPlayheadMs(0)
                  if (!playing) {
                    for (const media of videoPreviewRef.current.values()) void media.play().catch(() => {})
                  }
                  setPlaying(!playing)
                }}>
                  {playing ? t('暂停预监') : t('播放时间轴')}
                </StudioButton>
                <StudioButton size="small" disabled={!totalMS} onClick={() => setPlayheadMs(Math.min(totalMS, playheadMs + frameStepMs))}>
                  {t('下一帧')}
                </StudioButton>
                <div style={{ width: 78 }}>
                  <StudioSelect
                    size="small"
                    aria-label={t('倍速预监')}
                    value={String(playbackRate)}
                    onChange={(v) => setPlaybackRate(Number(v) || 1)}
                    options={[
                      { label: '0.5x', value: '0.5' },
                      { label: '1x', value: '1' },
                      { label: '1.5x', value: '1.5' },
                      { label: '2x', value: '2' },
                    ]}
                  />
                </div>
                {preview?.ducked ? (
                  <StudioTag tone="warning">
                    {`${t('人声触发 BGM 闪避压低')} (${Math.round(preview.bgmGain * 100)}%)`}
                  </StudioTag>
                ) : (
                  <StudioTag tone="success">{t('背景音乐正常增益 (100%)')}</StudioTag>
                )}
              </div>
              <input
                type="range"
                className="studio-editor-scrubber"
                aria-label={t('时间轴播放指针')}
                min={0}
                max={Math.max(1, totalMS)}
                step={1}
                value={playheadMs}
                onChange={(e) => { setMediaDecodeError(''); setPlayheadMs(Number(e.target.value)) }}
              />
              {activeProject.last_render_url && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 8, padding: 8, borderRadius: 8, border: '1px solid var(--studio-hairline)', background: 'var(--studio-canvas)' }}>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, flexWrap: 'wrap' }}>
                    <span className="studio-mono" style={{ fontSize: 12, color: 'var(--studio-muted)', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                      {`${t('最近成片导出地址')}: ${activeProject.last_render_url}`}
                    </span>
                    {isRenderableMediaUrl(activeProject.last_render_url) && (
                      <a href={resolveMediaUrl(activeProject.last_render_url)} download={`${activeProject.id}.mp4`}>
                        <StudioButton size="small" variant="primary">{t('下载 MP4')}</StudioButton>
                      </a>
                    )}
                  </div>
                  {isRenderableMediaUrl(activeProject.last_render_url) && (
                    <video
                      controls
                      preload="metadata"
                      crossOrigin="use-credentials"
                      src={resolveMediaUrl(activeProject.last_render_url)}
                      style={{ width: '100%', maxHeight: 180, borderRadius: 6 }}
                    />
                  )}
                </div>
              )}

              <div
                data-testid="editor-clip-inspector"
                className="studio-editor-inspector"
              >
                <strong style={{ fontSize: 13 }}>{t('片段属性检查器')}</strong>
                {!selectedClipRef ? (
                  <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                    {t('点击轨道中片段以编辑属性，或拖拽片段边缘微调入出点')}
                  </span>
                ) : (
                  <>
                    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
                      <StudioField label={t('名称')}>
                        {(props) => <StudioInput {...props} value={clipLabel} onChange={setClipLabel} />}
                      </StudioField>
                      <StudioField label={t('开始时间 (ms)')}>
                        {(props) => <StudioInput {...props} type="number" value={clipStartMs} onChange={setClipStartMs} />}
                      </StudioField>
                      <StudioField label={t('时长 (ms)')}>
                        {(props) => <StudioInput {...props} type="number" value={clipDurationMs} onChange={setClipDurationMs} />}
                      </StudioField>
                      <StudioField label={t('入点裁剪 (ms)')}>
                        {(props) => <StudioInput {...props} type="number" value={clipTrimInMs} onChange={setClipTrimInMs} />}
                      </StudioField>
                      <StudioField label={t('出点裁剪 (ms)')}>
                        {(props) => <StudioInput {...props} type="number" value={clipTrimOutMs} onChange={setClipTrimOutMs} />}
                      </StudioField>
                      <StudioField label={t('音量 (0-2)')}>
                        {(props) => <StudioInput {...props} type="number" value={clipVolume} onChange={setClipVolume} />}
                      </StudioField>
                      {selectedTrack?.kind !== 'subtitle' && (
                        <StudioField label={t('片段倍速')}>
                          {(props) => (
                            <StudioSelect
                              {...props}
                              value={clipSpeed}
                              onChange={setClipSpeed}
                              options={[
                                { label: '0.5x', value: '0.5' },
                                { label: '0.75x', value: '0.75' },
                                { label: '1x', value: '1' },
                                { label: '1.25x', value: '1.25' },
                                { label: '1.5x', value: '1.5' },
                                { label: '2x', value: '2' },
                              ]}
                            />
                          )}
                        </StudioField>
                      )}
                      {selectedTrack?.kind !== 'subtitle' && keyClip && (() => {
                        const matchingKeys = keyClip.keyframes?.filter((key) => key.property === keyProperty) ?? []
                        return (
                          <div style={{ gridColumn: '1 / -1', display: 'flex', flexDirection: 'column', gap: 8, paddingTop: 8, borderTop: '1px solid var(--studio-hairline)' }}>
                            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
                              <StudioSelect aria-label={t('关键帧属性')} value={keyProperty} onChange={setKeyProperty}
                                options={[
                                  { label: t('音量'), value: 'volume' }, { label: t('透明度'), value: 'opacity' },
                                  { label: t('缩放'), value: 'scale' }, { label: 'X (px)', value: 'x' }, { label: 'Y (px)', value: 'y' },
                                ].filter((entry) => selectedTrack?.kind === 'video' || selectedTrack?.kind === 'overlay' || entry.value === 'volume')} />
                              <StudioInput type="number" aria-label={t('关键帧数值')} value={keyValue} onChange={setKeyValue} />
                            </div>
                            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                              <StudioButton size="small" disabled={busy || !keyValue || !Number.isFinite(Number(keyValue)) ||
                                keyOffset < 0 || keyOffset > keyClip.duration_ms || lockedTrackIds.has(selectedTrack!.id)}
                                onClick={() => updateKey(false)}>{t('设置关键帧')}</StudioButton>
                              <StudioButton size="small" disabled={busy || !keyClip.keyframes?.some((key) =>
                                key.property === keyProperty && key.time_ms === keyOffset)}
                                onClick={() => updateKey(true)}>{t('删除关键帧')}</StudioButton>
                            </div>
                            {matchingKeys.length > 0 && (
                              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                                {matchingKeys.map((key) => (
                                  <StudioButton key={key.time_ms} size="small" onClick={() => {
                                    setPlayheadMs(keyClip.start_ms + key.time_ms)
                                    setKeyValue(String(key.value))
                                  }}>
                                    <span className="studio-tabular">{key.time_ms}ms · {key.value}</span>
                                  </StudioButton>
                                ))}
                              </div>
                            )}
                          </div>
                        )
                      })()}
                      <StudioField label={t('转场效果')}>
                        {(props) => (
                          <StudioSelect
                            {...props}
                            value={clipTransitionKind}
                            onChange={(v) => setClipTransitionKind(v as TransitionSpec['kind'])}
                            options={[
                              { label: t('无转场'), value: 'none' },
                              { label: t('叠化 (Cross Dissolve)'), value: 'cross_dissolve' },
                              { label: t('向右擦除'), value: 'wipe' },
                              { label: t('淡入黑场 (Fade Black)'), value: 'fade_black' },
                            ]}
                          />
                        )}
                      </StudioField>
                      <StudioField label={t('转场时长 (ms)')}>
                        {(props) => (
                          <StudioInput
                            {...props}
                            type="number"
                            disabled={clipTransitionKind === 'none'}
                            value={clipTransitionMs}
                            onChange={setClipTransitionMs}
                          />
                        )}
                      </StudioField>
                    </div>
                    <StudioField label={t('字幕文本')}>
                      {(props) => <StudioInput {...props} value={clipText} onChange={setClipText} />}
                    </StudioField>
                    {activeProject.tracks_json.find((tr) => tr.id === selectedClipRef.trackId)?.kind !== 'subtitle' && (
                      <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                        {workspaceAssets.filter((a) => isRenderableMediaUrl(a.media_url)).length > 0 && (
                          <StudioField label={t('从企业素材库选取')}>
                            {(props) => (
                              <StudioSelect
                                id={props.id}
                                value={workspaceAssets.some((a) => a.media_url === clipMediaUrl) ? clipMediaUrl : ''}
                                placeholder={t('选择已保存资产填充片段媒体')}
                                options={workspaceAssets
                                  .filter((a) => isRenderableMediaUrl(a.media_url))
                                  .map((a) => ({ label: `${a.name} (${a.kind})`, value: a.media_url }))}
                                onChange={(url) => {
                                  setClipMediaUrl(url)
                                  const matched = workspaceAssets.find((a) => a.media_url === url)
                                  if (matched && (!clipLabel || /^(video|voice|bgm)_\d+$/.test(clipLabel))) {
                                    setClipLabel(matched.name)
                                  }
                                }}
                              />
                            )}
                          </StudioField>
                        )}
                        <StudioField label={t('片段媒体地址')}>
                          {(props) => (
                            <StudioInput
                              {...props}
                              value={clipMediaUrl}
                              placeholder={t('粘贴 /api/v1/media/... 或从左侧资产抽屉插入引用')}
                              onChange={setClipMediaUrl}
                            />
                          )}
                        </StudioField>
                      </div>
                    )}
                    <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                      <StudioButton size="small" variant="primary" loading={busy} onClick={() => void handleSaveSelectedClip()}>
                        {t('保存片段修改')}
                      </StudioButton>
                      <StudioButton size="small" disabled={busy} onClick={() => void handleDeleteSelectedClip()}>
                        {t('删除片段')}
                      </StudioButton>
                    </div>
                  </>
                )}
                {activeProject && (
                  <div style={{ marginTop: 12, paddingTop: 10, borderTop: '1px solid var(--studio-hairline)', display: 'flex', flexDirection: 'column', gap: 8 }}>
                    <strong style={{ fontSize: 12 }}>{t('字幕样式设置')}</strong>
                    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
                      <StudioField label={t('字号 (px)')}>
                        {(props) => <StudioInput {...props} type="number" value={subFontSize} onChange={setSubFontSize} />}
                      </StudioField>
                      <StudioField label={t('底部边距 (px)')}>
                        {(props) => <StudioInput {...props} type="number" value={subMarginV} onChange={setSubMarginV} />}
                      </StudioField>
                      <StudioField label={t('字幕主色')}>
                        {(props) => <StudioInput {...props} value={subPrimaryColor} onChange={setSubPrimaryColor} />}
                      </StudioField>
                      <StudioField label={t('描边颜色')}>
                        {(props) => <StudioInput {...props} value={subOutlineColor} onChange={setSubOutlineColor} />}
                      </StudioField>
                      <StudioField label={t('对齐位置')}>
                        {(props) => (
                          <StudioSelect
                            {...props}
                            value={subAlignment}
                            onChange={setSubAlignment}
                            options={[
                              { label: t('底部居中'), value: '2' },
                              { label: t('屏幕居中'), value: '5' },
                              { label: t('顶部居中'), value: '8' },
                            ]}
                          />
                        )}
                      </StudioField>
                    </div>
                    <StudioButton size="small" loading={busy} onClick={() => void handleSaveSubtitleStyle()}>
                      {t('保存字幕样式')}
                    </StudioButton>
                  </div>
                )}
              </div>
            </div>
          </div>

          <div className="studio-editor-nle-toolbar" data-testid="editor-nle-toolbar">
            <div className="studio-editor-nle-group">
              <div style={{ width: 118 }}>
                <StudioSelect size="small" aria-label={t('轨道类型')} value={newTrack}
                  onChange={(kind) => setNewTrack(kind as TimelineTrack['kind'])}
                  options={[
                    { label: t('音效轨'), value: 'sfx' }, { label: t('视频轨'), value: 'video' },
                    { label: t('画中画/贴纸轨'), value: 'overlay' },
                    { label: t('配音轨'), value: 'voice' }, { label: t('背景音乐轨'), value: 'bgm' },
                    { label: t('字幕轨'), value: 'subtitle' },
                  ]} />
              </div>
              <StudioButton size="small" disabled={busy} onClick={() => void commitTracks([
                ...activeProject.tracks_json,
                { id: 'track_' + Date.now(), name: newTrack + ' ' + (activeProject.tracks_json.length + 1),
                  kind: newTrack, muted: false, clips: [] },
              ])}>{t('添加轨道')}</StudioButton>
              <StudioButton size="small" disabled={busy || historyPast.length === 0} onClick={() => void handleUndo()}>
                {t('撤销')}
              </StudioButton>
              <StudioButton size="small" disabled={busy || historyFuture.length === 0} onClick={() => void handleRedo()}>
                {t('重做')}
              </StudioButton>
              <StudioButton size="small" disabled={busy || !splitAvailable} onClick={() => void handleSplitAtPlayhead()}>
                {t('分割片段')}
              </StudioButton>
              <StudioButton size="small" disabled={busy || !selectedClipRef} onClick={() => void handleDuplicateSelected()}>
                {t('复制片段')}
              </StudioButton>
              <StudioButton size="small" disabled={busy || activeProject.tracks_json.length === 0} onClick={() => void handleCloseGaps()}>
                {t('消除空隙')}
              </StudioButton>
              <StudioButton
                size="small"
                variant={snapEnabled ? 'primary' : 'default'}
                active={snapEnabled}
                onClick={() => setSnapEnabled((s) => !s)}
              >
                {snapEnabled ? t('磁吸对齐: 开') : t('磁吸对齐: 关')}
              </StudioButton>
              <StudioButton
                size="small"
                disabled={busy || !activeProject}
                onClick={() => void handleChangeAspectPreset('9:16')}
              >
                {t('竖屏适配')}
              </StudioButton>
              <div style={{ width: 76 }}>
                <StudioInput
                  type="number"
                  aria-label={t('字幕偏移 ms')}
                  value={subtitleShiftMs}
                  onChange={setSubtitleShiftMs}
                />
              </div>
              <StudioButton
                size="small"
                disabled={busy || !activeProject}
                onClick={() => {
                  const delta = Math.round(Number(subtitleShiftMs) || 0)
                  if (!delta) return
                  const next = activeProject.tracks_json.map((tr) =>
                    tr.kind !== 'subtitle'
                      ? tr
                      : {
                          ...tr,
                          clips: tr.clips.map((c) => ({
                            ...c,
                            start_ms: Math.max(0, c.start_ms + delta),
                          })),
                        },
                  )
                  void commitTracks(next)
                  setNotice(`${t('字幕时间已偏移')} ${delta > 0 ? `+${delta}` : delta}ms`)
                }}
              >
                {t('字幕偏移')}
              </StudioButton>
              <div style={{ width: 106 }}>
                <StudioSelect
                  size="small"
                  aria-label={t('节拍 BPM')}
                  value={beatBpm}
                  onChange={setBeatBpm}
                  options={[
                    { label: '90 BPM', value: '90' },
                    { label: '120 BPM', value: '120' },
                    { label: '140 BPM', value: '140' },
                  ]}
                />
              </div>
              <StudioButton
                size="small"
                disabled={busy || !activeProject || totalMS <= 0}
                onClick={() => {
                  const interval = Math.max(250, Math.round(60000 / Math.max(60, Number(beatBpm) || 120)))
                  const clips = []
                  for (let ms = 0, idx = 1; ms < totalMS && idx <= 64; ms += interval, idx++) {
                    clips.push({
                      id: `beat_${Date.now()}_${idx}`,
                      label: `Beat ${idx}`,
                      start_ms: ms,
                      duration_ms: 150,
                      trim_in_ms: 0,
                      trim_out_ms: 150,
                      volume: 0,
                      text: `♪ ${idx}`,
                    })
                  }
                  void commitTracks([
                    ...activeProject.tracks_json,
                    { id: `tr_beat_${Date.now()}`, kind: 'subtitle', name: `${beatBpm} BPM`, muted: true, clips },
                  ])
                  setNotice(`${t('已生成节拍标记')} (${clips.length})`)
                }}
              >
                {t('节拍标记')}
              </StudioButton>
            </div>
            <div className="studio-editor-nle-group">
              <StudioButton size="small" onClick={() => setZoom((z) => Math.max(0.5, Number((z - 0.25).toFixed(2))))}>
                -
              </StudioButton>
              <span className="studio-mono" style={{ fontSize: 12, minWidth: 46, textAlign: 'center' }}>
                {`${Math.round(zoom * 100)}%`}
              </span>
              <StudioButton size="small" onClick={() => setZoom((z) => Math.min(4, Number((z + 0.25).toFixed(2))))}>
                +
              </StudioButton>
              <StudioButton size="small" onClick={() => setZoom(1)}>
                {t('适应窗口')}
              </StudioButton>
            </div>
          </div>

          <div className="studio-editor-tracks">
            <div className="studio-editor-ruler-row">
              <span className="studio-mono" style={{ fontSize: 11, color: 'var(--studio-muted)' }}>
                {t('时间标尺 (点击/拖拽定位)')}
              </span>
              <div className="studio-editor-ruler-scroll">
                <div
                  ref={rulerRef}
                  className="studio-editor-ruler-track"
                  style={{ width: `${Math.max(100, zoom * 100)}%` }}
                  data-testid="editor-time-ruler"
                  onPointerDown={(ev) => {
                    if (totalMS <= 0 || !rulerRef.current) return
                    ev.preventDefault()
                    rulerScrubbingRef.current = true
                    const rect = rulerRef.current.getBoundingClientRect()
                    if (rect.width > 0) {
                      const ratio = Math.max(0, Math.min(1, (ev.clientX - rect.left) / rect.width))
                      setMediaDecodeError('')
                      setPlayheadMs(ratio * totalMS)
                    }
                  }}
                >
                  {rulerTicks.map((tickMs, idx) => (
                    <span
                      key={`${tickMs}-${idx}`}
                      className="studio-editor-ruler-tick"
                      style={{ left: `${totalMS > 0 ? (tickMs / totalMS) * 100 : 0}%` }}
                    >
                      {formatTimecode(tickMs, fps)}
                    </span>
                  ))}
                  <span
                    aria-hidden="true"
                    className="studio-editor-ruler-cap"
                    style={{ left: `${playheadMs / Math.max(1, totalMS) * 100}%` }}
                  />
                </div>
              </div>
            </div>

            {activeProject.tracks_json.map((track) => {
              const isLocked = lockedTrackIds.has(track.id)
              const isSolo = soloTrackId === track.id
              return (
                <div
                  key={track.id}
                  className="studio-track-row"
                  data-kind={track.kind}
                  data-testid={`editor-track-${track.id}`}
                  onDragOver={(e) => {
                    if (e.dataTransfer?.types?.includes(STUDIO_ASSET_DRAG_MIME)) {
                      e.preventDefault()
                    }
                  }}
                  onDrop={(e) => void handleDropOnTrack(e, track.id)}
                >
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                    <strong>{track.name}</strong>
                    <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                      <StudioTag>{track.kind}</StudioTag>
                      <StudioButton size="small" onClick={() => void handleToggleTrackMute(track.id)}>
                        {track.muted ? t('取消静音') : t('静音')}
                      </StudioButton>
                      <StudioButton
                        size="small"
                        variant={isSolo ? 'primary' : 'default'}
                        active={isSolo}
                        onClick={() => setSoloTrackId((prev) => (prev === track.id ? null : track.id))}
                      >
                        {isSolo ? t('独奏中') : t('独奏')}
                      </StudioButton>
                      <StudioButton
                        size="small"
                        variant={isLocked ? 'primary' : 'default'}
                        active={isLocked}
                        onClick={() => handleToggleTrackLock(track.id)}
                      >
                        {isLocked ? t('解锁') : t('锁定')}
                      </StudioButton>
                      <StudioButton size="small" onClick={() => void handleAddSampleClip(track.id, track.kind)}>
                        {t('添加片段')}
                      </StudioButton>
                    </div>
                  </div>
                  <div className="studio-track-clips-scroll">
                    <div
                      className="studio-track-clips studio-track-clips-canvas"
                      style={{ width: `${Math.max(100, zoom * 100)}%` }}
                    >
                      {track.clips.map((clip) => {
                        const isSelected =
                          selectedClipRef?.trackId === track.id && selectedClipRef.clipId === clip.id
                        return (
                          <button
                            key={clip.id}
                            type="button"
                            aria-pressed={isSelected}
                            title={clip.label}
                            data-kind={track.kind}
                            data-testid={`editor-clip-${clip.id}`}
                            className={`studio-track-clip${isLocked ? ' is-locked' : ''}`}
                            style={{
                              insetInlineStart: `${clip.start_ms / Math.max(1, totalMS) * 100}%`,
                              width: `${clip.duration_ms / Math.max(1, totalMS) * 100}%`,
                            }}
                            onPointerDown={(ev) => startClipDrag(ev, 'move', track.id, clip)}
                            onClick={() => syncInspectorFromClip(track.id, clip)}
                          >
                            <span
                              aria-hidden="true"
                              className="studio-clip-handle-left"
                              onPointerDown={(ev) => startClipDrag(ev, 'trim-left', track.id, clip)}
                            />
                            <strong>{clip.label}</strong>
                            <span className="studio-mono">{`${clip.start_ms}-${clip.start_ms + clip.duration_ms}ms`}</span>
                            {clip.text && <span>{clip.text}</span>}
                            <span
                              aria-hidden="true"
                              className="studio-clip-handle-right"
                              onPointerDown={(ev) => startClipDrag(ev, 'trim-right', track.id, clip)}
                            />
                          </button>
                        )
                      })}
                      <span
                        aria-hidden="true"
                        className="studio-editor-playhead"
                        style={{ insetInlineStart: `${playheadMs / Math.max(1, totalMS) * 100}%` }}
                      />
                    </div>
                  </div>
                </div>
              )
            })}
          </div>
        </>
      )}

      <ConnectorPickerModal
        open={connectorOpen}
        initialConnector="douyin"
        initialTab="publish"
        onClose={() => setConnectorOpen(false)}
        publishDefaults={
          activeProject
            ? {
                projectId: activeProject.id,
                title: activeProject.title,
                width: activeProject.width,
                height: activeProject.height,
                durationSec: Math.round(totalMS / 1000),
              }
            : undefined
        }
        onExportJianYing={activeProject ? () => void handleExportJianYing() : undefined}
        onRenderMP4={activeProject ? () => void handleRenderMP4() : undefined}
      />

      {deleteConfirmOpen && activeProject && (
        <ConfirmDialog
          title={t('确认删除剪辑工程')}
          message={`${t('删除剪辑工程后其时间轴与字幕配置将不可恢复，是否继续？')} (${activeProject.title})`}
          confirmLabel={t('确认删除')}
          cancelLabel={t('取消')}
          busy={busy}
          onConfirm={() => void handleDeleteProject()}
          onCancel={() => setDeleteConfirmOpen(false)}
        />
      )}
    </div>
  )
}
