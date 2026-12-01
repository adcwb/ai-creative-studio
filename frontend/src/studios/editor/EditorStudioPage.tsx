import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import { useOutletContext } from 'react-router-dom'
import { STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../../asset-drawer/AssetDrawer'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioInput } from '../../design-system/components/StudioInput'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import {
  createEditorProject,
  exportJianYingDraft,
  getEditorProject,
  listEditorProjects,
  triggerEditorRender,
  updateEditorProject,
  type EditorProject,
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

export function EditorStudioPage() {
  const { t } = useI18n()
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [projects, setProjects] = useState<EditorProject[]>([])
  const [activeProject, setActiveProject] = useState<EditorProject | null>(null)
  const [newTitle, setNewTitle] = useState('')
  const [playheadMs, setPlayheadMs] = useState(0)
  const [playing, setPlaying] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [rendering, setRendering] = useState(false)
  const [exporting, setExporting] = useState(false)
  const previewCanvasRef = useRef<HTMLCanvasElement | null>(null)
  const audioEngineRef = useRef<TimelinePreviewAudioEngine | null>(null)

  const selectProject = useCallback(async (id: string) => {
    if (!id) {
      setActiveProject(null)
      return
    }
    setError(null)
    try {
      const p = await getEditorProject(id)
      setActiveProject(p)
      setPlayheadMs(0)
    } catch (err) {
      setError(err)
    }
  }, [])

  useEffect(() => {
    let active = true
    listEditorProjects(workspaceId)
      .then((items) => {
        if (!active) return
        setProjects(items)
        if (items[0]?.id) {
          void selectProject(items[0].id)
        }
      })
      .catch((err) => {
        if (active) setError(err)
      })
    return () => {
      active = false
    }
  }, [selectProject, workspaceId])

  const totalMS = useMemo(
    () => (activeProject ? computeTotalDurationMS(activeProject.tracks_json) : 0),
    [activeProject],
  )

  useEffect(() => {
    if (!playing || totalMS <= 0) return
    const timer = window.setInterval(() => {
      setPlayheadMs((prev) => (prev + 200 > totalMS ? 0 : prev + 200))
    }, 200)
    return () => window.clearInterval(timer)
  }, [playing, totalMS])

  const preview = useMemo(() => {
    if (!activeProject) return null
    return findActivePreviewAtTime(playheadMs, activeProject.tracks_json, activeProject.ducking_json)
  }, [activeProject, playheadMs])

  useEffect(() => {
    if (!audioEngineRef.current) {
      audioEngineRef.current = new TimelinePreviewAudioEngine()
    }
    const engine = audioEngineRef.current
    if (playing) {
      engine.start()
      engine.updateMix(preview)
    } else {
      engine.stop()
    }
  }, [playing, preview])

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
      setNewTitle('')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleAddSampleClip = async (trackId: string, kind: TimelineTrack['kind']) => {
    if (!activeProject) return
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
            media_url: kind === 'subtitle' ? undefined : `s3://studio/media/${clipId}`,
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
    setBusy(true)
    setError(null)
    try {
      const updated = await updateEditorProject(activeProject.id, { tracks_json: nextTracks })
      setActiveProject(updated)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleToggleDucking = async () => {
    if (!activeProject) return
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
    if (!activeProject) return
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
    if (!activeProject) return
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

  const handleAssetDrop = async (event: DragEvent<HTMLDivElement>) => {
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
      const nextTracks = activeProject.tracks_json.map((tr) => {
        if (tr.kind !== targetKind) return tr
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
      const updated = await updateEditorProject(activeProject.id, { tracks_json: nextTracks })
      setActiveProject(updated)
      setNotice(`${t('已从资产抽屉拖入时间轴')}: ${dropped.name}`)
    } catch (err) {
      setError(err)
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
      onDrop={(e) => void handleAssetDrop(e)}
    >
      <div className="studio-editor-topbar">
        <div className="studio-editor-group">
          <StudioSelect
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
        </div>
      </div>

      {error ? <StudioError error={error} /> : null}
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
              <canvas
                ref={previewCanvasRef}
                data-testid="editor-preview-canvas"
                width={640}
                height={360}
                style={{
                  width: '100%',
                  maxHeight: 220,
                  borderRadius: 8,
                  marginTop: 8,
                  background: '#0b1220',
                }}
              />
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
                <StudioButton variant="primary" onClick={() => setPlaying((prev) => !prev)}>
                  {playing ? t('暂停预监') : t('WebCodecs 实时预监')}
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
                max={Math.max(100, totalMS)}
                step={100}
                value={playheadMs}
                onChange={(e) => setPlayheadMs(Number(e.target.value))}
              />
              {activeProject.last_render_url && (
                <div className="studio-mono" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                  {`${t('最近成片导出地址')}: ${activeProject.last_render_url}`}
                </div>
              )}
            </div>
          </div>

          <div className="studio-editor-tracks">
            {activeProject.tracks_json.map((track) => (
              <div key={track.id} className="studio-track-row">
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                  <strong>{track.name}</strong>
                  <div style={{ display: 'flex', gap: 6 }}>
                    <StudioTag>{track.kind}</StudioTag>
                    <StudioButton size="small" onClick={() => void handleAddSampleClip(track.id, track.kind)}>
                      {t('添加片段')}
                    </StudioButton>
                  </div>
                </div>
                <div className="studio-track-clips">
                  {track.clips.map((clip) => (
                    <div key={clip.id} className="studio-track-clip">
                      <strong>{clip.label}</strong>
                      <span className="studio-mono">{`${clip.start_ms}-${clip.start_ms + clip.duration_ms}ms`}</span>
                      {clip.text && <span>{clip.text}</span>}
                    </div>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </>
      )}
    </div>
  )
}
