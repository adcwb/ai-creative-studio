import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import { Link, useNavigate, useOutletContext } from 'react-router-dom'
import { isRenderableMediaUrl, resolveMediaUrl } from '../../api'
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
import { SendToTargetDialog, type HandoffSelection } from '../../design-system/components/SendToTargetDialog'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import { createLibraryAsset } from '../../services/assets'
import { handoffImageToCanvas } from '../../services/handoff'
import {
  cancelTask,
  deleteTask,
  getTask,
  onTaskRetried,
  listOwnTasks,
  listPublicSlots,
  submitTask,
  type ResolvedSlotView,
  type TaskItem,
} from '../../services/catalog'
import { useShellStore } from '../../stores/shell'
import {
  extractTaskLatencyMs,
  extractTaskUsage,
  formatLatency,
  formatTaskUsageSummary,
} from '../../utils/taskUsage'
import './image.css'

function extractTaskMediaUrl(task: TaskItem): string {
  const result = task.result_json
  if (!result || typeof result !== 'object') return ''
  for (const key of ['media_url', 'image_url', 'output_url'] as const) {
    const val = result[key]
    if (typeof val === 'string' && val.trim()) {
      return val.trim()
    }
  }
  return ''
}

function extractStorageLabel(task: TaskItem, mediaUrl: string): string {
  const backend = task.result_json?.storage_backend
  if (backend === 's3') return 'S3 对象存储'
  if (backend === 'local') return '本地存储'
  if (/^https?:\/\//i.test(mediaUrl)) return '临时外链'
  return ''
}

function isImageGalleryTask(task: TaskItem): boolean {
  if (task.slot_code === 'image.prompt_enhance') return false
  return (
    task.slot_code.includes('image') ||
    task.slot_code.startsWith('canvas.') ||
    task.slot_code.startsWith('canvas_')
  )
}

function extractEnhancedPrompt(task: TaskItem): string {
  const result = task.result_json
  if (!result || typeof result !== 'object') return ''
  for (const key of ['enhanced_prompt', 'prompt', 'text', 'revised_prompt'] as const) {
    const val = result[key]
    if (typeof val === 'string' && val.trim()) {
      return val.trim()
    }
  }
  return ''
}

interface StylePreset {
  id: string
  title: string
  subtitle: string
  prompt: string
  negativePrompt: string
  aspectRatio: string
}

const IMAGE_PRESETS: StylePreset[] = [
  {
    id: 'product',
    title: '商业产品主视觉',
    subtitle: '极简影棚光影 · 金属玻璃质感',
    prompt: '极简工业设计旗舰硬件产品特写，拉丝钛金属与磨砂玻璃材质，中性灰影棚三点布光，85mm 定焦微距，纯净背景，高解析细节',
    negativePrompt: '杂乱背景，低清晰度，畸变，水印',
    aspectRatio: '16:9',
  },
  {
    id: 'poster',
    title: '品牌宣发海报',
    subtitle: '留白构图 · 适配海报图层叠加',
    prompt: '现代科技品牌发布会主视觉海报底图，上部预留文字排版安全区，深邃曜石质感搭配克制光线，高对比几何构图',
    negativePrompt: '杂乱文字，logo 涂抹，过曝',
    aspectRatio: '3:4',
  },
  {
    id: 'architecture',
    title: '极简建筑摄影',
    subtitle: 'D65 自然光 · 几何纵深',
    prompt: '当代美术馆清水混凝土建筑中庭，D65 标准日光斜射光影，建筑摄影移轴透视，无畸变，柔和氛围',
    negativePrompt: '行人喧闹，色彩失真，HDR 过度',
    aspectRatio: '16:9',
  },
  {
    id: 'character',
    title: '角色三视图设定',
    subtitle: '角色设定 · 统一服饰与比例',
    prompt: '企业科普虚拟主讲人正面、侧面、背面三视图设定图，统一中性灰白底图，干练深蓝科技风工装外套，面部五官清晰稳定',
    negativePrompt: '多头多手，比例失调，背景杂物',
    aspectRatio: '1:1',
  },
]

function extractTaskMeta(task: TaskItem) {
  const payload = (task.payload_json ?? {}) as Record<string, unknown>
  const params = (payload.params as Record<string, unknown> | undefined) ?? payload
  return {
    prompt: String(params.prompt ?? task.slot_code),
    ratio: String(params.aspect_ratio ?? '16:9'),
    resolution: String(params.resolution ?? '1K'),
  }
}

interface ExtractedReuseParams {
  prompt: string
  negativePrompt: string
  seed: string
  aspectRatio: string
  resolution: string
  referenceUrls: string[]
  referenceVersions: number[]
}

function extractTaskReuseParams(task: TaskItem): ExtractedReuseParams {
  const payload = (task.payload_json ?? {}) as Record<string, unknown>
  const params =
    payload.params && typeof payload.params === 'object'
      ? (payload.params as Record<string, unknown>)
      : payload
  const extra =
    params.extra && typeof params.extra === 'object'
      ? (params.extra as Record<string, unknown>)
      : payload.extra && typeof payload.extra === 'object'
        ? (payload.extra as Record<string, unknown>)
        : {}

  const promptVal =
    typeof params.prompt === 'string'
      ? params.prompt
      : typeof payload.prompt === 'string'
        ? payload.prompt
        : ''
  const rawNeg = extra.negative_prompt ?? params.negative_prompt ?? payload.negative_prompt
  const negativePrompt = typeof rawNeg === 'string' ? rawNeg : ''

  const rawSeed = extra.seed ?? params.seed ?? payload.seed
  const seed =
    typeof rawSeed === 'number' && Number.isFinite(rawSeed)
      ? String(rawSeed)
      : typeof rawSeed === 'string'
        ? rawSeed.trim()
        : ''

  const rawRatio = params.aspect_ratio ?? payload.aspect_ratio
  const aspectRatio = typeof rawRatio === 'string' ? rawRatio.trim() : ''

  const rawResolution = params.resolution ?? payload.resolution
  const resolution = typeof rawResolution === 'string' ? rawResolution.trim() : ''

  const rawRefs = extra.reference_urls ?? params.reference_urls ?? payload.reference_urls
  const referenceUrls = Array.isArray(rawRefs)
    ? rawRefs.filter((u): u is string => typeof u === 'string' && u.trim() !== '').map((u) => u.trim())
    : []

  const rawVers = extra.reference_versions ?? params.reference_versions ?? payload.reference_versions
  const referenceVersions = Array.isArray(rawVers)
    ? rawVers.filter((v): v is number => typeof v === 'number' && Number.isFinite(v))
    : []

  return {
    prompt: promptVal,
    negativePrompt,
    seed,
    aspectRatio,
    resolution,
    referenceUrls,
    referenceVersions,
  }
}

/**
 * Dedicated Image Creation Studio with capability-aware parameters, presets, reference drop, and history reuse.
 */
export function ImageStudioPage() {
  const { t, formatDate } = useI18n()
  const navigate = useNavigate()
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const pendingUiAction = useShellStore((state) => state.pendingUiAction)
  const consumeUiAction = useShellStore((state) => state.consumeUiAction)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [slots, setSlots] = useState<ResolvedSlotView[]>([])
  const [slotsLoaded, setSlotsLoaded] = useState(false)
  const [enhanceSlotBound, setEnhanceSlotBound] = useState(false)
  const [tasks, setTasks] = useState<TaskItem[]>([])
  const [slotCode, setSlotCode] = useState('')
  const [prompt, setPrompt] = useState('')
  const [negativePrompt, setNegativePrompt] = useState('')
  const [aspectRatio, setAspectRatio] = useState('16:9')
  const [resolution, setResolution] = useState('1K')
  const [batchCount, setBatchCount] = useState('1')
  const [seed, setSeed] = useState('')
  const [refInputUrl, setRefInputUrl] = useState('')
  const [refImages, setRefImages] = useState<Array<{ id: string; name: string; url: string; version?: number }>>([])
  const [dropActive, setDropActive] = useState(false)
  const [busy, setBusy] = useState(false)
  const [enhancing, setEnhancing] = useState(false)
  const [connectorOpen, setConnectorOpen] = useState(false)
  const [previousPromptBeforeEnhance, setPreviousPromptBeforeEnhance] = useState<string | null>(null)
  const [pendingEnhancedPrompt, setPendingEnhancedPrompt] = useState<{
    enhanced: string
    base: string
  } | null>(null)
  const [reuseWarnings, setReuseWarnings] = useState<string[]>([])
  const [sendingTaskId, setSendingTaskId] = useState<string | null>(null)
  const [handoffTask, setHandoffTask] = useState<TaskItem | null>(null)
  const [compareIds, setCompareIds] = useState<string[]>([])
  const [compareOpen, setCompareOpen] = useState(false)
  const [customStyleName, setCustomStyleName] = useState('')
  const [customStyles, setCustomStyles] = useState<StylePreset[]>(() => {
    try {
      const raw = window.localStorage.getItem(`studio.image.customStyles.${workspaceId}`)
      if (raw) return JSON.parse(raw) as StylePreset[]
    } catch {
      // ignore unavailable localStorage
    }
    return []
  })

  const saveCustomStyles = useCallback(
    (next: StylePreset[]) => {
      setCustomStyles(next)
      try {
        window.localStorage.setItem(`studio.image.customStyles.${workspaceId}`, JSON.stringify(next))
      } catch {
        // ignore storage quota errors
      }
    },
    [workspaceId],
  )

  const handleSaveCurrentStyle = () => {
    const trimmed = prompt.trim()
    if (!trimmed) return
    const title = customStyleName.trim() || trimmed.slice(0, 12)
    const entry: StylePreset = {
      id: `custom_${Date.now()}`,
      title,
      subtitle: aspectRatio,
      prompt: trimmed,
      negativePrompt: negativePrompt.trim(),
      aspectRatio,
    }
    saveCustomStyles([entry, ...customStyles].slice(0, 20))
    setCustomStyleName('')
    setNotice(`${t('已保存个人风格')}: ${title}`)
  }

  const toggleCompareTask = (taskId: string) => {
    setCompareIds((prev) => {
      if (prev.includes(taskId)) return prev.filter((id) => id !== taskId)
      if (prev.length >= 4) return prev
      return [...prev, taskId]
    })
  }

  const handleBatchDownloadSelected = () => {
    const selected = tasks.filter((item) => compareIds.includes(item.id) && item.status === 'succeeded')
    for (const item of selected) {
      const url = extractTaskMediaUrl(item)
      if (!url || !isRenderableMediaUrl(url)) continue
      const a = document.createElement('a')
      a.href = resolveMediaUrl(url)
      a.download = `${item.slot_code.replace(/[^a-z0-9_-]/gi, '_')}-${item.id}.png`
      a.target = '_blank'
      a.rel = 'noopener noreferrer'
      document.body.appendChild(a)
      a.click()
      document.body.removeChild(a)
    }
    if (selected.length > 0) {
      setNotice(`${t('已触发批量下载')} · ${selected.length}`)
    }
  }
  const [deletingTaskId, setDeletingTaskId] = useState<string | null>(null)
  const [previewTaskId, setPreviewTaskId] = useState<string | null>(null)
  const previewTask = useMemo(
    () => (previewTaskId ? tasks.find((item) => item.id === previewTaskId) ?? null : null),
    [previewTaskId, tasks],
  )
  const [brokenUrls, setBrokenUrls] = useState<Record<string, boolean>>({})
  const [copiedPrompt, setCopiedPrompt] = useState(false)
  const [historyQuery, setHistoryQuery] = useState('')
  const [historyStatus, setHistoryStatus] = useState<'all' | 'succeeded' | 'active' | 'failed'>('all')
  const [historyPage, setHistoryPage] = useState(1)
  const [historyPageSize, setHistoryPageSize] = useState(6)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState<unknown>(null)
  const mountedRef = useRef(true)
  const workspaceSeqRef = useRef(0)
  const promptVersionRef = useRef(0)
  const activeEnhanceTaskIdRef = useRef<string | null>(null)

  useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
      if (activeEnhanceTaskIdRef.current) {
        void cancelTask(activeEnhanceTaskIdRef.current).catch(() => {})
        activeEnhanceTaskIdRef.current = null
      }
    }
  }, [])

  const loadSlots = useCallback(async () => {
    try {
      const slotList = await listPublicSlots()
      if (!mountedRef.current) return
      const imageSlots = slotList.filter(
        (item) =>
          (item.binding.modality === 'image_generation' ||
            item.binding.modality === 'image_inpaint') &&
          Boolean(item.primary?.id) &&
          item.primary?.enabled !== false,
      )
      setSlots(imageSlots)
      setEnhanceSlotBound(
        slotList.some(
          (item) =>
            item.binding.slot_code === 'image.prompt_enhance' &&
            Boolean(item.primary?.id) &&
            item.primary?.enabled !== false,
        ),
      )
      setSlotCode((prev) => {
        if (prev && imageSlots.some((s) => s.binding.slot_code === prev)) {
          return prev
        }
        return imageSlots[0]?.binding.slot_code ?? ''
      })
      setSlotsLoaded(true)
    } catch (err) {
      if (!mountedRef.current) return
      setError(err)
      setSlotsLoaded(true)
    }
  }, [])

  const loadTasksForWorkspace = useCallback(async (targetWorkspaceId: string, seq: number) => {
    try {
      const taskList = await listOwnTasks({ workspaceId: targetWorkspaceId })
      if (!mountedRef.current || seq !== workspaceSeqRef.current) return
      setTasks(taskList.filter(isImageGalleryTask))
    } catch (err) {
      if (!mountedRef.current || seq !== workspaceSeqRef.current) return
      setError(err)
    }
  }, [])

  useEffect(() => {
    void loadSlots()
  }, [loadSlots])

  useEffect(() => {
    workspaceSeqRef.current += 1
    const seq = workspaceSeqRef.current
    if (activeEnhanceTaskIdRef.current) {
      void cancelTask(activeEnhanceTaskIdRef.current).catch(() => {})
      activeEnhanceTaskIdRef.current = null
    }
    setTasks([])
    setPreviewTaskId(null)
    setCopiedPrompt(false)
    setHistoryPage(1)
    setNotice('')
    setError(null)
    setEnhancing(false)
    setPreviousPromptBeforeEnhance(null)
    setPendingEnhancedPrompt(null)
    setReuseWarnings([])
    void loadTasksForWorkspace(workspaceId, seq)
  }, [loadTasksForWorkspace, workspaceId])

  useEffect(() => onTaskRetried((task) => {
    if (task.workspace_id !== workspaceId || !isImageGalleryTask(task)) return
    setTasks((prev) => prev.map((item) => item.id === task.id ? task : item))
  }), [workspaceId])

  const refreshAll = useCallback(async () => {
    const seq = workspaceSeqRef.current
    setError(null)
    await Promise.all([loadSlots(), loadTasksForWorkspace(workspaceId, seq)])
  }, [loadSlots, loadTasksForWorkspace, workspaceId])

  const hasActiveTasks = useMemo(
    () => tasks.some((tk) => tk.status === 'queued' || tk.status === 'leased' || tk.status === 'running'),
    [tasks],
  )

  useEffect(() => {
    if (!hasActiveTasks) return undefined
    const seq = workspaceSeqRef.current
    const targetWs = workspaceId
    const timer = window.setInterval(() => {
      void listOwnTasks({ workspaceId: targetWs })
        .then((taskList) => {
          if (!mountedRef.current || seq !== workspaceSeqRef.current) return
          setTasks(taskList.filter(isImageGalleryTask))
        })
        .catch(() => {
          // keep polling resilient while queued tasks run
        })
    }, 3000)
    return () => window.clearInterval(timer)
  }, [hasActiveTasks, workspaceId])

  const activeSlot = useMemo(
    () => slots.find((s) => s.binding.slot_code === slotCode) ?? null,
    [slotCode, slots],
  )

  const allowedRatios = useMemo(() => {
    const specRatios = activeSlot?.primary?.capability_spec.aspectRatios
    if (specRatios && specRatios.length > 0) return specRatios
    return ['1:1', '16:9', '9:16', '4:3', '3:4']
  }, [activeSlot])

  const allowedResolutions = useMemo(() => {
    const specRes = activeSlot?.primary?.capability_spec.resolutions
    if (specRes && specRes.length > 0) return specRes
    return ['1K', '2K']
  }, [activeSlot])

  const maxRefImages = activeSlot?.primary?.capability_spec.maxReferenceImages ?? 4

  useEffect(() => {
    if (reuseWarnings.length > 0) return
    if (aspectRatio && !allowedRatios.includes(aspectRatio)) {
      setAspectRatio(allowedRatios[0] ?? '16:9')
    } else if (!aspectRatio && allowedRatios[0]) {
      setAspectRatio(allowedRatios[0])
    }
  }, [allowedRatios, aspectRatio, reuseWarnings.length])

  useEffect(() => {
    if (reuseWarnings.length > 0) return
    const matched = allowedResolutions.find((r) => r.toLowerCase() === resolution.toLowerCase())
    if (resolution && !matched) {
      setResolution(allowedResolutions[0] ?? '1K')
    } else if (matched && matched !== resolution) {
      setResolution(matched)
    } else if (!resolution && allowedResolutions[0]) {
      setResolution(allowedResolutions[0])
    }
  }, [allowedResolutions, resolution, reuseWarnings.length])

  const setSelectedSpecPreset = useShellStore((state) => state.setSelectedSpecPreset)

  useEffect(() => {
    setSelectedSpecPreset({
      slotCode: slotCode || undefined,
      aspectRatio: aspectRatio || undefined,
      resolution: resolution || undefined,
    })
  }, [aspectRatio, resolution, setSelectedSpecPreset, slotCode])

  useEffect(() => {
    const onInsertAsset = (event: Event) => {
      const asset = (event as CustomEvent<StudioAssetItem>).detail
      if (!asset?.media_url) {
        setNotice(t('该资产缺少有效媒体地址，无法引用'))
        return
      }
      setRefImages((prev) => {
        if (prev.length >= maxRefImages) {
          setNotice(`${t('参考图上限为')} ${maxRefImages}`)
          return prev
        }
        if (prev.some((item) => item.url === asset.media_url)) {
          setNotice(`${t('已存在该参考图')}: ${asset.name}`)
          return prev
        }
        setNotice(`${t('已添加参考图')}: ${asset.name}`)
        return [
          ...prev,
          {
            id: asset.id,
            name: asset.name,
            url: asset.media_url,
            version: asset.locked_version,
          },
        ]
      })
    }
    window.addEventListener('studio-asset-insert', onInsertAsset)
    return () => window.removeEventListener('studio-asset-insert', onInsertAsset)
  }, [maxRefImages, t])

  const slotOptions = useMemo(() => {
    if (slots.length > 0) {
      return slots.map((s) => ({
        label: `${s.binding.display_name || s.binding.slot_code}${s.model_code ? ` · ${s.model_code}` : ''}`,
        value: s.binding.slot_code,
      }))
    }
    if (!slotsLoaded) {
      return [{ label: t('加载模型槽位中…'), value: '' }]
    }
    return [{ label: t('图像生成能力未配置，请先在管理后台绑定模型槽位'), value: '' }]
  }, [slots, slotsLoaded, t])

  const handleApplyPreset = (preset: StylePreset) => {
    promptVersionRef.current += 1
    setPreviousPromptBeforeEnhance(null)
    setPendingEnhancedPrompt(null)
    setReuseWarnings([])
    setPrompt(t(preset.prompt))
    setNegativePrompt(t(preset.negativePrompt))
    if (allowedRatios.includes(preset.aspectRatio)) {
      setAspectRatio(preset.aspectRatio)
    }
    setNotice(`${t('已应用视觉模板')}: ${t(preset.title)}`)
  }

  const handleEnhancePrompt = async () => {
    const base = prompt.trim()
    if (!base || !enhanceSlotBound || enhancing) return
    const startSeq = workspaceSeqRef.current
    const startPromptVersion = promptVersionRef.current
    const startWorkspaceId = workspaceId
    setEnhancing(true)
    setPendingEnhancedPrompt(null)
    setError(null)
    setNotice('')
    try {
      let current = await submitTask({
        idempotency_key: `img_enh_${Date.now()}`,
        workspace_id: startWorkspaceId,
        slot_code: 'image.prompt_enhance',
        params: { prompt: base },
      })
      activeEnhanceTaskIdRef.current = current.id
      let pollErrors = 0
      for (let attempt = 0; attempt < 300; attempt += 1) {
        if (!mountedRef.current || startSeq !== workspaceSeqRef.current) {
          if (current.status === 'queued' || current.status === 'leased' || current.status === 'running') {
            void cancelTask(current.id).catch(() => {})
          }
          return
        }
        if (current.status === 'succeeded' || current.status === 'failed' || current.status === 'cancelled') {
          break
        }
        await new Promise((resolve) => window.setTimeout(resolve, 1000))
        if (!mountedRef.current || startSeq !== workspaceSeqRef.current) {
          void cancelTask(current.id).catch(() => {})
          return
        }
        try {
          current = await getTask(current.id)
          pollErrors = 0
        } catch (pollErr) {
          pollErrors += 1
          if (pollErrors >= 3) {
            throw pollErr
          }
        }
      }
      activeEnhanceTaskIdRef.current = null
      if (!mountedRef.current || startSeq !== workspaceSeqRef.current) return
      if (current.status === 'succeeded') {
        const enhanced = extractEnhancedPrompt(current)
        if (!enhanced) {
          setError(new Error(t('提示词增强未返回有效内容，请检查模型槽位配置')))
          return
        }
        if (promptVersionRef.current !== startPromptVersion) {
          setPendingEnhancedPrompt({ enhanced, base })
          setNotice(t('提示词增强已完成，因您期间修改了提示词，请选择是否应用增强结果'))
        } else {
          setPreviousPromptBeforeEnhance(base)
          setPrompt(enhanced)
          setNotice(t('已优化画面提示词，可直接微调或点击“生成图像”'))
        }
      } else if (current.status === 'failed' || current.status === 'cancelled') {
        setError(new Error(current.error_message || t('提示词增强失败，请稍后重试')))
      } else {
        void cancelTask(current.id).catch(() => {})
        setError(new Error(t('提示词增强超时，请检查 Worker 与模型服务状态')))
      }
    } catch (err) {
      activeEnhanceTaskIdRef.current = null
      if (mountedRef.current && startSeq === workspaceSeqRef.current) {
        setError(err)
      }
    } finally {
      activeEnhanceTaskIdRef.current = null
      if (mountedRef.current && startSeq === workspaceSeqRef.current) {
        setEnhancing(false)
      }
    }
  }

  const handleAddReferenceUrl = () => {
    const url = refInputUrl.trim()
    if (!url || refImages.length >= maxRefImages) return
    setRefImages((prev) => [
      ...prev,
      { id: `ref_${Date.now()}`, name: url.split('/').pop() || url, url },
    ])
    setRefInputUrl('')
  }

  const handleReferenceDrop = (event: DragEvent<HTMLDivElement>) => {
    setDropActive(false)
    const raw = event.dataTransfer?.getData(STUDIO_ASSET_DRAG_MIME)
    if (!raw || refImages.length >= maxRefImages) return
    event.preventDefault()
    try {
      const asset = JSON.parse(raw) as StudioAssetItem
      if (!asset.media_url) {
        setNotice(t('该资产缺少有效媒体地址，无法引用'))
        return
      }
      setRefImages((prev) => [
        ...prev,
        {
          id: asset.id,
          name: asset.name,
          url: asset.media_url,
          version: asset.locked_version,
        },
      ])
      setNotice(`${t('已添加参考图')}: ${asset.name}`)
    } catch {
      // ignore invalid drag payload
    }
  }

  const submitGeneration = useCallback(
    async (opts: {
      promptText: string
      ratio: string
      res: string
      negPrompt: string
      count: number
      seedText: string
      referenceUrls?: string[]
    }) => {
      if (!opts.promptText.trim() || !slotCode || !opts.ratio || !opts.res) return
      const submitSeq = workspaceSeqRef.current
      const submitWs = workspaceId
      const safeCount = Math.min(4, Math.max(1, opts.count || 1))
      const effectiveRefs = opts.referenceUrls ?? refImages.map((r) => r.url)
      setBusy(true)
      setError(null)
      try {
        const created: TaskItem[] = []
        const baseSeed = opts.seedText.trim() ? Number(opts.seedText.trim()) : undefined
        for (let i = 0; i < safeCount; i += 1) {
          const task = await submitTask({
            idempotency_key: `img_${Date.now()}_${i}`,
            workspace_id: submitWs,
            slot_code: slotCode,
            capability_id: activeSlot?.primary?.id ?? undefined,
            params: {
              prompt: opts.promptText.trim(),
              aspect_ratio: opts.ratio,
              resolution: opts.res,
              reference_image_count: effectiveRefs.length,
              extra: {
                negative_prompt: opts.negPrompt.trim() || undefined,
                seed: baseSeed !== undefined && !Number.isNaN(baseSeed) ? baseSeed + i : undefined,
                reference_urls: effectiveRefs,
                reference_versions: opts.referenceUrls
                  ? []
                  : refImages
                      .map((r) => r.version)
                      .filter((v): v is number => typeof v === 'number'),
              },
            },
          })
          created.push(task)
        }
        if (!mountedRef.current || submitSeq !== workspaceSeqRef.current) return
        setTasks((prev) => [...created, ...prev])
        setHistoryPage(1)
        setNotice(`${t('已提交图像生成任务')}: ${created.length}`)
      } catch (err) {
        if (mountedRef.current && submitSeq === workspaceSeqRef.current) setError(err)
      } finally {
        if (mountedRef.current && submitSeq === workspaceSeqRef.current) setBusy(false)
      }
    },
    [activeSlot?.primary?.id, refImages, slotCode, t, workspaceId],
  )

  const handleSubmit = async () => {
    await submitGeneration({
      promptText: prompt,
      ratio: aspectRatio,
      res: resolution,
      negPrompt: negativePrompt,
      count: Number(batchCount) || 1,
      seedText: seed,
    })
  }

  useEffect(() => {
    if (!pendingUiAction || pendingUiAction.kind !== 'create_image' || !slotsLoaded || !slotCode) {
      return
    }
    const action = pendingUiAction
    consumeUiAction(action.id)
    const p = action.params ?? {}
    const reqPrompt = String(p.prompt ?? '').trim()
    const rawRatio = String(p.aspect_ratio ?? '').trim()
    const nextRatio = rawRatio && allowedRatios.includes(rawRatio) ? rawRatio : (aspectRatio || allowedRatios[0] || '16:9')
    const rawRes = String(p.resolution ?? '').trim()
    const matchedRes = allowedResolutions.find((r) => r.toLowerCase() === rawRes.toLowerCase())
    const nextRes = matchedRes || resolution || allowedResolutions[0] || '1K'
    const nextNeg = String(p.negative_prompt ?? '').trim()
    const nextCount = Math.min(4, Math.max(1, Number(p.count) || 1))
    const nextRefs = Array.isArray(p.reference_urls)
      ? p.reference_urls
          .map((item) => String(item ?? '').trim())
          .filter(Boolean)
          .slice(0, maxRefImages)
      : []
    if (reqPrompt) setPrompt(reqPrompt)
    setNegativePrompt(nextNeg)
    setAspectRatio(nextRatio)
    setResolution(nextRes)
    setBatchCount(String(nextCount))
    if (nextRefs.length > 0) {
      setRefImages(nextRefs.map((url, idx) => ({ id: `copilot_ref_${idx}`, name: `参考图 ${idx + 1}`, url })))
    }
    setNotice(t('AI 导演已自动填入参数并开始图像生成'))
    if (reqPrompt && p.auto_submit !== false) {
      void submitGeneration({
        promptText: reqPrompt,
        ratio: nextRatio,
        res: nextRes,
        negPrompt: nextNeg,
        count: nextCount,
        seedText: seed,
        referenceUrls: nextRefs.length > 0 ? nextRefs : undefined,
      })
    }
  }, [
    allowedRatios,
    allowedResolutions,
    aspectRatio,
    consumeUiAction,
    maxRefImages,
    pendingUiAction,
    resolution,
    seed,
    slotCode,
    slotsLoaded,
    submitGeneration,
    t,
  ])

  const handleReuseTask = (task: TaskItem) => {
    const extracted = extractTaskReuseParams(task)
    const warnings: string[] = []
    promptVersionRef.current += 1
    setPreviousPromptBeforeEnhance(null)
    setPendingEnhancedPrompt(null)
    setError(null)

    // Clear all optional fields first so previous record values never leak
    setPrompt(extracted.prompt)
    setNegativePrompt(extracted.negativePrompt)
    setSeed(extracted.seed)
    setRefImages([])

    const targetSlot = slots.find((s) => s.binding.slot_code === task.slot_code) ?? null
    if (targetSlot) {
      setSlotCode(targetSlot.binding.slot_code)
    } else if (slots.length > 0) {
      warnings.push(
        `${t('原模型槽位不再可用')}: ${task.slot_code}，${t('已切换至当前可用模型，请确认兼容参数')}`,
      )
    } else {
      warnings.push(`${t('原模型槽位不再可用')}: ${task.slot_code}`)
    }

    const effectiveSlot = targetSlot ?? activeSlot
    const targetRatios =
      effectiveSlot?.primary?.capability_spec.aspectRatios &&
      effectiveSlot.primary.capability_spec.aspectRatios.length > 0
        ? effectiveSlot.primary.capability_spec.aspectRatios
        : ['1:1', '16:9', '9:16', '4:3', '3:4']
    const targetResolutions =
      effectiveSlot?.primary?.capability_spec.resolutions &&
      effectiveSlot.primary.capability_spec.resolutions.length > 0
        ? effectiveSlot.primary.capability_spec.resolutions
        : ['1K', '2K']
    const targetMaxRefs = effectiveSlot?.primary?.capability_spec.maxReferenceImages ?? 4

    if (extracted.aspectRatio) {
      if (targetRatios.includes(extracted.aspectRatio)) {
        setAspectRatio(extracted.aspectRatio)
      } else {
        setAspectRatio('')
        warnings.push(
          `${t('历史画幅比例不受当前模型支持')}: ${extracted.aspectRatio}（${t('请重新选择有效画幅')}）`,
        )
      }
    } else {
      setAspectRatio(targetRatios[0] ?? '16:9')
    }

    if (extracted.resolution) {
      const matchedRes = targetResolutions.find(
        (r) => r.toLowerCase() === extracted.resolution.toLowerCase(),
      )
      if (matchedRes) {
        setResolution(matchedRes)
      } else {
        setResolution('')
        warnings.push(
          `${t('历史分辨率不受当前模型支持')}: ${extracted.resolution}（${t('请重新选择有效分辨率')}）`,
        )
      }
    } else {
      setResolution(targetResolutions[0] ?? '1K')
    }

    if (extracted.referenceUrls.length > 0) {
      if (targetMaxRefs <= 0) {
        warnings.push(
          `${t('当前模型不支持参考图输入，已忽略历史参考图')}: ${extracted.referenceUrls.length} ${t('张')}`,
        )
      } else {
        const sliced = extracted.referenceUrls.slice(0, targetMaxRefs)
        if (extracted.referenceUrls.length > targetMaxRefs) {
          warnings.push(
            `${t('历史参考图数量超出当前模型上限')} (${targetMaxRefs})，${t('已截取前')} ${targetMaxRefs} ${t('张')}`,
          )
        }
        setRefImages(
          sliced.map((url, idx) => ({
            id: `reuse_ref_${Date.now()}_${idx}`,
            name: url.split('/').pop() || url,
            url,
            version: extracted.referenceVersions[idx],
          })),
        )
      }
    }

    setReuseWarnings(warnings)
    if (warnings.length > 0) {
      setNotice(t('已恢复兼容参数，请处理不兼容项后再生成'))
    } else {
      setNotice(t('已回填该任务创作参数'))
    }
  }

  const handleSaveToAssets = async (task: TaskItem) => {
    const resultUrl = extractTaskMediaUrl(task)
    if (!resultUrl) {
      setNotice(t('当前任务尚未产出可保存的媒体文件'))
      return
    }
    setError(null)
    try {
      const promptText = String(
        ((task.payload_json?.params as Record<string, unknown> | undefined)?.prompt ??
          task.payload_json?.prompt ??
          task.id),
      )
      await createLibraryAsset({
        workspace_id: workspaceId,
        scope: 'self',
        kind: 'image',
        name: promptText.slice(0, 28) || task.id,
        media_url: resultUrl,
        meta: task.slot_code,
      })
      setNotice(`${t('已保存至企业素材库')}: ${task.id}`)
    } catch (err) {
      setError(err)
    }
  }

  const handleSendToCanvas = (task: TaskItem) => {
    const resultUrl = extractTaskMediaUrl(task)
    if (!resultUrl || task.status !== 'succeeded') {
      setNotice(t('图像生成完成后才可送入无限画布'))
      return
    }
    setHandoffTask(task)
  }

  const handleConfirmSendToCanvas = async (selection: HandoffSelection) => {
    const task = handoffTask
    if (!task) return
    const startSeq = workspaceSeqRef.current
    const payload = (task.payload_json ?? {}) as Record<string, unknown>
    const params = (payload.params as Record<string, unknown> | undefined) ?? payload
    const taskPrompt = String(params.prompt ?? task.slot_code)
    const ratio = String(params.aspect_ratio ?? '16:9')
    const res = String(params.resolution ?? '1K')
    const resultUrl = extractTaskMediaUrl(task)
    if (!resultUrl || task.status !== 'succeeded') {
      setHandoffTask(null)
      setNotice(t('图像生成完成后才可送入无限画布'))
      return
    }
    const taskIdx = Math.max(0, tasks.findIndex((item) => item.id === task.id))

    setSendingTaskId(task.id)
    setError(null)
    try {
      const { board: targetBoard } = await handoffImageToCanvas({
        workspaceId,
        boardId: selection.targetId,
        newBoardTitle: selection.newTitle,
        fallbackBoardTitle: t('默认创作画板'),
        nodeTitle: taskPrompt.slice(0, 28) || task.id,
        mediaUrl: resultUrl,
        fallbackIndex: taskIdx,
        dataJson: {
          task_id: task.id,
          slot_code: task.slot_code,
          model_label: task.slot_code,
          status: task.status,
          prompt: taskPrompt,
          aspect_ratio: ratio,
          resolution: res,
          asset_name: taskPrompt.slice(0, 40),
          asset_url: resultUrl,
          image_url: resultUrl,
        },
      })
      if (!mountedRef.current || startSeq !== workspaceSeqRef.current) return
      setHandoffTask(null)
      setPreviewTaskId(null)
      navigate(`/studio/canvas?boardId=${encodeURIComponent(targetBoard.id)}`)
    } catch (err) {
      setError(err)
      throw err
    } finally {
      setSendingTaskId(null)
    }
  }

  const handleDeleteTask = async (task: TaskItem) => {
    setDeletingTaskId(task.id)
    setError(null)
    try {
      await deleteTask(task.id)
      setTasks((prev) => prev.filter((item) => item.id !== task.id))
      setPreviewTaskId((prev) => (prev === task.id ? null : prev))
      setNotice(`${t('已删除历史记录')}: ${task.id}`)
    } catch (err) {
      setError(err)
    } finally {
      setDeletingTaskId(null)
    }
  }

  const handleOpenDetail = useCallback((task: TaskItem) => {
    setCopiedPrompt(false)
    setPreviewTaskId(task.id)
  }, [])

  const handleCopyPrompt = useCallback((text: string) => {
    if (!text) return
    void navigator.clipboard?.writeText(text).catch(() => {})
    setCopiedPrompt(true)
    window.setTimeout(() => {
      if (mountedRef.current) setCopiedPrompt(false)
    }, 1800)
  }, [])

  const filteredTasks = useMemo(() => {
    const q = historyQuery.trim().toLowerCase()
    return tasks.filter((tk) => {
      if (historyStatus === 'succeeded' && tk.status !== 'succeeded') return false
      if (
        historyStatus === 'active' &&
        tk.status !== 'queued' &&
        tk.status !== 'leased' &&
        tk.status !== 'running'
      ) {
        return false
      }
      if (historyStatus === 'failed' && tk.status !== 'failed' && tk.status !== 'cancelled') {
        return false
      }
      if (!q) return true
      const { prompt: tkPrompt } = extractTaskMeta(tk)
      const mediaUrl = extractTaskMediaUrl(tk)
      return (
        tk.id.toLowerCase().includes(q) ||
        tk.slot_code.toLowerCase().includes(q) ||
        tkPrompt.toLowerCase().includes(q) ||
        mediaUrl.toLowerCase().includes(q)
      )
    })
  }, [historyQuery, historyStatus, tasks])

  const totalPages = Math.max(1, Math.ceil(filteredTasks.length / historyPageSize))
  const safePage = Math.min(historyPage, totalPages)

  const paginatedTasks = useMemo(() => {
    const start = (safePage - 1) * historyPageSize
    return filteredTasks.slice(start, start + historyPageSize)
  }, [filteredTasks, historyPageSize, safePage])

  const detailCandidates = useMemo(() => {
    if (previewTask && filteredTasks.some((tk) => tk.id === previewTask.id)) {
      return filteredTasks
    }
    return tasks
  }, [filteredTasks, previewTask, tasks])

  const lightboxIndex = previewTask
    ? detailCandidates.findIndex((tk) => tk.id === previewTask.id)
    : -1

  return (
    <div className="studio-image-page">
      <header className="studio-page-header">
        <div>
          <h1>{t('图像创作工作台')}</h1>
          <p>{t('描述画面主体、预设构图模板与参考图约束，快速生成可复用企业图像资产。')}</p>
        </div>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
          <StudioTag>{`${tasks.length} ${t('次创作探索')}`}</StudioTag>
          <Link to="/studio/canvas">
            <StudioButton>{t('进入无限画布精修')}</StudioButton>
          </Link>
        </div>
      </header>

      {error ? <StudioError error={error} /> : null}
      {notice && (
        <div>
          <StudioTag tone="success">{notice}</StudioTag>
        </div>
      )}

      <div className="studio-image-grid">
        <div className="studio-image-left-col">
        <StudioCard
          title={t('图像生成控制台')}
          extra={
            <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
              {previousPromptBeforeEnhance !== null && (
                <StudioButton
                  size="small"
                  data-testid="image-undo-enhance-btn"
                  disabled={enhancing || busy}
                  onClick={() => {
                    setPrompt(previousPromptBeforeEnhance)
                    setPreviousPromptBeforeEnhance(null)
                  }}
                >
                  {t('撤销增强')}
                </StudioButton>
              )}
              <StudioButton
                size="small"
                data-testid="image-connector-import-btn"
                disabled={busy}
                onClick={() => setConnectorOpen(true)}
              >
                {t('连接器灵感')}
              </StudioButton>
              <StudioButton
                size="small"
                loading={enhancing}
                disabled={!prompt.trim() || !enhanceSlotBound || busy || enhancing}
                title={
                  enhanceSlotBound || !slotsLoaded
                    ? t('调用大模型将简短描述扩写为包含光影、构图与材质细节的画面提示词并自动回填')
                    : t('提示词增强能力未配置')
                }
                onClick={() => void handleEnhancePrompt()}
              >
                {enhancing
                  ? t('增强中…')
                  : !slotsLoaded || enhanceSlotBound
                    ? t('增强描述词')
                    : t('提示词增强能力未配置')}
              </StudioButton>
            </div>
          }
        >
          <div className="studio-form-stack">
            {slotsLoaded && slots.length === 0 && (
              <StudioTag tone="warning">
                {t('图像生成能力未配置，请先在管理后台绑定模型槽位')}
              </StudioTag>
            )}
            <StudioField label={t('生成模型槽位')}>
              {(props) => (
                <StudioSelect
                  id={props.id}
                  value={slotCode}
                  options={slotOptions}
                  onChange={setSlotCode}
                />
              )}
            </StudioField>

            <div>
              <div style={{ fontSize: 12, fontWeight: 600, marginBottom: 6, color: 'var(--studio-muted)' }}>
                {t('企业视觉预设模板')}
              </div>
              <div className="studio-image-presets">
                {IMAGE_PRESETS.map((preset) => (
                  <button
                    key={preset.id}
                    type="button"
                    className="studio-image-preset-btn"
                    onClick={() => handleApplyPreset(preset)}
                  >
                    <strong>{t(preset.title)}</strong>
                    <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>{t(preset.subtitle)}</span>
                  </button>
                ))}
                {customStyles.map((preset) => (
                  <div key={preset.id} style={{ position: 'relative' }}>
                    <button
                      type="button"
                      className="studio-image-preset-btn"
                      style={{ width: '100%', paddingRight: 28 }}
                      onClick={() => handleApplyPreset(preset)}
                    >
                      <strong>{preset.title}</strong>
                      <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>{preset.subtitle}</span>
                    </button>
                    <button
                      type="button"
                      aria-label={`${t('删除风格')} ${preset.title}`}
                      onClick={() => saveCustomStyles(customStyles.filter((s) => s.id !== preset.id))}
                      style={{
                        position: 'absolute',
                        top: 6,
                        right: 6,
                        background: 'transparent',
                        border: 0,
                        color: 'var(--studio-muted)',
                        cursor: 'pointer',
                        fontSize: 14,
                      }}
                    >
                      ×
                    </button>
                  </div>
                ))}
              </div>
              <div style={{ display: 'flex', gap: 6, marginTop: 8 }}>
                <StudioInput
                  aria-label={t('风格名称')}
                  placeholder={t('输入名称保存当前风格')}
                  value={customStyleName}
                  onChange={setCustomStyleName}
                />
                <StudioButton size="small" disabled={!prompt.trim()} onClick={handleSaveCurrentStyle}>
                  {t('保存风格')}
                </StudioButton>
              </div>
            </div>

            <StudioField label={t('画面提示词')} required>
              {(props) => (
                <StudioTextArea
                  {...props}
                  rows={3}
                  value={prompt}
                  onChange={(val) => {
                    promptVersionRef.current += 1
                    setPrompt(val)
                  }}
                  placeholder={t('描述画面主体、场景材质、光线构图与摄影风格')}
                />
              )}
            </StudioField>

            {pendingEnhancedPrompt && (
              <div
                data-testid="image-pending-enhance-banner"
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: 8,
                  padding: '8px 10px',
                  borderRadius: 8,
                  border: '1px solid var(--studio-accent)',
                  background: 'var(--studio-surface-2)',
                }}
              >
                <span style={{ fontSize: 12 }}>
                  {t('增强结果已就绪（保留了您中途编辑的内容）：')}
                  <strong style={{ marginLeft: 4 }}>
                    {pendingEnhancedPrompt.enhanced.slice(0, 48)}
                    {pendingEnhancedPrompt.enhanced.length > 48 ? '…' : ''}
                  </strong>
                </span>
                <div style={{ display: 'flex', gap: 6, flexShrink: 0 }}>
                  <StudioButton
                    size="small"
                    variant="primary"
                    onClick={() => {
                      setPreviousPromptBeforeEnhance(prompt)
                      setPrompt(pendingEnhancedPrompt.enhanced)
                      setPendingEnhancedPrompt(null)
                      setNotice(t('已应用增强后的画面提示词'))
                    }}
                  >
                    {t('应用增强结果')}
                  </StudioButton>
                  <StudioButton size="small" onClick={() => setPendingEnhancedPrompt(null)}>
                    {t('忽略')}
                  </StudioButton>
                </div>
              </div>
            )}

            {reuseWarnings.length > 0 && (
              <div
                className="studio-image-reuse-warn"
                data-testid="image-reuse-warnings"
              >
                {reuseWarnings.map((w, idx) => (
                  <div key={idx}>{w}</div>
                ))}
              </div>
            )}

            <StudioField label={t('反向提示词（排除元素）')}>
              {(props) => (
                <StudioInput
                  {...props}
                  value={negativePrompt}
                  onChange={setNegativePrompt}
                  placeholder={t('例如：水印，低画质，多余手指，背景杂物')}
                />
              )}
            </StudioField>

            <div className="studio-image-params-grid">
              <StudioField label={t('画幅比例')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={aspectRatio}
                    placeholder={t('请选择有效画幅')}
                    options={allowedRatios.map((r) => ({ label: r, value: r }))}
                    onChange={(val) => {
                      setAspectRatio(val)
                      setReuseWarnings((prev) => prev.filter((w) => !w.includes('画幅')))
                    }}
                  />
                )}
              </StudioField>
              <StudioField label={t('输出分辨率')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={resolution}
                    placeholder={t('请选择有效分辨率')}
                    options={allowedResolutions.map((r) => ({ label: r.toUpperCase(), value: r }))}
                    onChange={(val) => {
                      setResolution(val)
                      setReuseWarnings((prev) => prev.filter((w) => !w.includes('分辨率')))
                    }}
                  />
                )}
              </StudioField>
              <StudioField label={t('生成张数')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={batchCount}
                    options={['1', '2', '3', '4'].map((n) => ({ label: `${n} ${t('张')}`, value: n }))}
                    onChange={setBatchCount}
                  />
                )}
              </StudioField>
              <StudioField label={t('随机种子（选填）')}>
                {(props) => (
                  <StudioInput {...props} type="number" value={seed} onChange={setSeed} placeholder="Auto" />
                )}
              </StudioField>
            </div>

            <div
              className={`studio-image-ref-zone${dropActive ? ' is-drop-active' : ''}`}
              data-testid="image-ref-drop-zone"
              onDragOver={(e) => {
                if (e.dataTransfer?.types?.includes(STUDIO_ASSET_DRAG_MIME)) {
                  e.preventDefault()
                  setDropActive(true)
                }
              }}
              onDragLeave={() => setDropActive(false)}
              onDrop={handleReferenceDrop}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <span style={{ fontSize: 12, fontWeight: 600 }}>
                  {`${t('参考图约束')} (${refImages.length} / ${maxRefImages})`}
                </span>
                <span style={{ fontSize: 11, color: 'var(--studio-muted)' }}>
                  {t('支持从左侧资产抽屉拖入参考图')}
                </span>
              </div>
              <div style={{ display: 'flex', gap: 8 }}>
                <StudioInput
                  value={refInputUrl}
                  aria-label={t('参考图地址')}
                  placeholder={t('粘贴图片链接或从左侧资产抽屉拖入')}
                  onChange={setRefInputUrl}
                />
                <StudioButton
                  disabled={!refInputUrl.trim() || refImages.length >= maxRefImages}
                  onClick={handleAddReferenceUrl}
                >
                  {t('添加参考图')}
                </StudioButton>
              </div>
              {refImages.length > 0 && (
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                  {refImages.map((ref) => (
                    <StudioButton
                      key={ref.id}
                      size="small"
                      onClick={() => setRefImages((prev) => prev.filter((item) => item.id !== ref.id))}
                    >
                      {`${ref.name} ×`}
                    </StudioButton>
                  ))}
                </div>
              )}
            </div>

            <StudioButton
              variant="primary"
              block
              loading={busy}
              disabled={!prompt.trim() || !slotCode || !aspectRatio || !resolution}
              onClick={() => void handleSubmit()}
            >
              {t('生成图像')}
            </StudioButton>
          </div>
        </StudioCard>
        </div>

        <div className="studio-image-right-col">
          <StudioCard
            title={t('图像探索历史与任务队列')}
            eyebrow={`${filteredTasks.length} / ${tasks.length} ${t('条记录')}`}
            extra={
              <StudioButton size="small" onClick={() => void refreshAll()}>
                {t('刷新')}
              </StudioButton>
            }
          >
            <div className="studio-image-history-toolbar">
              <div className="studio-image-search-wrap">
                <StudioInput
                  value={historyQuery}
                  aria-label={t('搜索历史记录')}
                  data-testid="image-history-search"
                  placeholder={t('搜索提示词、任务 ID 或模型槽位…')}
                  onChange={(val) => {
                    setHistoryQuery(val)
                    setHistoryPage(1)
                  }}
                />
              </div>
              <div className="studio-image-status-wrap">
                <StudioSelect
                  size="small"
                  aria-label={t('按状态筛选')}
                  data-testid="image-history-status-filter"
                  value={historyStatus}
                  options={[
                    { label: t('全部状态'), value: 'all' },
                    { label: t('已完成'), value: 'succeeded' },
                    { label: t('进行中'), value: 'active' },
                    { label: t('已失败'), value: 'failed' },
                  ]}
                  onChange={(val) => {
                    setHistoryStatus(val as 'all' | 'succeeded' | 'active' | 'failed')
                    setHistoryPage(1)
                  }}
                />
              </div>
              {(historyQuery.trim() !== '' || historyStatus !== 'all') && (
                <StudioButton
                  size="small"
                  onClick={() => {
                    setHistoryQuery('')
                    setHistoryStatus('all')
                    setHistoryPage(1)
                  }}
                >
                  {t('清空筛选')}
                </StudioButton>
              )}
            </div>

            {compareIds.length > 0 && (
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: 8,
                  flexWrap: 'wrap',
                  padding: '8px 10px',
                  borderRadius: 8,
                  border: '1px solid var(--studio-hairline)',
                  background: 'var(--studio-surface-2)',
                  marginBottom: 8,
                }}
              >
                <span className="studio-tabular" style={{ fontSize: 12 }}>
                  {`${t('已选对比')} ${compareIds.length} / 4`}
                </span>
                <div style={{ display: 'flex', gap: 6 }}>
                  <StudioButton size="small" variant="primary" onClick={() => setCompareOpen(true)}>
                    {t('并排对比')}
                  </StudioButton>
                  <StudioButton size="small" onClick={handleBatchDownloadSelected}>
                    {t('批量下载')}
                  </StudioButton>
                  <StudioButton size="small" variant="text" onClick={() => setCompareIds([])}>
                    {t('清空选择')}
                  </StudioButton>
                </div>
              </div>
            )}

            {tasks.length === 0 ? (
              <StudioEmpty
                title={t('暂无图像探索记录')}
                description={t('在左侧选择预设或输入画面描述词，点击“生成图像”提交任务。')}
              />
            ) : filteredTasks.length === 0 ? (
              <StudioEmpty
                title={t('未找到匹配的历史记录')}
                description={t('请调整搜索关键词或状态筛选条件。')}
              />
            ) : (
              <>
                <div
                  className="studio-image-task-scroll studio-scroll-panel"
                  role="region"
                  tabIndex={0}
                  aria-label={t('图像探索历史与任务队列')}
                >
                  <div className="studio-image-task-list">
                    {paginatedTasks.map((task) => {
                      const { prompt: taskPrompt, ratio, resolution: res } = extractTaskMeta(task)
                      const resultUrl = extractTaskMediaUrl(task)
                      const isRenderable = isRenderableMediaUrl(resultUrl)
                      const isBroken = Boolean(resultUrl && brokenUrls[resultUrl])
                      const isSelected = previewTask?.id === task.id
                      const storageLabel = extractStorageLabel(task, resultUrl)
                      const isPending =
                        task.status === 'queued' || task.status === 'leased' || task.status === 'running'
                      return (
                        <article
                          key={task.id}
                          className={`studio-image-task-card${isSelected ? ' is-selected' : ''}`}
                          data-testid={`image-history-card-${task.id}`}
                        >
                          {isRenderable && !isBroken ? (
                            <button
                              type="button"
                              className="studio-image-thumb-btn"
                              data-testid={`image-preview-thumb-${task.id}`}
                              aria-label={`${t('查看详情')} ${task.id}`}
                              onClick={() => handleOpenDetail(task)}
                            >
                              <img
                                src={resolveMediaUrl(resultUrl)}
                                alt={taskPrompt}
                                className="studio-image-thumb-img"
                                onError={() =>
                                  setBrokenUrls((prev) =>
                                    prev[resultUrl] ? prev : { ...prev, [resultUrl]: true },
                                  )
                                }
                              />
                              <span className="studio-image-thumb-badge">{t('查看详情')}</span>
                            </button>
                          ) : (
                            <button
                              type="button"
                              className="studio-image-thumb-btn is-placeholder"
                              data-testid={`image-preview-thumb-${task.id}`}
                              aria-label={`${t('查看详情')} ${task.id}`}
                              onClick={() => handleOpenDetail(task)}
                            >
                              <StudioTag
                                tone={
                                  task.status === 'failed' || task.status === 'cancelled'
                                    ? 'error'
                                    : isPending || isBroken
                                      ? 'warning'
                                      : 'default'
                                }
                              >
                                {isPending
                                  ? t('生成中…')
                                  : isBroken
                                    ? t('预览链接已过期')
                                    : task.status === 'failed' || task.status === 'cancelled'
                                      ? t('已失败')
                                      : t('不可直接预览')}
                              </StudioTag>
                              {task.status === 'failed' && task.error_message && (
                                <span
                                  className="studio-line-clamp-2"
                                  style={{ color: 'var(--studio-danger)' }}
                                >
                                  {task.error_message}
                                </span>
                              )}
                            </button>
                          )}

                          <div className="studio-image-card-meta">
                            <span
                              className="studio-mono studio-ellipsis-1"
                              style={{ fontSize: 11, color: 'var(--studio-muted)' }}
                              title={task.id}
                            >
                              {task.id}
                            </span>
                            <StudioTag
                              tone={
                                task.status === 'succeeded'
                                  ? 'success'
                                  : task.status === 'failed' || task.status === 'cancelled'
                                    ? 'error'
                                    : 'warning'
                              }
                            >
                              {task.status}
                            </StudioTag>
                          </div>

                          <div className="studio-image-card-tags">
                            <StudioTag>{task.slot_code}</StudioTag>
                            <StudioTag>{`${ratio} · ${res}`}</StudioTag>
                            {storageLabel && (
                              <StudioTag tone={storageLabel === '临时外链' ? 'warning' : 'success'}>
                                {t(storageLabel)}
                              </StudioTag>
                            )}
                          </div>

                          <div
                            className="studio-image-card-prompt studio-line-clamp-2"
                            data-testid={`image-card-prompt-${task.id}`}
                            title={taskPrompt}
                          >
                            {taskPrompt}
                          </div>

                          <div className="studio-image-card-footer">
                            <div className="studio-image-card-footer-actions">
                              <StudioButton
                                size="small"
                                data-testid={`image-detail-btn-${task.id}`}
                                onClick={() => handleOpenDetail(task)}
                              >
                                {t('查看详情')}
                              </StudioButton>
                              <StudioButton size="small" onClick={() => handleReuseTask(task)}>
                                {t('复用参数')}
                              </StudioButton>
                              {task.status === 'succeeded' && isRenderable && (
                                <StudioButton
                                  size="small"
                                  variant={compareIds.includes(task.id) ? 'primary' : 'default'}
                                  active={compareIds.includes(task.id)}
                                  onClick={() => toggleCompareTask(task.id)}
                                >
                                  {compareIds.includes(task.id) ? t('已选') : t('对比')}
                                </StudioButton>
                              )}
                            </div>
                            <StudioButton
                              size="small"
                              variant="danger"
                              data-testid={`image-delete-task-${task.id}`}
                              loading={deletingTaskId === task.id}
                              disabled={deletingTaskId !== null && deletingTaskId !== task.id}
                              onClick={() => void handleDeleteTask(task)}
                            >
                              {t('删除')}
                            </StudioButton>
                          </div>
                        </article>
                      )
                    })}
                  </div>
                </div>

                <div className="studio-image-pagination" data-testid="image-history-pagination">
                  <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                    {`${t('共')} ${filteredTasks.length} ${t('条记录')} · ${t('页码')} ${safePage} / ${totalPages}`}
                  </span>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                    <div style={{ width: 108 }}>
                      <StudioSelect
                        size="small"
                        aria-label={t('每页条数')}
                        value={String(historyPageSize)}
                        options={[
                          { label: `6 ${t('条/页')}`, value: '6' },
                          { label: `12 ${t('条/页')}`, value: '12' },
                          { label: `24 ${t('条/页')}`, value: '24' },
                        ]}
                        onChange={(val) => {
                          setHistoryPageSize(Number(val) || 6)
                          setHistoryPage(1)
                        }}
                      />
                    </div>
                    <StudioButton
                      size="small"
                      data-testid="image-history-prev"
                      disabled={safePage <= 1}
                      onClick={() => setHistoryPage((p) => Math.max(1, p - 1))}
                    >
                      {t('上一页')}
                    </StudioButton>
                    <StudioButton
                      size="small"
                      data-testid="image-history-next"
                      disabled={safePage >= totalPages}
                      onClick={() => setHistoryPage((p) => Math.min(totalPages, p + 1))}
                    >
                      {t('下一页')}
                    </StudioButton>
                  </div>
                </div>
              </>
            )}
          </StudioCard>
        </div>
      </div>

      {previewTask && (
        <StudioDialog
          title={`${t('图像任务详情')} · ${previewTask.id}`}
          onClose={() => {
            setCopiedPrompt(false)
            setPreviewTaskId(null)
          }}
          width={980}
        >
          {(() => {
            const { prompt: taskPrompt, ratio, resolution: res } = extractTaskMeta(previewTask)
            const reuse = extractTaskReuseParams(previewTask)
            const previewUrl = extractTaskMediaUrl(previewTask)
            const fullPrompt = reuse.prompt || taskPrompt
            const storageLabel = extractStorageLabel(previewTask, previewUrl)
            const isPending =
              previewTask.status === 'queued' ||
              previewTask.status === 'leased' ||
              previewTask.status === 'running'
            return (
              <div data-testid="image-preview-dialog">
                <div className="studio-dialog-body">
                  <div className="studio-image-detail-layout">
                    <div className="studio-image-detail-stage">
                      <div className="studio-image-detail-media-box">
                        {isRenderableMediaUrl(previewUrl) && !(previewUrl && brokenUrls[previewUrl]) ? (
                          <img
                            src={resolveMediaUrl(previewUrl)}
                            alt={fullPrompt}
                            className="studio-image-lightbox-img"
                            onError={() =>
                              previewUrl &&
                              setBrokenUrls((prev) =>
                                prev[previewUrl] ? prev : { ...prev, [previewUrl]: true },
                              )
                            }
                          />
                        ) : previewUrl && brokenUrls[previewUrl] ? (
                          <div className="studio-image-unrenderable">
                            <StudioTag tone="warning">{t('预览链接已过期')}</StudioTag>
                            <div>{t('临时外部图片链接已失效，建议重新生成并入库保存。')}</div>
                          </div>
                        ) : isPending ? (
                          <div style={{ textAlign: 'center', color: 'var(--studio-muted)', padding: 20 }}>
                            <StudioTag tone="warning">{previewTask.status}</StudioTag>
                            <div style={{ marginTop: 8 }}>{t('图像正在生成中，完成后将自动在此展示实时预览…')}</div>
                          </div>
                        ) : previewTask.status === 'failed' || previewTask.status === 'cancelled' ? (
                          <div style={{ textAlign: 'center', color: 'var(--studio-danger)', padding: 20 }}>
                            <StudioTag tone="error">{previewTask.status}</StudioTag>
                            <div style={{ marginTop: 8 }}>{previewTask.error_message || t('图像生成失败')}</div>
                          </div>
                        ) : (
                          <div className="studio-image-unrenderable">
                            {previewUrl && <div className="studio-mono">{previewUrl}</div>}
                            <div>
                              {t(
                                '当前结果地址无法在浏览器中直接预览，请重新生成图像以获取可预览图片。',
                              )}
                            </div>
                          </div>
                        )}
                      </div>

                      {detailCandidates.length > 1 && lightboxIndex >= 0 && (
                        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                          <span className="studio-tabular" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                            {`${lightboxIndex + 1} / ${detailCandidates.length}`}
                          </span>
                          <div style={{ display: 'flex', gap: 8 }}>
                            <StudioButton
                              size="small"
                              disabled={lightboxIndex <= 0}
                              onClick={() => handleOpenDetail(detailCandidates[lightboxIndex - 1])}
                            >
                              {t('上一条')}
                            </StudioButton>
                            <StudioButton
                              size="small"
                              disabled={lightboxIndex >= detailCandidates.length - 1}
                              onClick={() => handleOpenDetail(detailCandidates[lightboxIndex + 1])}
                            >
                              {t('下一条')}
                            </StudioButton>
                          </div>
                        </div>
                      )}
                    </div>

                    <div
                      className="studio-image-detail-meta studio-scroll-panel"
                      role="region"
                      tabIndex={0}
                      aria-label={t('参数与元数据')}
                    >
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                        <StudioTag
                          tone={
                            previewTask.status === 'succeeded'
                              ? 'success'
                              : previewTask.status === 'failed' || previewTask.status === 'cancelled'
                                ? 'error'
                                : 'warning'
                          }
                        >
                          {previewTask.status}
                        </StudioTag>
                        <StudioTag>{previewTask.slot_code}</StudioTag>
                        <StudioTag>{`${ratio} · ${res}`}</StudioTag>
                        {storageLabel && (
                          <StudioTag tone={storageLabel === '临时外链' ? 'warning' : 'success'}>
                            {t(storageLabel)}
                          </StudioTag>
                        )}
                      </div>

                      <div className="studio-image-detail-section">
                        <div className="studio-image-detail-section-head">
                          <span>{t('正向提示词')}</span>
                          <StudioButton
                            size="small"
                            data-testid="image-detail-copy-prompt"
                            onClick={() => handleCopyPrompt(fullPrompt)}
                          >
                            {copiedPrompt ? t('已复制') : t('复制提示词')}
                          </StudioButton>
                        </div>
                        <div className="studio-detail-prompt-box" data-testid="image-detail-full-prompt">
                          {fullPrompt}
                        </div>
                      </div>

                      {reuse.negativePrompt && (
                        <div className="studio-image-detail-section">
                          <div className="studio-image-detail-section-head">
                            <span>{t('反向提示词')}</span>
                          </div>
                          <div className="studio-detail-prompt-box" data-testid="image-detail-negative-prompt">
                            {reuse.negativePrompt}
                          </div>
                        </div>
                      )}

                      <div className="studio-image-detail-section">
                        <div className="studio-image-detail-section-head">
                          <span>{t('参数与元数据')}</span>
                        </div>
                        <dl className="studio-detail-kv">
                          <div className="studio-detail-kv-item">
                            <dt>{t('任务编号')}</dt>
                            <dd className="studio-mono">{previewTask.id}</dd>
                          </div>
                          <div className="studio-detail-kv-item">
                            <dt>{t('模型槽位')}</dt>
                            <dd className="studio-mono">{previewTask.slot_code}</dd>
                          </div>
                          <div className="studio-detail-kv-item">
                            <dt>{t('画幅比例')}</dt>
                            <dd>{ratio}</dd>
                          </div>
                          <div className="studio-detail-kv-item">
                            <dt>{t('分辨率')}</dt>
                            <dd>{res}</dd>
                          </div>
                          <div className="studio-detail-kv-item">
                            <dt>{t('随机种子')}</dt>
                            <dd className="studio-mono">{reuse.seed || '—'}</dd>
                          </div>
                          <div className="studio-detail-kv-item">
                            <dt>{t('重试次数')}</dt>
                            <dd className="studio-tabular">{`${previewTask.attempt} / ${previewTask.max_attempts}`}</dd>
                          </div>
                          <div className="studio-detail-kv-item" style={{ gridColumn: 'span 2' }}>
                            <dt>{t('Token / 用量')}</dt>
                            <dd className="studio-tabular" data-testid="image-detail-usage">
                              {formatTaskUsageSummary(
                                extractTaskUsage(previewTask.result_json),
                                t,
                                previewTask.status,
                              )}
                            </dd>
                          </div>
                          <div className="studio-detail-kv-item">
                            <dt>{t('执行耗时')}</dt>
                            <dd className="studio-tabular" data-testid="image-detail-latency">
                              {formatLatency(extractTaskLatencyMs(previewTask.result_json))}
                            </dd>
                          </div>
                          <div className="studio-detail-kv-item">
                            <dt>{t('创建时间')}</dt>
                            <dd className="studio-tabular">
                              {previewTask.created_at ? formatDate(previewTask.created_at) : '—'}
                            </dd>
                          </div>
                        </dl>
                      </div>

                      {reuse.referenceUrls.length > 0 && (
                        <div className="studio-image-detail-section">
                          <div className="studio-image-detail-section-head">
                            <span>{`${t('参考图')} (${reuse.referenceUrls.length})`}</span>
                          </div>
                          <div className="studio-image-detail-refs">
                            {reuse.referenceUrls.map((refUrl, idx) => (
                              <div key={`${refUrl}-${idx}`} className="studio-image-detail-ref-item">
                                {isRenderableMediaUrl(refUrl) && (
                                  <img
                                    src={resolveMediaUrl(refUrl)}
                                    alt={`${t('参考图')} ${idx + 1}`}
                                    className="studio-image-detail-ref-thumb"
                                  />
                                )}
                                <span className="studio-mono studio-ellipsis-1" title={refUrl}>
                                  {refUrl}
                                </span>
                              </div>
                            ))}
                          </div>
                        </div>
                      )}

                      {(previewTask.error_message || previewTask.error_code) && (
                        <div className="studio-image-detail-section">
                          <div className="studio-image-detail-section-head">
                            <span>{t('异常信息')}</span>
                          </div>
                          <div
                            className="studio-detail-prompt-box"
                            style={{ borderColor: 'var(--studio-danger)', color: 'var(--studio-danger)' }}
                          >
                            {previewTask.error_code ? `[${previewTask.error_code}] ` : ''}
                            {previewTask.error_message || ''}
                          </div>
                        </div>
                      )}
                    </div>
                  </div>
                </div>

                <div className="studio-dialog-actions">
                  <StudioButton
                    size="small"
                    onClick={() => {
                      handleReuseTask(previewTask)
                      setPreviewTaskId(null)
                    }}
                  >
                    {t('复用参数')}
                  </StudioButton>
                  <StudioButton
                    size="small"
                    disabled={!previewUrl}
                    onClick={() => void handleSaveToAssets(previewTask)}
                  >
                    {t('保存至素材库')}
                  </StudioButton>
                  {previewUrl && (
                    <a href={resolveMediaUrl(previewUrl)} download={`${previewTask.id}.png`}>
                      <StudioButton size="small">{t('下载结果')}</StudioButton>
                    </a>
                  )}
                  <StudioButton
                    size="small"
                    variant="primary"
                    disabled={!previewUrl || previewTask.status !== 'succeeded'}
                    loading={sendingTaskId === previewTask.id}
                    onClick={() => void handleSendToCanvas(previewTask)}
                  >
                    {sendingTaskId === previewTask.id ? t('正在送入画布…') : t('送入无限画布')}
                  </StudioButton>
                  <StudioButton
                    size="small"
                    variant="danger"
                    data-testid="image-lightbox-delete"
                    loading={deletingTaskId === previewTask.id}
                    onClick={() => void handleDeleteTask(previewTask)}
                  >
                    {t('删除')}
                  </StudioButton>
                  <StudioButton size="small" onClick={() => setPreviewTaskId(null)}>
                    {t('关闭')}
                  </StudioButton>
                </div>
              </div>
            )
          })()}
        </StudioDialog>
      )}
      <ConnectorPickerModal
        open={connectorOpen}
        initialConnector="xiaohongshu"
        initialTab="resources"
        onClose={() => setConnectorOpen(false)}
        onImportText={(text) => {
          setPrompt((prev) => (prev.trim() ? `${prev.trim()}\n${text}` : text))
          promptVersionRef.current += 1
        }}
      />
      {handoffTask && (
        <SendToTargetDialog
          mode="canvas"
          workspaceId={workspaceId}
          title={t('送入无限画布')}
          defaultNewTitle={t('默认创作画板')}
          busy={sendingTaskId === handoffTask.id}
          onConfirm={handleConfirmSendToCanvas}
          onClose={() => setHandoffTask(null)}
        />
      )}
      {compareOpen && (
        <StudioDialog title={t('多图并排对比')} width={960} onClose={() => setCompareOpen(false)}>
          <div className="studio-dialog-body" style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12 }}>
            {tasks
              .filter((item) => compareIds.includes(item.id))
              .map((item) => {
                const url = extractTaskMediaUrl(item)
                const meta = extractTaskMeta(item)
                return (
                  <div
                    key={item.id}
                    style={{
                      border: '1px solid var(--studio-hairline)',
                      borderRadius: 8,
                      padding: 10,
                      display: 'flex',
                      flexDirection: 'column',
                      gap: 8,
                    }}
                  >
                    {isRenderableMediaUrl(url) && (
                      <img
                        src={resolveMediaUrl(url)}
                        alt={meta.prompt}
                        style={{ width: '100%', height: 220, objectFit: 'contain', borderRadius: 6, background: 'var(--studio-canvas)' }}
                      />
                    )}
                    <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                      <StudioTag>{item.slot_code}</StudioTag>
                      <StudioTag>{`${meta.ratio} · ${meta.resolution}`}</StudioTag>
                    </div>
                    <div className="studio-line-clamp-2" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
                      {meta.prompt}
                    </div>
                    <div style={{ display: 'flex', gap: 6 }}>
                      <StudioButton size="small" onClick={() => handleSendToCanvas(item)}>
                        {t('送入无限画布')}
                      </StudioButton>
                      <StudioButton size="small" variant="text" onClick={() => toggleCompareTask(item.id)}>
                        {t('移除')}
                      </StudioButton>
                    </div>
                  </div>
                )
              })}
          </div>
          <div className="studio-dialog-actions">
            <StudioButton onClick={handleBatchDownloadSelected}>{t('批量下载')}</StudioButton>
            <StudioButton onClick={() => setCompareOpen(false)}>{t('关闭')}</StudioButton>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
