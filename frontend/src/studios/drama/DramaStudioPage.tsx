import { Select } from 'antd'
import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import { useNavigate, useOutletContext, useSearchParams } from 'react-router-dom'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import { STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../../asset-drawer/AssetDrawer'
import { ConnectorPickerModal } from '../../components/ConnectorPickerModal'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioCard } from '../../design-system/components/StudioCard'
import { StudioDialog } from '../../design-system/components/StudioDialog'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../../design-system/components/StudioInput'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import {
  batchGenerateDramaEpisode,
  checkDramaContinuity,
  createDramaEpisode,
  createDramaSeries,
  deleteDramaAsset,
  deleteDramaEpisode,
  deleteDramaSeries,
  deleteDramaShot,
  draftDramaBible,
  generateDramaFromScene,
  generateEpisodeStoryboard,
  generateShotCandidate,
  getDramaSeriesDetail,
  listDramaGenerationRuns,
  listDramaSeries,
  listDramaShots,
  pushEpisodeToEditor,
  reorderDramaShots,
  repairDramaContinuity,
  selectShotCandidate,
  updateDramaEpisode,
  updateDramaSeries,
  upsertBibleAsset,
  upsertDramaShot,
  type AssetKind,
  type BibleAsset,
  type BibleAssetDraft,
  type ContinuityConflict,
  type DramaEpisode,
  type DramaGenerationRun,
  type DramaSeries,
  type DramaShot,
  type TenElements,
  type ShotCandidate,
  type ShotMediaKind,
} from '../../services/drama'
import { listVoices, type VoiceProfile } from '../../services/audio'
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

function CandidateMedia({ candidate, title }: { candidate: ShotCandidate; title: string }) {
  if (!isRenderableMediaUrl(candidate.media_url)) return null
  const src = resolveMediaUrl(candidate.media_url)
  const lazy = { loading: 'lazy' }
  if (candidate.kind === 'audio') {
    return <audio {...lazy} controls preload="none" src={src} aria-label={title} />
  }
  if (candidate.kind === 'video') {
    return <video {...lazy} controls playsInline preload="none" width={280} height={158}
      src={src} aria-label={title} style={{ maxWidth: '100%', height: 'auto' }} />
  }
  return <img src={src} alt={title} loading="lazy" style={{ maxWidth: '100%', maxHeight: 280, objectFit: 'contain' }} />
}

const isReadyCandidate = (candidate: ShotCandidate, kind: ShotMediaKind) =>
  candidate.kind === kind && (!candidate.status || candidate.status === 'succeeded') && isRenderableMediaUrl(candidate.media_url)

const isPendingCandidate = (candidate: ShotCandidate) =>
  candidate.status === 'queued' || candidate.status === 'running'

const assetDraftKey = (asset: { kind: AssetKind; name: string }) =>
  `${asset.kind}:${asset.name.trim().replace(/\s+/g, ' ').toLowerCase()}`

export function DramaStudioPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const requestedSeries = searchParams.get('series') ?? ''
  const requestedEpisode = searchParams.get('episode') ?? ''
  const requestedProject = searchParams.get('editor') ?? ''
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const pendingUiAction = useShellStore((state) => state.pendingUiAction)
  const consumeUiAction = useShellStore((state) => state.consumeUiAction)
  const [seriesLoaded, setSeriesLoaded] = useState(false)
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
  const [batchKind, setBatchKind] = useState<ShotMediaKind | null>(null)
  const [batchFailures, setBatchFailures] = useState<string[]>([])
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  // New & edit episode inputs
  const [epTitle, setEpTitle] = useState('')
  const [epScript, setEpScript] = useState('')
  const [editingEpisode, setEditingEpisode] = useState(false)
  const [editEpTitle, setEditEpTitle] = useState('')
  const [editEpScript, setEditEpScript] = useState('')

  // Story Bible asset form
  const [voices, setVoices] = useState<VoiceProfile[]>([])
  const [assetKind, setAssetKind] = useState<AssetKind>('character')
  const [assetName, setAssetName] = useState('')
  const [assetVoiceId, setAssetVoiceId] = useState('voice_corp_narrator')
  const [assetDesc, setAssetDesc] = useState('')
  const [bibleDrafts, setBibleDrafts] = useState<BibleAssetDraft[]>([])
  const [draftingBible, setDraftingBible] = useState(false)
  const [savingBibleDrafts, setSavingBibleDrafts] = useState(false)

  // Ten-element shot creation & editing form
  const [editingShotId, setEditingShotId] = useState<string | null>(null)
  const [shotTitle, setShotTitle] = useState('')
  const [shotTen, setShotTen] = useState<TenElements>({ ...EMPTY_TEN })
  const [shotPinnedAssetIds, setShotPinnedAssetIds] = useState<string[]>([])
  const [showExtraTenFields, setShowExtraTenFields] = useState(false)
  const [detailShot, setDetailShot] = useState<DramaShot | null>(null)

  // LLM scene-to-script & auto-storyboard state
  const [sceneIdea, setSceneIdea] = useState('')
  const [genre, setGenre] = useState('赛博科幻')
  const [connectorOpen, setConnectorOpen] = useState(false)
  const [targetShots, setTargetShots] = useState('4')
  const [generatingLLM, setGeneratingLLM] = useState(false)
  const [engineNotice, setEngineNotice] = useState('')
  const [generationRuns, setGenerationRuns] = useState<DramaGenerationRun[]>([])

  const workspaceSeqRef = useRef(0)
  const episodeLoadRef = useRef(0)
  const seriesLoadRef = useRef(0)

  const loadEpisodeShots = useCallback(async (episodeId: string, seq = workspaceSeqRef.current) => {
    const load = ++episodeLoadRef.current
    if (!episodeId) {
      setShots([])
      return
    }
    try {
      const items = await listDramaShots(episodeId)
      if (workspaceSeqRef.current !== seq || episodeLoadRef.current !== load) return
      setShots(items)
    } catch (err) {
      if (workspaceSeqRef.current === seq && episodeLoadRef.current === load) setError(err)
    }
  }, [])

  const refreshGenerationRuns = useCallback(
    async (seriesId: string, seq = workspaceSeqRef.current) => {
      if (!seriesId) {
        setGenerationRuns([])
        return []
      }
      try {
        const runs = await listDramaGenerationRuns(seriesId)
        if (workspaceSeqRef.current !== seq) return []
        setGenerationRuns(Array.isArray(runs) ? runs : [])
        return Array.isArray(runs) ? runs : []
      } catch {
        return []
      }
    },
    [],
  )

  const loadSeriesDetail = useCallback(
    async (seriesId: string, seq = workspaceSeqRef.current, preferredEpisode = '', refreshSettings = true) => {
      const load = ++seriesLoadRef.current
      if (!seriesId) {
        setWorldSettingInput('')
        setStyleGuideInput('')
        setAssets([])
        setEpisodes([])
        setActiveEpisodeId('')
        setActiveParagraphId('')
        setShots([])
        setGenerationRuns([])
        return
      }
      setError(null)
      try {
        const [detail, runs] = await Promise.all([
          getDramaSeriesDetail(seriesId),
          listDramaGenerationRuns(seriesId).catch(() => []),
        ])
        if (workspaceSeqRef.current !== seq || seriesLoadRef.current !== load) return
        if (refreshSettings) {
          setWorldSettingInput(detail.series.world_setting ?? '')
          setStyleGuideInput(detail.series.style_guide ?? '')
        }
        setAssets(detail.assets ?? [])
        setEpisodes(detail.episodes ?? [])
        setGenerationRuns(Array.isArray(runs) ? runs : [])
        const episode = detail.episodes?.find((item) => item.id === preferredEpisode) ?? detail.episodes?.[0]
        setActiveEpisodeId(episode?.id ?? '')
        setActiveParagraphId(episode?.paragraphs_json?.[0]?.id ?? '')
        if (episode) {
          await loadEpisodeShots(episode.id, seq)
        } else {
          setShots([])
        }
      } catch (err) {
        if (workspaceSeqRef.current === seq && seriesLoadRef.current === load) setError(err)
      }
    },
    [loadEpisodeShots],
  )

  useEffect(() => {
    const seq = ++workspaceSeqRef.current
    // Clear stale previous-workspace state immediately on switch.
    setSeriesList([])
    setActiveSeriesId('')
    setWorldSettingInput('')
    setStyleGuideInput('')
    setAssets([])
    setEpisodes([])
    setActiveEpisodeId('')
    setActiveParagraphId('')
    setShots([])
    setGenerationRuns([])
    setConflicts(null)
    setEditingShotId(null)
    setShotPinnedAssetIds([])
    setEngineNotice('')
    setBibleDrafts([])
    setDraftingBible(false)
    setSavingBibleDrafts(false)
    setBatchKind(null)
    setBatchFailures([])
    setError(null)
    setSeriesLoaded(false)

    try {
      const prefill = window.sessionStorage.getItem('studio.drama.prefillScript')
      if (prefill && prefill.trim()) {
        setSceneIdea(prefill.trim())
        window.sessionStorage.removeItem('studio.drama.prefillScript')
      }
    } catch {
      // ignore unavailable sessionStorage
    }

    listDramaSeries(workspaceId)
      .then((items) => {
        if (workspaceSeqRef.current !== seq) return
        setSeriesList(items)
        const firstId = items.find((item) => item.id === requestedSeries)?.id ?? items[0]?.id ?? ''
        setActiveSeriesId(firstId)
        setSeriesLoaded(true)
        if (firstId) {
          void loadSeriesDetail(firstId, seq, firstId === requestedSeries ? requestedEpisode : '')
        }
      })
      .catch((err) => {
        if (workspaceSeqRef.current === seq) {
          setSeriesLoaded(true)
          setError(err)
        }
      })
    listVoices(workspaceId)
      .then((vList) => {
        if (workspaceSeqRef.current === seq) setVoices(vList ?? [])
      })
      .catch(() => {
        if (workspaceSeqRef.current === seq) setVoices([])
      })
  }, [loadSeriesDetail, requestedEpisode, requestedSeries, workspaceId])

  const hasPendingCandidates = useMemo(
    () =>
      shots.some((sh) =>
        sh.candidates_json.some(isPendingCandidate),
      ),
    [shots],
  )

  useEffect(() => {
    if (!activeEpisodeId || !hasPendingCandidates || batchKind || typeof window === 'undefined') return
    const seq = workspaceSeqRef.current
    const timer = window.setInterval(() => {
      void loadEpisodeShots(activeEpisodeId, seq)
    }, 3000)
    return () => window.clearInterval(timer)
  }, [activeEpisodeId, batchKind, hasPendingCandidates, loadEpisodeShots])

  const hasRunningGen = useMemo(
    () => generatingLLM || generationRuns.some((r) => r.status === 'running'),
    [generatingLLM, generationRuns],
  )

  useEffect(() => {
    if (!activeSeriesId || !hasRunningGen || typeof window === 'undefined') return
    const seq = workspaceSeqRef.current
    const hadRunning = generationRuns.some((r) => r.status === 'running')
    const timer = window.setInterval(() => {
      void refreshGenerationRuns(activeSeriesId, seq).then((latest) => {
        if (hadRunning && latest.some((r) => r.status === 'succeeded')) {
          void loadSeriesDetail(activeSeriesId, seq, activeEpisodeId, false)
        }
      })
    }, 4000)
    return () => window.clearInterval(timer)
  }, [activeEpisodeId, activeSeriesId, generationRuns, hasRunningGen, loadSeriesDetail, refreshGenerationRuns])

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
    if (productionBusy || !activeSeriesId || !epTitle.trim()) return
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
    setShotPinnedAssetIds(sh.pinned_assets_json.map((p) => p.asset_id))
    setShowExtraTenFields(true)
  }

  const handleCancelEditShot = () => {
    setEditingShotId(null)
    setShotTitle('')
    setShotTen({ ...EMPTY_TEN })
    setShotPinnedAssetIds([])
  }

  const handleAddShot = async () => {
    if (productionBusy || !activeEpisodeId || (!shotTitle.trim() && !shotTen.subject_action.trim())) return
    setBusy(true)
    setError(null)
    try {
      const existing = editingShotId ? shots.find((s) => s.id === editingShotId) : undefined
      const selectedPins = shotPinnedAssetIds
        .map((id) => assets.find((a) => a.id === id))
        .filter((a): a is BibleAsset => Boolean(a))
        .map((a) => ({
          asset_id: a.id,
          asset_kind: a.kind,
          pinned_version: a.locked_version,
          voice_id: a.voice_id,
        }))
      const resolvedPins =
        selectedPins.length > 0
          ? selectedPins
          : existing
            ? []
            : assets.find((a) => a.kind === 'character')
              ? [
                  {
                    asset_id: assets.find((a) => a.kind === 'character')!.id,
                    asset_kind: assets.find((a) => a.kind === 'character')!.kind,
                    pinned_version: assets.find((a) => a.kind === 'character')!.locked_version,
                    voice_id: assets.find((a) => a.kind === 'character')!.voice_id,
                  },
                ]
              : []
      const maxSeq = shots.reduce((acc, s) => Math.max(acc, s.sequence_no), 0)
      const saved = await upsertDramaShot(activeEpisodeId, {
        id: existing?.id,
        sequence_no: existing?.sequence_no ?? maxSeq + 1,
        source_paragraph_id: existing?.source_paragraph_id ?? activeParagraphId,
        title: shotTitle.trim() || shotTen.subject_action.trim(),
        ten_elements_json: {
          ...shotTen,
          subject_action: shotTen.subject_action.trim() || shotTitle.trim(),
          duration_sec: Number(shotTen.duration_sec) || 4,
        },
        pinned_assets_json: resolvedPins,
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
      setShotPinnedAssetIds([])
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

  const handleGenerateCandidate = async (shotId: string, kind: ShotMediaKind) => {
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

  const eligibleShots = (kind: ShotMediaKind, items = shots) => items.filter((shot) =>
    (kind !== 'audio' || shot.ten_elements_json.dialogue?.trim()) &&
    !shot.candidates_json.some((candidate) => candidate.kind === kind &&
      (isPendingCandidate(candidate) || isReadyCandidate(candidate, kind))),
  )

  const readyVideos = shots.filter((shot) => shot.candidates_json.some((candidate) => isReadyCandidate(candidate, 'video'))).length
  const pendingVideos = shots.filter((shot) => shot.candidates_json.some((candidate) =>
    candidate.kind === 'video' && isPendingCandidate(candidate))).length
  const returnProjectId = activeSeriesId === requestedSeries && activeEpisodeId === requestedEpisode
    ? requestedProject : ''
  const productionBusy = busy || !!batchKind || generatingLLM || draftingBible || savingBibleDrafts

  const handleBatchGenerate = async (kind: ShotMediaKind) => {
    if (!activeEpisodeId || productionBusy) return
    const episodeId = activeEpisodeId
    const seq = workspaceSeqRef.current
    const isCurrent = () => workspaceSeqRef.current === seq
    setBatchKind(kind)
    setBatchFailures([])
    setError(null)
    setEngineNotice('')
    try {
      let items = await listDramaShots(episodeId)
      if (!isCurrent()) return
      if (kind === 'video' && items.length === 0) {
        setEngineNotice(t('正在根据剧本拆解分镜'))
        const storyboard = await generateEpisodeStoryboard(episodeId)
        if (!isCurrent()) return
        items = storyboard.shots ?? []
        setShots(items)
        void refreshGenerationRuns(activeSeriesId, seq)
      }
      const targets = eligibleShots(kind, items)
      if (!targets.length) {
        setShots(items)
        setEngineNotice(t('当前没有待提交的镜头'))
        return
      }
      const found = await checkDramaContinuity(episodeId)
      if (!isCurrent()) return
      setConflicts(found)
      if (found.length) {
        setEngineNotice('')
        return
      }
      setEngineNotice(t('正在提交分镜素材任务'))
      const batchRes = await batchGenerateDramaEpisode(episodeId, kind)
      if (!isCurrent()) return
      await loadEpisodeShots(episodeId, seq)
      setEngineNotice(batchRes.submitted ? `${t('已提交镜头任务')} · ${batchRes.submitted}/${batchRes.submitted + batchRes.skipped + batchRes.failed.length}` : t('当前没有待提交的镜头'))
      setBatchFailures(batchRes.failed ?? [])
    } catch (err) {
      if (isCurrent()) {
        setError(err)
        setEngineNotice('')
      }
    } finally {
      if (isCurrent()) setBatchKind(null)
    }
  }

  const handleSaveEpisodeEdit = async () => {
    if (!activeEpisodeId) return
    setBusy(true)
    setError(null)
    try {
      const updated = await updateDramaEpisode(activeEpisodeId, {
        title: editEpTitle.trim(),
        script_text: editEpScript,
      })
      setEpisodes((prev) => prev.map((ep) => (ep.id === updated.id ? updated : ep)))
      setActiveParagraphId(updated.paragraphs_json?.[0]?.id ?? '')
      setEditingEpisode(false)
      setEngineNotice(t('分集脚本已保存'))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleMoveShot = async (shotId: string, direction: -1 | 1) => {
    if (!activeEpisodeId) return
    const idx = shots.findIndex((item) => item.id === shotId)
    const targetIdx = idx + direction
    if (idx < 0 || targetIdx < 0 || targetIdx >= shots.length) return
    const nextOrder = [...shots]
    const [moved] = nextOrder.splice(idx, 1)
    nextOrder.splice(targetIdx, 0, moved)
    setBusy(true)
    setError(null)
    try {
      const saved = await reorderDramaShots(activeEpisodeId, nextOrder.map((item) => item.id))
      setShots(saved)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const shotKindStatus = (shot: DramaShot, kind: ShotMediaKind): 'ready' | 'running' | 'failed' | 'missing' => {
    const items = (shot.candidates_json ?? []).filter((c) => c.kind === kind)
    if (items.some((c) => c.status === 'succeeded' && c.media_url)) return 'ready'
    if (items.some((c) => c.status === 'queued' || c.status === 'running')) return 'running'
    if (items.some((c) => c.status === 'failed')) return 'failed'
    return 'missing'
  }

  const shotOverallStatus = (shot: DramaShot): 'ready' | 'running' | 'failed' | 'missing' => {
    const statuses = [shotKindStatus(shot, 'image'), shotKindStatus(shot, 'video'), shotKindStatus(shot, 'audio')]
    if (statuses.every((s) => s === 'ready')) return 'ready'
    if (statuses.some((s) => s === 'failed')) return 'failed'
    if (statuses.some((s) => s === 'running')) return 'running'
    return 'missing'
  }

  const handleFillMissingMedia = async () => {
    if (!activeEpisodeId || productionBusy) return
    for (const kind of ['image', 'video', 'audio'] as const) {
      if (eligibleShots(kind).length > 0) {
        await handleBatchGenerate(kind)
        return
      }
    }
    setEngineNotice(t('当前没有待提交的镜头'))
  }

  const handleRetryFailedShots = async () => {
    if (!activeEpisodeId || productionBusy) return
    const episodeId = activeEpisodeId
    const seq = workspaceSeqRef.current
    const isCurrent = () => workspaceSeqRef.current === seq
    const failedPairs: Array<{ shot: DramaShot; kind: ShotMediaKind }> = []
    for (const shot of shots) {
      for (const kind of ['image', 'video', 'audio'] as const) {
        if (shotKindStatus(shot, kind) === 'failed') {
          failedPairs.push({ shot, kind })
        }
      }
    }
    if (!failedPairs.length) {
      setEngineNotice(t('当前没有待提交的镜头'))
      return
    }
    setBatchKind('image')
    setBatchFailures([])
    setError(null)
    let submitted = 0
    const failed: string[] = []
    try {
      for (const { shot, kind } of failedPairs) {
        if (!isCurrent()) return
        try {
          const res = await generateShotCandidate(episodeId, shot.id, { kind })
          if (!isCurrent()) return
          setShots((cur) => cur.map((item) => (item.id === res.shot.id ? res.shot : item)))
          submitted++
        } catch (err) {
          if (!isCurrent()) return
          failed.push(`${shot.title} (${kind})`)
          setError(err)
        }
      }
      setEngineNotice(submitted ? `${t('已提交镜头任务')} · ${submitted}/${failedPairs.length}` : '')
      setBatchFailures(failed)
    } finally {
      if (isCurrent()) setBatchKind(null)
    }
  }

  const handleDraftBible = async () => {
    if (!activeSeriesId || productionBusy || (!activeEpisode?.script_text?.trim() && !sceneIdea.trim())) return
    const seq = workspaceSeqRef.current
    setDraftingBible(true)
    setError(null)
    setEngineNotice('')
    try {
      const draft = await draftDramaBible(activeSeriesId, {
        episode_id: activeEpisodeId || undefined,
        scene_idea: sceneIdea.trim() || undefined,
      })
      if (workspaceSeqRef.current !== seq) return
      setWorldSettingInput((current) => current.trim() ? current : draft.world_setting)
      setStyleGuideInput((current) => current.trim() ? current : draft.style_guide)
      setBibleDrafts(draft.assets)
      setEngineNotice(draft.world_setting || draft.style_guide || draft.assets.length
        ? t('设定草稿已填入，请核对后保存') : t('当前剧本没有需要补充的设定'))
    } catch (err) {
      if (workspaceSeqRef.current === seq) setError(err)
    } finally {
      if (workspaceSeqRef.current === seq) setDraftingBible(false)
    }
  }

  const handleSaveBibleDrafts = async () => {
    if (!activeSeriesId || productionBusy || bibleDrafts.length === 0) return
    const seq = workspaceSeqRef.current
    setSavingBibleDrafts(true)
    setError(null)
    try {
      const detail = await getDramaSeriesDetail(activeSeriesId)
      const seen = new Set((detail.assets ?? []).map(assetDraftKey))
      for (const draft of bibleDrafts) {
        if (workspaceSeqRef.current !== seq) return
        const key = assetDraftKey(draft)
        if (!seen.has(key)) {
          const saved = await upsertBibleAsset(activeSeriesId, draft)
          if (workspaceSeqRef.current !== seq) return
          setAssets((current) => [...current, saved])
          seen.add(key)
        }
        setBibleDrafts((current) => current.filter((item) => assetDraftKey(item) !== key))
      }
      setEngineNotice(t('已将 AI 草稿加入固定设定库'))
    } catch (err) {
      if (workspaceSeqRef.current === seq) setError(err)
    } finally {
      if (workspaceSeqRef.current === seq) setSavingBibleDrafts(false)
    }
  }

  const handleSelectCandidate = async (shotId: string, candidateId: string) => {
    if (!activeEpisodeId) return
    setBusy(true)
    setError(null)
    try {
      const updated = await selectShotCandidate(activeEpisodeId, shotId, candidateId)
      setShots((prev) => prev.map((s) => (s.id === updated.id ? updated : s)))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleDeleteSeries = async () => {
    if (!activeSeriesId) return
    setBusy(true)
    setError(null)
    try {
      await deleteDramaSeries(activeSeriesId)
      const remaining = seriesList.filter((s) => s.id !== activeSeriesId)
      setSeriesList(remaining)
      const nextId = remaining[0]?.id ?? ''
      setActiveSeriesId(nextId)
      await loadSeriesDetail(nextId)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleDeleteAsset = async (assetId: string) => {
    if (!activeSeriesId) return
    setBusy(true)
    setError(null)
    try {
      await deleteDramaAsset(activeSeriesId, assetId)
      setAssets((prev) => prev.filter((a) => a.id !== assetId))
      setShots((prev) =>
        prev.map((sh) => ({
          ...sh,
          pinned_assets_json: sh.pinned_assets_json.filter((p) => p.asset_id !== assetId),
        })),
      )
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleDeleteEpisode = async () => {
    if (!activeEpisodeId) return
    setBusy(true)
    setError(null)
    try {
      await deleteDramaEpisode(activeEpisodeId)
      const remaining = episodes.filter((ep) => ep.id !== activeEpisodeId)
      setEpisodes(remaining)
      const nextEpId = remaining[0]?.id ?? ''
      setActiveEpisodeId(nextEpId)
      setActiveParagraphId(remaining[0]?.paragraphs_json?.[0]?.id ?? '')
      if (nextEpId) {
        await loadEpisodeShots(nextEpId)
      } else {
        setShots([])
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleDeleteShot = async (shotId: string) => {
    if (!activeEpisodeId) return
    setBusy(true)
    setError(null)
    try {
      await deleteDramaShot(activeEpisodeId, shotId)
      setShots((prev) => prev.filter((s) => s.id !== shotId))
      if (editingShotId === shotId) {
        handleCancelEditShot()
      }
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handlePushToEditor = async () => {
    if (!activeEpisodeId || productionBusy || (returnProjectId && readyVideos === 0)) return
    const seq = workspaceSeqRef.current
    setBusy(true)
    setError(null)
    try {
      const res = await pushEpisodeToEditor(activeEpisodeId, returnProjectId || undefined)
      if (workspaceSeqRef.current === seq) navigate(`/studio/editor?project=${encodeURIComponent(res.editor_project_id)}`)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleGenerateFromScene = async (autoStoryboard: boolean) => {
    if (productionBusy || !activeSeriesId || !sceneIdea.trim()) return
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
      void refreshGenerationRuns(activeSeriesId)
    } catch (err) {
      setError(err)
      void refreshGenerationRuns(activeSeriesId)
    } finally {
      setGeneratingLLM(false)
    }
  }

  useEffect(() => {
    if (!pendingUiAction || pendingUiAction.kind !== 'create_drama' || !seriesLoaded) return
    const action = pendingUiAction
    consumeUiAction(action.id)
    const p = action.params ?? {}
    if (p.already_executed === true) {
      const targetSeriesId = String(p.series_id ?? '').trim()
      const targetEpisodeId = String(p.episode_id ?? '').trim()
      const seq = workspaceSeqRef.current
      void (async () => {
        try {
          const items = await listDramaSeries(workspaceId)
          if (workspaceSeqRef.current !== seq) return
          setSeriesList(items)
          const chosen = targetSeriesId || activeSeriesId || items[0]?.id || ''
          if (chosen) {
            setActiveSeriesId(chosen)
            await loadSeriesDetail(chosen, seq, targetEpisodeId, true)
          }
          setEngineNotice(action.label || t('AI 导演已同步最新分集与任务进度'))
        } catch (err) {
          if (workspaceSeqRef.current === seq) setError(err)
        }
      })()
      return
    }
    const idea = String(p.scene_idea ?? '').trim()
    const reqSeriesId = String(p.series_id ?? '').trim()
    const reqSeriesTitle = String(p.series_title ?? '').trim()
    const reqGenre = String(p.genre ?? '').trim() || genre
    const reqShots = Math.max(1, Math.min(20, Number(p.target_shots) || 3))
    if (idea) setSceneIdea(idea)
    if (reqGenre) setGenre(reqGenre)
    setTargetShots(String(reqShots))
    if (!idea || p.auto_submit === false) return

    const runAutopilotDrama = async () => {
      setGeneratingLLM(true)
      setError(null)
      try {
        const lowerReqTitle = reqSeriesTitle.toLowerCase()
        const matched =
          (reqSeriesId ? seriesList.find((s) => s.id === reqSeriesId) : undefined) ??
          (lowerReqTitle
            ? seriesList.find(
                (s) =>
                  s.title.trim().toLowerCase() === lowerReqTitle ||
                  s.title.toLowerCase().includes(lowerReqTitle) ||
                  lowerReqTitle.includes(s.title.trim().toLowerCase()),
              )
            : undefined)
        let targetSeriesId = matched?.id || activeSeriesId
        if (!targetSeriesId) {
          const createdSeries = await createDramaSeries({
            workspace_id: workspaceId,
            title: reqSeriesTitle || `${t('AI 导演新建剧集')} · ${idea.slice(0, 12)}`,
          })
          setSeriesList((prev) => [createdSeries, ...prev])
          setActiveSeriesId(createdSeries.id)
          targetSeriesId = createdSeries.id
        } else if (targetSeriesId !== activeSeriesId) {
          setActiveSeriesId(targetSeriesId)
        }
        const res = await generateDramaFromScene(targetSeriesId, {
          scene_idea: idea,
          genre: reqGenre,
          target_shots: reqShots,
          auto_storyboard: true,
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
        if (res.shots) setShots(res.shots)
        setSceneIdea('')
        setEngineNotice(`${t('AI 导演已自动创建剧本与分镜')} (${res.shots?.length ?? reqShots})`)
        void refreshGenerationRuns(targetSeriesId)
      } catch (err) {
        setError(err)
      } finally {
        setGeneratingLLM(false)
      }
    }
    void runAutopilotDrama()
  }, [
    activeSeriesId,
    consumeUiAction,
    genre,
    loadSeriesDetail,
    pendingUiAction,
    refreshGenerationRuns,
    seriesList,
    seriesLoaded,
    t,
    workspaceId,
  ])

  const handleAutoStoryboard = async () => {
    if (productionBusy || !activeEpisodeId) return
    setBusy(true)
    setError(null)
    try {
      const res = await generateEpisodeStoryboard(activeEpisodeId)
      setShots((prev) => [...prev, ...(res.shots ?? [])])
      setEngineNotice(
        `${t('已自动拆解十要素分镜')}: ${(res.shots ?? []).length} · ${res.engine_source}`,
      )
      if (activeSeriesId) void refreshGenerationRuns(activeSeriesId)
    } catch (err) {
      setError(err)
      if (activeSeriesId) void refreshGenerationRuns(activeSeriesId)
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
        <div className="studio-drama-topbar-row">
          <div className="studio-drama-group">
            <StudioSelect
              disabled={productionBusy}
              value={activeSeriesId}
              placeholder={t('选择漫剧系列')}
              aria-label={t('选择漫剧系列')}
              options={seriesList.map((s) => ({ label: s.title, value: s.id }))}
              onChange={(id) => {
                setActiveSeriesId(id)
                setActiveEpisodeId('')
                setShots([])
                setBibleDrafts([])
                setConflicts(null)
                void loadSeriesDetail(id)
              }}
            />
            {activeSeriesId && (
              <StudioButton size="small" disabled={productionBusy} onClick={() => void handleDeleteSeries()}>
                {t('删除系列')}
              </StudioButton>
            )}
            <span className="studio-drama-divider" aria-hidden="true" />
            <StudioSelect
              disabled={productionBusy}
              value={activeEpisodeId}
              placeholder={t('暂无分集')}
              aria-label={t('选择当前分集')}
              options={episodes.map((e) => ({ label: e.title, value: e.id }))}
              onChange={(id) => {
                setActiveEpisodeId(id)
                setShots([])
                setBatchFailures([])
                setConflicts(null)
                void loadEpisodeShots(id)
              }}
            />
            {activeEpisodeId && (
              <StudioButton size="small" disabled={productionBusy} onClick={() => void handleDeleteEpisode()}>
                {t('删除分集')}
              </StudioButton>
            )}
          </div>

          <div className="studio-drama-group">
            <StudioInput
              value={newSeriesTitle}
              onChange={setNewSeriesTitle}
              placeholder={t('输入新系列标题')}
              aria-label={t('输入新系列标题')}
            />
            <StudioButton size="small" variant="primary" loading={busy} disabled={productionBusy} onClick={() => void handleCreateSeries()}>
              {t('新建漫剧系列')}
            </StudioButton>
          </div>
        </div>

        <div className="studio-drama-topbar-row">
          <div className="studio-drama-group" role="status">
            {activeEpisodeId && shots.length > 0 && (
              <StudioTag tone={readyVideos === shots.length ? 'success' : 'default'}>
                {`${t('分镜视频就绪')} ${readyVideos}/${shots.length}`}
              </StudioTag>
            )}
            {pendingVideos > 0 && <StudioTag tone="warning">{`${t('视频生成中')} ${pendingVideos}`}</StudioTag>}
            {activeEpisodeId && readyVideos === 0 && (
              <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                {t(shots.length
                  ? '可先推送分镜画面至剪辑台粗剪，视频生成后可再更新。'
                  : '已有分镜会直接用于视频生成，也可以从剧本自动拆分分镜。')}
              </span>
            )}
          </div>

          <div className="studio-drama-group">
            <StudioButton
              size="small"
              data-testid="drama-douyin-import-btn"
              onClick={() => setConnectorOpen(true)}
            >
              {t('连接器素材导入')}
            </StudioButton>
            <StudioButton size="small" disabled={!activeEpisodeId || productionBusy} onClick={() => void handleCheckContinuity()}>
              {t('连续性冲突检查')}
            </StudioButton>
            <StudioButton
              size="small"
              variant="primary"
              disabled={!activeEpisodeId || productionBusy ||
                (shots.length ? eligibleShots('video').length === 0 : !activeEpisode?.script_text?.trim())}
              loading={batchKind === 'video'}
              onClick={() => void handleBatchGenerate('video')}
            >
              {t('剧本生成分镜视频')}
            </StudioButton>
            <StudioButton
              size="small"
              variant={readyVideos ? 'primary' : 'default'}
              disabled={!activeEpisodeId || shots.length === 0 || productionBusy ||
                (!!returnProjectId && readyVideos === 0)}
              loading={busy}
              onClick={() => void handlePushToEditor()}
            >
              {returnProjectId ? t('更新原剪辑工程') : t('一键推送至剪辑台')}
            </StudioButton>
          </div>
        </div>
      </div>

      {error ? <StudioError error={error} /> : null}
      {engineNotice && (
        <div role="status">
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

      {shots.length > 0 && (() => {
        const readyCount = shots.filter((s) => shotOverallStatus(s) === 'ready').length
        const failedCount = shots.filter((s) => shotOverallStatus(s) === 'failed').length
        const tagMeta = (st: 'ready' | 'running' | 'failed' | 'missing') => {
          if (st === 'ready') return { tone: 'success' as const, label: t('已完成') }
          if (st === 'running') return { tone: 'warning' as const, label: t('进行中') }
          if (st === 'failed') return { tone: 'error' as const, label: t('已失败') }
          return { tone: undefined, label: t('未生成') }
        }
        return (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            <div className="studio-drama-batch-bar">
              <span className="studio-drama-batch-title">{t('批量生成分镜素材')}</span>
              <div className="studio-drama-group">
                {([{ kind: 'image', label: t('批量生成分镜图') },
                  { kind: 'audio', label: t('批量生成对白配音') },
                  { kind: 'video', label: t('批量生成镜头视频') }] as const).map(({ kind, label }) => (
                  <StudioButton key={kind} size="small" variant={kind === 'image' ? 'primary' : 'default'}
                    disabled={productionBusy || eligibleShots(kind).length === 0}
                    loading={batchKind === kind} onClick={() => void handleBatchGenerate(kind)}>
                    {label} {`(${eligibleShots(kind).length})`}
                  </StudioButton>
                ))}
                <StudioButton size="small" disabled={productionBusy} onClick={() => void handleFillMissingMedia()}>
                  {t('补齐缺失素材')}
                </StudioButton>
                {failedCount > 0 && (
                  <StudioButton size="small" variant="danger" disabled={productionBusy} onClick={() => void handleRetryFailedShots()}>
                    {`${t('重做失败镜头')} (${failedCount})`}
                  </StudioButton>
                )}
              </div>
              {batchFailures.length > 0 && (
                <div role="status" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                  {t('提交失败的镜头')} · {batchFailures.join('、')}
                </div>
              )}
            </div>
            <div
              data-testid="drama-production-matrix"
              style={{
                border: '1px solid var(--studio-hairline)',
                borderRadius: 8,
                padding: '10px 12px',
                background: 'var(--studio-surface-2)',
                overflowX: 'auto',
              }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 8, gap: 8 }}>
                <strong style={{ fontSize: 13 }}>{t('剧集生产进度表')}</strong>
                <span className="studio-tabular" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                  {`${t('可交付')} ${readyCount} / ${shots.length}`}
                </span>
              </div>
              <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 12 }}>
                <thead>
                  <tr style={{ textAlign: 'left', color: 'var(--studio-muted)', borderBottom: '1px solid var(--studio-hairline)' }}>
                    <th style={{ padding: '4px 8px' }}>{t('分镜')}</th>
                    <th style={{ padding: '4px 8px' }}>{t('画面')}</th>
                    <th style={{ padding: '4px 8px' }}>{t('视频')}</th>
                    <th style={{ padding: '4px 8px' }}>{t('配音')}</th>
                    <th style={{ padding: '4px 8px' }}>{t('制作状态')}</th>
                  </tr>
                </thead>
                <tbody>
                  {shots.map((shot) => {
                    const imgSt = tagMeta(shotKindStatus(shot, 'image'))
                    const vidSt = tagMeta(shotKindStatus(shot, 'video'))
                    const audSt = tagMeta(shotKindStatus(shot, 'audio'))
                    const overall = shotOverallStatus(shot)
                    const overallLabel = overall === 'ready' ? t('可交付') : overall === 'failed' ? t('需要处理') : overall === 'running' ? t('生成中') : t('待制作')
                    const overallTone = overall === 'ready' ? 'success' : overall === 'failed' ? 'error' : overall === 'running' ? 'warning' : undefined
                    return (
                      <tr key={shot.id} style={{ borderBottom: '1px solid var(--studio-hairline)' }}>
                        <td style={{ padding: '6px 8px', fontWeight: 500 }}>
                          <span className="studio-tabular">#{shot.sequence_no}</span>{' '}
                          <span>{shot.title}</span>
                        </td>
                        <td style={{ padding: '6px 8px' }}><StudioTag tone={imgSt.tone}>{imgSt.label}</StudioTag></td>
                        <td style={{ padding: '6px 8px' }}><StudioTag tone={vidSt.tone}>{vidSt.label}</StudioTag></td>
                        <td style={{ padding: '6px 8px' }}><StudioTag tone={audSt.tone}>{audSt.label}</StudioTag></td>
                        <td style={{ padding: '6px 8px' }}><StudioTag tone={overallTone}>{overallLabel}</StudioTag></td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          </div>
        )
      })()}

      {!activeSeriesId ? (
        <StudioEmpty
          title={t('暂无漫剧系列')}
          description={t('在上方创建一个漫剧系列，随后录入剧本、固定角色场景设定与十要素分镜')}
        />
      ) : (
        <>
          <ol className="studio-drama-stepper">
            <li className={`studio-drama-step${activeSeriesId ? ' is-done' : ''}`}>
              <span className="studio-drama-step-num studio-tabular">1</span>
              <span>{t('场景灵感创意')}</span>
            </li>
            <li className={`studio-drama-step${activeEpisodeId ? ' is-done' : ''}`}>
              <span className="studio-drama-step-num studio-tabular">2</span>
              <span>{t('AI 剧本与角色设定')}</span>
            </li>
            <li className={`studio-drama-step${shots.length > 0 ? ' is-done' : ''}`}>
              <span className="studio-drama-step-num studio-tabular">3</span>
              <span>{t('十要素分镜板')}</span>
            </li>
            <li className={`studio-drama-step${conflicts?.length === 0 ? ' is-done' : ''}`}>
              <span className="studio-drama-step-num studio-tabular">4</span>
              <span>{t('连续性检查与剪辑')}</span>
            </li>
          </ol>

          <section className="studio-drama-ai-card" data-testid="drama-llm-scene-card">
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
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
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
              <StudioButton size="small" onClick={() => void refreshGenerationRuns(activeSeriesId)}>
                {t('查询最新生成状态')}
              </StudioButton>
              <div style={{ display: 'flex', gap: 8 }}>
                <StudioButton
                  size="small"
                  disabled={productionBusy || !sceneIdea.trim()}
                  loading={generatingLLM}
                  onClick={() => void handleGenerateFromScene(false)}
                >
                  {t('仅生成剧本与角色设定')}
                </StudioButton>
                <StudioButton
                  size="small"
                  variant="primary"
                  disabled={productionBusy || !sceneIdea.trim()}
                  loading={generatingLLM}
                  onClick={() => void handleGenerateFromScene(true)}
                >
                  {t('LLM 一键生成剧本与全套分镜')}
                </StudioButton>
              </div>
            </div>
            {hasRunningGen && (
              <div role="status" aria-live="polite" style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
                <progress style={{ width: '100%', height: 6 }} />
                <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                  {t('剧本生成正在执行（最长 5 分钟），可切换页面后返回查询结果')}
                </span>
              </div>
            )}
            {generationRuns.length > 0 && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 4, fontSize: 12 }}>
                <strong>{t('最近生成记录')}</strong>
                {generationRuns.slice(0, 3).map((run) => (
                  <div
                    key={run.id}
                    data-testid={`drama-run-${run.id}`}
                    style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}
                  >
                    <StudioTag
                      tone={run.status === 'succeeded' ? 'success' : run.status === 'failed' ? 'warning' : 'default'}
                    >
                      {run.status === 'running' ? t('生成中') : run.status === 'failed' ? t('已失败') : t('已成功')}
                    </StudioTag>
                    <span>{run.kind}</span>
                    {run.prompt_summary && <span style={{ color: 'var(--studio-muted)' }}>{run.prompt_summary}</span>}
                    {run.error_message && <span style={{ color: 'var(--studio-danger-text)' }}>{run.error_message}</span>}
                  </div>
                ))}
              </div>
            )}
          </section>

          <div className="studio-drama-columns">
          {/* Left Column: Script Source Anchors */}
          <div className="studio-drama-col">
            <StudioCard title={t('剧本原文溯源锚点')} eyebrow={`${activeEpisode?.paragraphs_json?.length ?? 0} ${t('段落')}`}>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                <div
                  className="studio-drama-col-scroll studio-scroll-panel"
                  role="region"
                  tabIndex={0}
                  aria-label={t('剧本原文溯源锚点')}
                >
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
                        <div className="studio-para-head">
                          <span className="studio-para-id">{para.id}</span>
                          {para.speaker && <StudioTag>{para.speaker}</StudioTag>}
                        </div>
                        <div className="studio-para-text">{para.text}</div>
                      </button>
                    )
                  })}
                </div>
                {activeEpisode && (
                  <div className="studio-drama-subpanel">
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                      <span className="studio-drama-subpanel-label">{t('编辑当前分集脚本')}</span>
                      <StudioButton
                        size="small"
                        onClick={() => {
                          if (!editingEpisode) {
                            setEditEpTitle(activeEpisode.title)
                            setEditEpScript(activeEpisode.script_text)
                          }
                          setEditingEpisode((v) => !v)
                        }}
                      >
                        {editingEpisode ? t('取消编辑') : t('编辑脚本')}
                      </StudioButton>
                    </div>
                    {editingEpisode && (
                      <>
                        <StudioInput
                          value={editEpTitle}
                          onChange={setEditEpTitle}
                          aria-label={t('输入分集标题')}
                        />
                        <StudioTextArea
                          rows={4}
                          value={editEpScript}
                          onChange={setEditEpScript}
                          aria-label={t('剧本正文')}
                        />
                        <StudioButton size="small" variant="primary" loading={busy} onClick={() => void handleSaveEpisodeEdit()}>
                          {t('保存分集修改')}
                        </StudioButton>
                      </>
                    )}
                  </div>
                )}
                <div className="studio-drama-subpanel">
                  <span className="studio-drama-subpanel-label">{t('新增分集脚本')}</span>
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
                  <StudioButton size="small" variant="primary" disabled={productionBusy} loading={busy} onClick={() => void handleCreateEpisode()}>
                    {t('新增分集并切分段落')}
                  </StudioButton>
                </div>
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
                  disabled={productionBusy || !activeEpisodeId}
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
                  <StudioField label={t('光影风格')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        value={shotTen.lighting}
                        onChange={(val) => setShotTen((prev) => ({ ...prev, lighting: val }))}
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
                  {showExtraTenFields && (
                    <>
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
                    </>
                  )}
                </div>
                <StudioField label={t('绑定角色/场景资产')}>
                  {(props) => (
                    <Select<string[]>
                      id={props.id}
                      mode="multiple"
                      allowClear
                      maxTagCount="responsive"
                      popupMatchSelectWidth={false}
                      style={{ width: '100%' }}
                      placeholder={t('可多选绑定角色/场景/道具资产')}
                      aria-label={t('绑定角色/场景资产')}
                      value={shotPinnedAssetIds}
                      options={assets.map((a) => ({
                        label: `${a.name} (${a.kind} v${a.locked_version})`,
                        value: a.id,
                      }))}
                      onChange={setShotPinnedAssetIds}
                    />
                  )}
                </StudioField>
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
                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                  <StudioButton
                    size="small"
                    variant="primary"
                    disabled={!activeEpisodeId}
                    loading={busy}
                    onClick={() => void handleAddShot()}
                  >
                    {editingShotId ? t('保存分镜修改') : t('新增十要素分镜')}
                  </StudioButton>
                  {editingShotId && (
                    <StudioButton size="small" onClick={handleCancelEditShot}>{t('取消编辑')}</StudioButton>
                  )}
                  <StudioButton size="small" onClick={() => setShowExtraTenFields((v) => !v)}>
                    {showExtraTenFields ? t('收起更多导演参数') : t('展开更多导演参数')}
                  </StudioButton>
                </div>

                <div
                  className="studio-drama-col-scroll studio-scroll-panel"
                  role="region"
                  tabIndex={0}
                  aria-label={t('十要素导演分镜板')}
                >
                {shots.map((sh, shotIdx) => {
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
                      <div
                        className="studio-line-clamp-2"
                        style={{ fontSize: 13 }}
                        title={sh.ten_elements_json.subject_action}
                      >
                        {sh.ten_elements_json.subject_action}
                      </div>
                      {sh.ten_elements_json.dialogue && (
                        <div
                          className="studio-line-clamp-2"
                          style={{ fontSize: 12 }}
                          title={sh.ten_elements_json.dialogue}
                        >
                          {`${t('台词')}: ${sh.ten_elements_json.dialogue}`}
                        </div>
                      )}
                      <div
                        style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }}
                        onClick={(e) => e.stopPropagation()}
                      >
                        {sh.pinned_assets_json.map((pin) => {
                          const assetName = assets.find((a) => a.id === pin.asset_id)?.name ?? pin.asset_id
                          return (
                            <StudioTag key={pin.asset_id} tone="warning">
                              {`${assetName} @ v${pin.pinned_version}`}
                            </StudioTag>
                          )
                        })}
                        {sh.candidates_json.length > 0 && (
                          <StudioTag tone="success">{`${sh.candidates_json.length} ${t('组候选生成')}`}</StudioTag>
                        )}
                        <StudioButton size="small" onClick={() => setDetailShot(sh)}>
                          {t('详情')}
                        </StudioButton>
                        <StudioButton size="small" disabled={productionBusy || shotIdx === 0} onClick={() => void handleMoveShot(sh.id, -1)}>
                          {t('上移')}
                        </StudioButton>
                        <StudioButton size="small" disabled={productionBusy || shotIdx === shots.length - 1} onClick={() => void handleMoveShot(sh.id, 1)}>
                          {t('下移')}
                        </StudioButton>
                        <StudioButton size="small" onClick={() => handleStartEditShot(sh)}>
                          {t('编辑')}
                        </StudioButton>
                        <StudioButton size="small" disabled={productionBusy} onClick={() => void handleDeleteShot(sh.id)}>
                          {t('删除分镜')}
                        </StudioButton>
                        <StudioButton
                          size="small"
                          disabled={busy || !!batchKind}
                          onClick={() => void handleGenerateCandidate(sh.id, 'image')}
                        >
                          {t('生成分镜图')}
                        </StudioButton>
                        <StudioButton
                          size="small"
                          disabled={busy || !!batchKind}
                          onClick={() => void handleGenerateCandidate(sh.id, 'video')}
                        >
                          {t('生成镜头视频')}
                        </StudioButton>
                        <StudioButton size="small" disabled={busy || !!batchKind || !sh.ten_elements_json.dialogue?.trim()}
                          onClick={() => void handleGenerateCandidate(sh.id, 'audio')}>
                          {t('生成对白配音')}
                        </StudioButton>
                      </div>
                      {sh.candidates_json.length > 0 && (
                        <div
                          style={{ display: 'flex', flexDirection: 'column', gap: 6, marginTop: 6 }}
                          onClick={(e) => e.stopPropagation()}
                        >
                          {sh.candidates_json.map((cand) => {
                            const statusLabel =
                              cand.status === 'succeeded'
                                ? t('已完成')
                                : cand.status === 'failed'
                                  ? t('已失败')
                                  : cand.status === 'running'
                                    ? t('执行中')
                                    : t('排队中')
                            const isSelected = cand.selected || sh.selected_candidate_id === cand.id
                            return (
                              <div
                                key={cand.id}
                                data-testid={`drama-candidate-${cand.id}`}
                                style={{
                                  padding: 6,
                                  borderRadius: 6,
                                  border: '1px solid var(--studio-hairline)',
                                  display: 'flex',
                                  flexDirection: 'column',
                                  gap: 4,
                                }}
                              >
                                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6, flexWrap: 'wrap' }}>
                                  <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                                    <StudioTag tone={cand.status === 'succeeded' ? 'success' : cand.status === 'failed' ? 'warning' : 'default'}>
                                      {statusLabel}
                                    </StudioTag>
                                    <code style={{ fontSize: 11 }}>{cand.slot_code}</code>
                                    {cand.model_code && <span style={{ fontSize: 11 }}>{cand.model_code}</span>}
                                  </div>
                                  {cand.status === 'succeeded' && cand.media_url && cand.kind !== 'audio' && (
                                    <StudioButton
                                      size="small"
                                      variant={isSelected ? 'primary' : 'default'}
                                      disabled={busy}
                                      onClick={() => void handleSelectCandidate(sh.id, cand.id)}
                                    >
                                      {isSelected ? t('已选用') : t('选用此候选')}
                                    </StudioButton>
                                  )}
                                </div>
                                {cand.error_message && (
                                  <div style={{ fontSize: 12, color: 'var(--studio-danger-text)' }}>{cand.error_message}</div>
                                )}
                                {cand.media_url && isLegacyS3Url(cand.media_url) && (
                                  <div style={{ fontSize: 11, color: 'var(--studio-muted)' }}>
                                    {t('旧版 s3:// 地址无法在浏览器直接预览，可重新上传本地文件')}
                                  </div>
                                )}
                                <CandidateMedia candidate={cand} title={sh.title} />
                              </div>
                            )
                          })}
                        </div>
                      )}
                    </div>
                  )
                })}
                </div>
              </div>
            </StudioCard>
          </div>

          {/* Right Column: Fixed Story Bible Assets */}
          <div className="studio-drama-col">
            <StudioCard
              title={t('世界观与视觉风格设定')}
              extra={
                <StudioButton
                  size="small"
                  variant="primary"
                  loading={draftingBible}
                  disabled={productionBusy || (!activeEpisode?.script_text?.trim() && !sceneIdea.trim())}
                  onClick={() => void handleDraftBible()}
                >
                  {t('AI 补全设定')}
                </StudioButton>
              }
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                <StudioField label={t('世界观设定')}>
                  {(props) => (
                    <StudioTextArea
                      {...props}
                      rows={3}
                      value={worldSettingInput}
                      onChange={setWorldSettingInput}
                    />
                  )}
                </StudioField>
                <StudioField label={t('视觉风格指南')}>
                  {(props) => (
                    <StudioTextArea
                      {...props}
                      rows={3}
                      value={styleGuideInput}
                      onChange={setStyleGuideInput}
                    />
                  )}
                </StudioField>
                <StudioButton size="small" loading={busy} disabled={productionBusy} onClick={() => void handleSaveSeriesMeta()}>
                  {t('保存世界观与风格')}
                </StudioButton>
              </div>
            </StudioCard>
            <StudioCard title={t('角色与场景固定设定库')} eyebrow={`${assets.length} ${t('项设定')}`}>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                {bibleDrafts.length > 0 && (
                  <div className="studio-form-stack">
                    <strong>{t('AI 生成的设定草稿')}</strong>
                    {bibleDrafts.map((draft) => (
                      <div key={assetDraftKey(draft)} className="studio-shot-card">
                        <span>{draft.name} · {t({ character: '固定角色', scene: '固定场景', prop: '关键道具' }[draft.kind])}</span>
                        <StudioField label={`${t('设定草稿描述')} · ${draft.name}`}>
                          {(props) => <StudioTextArea {...props} rows={2} value={draft.description}
                            disabled={savingBibleDrafts} onChange={(description) => setBibleDrafts((current) =>
                              current.map((item) => item === draft ? { ...item, description } : item))} />}
                        </StudioField>
                        <StudioButton size="small" disabled={savingBibleDrafts}
                          ariaLabel={`${t('移除设定草稿')} ${draft.name}`}
                          onClick={() => setBibleDrafts((current) => current.filter((item) => item !== draft))}>
                          {t('移除设定草稿')}
                        </StudioButton>
                      </div>
                    ))}
                    <StudioButton size="small" variant="primary" disabled={productionBusy || bibleDrafts.some((draft) => !draft.description.trim())}
                      loading={savingBibleDrafts} onClick={() => void handleSaveBibleDrafts()}>
                      {t('加入固定设定库')}
                    </StudioButton>
                  </div>
                )}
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
                    {(props) => {
                      const presetVoices = [
                        { label: `${t('映创首席科普旁白')} (voice_corp_narrator)`, value: 'voice_corp_narrator' },
                        { label: `${t('漫剧青年主角')} (voice_drama_lead)`, value: 'voice_drama_lead' },
                        { label: `${t('品牌亲和女声')} (voice_brand_warm)`, value: 'voice_brand_warm' },
                      ]
                      const voiceOptions = voices.map((v) => ({
                        label: `${v.name} (${v.id})`,
                        value: v.id,
                      }))
                      for (const preset of presetVoices) {
                        if (!voiceOptions.some((o) => o.value === preset.value)) {
                          voiceOptions.push(preset)
                        }
                      }
                      if (
                        assetVoiceId &&
                        !voiceOptions.some((o) => o.value === assetVoiceId)
                      ) {
                        voiceOptions.unshift({ label: assetVoiceId, value: assetVoiceId })
                      }
                      return (
                        <StudioSelect
                          id={props.id}
                          value={assetVoiceId}
                          options={voiceOptions}
                          onChange={setAssetVoiceId}
                        />
                      )
                    }}
                  </StudioField>
                )}
                <StudioField label={t('三视图与风格描述')}>
                  {(props) => (
                    <StudioTextArea {...props} rows={2} value={assetDesc} onChange={setAssetDesc} />
                  )}
                </StudioField>
                <StudioButton size="small" variant="primary" loading={busy} onClick={() => void handleUpsertAsset()}>
                  {t('锁定并保存设定')}
                </StudioButton>

                <div
                  className="studio-drama-col-scroll studio-scroll-panel"
                  role="region"
                  tabIndex={0}
                  aria-label={t('角色与场景固定设定库')}
                >
                  {assets.map((asset) => (
                    <div key={asset.id} className="studio-shot-card">
                      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6 }}>
                        <strong>{asset.name}</strong>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
                          <StudioTag tone="success">{`v${asset.locked_version}`}</StudioTag>
                          <StudioButton
                            size="small"
                            disabled={busy}
                            ariaLabel={`${t('删除设定')} ${asset.name}`}
                            onClick={() => void handleDeleteAsset(asset.id)}
                          >
                            {t('删除')}
                          </StudioButton>
                        </div>
                      </div>
                      <div style={{ display: 'flex', gap: 6 }}>
                        <StudioTag>{asset.kind}</StudioTag>
                        {asset.voice_id && <StudioTag tone="warning">{asset.voice_id}</StudioTag>}
                      </div>
                      {asset.description && (
                        <div
                          className="studio-line-clamp-3"
                          style={{ fontSize: 12, color: 'var(--studio-muted)' }}
                          title={asset.description}
                        >
                          {asset.description}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            </StudioCard>
          </div>
        </div>
        </>
      )}

      {detailShot && (
        <StudioDialog
          title={`${t('分镜详情')} · #${detailShot.sequence_no} ${detailShot.title}`}
          width={860}
          onClose={() => setDetailShot(null)}
        >
          <div data-testid="drama-shot-detail-dialog">
            <div className="studio-dialog-body" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <dl className="studio-detail-kv">
                <div className="studio-detail-kv-item">
                  <dt>{t('景别')}</dt>
                  <dd>{detailShot.ten_elements_json.shot_size}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('机位角度')}</dt>
                  <dd>{detailShot.ten_elements_json.camera_angle}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('运镜方式')}</dt>
                  <dd>{detailShot.ten_elements_json.camera_movement}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('光影风格')}</dt>
                  <dd>{detailShot.ten_elements_json.lighting}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('场景氛围')}</dt>
                  <dd>{detailShot.ten_elements_json.atmosphere}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('环境音效')}</dt>
                  <dd>{detailShot.ten_elements_json.sound_fx}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('时长（秒）')}</dt>
                  <dd className="studio-tabular">{`${detailShot.ten_elements_json.duration_sec}s`}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('画幅比例')}</dt>
                  <dd>{detailShot.ten_elements_json.aspect_ratio}</dd>
                </div>
              </dl>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                  {t('完整动作描述')}
                </span>
                <div className="studio-detail-prompt-box">{detailShot.ten_elements_json.subject_action}</div>
              </div>
              {detailShot.ten_elements_json.dialogue && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                  <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                    {t('镜头对白 / 旁白')}
                  </span>
                  <div className="studio-detail-prompt-box">{detailShot.ten_elements_json.dialogue}</div>
                </div>
              )}
              {detailShot.candidates_json.length > 0 && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                  <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                    {`${t('组候选生成')} (${detailShot.candidates_json.length})`}
                  </span>
                  {detailShot.candidates_json.map((cand) => {
                    const isSelected = cand.selected || detailShot.selected_candidate_id === cand.id
                    return (
                      <div
                        key={cand.id}
                        style={{
                          padding: 10,
                          borderRadius: 8,
                          border: '1px solid var(--studio-hairline)',
                          background: 'var(--studio-canvas)',
                          display: 'flex',
                          flexDirection: 'column',
                          gap: 8,
                        }}
                      >
                        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8 }}>
                          <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                            <StudioTag tone={cand.status === 'succeeded' ? 'success' : cand.status === 'failed' ? 'warning' : 'default'}>
                              {cand.status}
                            </StudioTag>
                            <code style={{ fontSize: 12 }}>{cand.slot_code}</code>
                          </div>
                          {cand.status === 'succeeded' && cand.media_url && cand.kind !== 'audio' && (
                            <StudioButton
                              size="small"
                              variant={isSelected ? 'primary' : 'default'}
                              disabled={busy}
                              onClick={() => void handleSelectCandidate(detailShot.id, cand.id)}
                            >
                              {isSelected ? t('已选用') : t('选用此候选')}
                            </StudioButton>
                          )}
                        </div>
                        <CandidateMedia candidate={cand} title={detailShot.title} />
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
            <div className="studio-dialog-actions">
              <StudioButton size="small" onClick={() => setDetailShot(null)}>
                {t('关闭')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}

      <ConnectorPickerModal
        open={connectorOpen}
        initialConnector="douyin"
        initialTab="resources"
        onClose={() => setConnectorOpen(false)}
        onImportText={(text) => {
          setSceneIdea((prev) => (prev.trim() ? `${prev.trim()}\n\n${text}` : text))
          setEpScript((prev) => (prev.trim() ? `${prev.trim()}\n\n${text}` : text))
        }}
      />
    </div>
  )
}
