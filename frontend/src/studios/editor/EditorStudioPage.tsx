import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import { useNavigate, useOutletContext, useSearchParams } from 'react-router-dom'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import { STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../../asset-drawer/AssetDrawer'
import { ConnectorPickerModal } from '../../components/ConnectorPickerModal'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioInput } from '../../design-system/components/StudioInput'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import {
  createEditorProject,
  createEditorRoughCut,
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
} from '../../services/editor'
import { useShellStore } from '../../stores/shell'
import '../drama/drama.css'
import { downloadBlob } from '../download'
import {
  TimelinePreviewAudioEngine,
  computeTotalDurationMS,
  findActivePreviewAtTime,
} from './audioEngine'

function isImageMediaUrl(url?: string): boolean {
  if (!url) return false
  return /^data:image\//i.test(url) || /\.(png|jpe?g|webp|gif)(\?|#|$)/i.test(url)
}

export function EditorStudioPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const requestedProject = searchParams.get('project')
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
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
  const [notice, setNotice] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [roughCutRunning, setRoughCutRunning] = useState(false)
  const [storyboardSource, setStoryboardSource] = useState<{ projectId: string; source: EditorStoryboardSource } | null>(null)
  const [rendering, setRendering] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [mediaDecodeError, setMediaDecodeError] = useState('')
  const [connectorOpen, setConnectorOpen] = useState(false)

  // Selected clip & inspector fields (BUG-05)
  const [selectedClipRef, setSelectedClipRef] = useState<{ trackId: string; clipId: string } | null>(null)
  const [clipLabel, setClipLabel] = useState('')
  const [clipStartMs, setClipStartMs] = useState('0')
  const [clipDurationMs, setClipDurationMs] = useState('3000')
  const [clipTrimInMs, setClipTrimInMs] = useState('0')
  const [clipTrimOutMs, setClipTrimOutMs] = useState('3000')
  const [clipVolume, setClipVolume] = useState('1')
  const [clipText, setClipText] = useState('')

  const previewCanvasRef = useRef<HTMLCanvasElement | null>(null)
  const videoPreviewRef = useRef<HTMLVideoElement | null>(null)
  const audioEngineRef = useRef<TimelinePreviewAudioEngine | null>(null)
  const workspaceSeqRef = useRef(0)

  const selectProject = useCallback(
    async (id: string, seq = workspaceSeqRef.current) => {
      if (!id) {
        setActiveProject(null)
        setSelectedClipRef(null)
        return
      }
      setError(null)
      try {
        const p = await getEditorProject(id)
        if (workspaceSeqRef.current !== seq) return
        setActiveProject(p)
        setSelectedClipRef(null)
        setPlayheadMs(0)
        setPlaying(false)
        setMediaDecodeError('')
      } catch (err) {
        if (workspaceSeqRef.current === seq) setError(err)
      }
    },
    [setPlayheadMs],
  )

  useEffect(() => {
    const seq = ++workspaceSeqRef.current
    // Immediately clear stale previous-workspace project & playback state (BUG-03)
    setProjects([])
    setActiveProject(null)
    setSelectedClipRef(null)
    setPlaying(false)
    setPlayheadMs(0)
    setNotice('')
    setError(null)
    setMediaDecodeError('')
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
  }, [requestedProject, selectProject, setPlayheadMs, workspaceId])

  const totalMS = useMemo(
    () => (activeProject ? computeTotalDurationMS(activeProject.tracks_json) : 0),
    [activeProject],
  )

  useEffect(() => {
    if (!playing || totalMS <= 0 || typeof window === 'undefined') return
    let lastTs = performance.now()
    let rafId = 0
    const tick = (now: number) => {
      const delta = Math.max(0, now - lastTs)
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
  }, [playing, setPlayheadMs, totalMS])

  const preview = useMemo(() => {
    if (!activeProject) return null
    const sampleTime = Math.min(playheadMs, Math.max(0, totalMS - 1))
    return findActivePreviewAtTime(sampleTime, activeProject.tracks_json, activeProject.ducking_json)
  }, [activeProject, playheadMs, totalMS])

  useEffect(() => {
    if (!audioEngineRef.current) {
      audioEngineRef.current = new TimelinePreviewAudioEngine()
    }
    const engine = audioEngineRef.current
    if (playing) {
      engine.start()
      engine.updateMix(preview, playheadMs)
    } else {
      engine.stop()
    }
  }, [playheadMs, playing, preview])

  useEffect(() => {
    const v = videoPreviewRef.current
    const vClip = preview?.videoClip
    if (!v || !vClip || !isRenderableMediaUrl(vClip.media_url) || isImageMediaUrl(vClip.media_url)) {
      return
    }
    const clipTime = Math.max(0, (playheadMs - vClip.start_ms + (vClip.trim_in_ms ?? 0)) / 1000)
    const targetSec = Number.isFinite(v.duration) ? Math.min(clipTime, Math.max(0, v.duration - 0.01)) : clipTime
    v.volume = Math.max(0, Math.min(1, vClip.volume ?? 1))
    const seekTolerance = playing ? 0.35 : 0.025
    if (v.readyState >= 1 && Math.abs(v.currentTime - targetSec) > seekTolerance) {
      try {
        v.currentTime = targetSec
      } catch {
        // ignore seek before metadata
      }
    }
    if (playing && v.paused && (!v.ended || targetSec < v.duration)) {
      void v.play().catch((err: unknown) => {
        if (err instanceof DOMException && err.name === 'NotAllowedError') v.muted = true
      })
    } else if (!playing && !v.paused) {
      v.pause()
    }
  }, [playheadMs, playing, preview?.videoClip])

  useEffect(() => {
    return () => {
      audioEngineRef.current?.stop()
    }
  }, [])

  useEffect(() => {
    const canvas = previewCanvasRef.current
    if (!canvas || !activeProject) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    ctx.fillStyle = '#0b1220'
    ctx.fillRect(0, 0, canvas.width, canvas.height)

    ctx.fillStyle = '#1e293b'
    ctx.fillRect(20, 20, canvas.width - 40, canvas.height - 84)

    ctx.fillStyle = '#94a3b8'
    ctx.font = '12px monospace'
    ctx.fillText(`${activeProject.width}x${activeProject.height} @ ${activeProject.fps}fps`, 32, 42)
    ctx.fillText(`${playheadMs} / ${totalMS} ms`, canvas.width - 150, 42)

    ctx.fillStyle = '#f8fafc'
    ctx.font = 'bold 22px sans-serif'
    ctx.textAlign = 'center'
    ctx.fillText(preview?.videoClip ? preview.videoClip.label : 'Waiting for video clip', canvas.width / 2, 160)

    if (preview?.subtitleClip?.text) {
      ctx.fillStyle = 'rgba(15, 23, 42, 0.85)'
      ctx.fillRect(60, canvas.height - 108, canvas.width - 120, 34)
      ctx.fillStyle = '#fde68a'
      ctx.font = '15px sans-serif'
      ctx.fillText(preview.subtitleClip.text, canvas.width / 2, canvas.height - 86)
    }

    ctx.textAlign = 'left'
    ctx.fillStyle = '#334155'
    ctx.fillRect(20, canvas.height - 46, canvas.width - 40, 20)
    const gainWidth = Math.round((canvas.width - 40) * (preview?.bgmGain ?? 1))
    ctx.fillStyle = preview?.ducked ? '#f59e0b' : '#10b981'
    ctx.fillRect(20, canvas.height - 46, gainWidth, 20)
  }, [activeProject, playheadMs, preview, totalMS])

  const syncInspectorFromClip = (trackId: string, clip: TimelineClip) => {
    setMediaDecodeError('')
    setPlayheadMs(clip.start_ms)
    setSelectedClipRef({ trackId, clipId: clip.id })
    setClipLabel(clip.label)
    setClipStartMs(String(clip.start_ms))
    setClipDurationMs(String(clip.duration_ms))
    setClipTrimInMs(String(clip.trim_in_ms ?? 0))
    setClipTrimOutMs(String(clip.trim_out_ms ?? clip.duration_ms))
    setClipVolume(String(clip.volume ?? 1))
    setClipText(clip.text ?? '')
  }

  const persistTracks = async (nextTracks: TimelineTrack[], successNotice?: string) => {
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
  }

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
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleAddSampleClip = async (trackId: string, kind: TimelineTrack['kind']) => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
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
    await persistTracks(nextTracks)
  }

  const handleToggleTrackMute = async (trackId: string) => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    const nextTracks = activeProject.tracks_json.map((tr) =>
      tr.id === trackId ? { ...tr, muted: !tr.muted } : tr,
    )
    await persistTracks(nextTracks)
  }

  const handleSaveSelectedClip = async () => {
    if (!activeProject || !selectedClipRef) return
    const nextStart = Math.max(0, Number(clipStartMs) || 0)
    const nextDur = Math.max(100, Number(clipDurationMs) || 1000)
    const nextTrimIn = Math.max(0, Number(clipTrimInMs) || 0)
    const nextTrimOut = Math.max(nextTrimIn + 100, Number(clipTrimOutMs) || nextTrimIn + nextDur)
    const nextVol = Math.max(0, Math.min(2, Number(clipVolume) || 0))
    const nextTracks = activeProject.tracks_json.map((tr) => {
      if (tr.id !== selectedClipRef.trackId) return tr
      return {
        ...tr,
        clips: tr.clips.map((c) =>
          c.id === selectedClipRef.clipId
            ? {
                ...c,
                label: clipLabel.trim() || c.label,
                start_ms: nextStart,
                duration_ms: nextDur,
                trim_in_ms: nextTrimIn,
                trim_out_ms: nextTrimOut,
                volume: nextVol,
                text: tr.kind === 'subtitle' || c.text !== undefined ? clipText : c.text,
              }
            : c,
        ),
      }
    })
    await persistTracks(nextTracks)
  }

  const handleDeleteSelectedClip = async () => {
    if (!activeProject || !selectedClipRef) return
    const nextTracks = activeProject.tracks_json.map((tr) =>
      tr.id === selectedClipRef.trackId
        ? { ...tr, clips: tr.clips.filter((c) => c.id !== selectedClipRef.clipId) }
        : tr,
    )
    setSelectedClipRef(null)
    await persistTracks(nextTracks)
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

  const handleRenderMP4 = async () => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
    setRendering(true)
    setError(null)
    try {
      const res = await triggerEditorRender(activeProject.id)
      setActiveProject(res.project)
      setNotice(`${t('已提交 FFmpeg 分段 MP4 渲染任务')}: ${res.task_id}`)
    } catch (err) {
      setError(err)
    } finally {
      setRendering(false)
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

  const appendDroppedAssetToTrack = async (dropped: StudioAssetItem, targetTrackId: string) => {
    if (!activeProject || activeProject.workspace_id !== workspaceId) return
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
    await persistTracks(nextTracks, `${t('已从资产抽屉拖入时间轴')}: ${dropped.name}`)
  }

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
  const activeVideoRenderable = isRenderableMediaUrl(activeVideoUrl)
  const activeVideoIsLegacy = isLegacyS3Url(activeVideoUrl)
  const fade = activeVideoClip?.transition
  const mediaOpacity = fade?.kind === 'fade_black' && activeVideoClip
    ? Math.min(1, (playheadMs - activeVideoClip.start_ms) / Math.max(1, fade.duration_ms))
    : 1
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
      setNotice(t('AI 粗剪已保存，可播放预览'))
    } catch (err) {
      if (workspaceSeqRef.current === seq) setError(err)
    } finally {
      setRoughCutRunning(false)
    }
  }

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
            onChange={(id) => void selectProject(id)}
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
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <StudioTag>{`${activeProject.width}x${activeProject.height} @ ${activeProject.fps}fps`}</StudioTag>
                <span className="studio-mono">{`${playheadMs} / ${totalMS} ms`}</span>
              </div>
              {activeVideoRenderable && (
                <div className="studio-editor-picture" style={{ aspectRatio: `${activeProject.width} / ${activeProject.height}` }}>
                  {isImageMediaUrl(activeVideoUrl) ? (
                    <img
                      src={resolveMediaUrl(activeVideoUrl)}
                      alt={activeVideoClip?.label ?? t('媒体预览')}
                      onError={() => setMediaDecodeError(t('当前片段媒体为旧版 s3:// 或不可解码地址，无法播放真实画面/音频'))}
                      style={{ opacity: mediaOpacity }}
                    />
                  ) : (
                    <video
                      key={activeVideoUrl}
                      ref={videoPreviewRef}
                      width={activeProject.width}
                      height={activeProject.height}
                      aria-label={activeVideoClip?.label ?? t('媒体预览')}
                      preload="metadata"
                      crossOrigin={activeVideoUrl?.startsWith('/api/v1/media/') ? 'use-credentials' : undefined}
                      src={resolveMediaUrl(activeVideoUrl)}
                      playsInline
                      onLoadedMetadata={(event) => {
                        if (!activeVideoClip) return
                        const offset = (playheadMs - activeVideoClip.start_ms + activeVideoClip.trim_in_ms) / 1000
                        if (offset > 0.025) event.currentTarget.currentTime = offset
                        setMediaDecodeError('')
                      }}
                      onError={() => setMediaDecodeError(t('当前片段媒体为旧版 s3:// 或不可解码地址，无法播放真实画面/音频'))}
                      style={{ opacity: mediaOpacity }}
                    />
                  )}
                </div>
              )}
              {(activeVideoIsLegacy || mediaDecodeError) && (
                <div style={{ fontSize: 12, color: 'var(--studio-tally-text)', marginTop: 6 }}>
                  {mediaDecodeError || t('当前片段媒体为旧版 s3:// 或不可解码地址，无法播放真实画面/音频')}
                </div>
              )}
              {!activeVideoRenderable && <canvas
                ref={previewCanvasRef}
                data-testid="editor-preview-canvas"
                width={640}
                height={360}
                style={{
                  width: '100%',
                  maxHeight: 220,
                  borderRadius: 8,
                  marginTop: 8,
                  background: 'var(--studio-canvas)',
                }}
              />}
              <div style={{ textAlign: 'center', margin: '10px 0' }}>
                <div style={{ fontSize: 16, fontWeight: 600 }}>
                  {preview?.videoClip ? preview.videoClip.label : t('等待视频轨画面输入')}
                </div>
                {preview?.videoClip?.transition && (
                  <StudioTag tone="warning">{preview.videoClip.transition.kind}</StudioTag>
                )}
              </div>
              <div style={{ textAlign: 'center', minHeight: 24, fontSize: 14 }}>
                {preview?.subtitleClip?.text ?? ''}
              </div>
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                <StudioButton variant="primary" disabled={!totalMS} onClick={() => {
                  if (!playing && playheadMs >= totalMS) setPlayheadMs(0)
                  if (!playing && videoPreviewRef.current) {
                    const media = videoPreviewRef.current
                    media.muted = false
                    void media.play().catch(() => {})
                  }
                  setPlaying(!playing)
                }}>
                  {playing ? t('暂停预监') : t('播放时间轴')}
                </StudioButton>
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
                aria-label={t('时间轴播放指针')}
                min={0}
                max={Math.max(1, totalMS)}
                step={1}
                value={playheadMs}
                onChange={(e) => { setMediaDecodeError(''); setPlayheadMs(Number(e.target.value)) }}
              />
              {activeProject.last_render_url && (
                <div className="studio-mono" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                  {`${t('最近成片导出地址')}: ${activeProject.last_render_url}`}
                </div>
              )}

              <div
                data-testid="editor-clip-inspector"
                style={{
                  padding: 10,
                  borderRadius: 8,
                  border: '1px solid var(--studio-hairline)',
                  background: 'var(--studio-surface-1)',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 8,
                }}
              >
                <strong style={{ fontSize: 13 }}>{t('片段属性检查器')}</strong>
                {!selectedClipRef ? (
                  <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                    {t('点击轨道中片段以编辑属性')}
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
                    </div>
                    <StudioField label={t('字幕文本')}>
                      {(props) => <StudioInput {...props} value={clipText} onChange={setClipText} />}
                    </StudioField>
                    <div style={{ display: 'flex', gap: 8 }}>
                      <StudioButton size="small" variant="primary" loading={busy} onClick={() => void handleSaveSelectedClip()}>
                        {t('保存片段修改')}
                      </StudioButton>
                      <StudioButton size="small" disabled={busy} onClick={() => void handleDeleteSelectedClip()}>
                        {t('删除片段')}
                      </StudioButton>
                    </div>
                  </>
                )}
              </div>
            </div>
          </div>

          <div className="studio-editor-tracks">
            {activeProject.tracks_json.map((track) => (
              <div
                key={track.id}
                className="studio-track-row"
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
                    <StudioButton size="small" onClick={() => void handleAddSampleClip(track.id, track.kind)}>
                      {t('添加片段')}
                    </StudioButton>
                  </div>
                </div>
                <div className="studio-track-clips">
                  {track.clips.map((clip) => {
                    const isSelected =
                      selectedClipRef?.trackId === track.id && selectedClipRef.clipId === clip.id
                    return (
                      <button
                        key={clip.id}
                        type="button"
                        aria-pressed={isSelected}
                        title={clip.label}
                        data-testid={`editor-clip-${clip.id}`}
                        className="studio-track-clip"
                        style={{
                          insetInlineStart: `${clip.start_ms / Math.max(1, totalMS) * 100}%`,
                          width: `${clip.duration_ms / Math.max(1, totalMS) * 100}%`,
                        }}
                        onClick={() => syncInspectorFromClip(track.id, clip)}
                      >
                        <strong>{clip.label}</strong>
                        <span className="studio-mono">{`${clip.start_ms}-${clip.start_ms + clip.duration_ms}ms`}</span>
                        {clip.text && <span>{clip.text}</span>}
                      </button>
                    )
                  })}
                  <span aria-hidden="true" className="studio-editor-playhead"
                    style={{ insetInlineStart: `${playheadMs / Math.max(1, totalMS) * 100}%` }} />
                </div>
              </div>
            ))}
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
    </div>
  )
}
