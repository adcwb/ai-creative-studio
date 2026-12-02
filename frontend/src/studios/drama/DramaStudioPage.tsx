import { useCallback, useEffect, useMemo, useState, type DragEvent } from 'react'
import { Link, useOutletContext } from 'react-router-dom'
import { STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../../asset-drawer/AssetDrawer'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioCard } from '../../design-system/components/StudioCard'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../../design-system/components/StudioInput'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import {
  checkDramaContinuity,
  createDramaEpisode,
  createDramaSeries,
  generateDramaFromScene,
  generateEpisodeStoryboard,
  generateShotCandidate,
  getDramaSeriesDetail,
  listDramaSeries,
  listDramaShots,
  pushEpisodeToEditor,
  repairDramaContinuity,
  updateDramaSeries,
  upsertBibleAsset,
  upsertDramaShot,
  type AssetKind,
  type BibleAsset,
  type ContinuityConflict,
  type DramaEpisode,
  type DramaSeries,
  type DramaShot,
  type TenElements,
} from '../../services/drama'
import { useShellStore } from '../../stores/shell'
import './drama.css'

const EMPTY_TEN: TenElements = {
  shot_size: '中近景',
  camera_angle: '平视',
  camera_movement: '缓慢推进',
  subject_action: '',
  dialogue: '',
  lighting: '柔和侧逆光',
  atmosphere: '沉浸科技感',
  sound_fx: '低频环境音',
  duration_sec: 4,
  aspect_ratio: '16:9',
}

export function DramaStudioPage() {
  const { t } = useI18n()
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [seriesList, setSeriesList] = useState<DramaSeries[]>([])
  const [activeSeriesId, setActiveSeriesId] = useState('')
  const [newSeriesTitle, setNewSeriesTitle] = useState('')
  const [worldSettingInput, setWorldSettingInput] = useState('')
  const [styleGuideInput, setStyleGuideInput] = useState('')
  const [assets, setAssets] = useState<BibleAsset[]>([])
  const [episodes, setEpisodes] = useState<DramaEpisode[]>([])
  const [activeEpisodeId, setActiveEpisodeId] = useState('')
  const [shots, setShots] = useState<DramaShot[]>([])
  const [activeParagraphId, setActiveParagraphId] = useState('')
  const [conflicts, setConflicts] = useState<ContinuityConflict[] | null>(null)
  const [repairingConflicts, setRepairingConflicts] = useState(false)
  const [pushedProjectId, setPushedProjectId] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  // New episode inputs
  const [epTitle, setEpTitle] = useState('')
  const [epScript, setEpScript] = useState('')

  // Story Bible asset form
  const [assetKind, setAssetKind] = useState<AssetKind>('character')
  const [assetName, setAssetName] = useState('')
  const [assetVoiceId, setAssetVoiceId] = useState('voice_corp_narrator')
  const [assetDesc, setAssetDesc] = useState('')

  // Ten-element shot creation & editing form
  const [editingShotId, setEditingShotId] = useState<string | null>(null)
  const [shotTitle, setShotTitle] = useState('')
  const [shotTen, setShotTen] = useState<TenElements>({ ...EMPTY_TEN })

  // LLM scene-to-script & auto-storyboard state
  const [sceneIdea, setSceneIdea] = useState('')
  const [genre, setGenre] = useState('赛博科幻')
  const [targetShots, setTargetShots] = useState('4')
  const [generatingLLM, setGeneratingLLM] = useState(false)
  const [engineNotice, setEngineNotice] = useState('')

  const loadEpisodeShots = useCallback(async (episodeId: string) => {
    if (!episodeId) {
      setShots([])
      return
    }
    try {
      const items = await listDramaShots(episodeId)
      setShots(items)
    } catch (err) {
      setError(err)
    }
  }, [])

  const loadSeriesDetail = useCallback(
    async (seriesId: string) => {
      if (!seriesId) {
        setWorldSettingInput('')
        setStyleGuideInput('')
        setAssets([])
        setEpisodes([])
        setActiveEpisodeId('')
        setShots([])
        return
      }
      setError(null)
      try {
        const detail = await getDramaSeriesDetail(seriesId)
        setWorldSettingInput(detail.series.world_setting ?? '')
        setStyleGuideInput(detail.series.style_guide ?? '')
        setAssets(detail.assets ?? [])
        setEpisodes(detail.episodes ?? [])
        const firstEp = detail.episodes?.[0]?.id ?? ''
        setActiveEpisodeId(firstEp)
        setActiveParagraphId(detail.episodes?.[0]?.paragraphs_json?.[0]?.id ?? '')
        if (firstEp) {
          await loadEpisodeShots(firstEp)
        } else {
          setShots([])
        }
      } catch (err) {
        setError(err)
      }
    },
    [loadEpisodeShots],
  )

  useEffect(() => {
    let active = true
    listDramaSeries(workspaceId)
      .then((items) => {
        if (!active) return
        setSeriesList(items)
        const firstId = items[0]?.id ?? ''
        setActiveSeriesId(firstId)
        if (firstId) {
          void loadSeriesDetail(firstId)
        }
      })
      .catch((err) => {
        if (active) setError(err)
      })
    return () => {
      active = false
    }
  }, [loadSeriesDetail, workspaceId])

  const activeEpisode = useMemo(
    () => episodes.find((e) => e.id === activeEpisodeId) ?? null,
    [activeEpisodeId, episodes],
  )

  const handleCreateSeries = async () => {
    if (!newSeriesTitle.trim()) return
    setBusy(true)
    setError(null)
    try {
      const created = await createDramaSeries({
        workspace_id: workspaceId,
        title: newSeriesTitle.trim(),
      })
      setSeriesList((prev) => [created, ...prev])
      setActiveSeriesId(created.id)
      setNewSeriesTitle('')
      await loadSeriesDetail(created.id)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleUpsertAsset = async () => {
    if (!activeSeriesId || !assetName.trim()) return
    setBusy(true)
    setError(null)
    try {
      const saved = await upsertBibleAsset(activeSeriesId, {
        kind: assetKind,
        name: assetName.trim(),
        description: assetDesc.trim(),
        voice_id: assetKind === 'character' ? assetVoiceId.trim() : undefined,
      })
      setAssets((prev) => {
        const exists = prev.some((item) => item.id === saved.id)
        return exists ? prev.map((item) => (item.id === saved.id ? saved : item)) : [...prev, saved]
      })
      setAssetName('')
      setAssetDesc('')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleCreateEpisode = async () => {
    if (!activeSeriesId || !epTitle.trim()) return
    setBusy(true)
    setError(null)
    try {
      const created = await createDramaEpisode(activeSeriesId, {
        episode_number: episodes.length + 1,
        title: epTitle.trim(),
        script_text: epScript,
      })
      setEpisodes((prev) => [...prev, created])
      setActiveEpisodeId(created.id)
      setActiveParagraphId(created.paragraphs_json?.[0]?.id ?? '')
      setEpTitle('')
      setEpScript('')
      setShots([])
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleSaveSeriesMeta = async () => {
    if (!activeSeriesId) return
    setBusy(true)
    setError(null)
    try {
      const updated = await updateDramaSeries(activeSeriesId, {
        world_setting: worldSettingInput,
        style_guide: styleGuideInput,
      })
      setSeriesList((prev) => prev.map((s) => (s.id === updated.id ? updated : s)))
      setEngineNotice(t('已保存世界观与风格指南'))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleStartEditShot = (sh: DramaShot) => {
    setEditingShotId(sh.id)
    setShotTitle(sh.title)
    setShotTen({ ...EMPTY_TEN, ...sh.ten_elements_json })
  }

  const handleCancelEditShot = () => {
    setEditingShotId(null)
    setShotTitle('')
    setShotTen({ ...EMPTY_TEN })
  }

  const handleAddShot = async () => {
    if (!activeEpisodeId || (!shotTitle.trim() && !shotTen.subject_action.trim())) return
    setBusy(true)
    setError(null)
    try {
      const existing = editingShotId ? shots.find((s) => s.id === editingShotId) : undefined
      const firstChar = assets.find((a) => a.kind === 'character')
      const saved = await upsertDramaShot(activeEpisodeId, {
        id: existing?.id,
        sequence_no: existing?.sequence_no ?? shots.length + 1,
        source_paragraph_id: existing?.source_paragraph_id ?? activeParagraphId,
        title: shotTitle.trim() || shotTen.subject_action.trim(),
        ten_elements_json: {
          ...shotTen,
          subject_action: shotTen.subject_action.trim() || shotTitle.trim(),
          duration_sec: Number(shotTen.duration_sec) || 4,
        },
        pinned_assets_json:
          existing?.pinned_assets_json ??
          (firstChar
            ? [
                {
                  asset_id: firstChar.id,
                  asset_kind: firstChar.kind,
                  pinned_version: firstChar.locked_version,
                  voice_id: firstChar.voice_id,
                },
              ]
            : []),
        candidates_json: existing?.candidates_json,
        selected_candidate_id: existing?.selected_candidate_id,
        status: existing?.status,
      })
      setShots((prev) =>
        existing ? prev.map((s) => (s.id === saved.id ? saved : s)) : [...prev, saved],
      )
      setEditingShotId(null)
      setShotTitle('')
      setShotTen({ ...EMPTY_TEN })
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleCheckContinuity = async () => {
    if (!activeEpisodeId) return
    setError(null)
    try {
      const found = await checkDramaContinuity(activeEpisodeId)
      setConflicts(found)
    } catch (err) {
      setError(err)
    }
  }

  const handleRepairContinuity = async (target?: { shot_id?: string; asset_id?: string }) => {
    if (!activeEpisodeId) return
    setRepairingConflicts(true)
    setError(null)
    try {
      const res = await repairDramaContinuity(activeEpisodeId, target)
      setShots(res.shots ?? [])
      setConflicts(res.remaining_conflicts ?? [])
      setEngineNotice(`${t('已自动修复连续性冲突')}: ${res.fixed_count}`)
    } catch (err) {
      setError(err)
    } finally {
      setRepairingConflicts(false)
    }
  }

  const handleGenerateCandidate = async (shotId: string, kind: 'image' | 'video') => {
    if (!activeEpisodeId) return
    setBusy(true)
    setError(null)
    try {
      const res = await generateShotCandidate(activeEpisodeId, shotId, { kind })
      setShots((prev) => prev.map((s) => (s.id === res.shot.id ? res.shot : s)))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handlePushToEditor = async () => {
    if (!activeEpisodeId) return
    setBusy(true)
    setError(null)
    try {
      const res = await pushEpisodeToEditor(activeEpisodeId)
      setPushedProjectId(res.editor_project_id)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleGenerateFromScene = async (autoStoryboard: boolean) => {
    if (!activeSeriesId || !sceneIdea.trim()) return
    setGeneratingLLM(true)
    setError(null)
    try {
      const res = await generateDramaFromScene(activeSeriesId, {
        scene_idea: sceneIdea.trim(),
        genre,
        target_shots: Number(targetShots) || 4,
        auto_storyboard: autoStoryboard,
      })
      setEpisodes((prev) => [...prev, res.episode])
      setActiveEpisodeId(res.episode.id)
      setActiveParagraphId(res.episode.paragraphs_json?.[0]?.id ?? '')
      if (res.assets?.length) {
        setAssets((prev) => {
          const map = new Map(prev.map((a) => [a.id, a]))
          res.assets.forEach((a) => map.set(a.id, a))
          return Array.from(map.values())
        })
      }
      if (res.shots) {
        setShots(res.shots)
      }
      setSceneIdea('')
      setEngineNotice(
        `${t('AI 漫剧生成完成')} · ${res.engine_source === 'builtin_planner' || res.engine_source === 'eino_planner_fallback' ? t('内建编剧规划引擎') : `${t('LLM 大模型生成')} (${res.engine_source})`}`,
      )
    } catch (err) {
      setError(err)
    } finally {
      setGeneratingLLM(false)
    }
  }

  const handleAutoStoryboard = async () => {
    if (!activeEpisodeId) return
    setBusy(true)
    setError(null)
    try {
      const res = await generateEpisodeStoryboard(activeEpisodeId)
      setShots((prev) => [...prev, ...(res.shots ?? [])])
      setEngineNotice(
        `${t('已自动拆解十要素分镜')}: ${(res.shots ?? []).length} · ${res.engine_source}`,
      )
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleAssetDrop = async (event: DragEvent<HTMLDivElement>) => {
    const raw = event.dataTransfer?.getData(STUDIO_ASSET_DRAG_MIME)
    if (!raw || !activeSeriesId) return
    event.preventDefault()
    try {
      const dropped = JSON.parse(raw) as StudioAssetItem
      if (!dropped.media_url) {
        setEngineNotice(t('该资产缺少有效媒体地址，无法引用'))
        return
      }
      const mappedKind: AssetKind =
        dropped.kind === 'scene' || dropped.kind === 'prop' ? dropped.kind : 'character'
      const saved = await upsertBibleAsset(activeSeriesId, {
        kind: mappedKind,
        name: dropped.name,
        description: dropped.meta || dropped.id,
        ref_image_urls: [dropped.media_url],
      })
      setAssets((prev) => [...prev, saved])
    } catch (err) {
      setError(err)
    }
  }

  return (
    <div
      className="studio-drama-page"
      data-testid="drama-drop-zone"
      onDragOver={(e) => {
        if (e.dataTransfer?.types?.includes(STUDIO_ASSET_DRAG_MIME)) {
          e.preventDefault()
        }
      }}
      onDrop={(e) => void handleAssetDrop(e)}
    >
      <div className="studio-drama-topbar">
        <div className="studio-drama-group">
          <StudioSelect
            value={activeSeriesId}
            aria-label={t('选择漫剧系列')}
            options={seriesList.map((s) => ({ label: s.title, value: s.id }))}
            onChange={(id) => {
              setActiveSeriesId(id)
              setConflicts(null)
              void loadSeriesDetail(id)
            }}
          />
          <StudioInput
            value={newSeriesTitle}
            onChange={setNewSeriesTitle}
            placeholder={t('输入新系列标题')}
            aria-label={t('输入新系列标题')}
          />
          <StudioButton variant="primary" loading={busy} onClick={() => void handleCreateSeries()}>
            {t('新建漫剧系列')}
          </StudioButton>
        </div>

        <div className="studio-drama-group">
          <StudioSelect
            value={activeEpisodeId}
            aria-label={t('选择当前分集')}
            options={episodes.map((e) => ({ label: e.title, value: e.id }))}
            onChange={(id) => {
              setActiveEpisodeId(id)
              setConflicts(null)
              void loadEpisodeShots(id)
            }}
          />
          <StudioButton disabled={!activeEpisodeId} onClick={() => void handleCheckContinuity()}>
            {t('连续性冲突检查')}
          </StudioButton>
          <StudioButton
            variant="primary"
            disabled={!activeEpisodeId || shots.length === 0}
            loading={busy}
            onClick={() => void handlePushToEditor()}
          >
            {t('一键推送至剪辑台')}
          </StudioButton>
        </div>
      </div>

      {error ? <StudioError error={error} /> : null}
      {engineNotice && (
        <div>
          <StudioTag tone="success">{engineNotice}</StudioTag>
        </div>
      )}

      {conflicts !== null && (
        <div className="studio-drama-conflicts-wrap">
          {conflicts.length === 0 ? (
            <StudioTag tone="success">{t('连续性检查通过：所有固定设定版本与音色绑定一致')}</StudioTag>
          ) : (
            <div className="studio-drama-conflicts-panel" data-testid="drama-conflicts-panel">
              <div className="studio-drama-conflicts-header">
                <StudioTag tone="warning">
                  {`${t('发现')} ${conflicts.length} ${t('处连续性冲突')}`}
                </StudioTag>
                <StudioButton
                  size="small"
                  variant="primary"
                  loading={repairingConflicts}
                  data-testid="drama-repair-all-conflicts"
                  onClick={() => void handleRepairContinuity()}
                >
                  {t('一键修复全部冲突')}
                </StudioButton>
              </div>
              <div className="studio-drama-conflicts-list">
                {conflicts.map((c, idx) => (
                  <div key={`${c.shot_id}-${c.asset_id ?? idx}-${idx}`} className="studio-drama-conflict-item">
                    <div className="studio-drama-conflict-msg">
                      <strong>{c.shot_title}</strong>
                      <span>{c.message}</span>
                    </div>
                    <StudioButton
                      size="small"
                      loading={repairingConflicts}
                      data-testid={`drama-repair-conflict-${idx}`}
                      onClick={() =>
                        void handleRepairContinuity({
                          shot_id: c.shot_id,
                          asset_id: c.asset_id,
                        })
                      }
                    >
                      {t('一键修复')}
                    </StudioButton>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}

      {pushedProjectId && (
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <StudioTag tone="success">{`${t('已生成剪辑台工程')}: ${pushedProjectId}`}</StudioTag>
          <Link to="/studio/editor">
            <StudioButton size="small" variant="primary">
              {t('前往剪辑台')}
            </StudioButton>
          </Link>
        </div>
      )}

      {!activeSeriesId ? (
        <StudioEmpty
          title={t('暂无漫剧系列')}
          description={t('在上方创建一个漫剧系列，随后录入剧本、固定角色场景设定与十要素分镜')}
        />
      ) : (
        <>
          <div className="studio-drama-stepper">
            <div className={`studio-drama-step${activeSeriesId ? ' is-done' : ''}`}>
              <StudioTag>01</StudioTag>
              <span>{t('场景灵感创意')}</span>
            </div>
            <div className={`studio-drama-step${activeEpisodeId ? ' is-done' : ''}`}>
              <StudioTag>02</StudioTag>
              <span>{t('AI 剧本与角色设定')}</span>
            </div>
            <div className={`studio-drama-step${shots.length > 0 ? ' is-done' : ''}`}>
              <StudioTag>03</StudioTag>
              <span>{t('十要素分镜板')}</span>
            </div>
            <div className={`studio-drama-step${pushedProjectId ? ' is-done' : ''}`}>
              <StudioTag>04</StudioTag>
              <span>{t('连续性检查与剪辑')}</span>
            </div>
          </div>

          <section className="studio-drama-ai-card" data-testid="drama-llm-scene-card">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 12 }}>
              <strong>{t('AI 场景灵感一键生成漫剧（LLM）')}</strong>
              <div className="studio-drama-group">
                <StudioSelect
                  size="small"
                  aria-label={t('漫剧题材风格')}
                  value={genre}
                  options={[
                    { label: t('赛博科幻'), value: '赛博科幻' },
                    { label: t('现代职场科普'), value: '现代职场科普' },
                    { label: t('古风悬疑'), value: '古风悬疑' },
                    { label: t('品牌微电影'), value: '品牌微电影' },
                  ]}
                  onChange={setGenre}
                />
                <StudioSelect
                  size="small"
                  aria-label={t('目标分镜数')}
                  value={targetShots}
                  options={[
                    { label: `4 ${t('镜头')}`, value: '4' },
                    { label: `6 ${t('镜头')}`, value: '6' },
                    { label: `8 ${t('镜头')}`, value: '8' },
                  ]}
                  onChange={setTargetShots}
                />
              </div>
            </div>
            <StudioTextArea
              rows={2}
              value={sceneIdea}
              aria-label={t('输入简单场景创意')}
              onChange={setSceneIdea}
              placeholder={t('输入一个简单场景或故事梗概（如：空间站深夜能源警报响起），自动通过 LLM 生成多段剧本、固定角色场景设定与十要素分镜')}
            />
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <StudioButton
                disabled={!sceneIdea.trim()}
                loading={generatingLLM}
                onClick={() => void handleGenerateFromScene(false)}
              >
                {t('仅生成剧本与角色设定')}
              </StudioButton>
              <StudioButton
                variant="primary"
                disabled={!sceneIdea.trim()}
                loading={generatingLLM}
                onClick={() => void handleGenerateFromScene(true)}
              >
                {t('LLM 一键生成剧本与全套分镜')}
              </StudioButton>
            </div>
          </section>

          <div className="studio-drama-columns">
          {/* Left Column: Script Source Anchors */}
          <div className="studio-drama-col">
            <StudioCard title={t('剧本原文溯源锚点')} eyebrow={`${activeEpisode?.paragraphs_json?.length ?? 0} ${t('段落')}`}>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {activeEpisode?.paragraphs_json?.map((para) => {
                  const active = para.id === activeParagraphId
                  return (
                    <button
                      key={para.id}
                      type="button"
                      className={`studio-para-item${active ? ' is-active' : ''}`}
                      data-active={active ? 'true' : 'false'}
                      onClick={() => setActiveParagraphId(para.id)}
                    >
                      <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 4 }}>
                        <span className="studio-mono">{para.id}</span>
                        {para.speaker && <StudioTag>{para.speaker}</StudioTag>}
                      </div>
                      <div style={{ fontSize: 13 }}>{para.text}</div>
                    </button>
                  )
                })}
                <hr style={{ borderColor: 'var(--studio-hairline)', width: '100%' }} />
                <StudioInput
                  value={epTitle}
                  onChange={setEpTitle}
                  placeholder={t('输入分集标题（如 第2集）')}
                  aria-label={t('输入分集标题')}
                />
                <StudioTextArea
                  rows={3}
                  value={epScript}
                  onChange={setEpScript}
                  placeholder={t('粘贴剧本段落，每行按“角色：台词”格式自动切分锚点')}
                  aria-label={t('剧本正文')}
                />
                <StudioButton variant="primary" loading={busy} onClick={() => void handleCreateEpisode()}>
                  {t('新增分集并切分段落')}
                </StudioButton>
              </div>
            </StudioCard>
          </div>

          {/* Center Column: Ten-Element Director Storyboard Cards */}
          <div className="studio-drama-col">
            <StudioCard
              title={t('十要素导演分镜板')}
              eyebrow={`${shots.length} ${t('镜头')}`}
              extra={
                <StudioButton
                  size="small"
                  disabled={!activeEpisodeId}
                  loading={busy}
                  onClick={() => void handleAutoStoryboard()}
                >
                  {t('LLM 自动拆解十要素分镜')}
                </StudioButton>
              }
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                <div className="studio-ten-grid">
                  <StudioField label={t('镜头名称')}>
                    {(props) => (
                      <StudioInput {...props} value={shotTitle} onChange={setShotTitle} />
                    )}
                  </StudioField>
                  <StudioField label={t('时长（秒）')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        type="number"
                        value={String(shotTen.duration_sec)}
                        onChange={(val) =>
                          setShotTen((prev) => ({ ...prev, duration_sec: Number(val) || 4 }))
                        }
                      />
                    )}
                  </StudioField>
                  <StudioField label={t('景别')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        value={shotTen.shot_size}
                        onChange={(val) => setShotTen((prev) => ({ ...prev, shot_size: val }))}
                      />
                    )}
                  </StudioField>
                  <StudioField label={t('机位角度')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        value={shotTen.camera_angle}
                        onChange={(val) => setShotTen((prev) => ({ ...prev, camera_angle: val }))}
                      />
                    )}
                  </StudioField>
                  <StudioField label={t('运镜方式')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        value={shotTen.camera_movement}
                        onChange={(val) => setShotTen((prev) => ({ ...prev, camera_movement: val }))}
                      />
                    )}
                  </StudioField>
                  <StudioField label={t('光影风格')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        value={shotTen.lighting}
                        onChange={(val) => setShotTen((prev) => ({ ...prev, lighting: val }))}
                      />
                    )}
                  </StudioField>
                  <StudioField label={t('场景氛围')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        value={shotTen.atmosphere}
                        onChange={(val) => setShotTen((prev) => ({ ...prev, atmosphere: val }))}
                      />
                    )}
                  </StudioField>
                  <StudioField label={t('环境音效')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        value={shotTen.sound_fx}
                        onChange={(val) => setShotTen((prev) => ({ ...prev, sound_fx: val }))}
                      />
                    )}
                  </StudioField>
                  <StudioField label={t('画幅比例')}>
                    {(props) => (
                      <StudioSelect
                        id={props.id}
                        value={shotTen.aspect_ratio}
                        options={['16:9', '9:16', '1:1', '4:3', '3:4'].map((r) => ({ label: r, value: r }))}
                        onChange={(val) => setShotTen((prev) => ({ ...prev, aspect_ratio: val }))}
                      />
                    )}
                  </StudioField>
                </div>
                <StudioField label={t('主体动作与画面调度')}>
                  {(props) => (
                    <StudioInput
                      {...props}
                      value={shotTen.subject_action}
                      onChange={(val) => setShotTen((prev) => ({ ...prev, subject_action: val }))}
                    />
                  )}
                </StudioField>
                <StudioField label={t('镜头对白 / 旁白')}>
                  {(props) => (
                    <StudioInput
                      {...props}
                      value={shotTen.dialogue}
                      onChange={(val) => setShotTen((prev) => ({ ...prev, dialogue: val }))}
                    />
                  )}
                </StudioField>
                <div style={{ display: 'flex', gap: 8 }}>
                  <StudioButton
                    variant="primary"
                    disabled={!activeEpisodeId}
                    loading={busy}
                    onClick={() => void handleAddShot()}
                  >
                    {editingShotId ? t('保存分镜修改') : t('新增十要素分镜')}
                  </StudioButton>
                  {editingShotId && (
                    <StudioButton onClick={handleCancelEditShot}>{t('取消编辑')}</StudioButton>
                  )}
                </div>

                {shots.map((sh) => {
                  const isLinked = sh.source_paragraph_id !== '' && sh.source_paragraph_id === activeParagraphId
                  return (
                    <div
                      key={sh.id}
                      className={`studio-shot-card${isLinked ? ' is-active' : ''}`}
                      onClick={() => {
                        if (sh.source_paragraph_id) setActiveParagraphId(sh.source_paragraph_id)
                      }}
                    >
                      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                        <strong>{`#${sh.sequence_no} ${sh.title}`}</strong>
                        <div style={{ display: 'flex', gap: 6 }}>
                          {sh.source_paragraph_id && <StudioTag>{sh.source_paragraph_id}</StudioTag>}
                          <StudioTag tone="success">{`${sh.ten_elements_json.duration_sec}s`}</StudioTag>
                          <StudioTag>{sh.ten_elements_json.aspect_ratio}</StudioTag>
                        </div>
                      </div>
                      <div style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                        {`${sh.ten_elements_json.shot_size} · ${sh.ten_elements_json.camera_angle} · ${sh.ten_elements_json.camera_movement} · ${sh.ten_elements_json.lighting}`}
                      </div>
                      <div style={{ fontSize: 13 }}>{sh.ten_elements_json.subject_action}</div>
                      {sh.ten_elements_json.dialogue && (
                        <div style={{ fontSize: 12 }}>{`${t('台词')}: ${sh.ten_elements_json.dialogue}`}</div>
                      )}
                      <div
                        style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }}
                        onClick={(e) => e.stopPropagation()}
                      >
                        {sh.pinned_assets_json.map((pin) => (
                          <StudioTag key={pin.asset_id} tone="warning">
                            {`${pin.asset_id} @ v${pin.pinned_version}`}
                          </StudioTag>
                        ))}
                        {sh.candidates_json.length > 0 && (
                          <StudioTag tone="success">{`${sh.candidates_json.length} ${t('组候选生成')}`}</StudioTag>
                        )}
                        <StudioButton size="small" onClick={() => handleStartEditShot(sh)}>
                          {t('编辑')}
                        </StudioButton>
                        <StudioButton
                          size="small"
                          onClick={() => void handleGenerateCandidate(sh.id, 'image')}
                        >
                          {t('生成首尾帧')}
                        </StudioButton>
                        <StudioButton
                          size="small"
                          onClick={() => void handleGenerateCandidate(sh.id, 'video')}
                        >
                          {t('生成镜头视频')}
                        </StudioButton>
                      </div>
                    </div>
                  )
                })}
              </div>
            </StudioCard>
          </div>

          {/* Right Column: Fixed Story Bible Assets */}
          <div className="studio-drama-col">
            <StudioCard title={t('世界观与视觉风格设定')}>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                <StudioField label={t('世界观设定')}>
                  {(props) => (
                    <StudioTextArea
                      {...props}
                      rows={2}
                      value={worldSettingInput}
                      onChange={setWorldSettingInput}
                    />
                  )}
                </StudioField>
                <StudioField label={t('视觉风格指南')}>
                  {(props) => (
                    <StudioTextArea
                      {...props}
                      rows={2}
                      value={styleGuideInput}
                      onChange={setStyleGuideInput}
                    />
                  )}
                </StudioField>
                <StudioButton loading={busy} onClick={() => void handleSaveSeriesMeta()}>
                  {t('保存世界观与风格')}
                </StudioButton>
              </div>
            </StudioCard>
            <StudioCard title={t('角色与场景固定设定库')} eyebrow={`${assets.length} ${t('项设定')}`}>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                <StudioField label={t('设定类型')}>
                  {(props) => (
                    <StudioSelect
                      id={props.id}
                      value={assetKind}
                      options={[
                        { label: t('固定角色'), value: 'character' },
                        { label: t('固定场景'), value: 'scene' },
                        { label: t('关键道具'), value: 'prop' },
                      ]}
                      onChange={(val) => setAssetKind(val as AssetKind)}
                    />
                  )}
                </StudioField>
                <StudioField label={t('设定名称')}>
                  {(props) => (
                    <StudioInput {...props} value={assetName} onChange={setAssetName} />
                  )}
                </StudioField>
                {assetKind === 'character' && (
                  <StudioField label={t('绑定声音实验室音色 ID')}>
                    {(props) => (
                      <StudioInput {...props} value={assetVoiceId} onChange={setAssetVoiceId} />
                    )}
                  </StudioField>
                )}
                <StudioField label={t('三视图与风格描述')}>
                  {(props) => (
                    <StudioTextArea {...props} rows={2} value={assetDesc} onChange={setAssetDesc} />
                  )}
                </StudioField>
                <StudioButton variant="primary" loading={busy} onClick={() => void handleUpsertAsset()}>
                  {t('锁定并保存设定')}
                </StudioButton>

                {assets.map((asset) => (
                  <div key={asset.id} className="studio-shot-card">
                    <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                      <strong>{asset.name}</strong>
                      <StudioTag tone="success">{`v${asset.locked_version}`}</StudioTag>
                    </div>
                    <div style={{ display: 'flex', gap: 6 }}>
                      <StudioTag>{asset.kind}</StudioTag>
                      {asset.voice_id && <StudioTag tone="warning">{asset.voice_id}</StudioTag>}
                    </div>
                    {asset.description && (
                      <div style={{ fontSize: 12, color: 'var(--studio-muted)' }}>{asset.description}</div>
                    )}
                  </div>
                ))}
              </div>
            </StudioCard>
          </div>
        </div>
        </>
      )}
    </div>
  )
}
