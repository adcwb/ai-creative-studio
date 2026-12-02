import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import { Link, useNavigate, useOutletContext } from 'react-router-dom'
import { STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../../asset-drawer/AssetDrawer'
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
import { createLibraryAsset } from '../../services/assets'
import { createCanvasBoard, createCanvasNode, listCanvasBoards } from '../../services/canvas'
import {
  deleteTask,
  getTask,
  listOwnTasks,
  listPublicSlots,
  submitTask,
  type ResolvedSlotView,
  type TaskItem,
} from '../../services/catalog'
import { useShellStore } from '../../stores/shell'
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

function isRenderableMediaUrl(url: string): boolean {
  return /^(https?:\/\/|blob:|data:image\/|\/)/i.test(url)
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
    resolution: String(params.resolution ?? '1k'),
  }
}

/**
 * Dedicated Image Creation Studio with capability-aware parameters, presets, reference drop, and history reuse.
 */
export function ImageStudioPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [slots, setSlots] = useState<ResolvedSlotView[]>([])
  const [slotsLoaded, setSlotsLoaded] = useState(false)
  const [enhanceSlotBound, setEnhanceSlotBound] = useState(false)
  const [tasks, setTasks] = useState<TaskItem[]>([])
  const [slotCode, setSlotCode] = useState('')
  const [prompt, setPrompt] = useState('')
  const [negativePrompt, setNegativePrompt] = useState('')
  const [aspectRatio, setAspectRatio] = useState('16:9')
  const [resolution, setResolution] = useState('1k')
  const [batchCount, setBatchCount] = useState('1')
  const [seed, setSeed] = useState('')
  const [refInputUrl, setRefInputUrl] = useState('')
  const [refImages, setRefImages] = useState<Array<{ id: string; name: string; url: string; version?: number }>>([])
  const [dropActive, setDropActive] = useState(false)
  const [busy, setBusy] = useState(false)
  const [enhancing, setEnhancing] = useState(false)
  const [previousPromptBeforeEnhance, setPreviousPromptBeforeEnhance] = useState<string | null>(null)
  const [sendingTaskId, setSendingTaskId] = useState<string | null>(null)
  const [deletingTaskId, setDeletingTaskId] = useState<string | null>(null)
  const [selectedTaskId, setSelectedTaskId] = useState<string | null>(null)
  const [previewTask, setPreviewTask] = useState<TaskItem | null>(null)
  const [historyQuery, setHistoryQuery] = useState('')
  const [historyStatus, setHistoryStatus] = useState<'all' | 'succeeded' | 'active' | 'failed'>('all')
  const [historyPage, setHistoryPage] = useState(1)
  const [historyPageSize, setHistoryPageSize] = useState(4)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState<unknown>(null)
  const mountedRef = useRef(true)

  useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
    }
  }, [])

  const refreshAll = useCallback(async () => {
    setError(null)
    try {
      const [slotList, taskList] = await Promise.all([listPublicSlots(), listOwnTasks()])
      const imageSlots = slotList.filter(
        (item) =>
          (item.binding.modality === 'image_generation' ||
            item.binding.modality === 'image_inpaint') &&
          Boolean(item.primary?.id),
      )
      setSlots(imageSlots)
      setEnhanceSlotBound(
        slotList.some(
          (item) => item.binding.slot_code === 'image.prompt_enhance' && Boolean(item.primary?.id),
        ),
      )
      if (imageSlots[0]) {
        if (!imageSlots.some((s) => s.binding.slot_code === slotCode)) {
          setSlotCode(imageSlots[0].binding.slot_code)
        }
      } else {
        setSlotCode('')
      }
      setTasks(taskList.filter(isImageGalleryTask))
      setSlotsLoaded(true)
    } catch (err) {
      setError(err)
      setSlotsLoaded(true)
    }
  }, [slotCode])

  useEffect(() => {
    void refreshAll()
  }, [refreshAll])

  const hasActiveTasks = useMemo(
    () => tasks.some((tk) => tk.status === 'queued' || tk.status === 'leased' || tk.status === 'running'),
    [tasks],
  )

  useEffect(() => {
    if (!hasActiveTasks) return undefined
    const timer = window.setInterval(() => {
      void listOwnTasks()
        .then((taskList) => {
          setTasks(taskList.filter(isImageGalleryTask))
        })
        .catch(() => {
          // keep polling resilient while queued tasks run
        })
    }, 3000)
    return () => window.clearInterval(timer)
  }, [hasActiveTasks])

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
    return ['1k', '2k']
  }, [activeSlot])

  const maxRefImages = activeSlot?.primary?.capability_spec.maxReferenceImages ?? 4

  useEffect(() => {
    if (!allowedRatios.includes(aspectRatio)) {
      setAspectRatio(allowedRatios[0] ?? '16:9')
    }
  }, [allowedRatios, aspectRatio])

  useEffect(() => {
    if (!allowedResolutions.includes(resolution)) {
      setResolution(allowedResolutions[0] ?? '1k')
    }
  }, [allowedResolutions, resolution])

  const slotOptions = useMemo(() => {
    if (slots.length > 0) {
      return slots.map((s) => ({
        label: `${s.binding.display_name || s.binding.slot_code}${s.model_code ? ` · ${s.model_code}` : ''}`,
        value: s.binding.slot_code,
      }))
    }
    return [{ label: t('图像生成能力未配置，请先在管理后台绑定模型槽位'), value: '' }]
  }, [slots, t])

  const handleApplyPreset = (preset: StylePreset) => {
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
    setEnhancing(true)
    setError(null)
    setNotice('')
    try {
      let current = await submitTask({
        idempotency_key: `img_enh_${Date.now()}`,
        workspace_id: workspaceId,
        slot_code: 'image.prompt_enhance',
        params: { prompt: base },
      })
      for (let attempt = 0; attempt < 60; attempt += 1) {
        if (!mountedRef.current) return
        if (current.status === 'succeeded' || current.status === 'failed' || current.status === 'cancelled') {
          break
        }
        await new Promise((resolve) => window.setTimeout(resolve, 1000))
        if (!mountedRef.current) return
        current = await getTask(current.id)
      }
      if (!mountedRef.current) return
      if (current.status === 'succeeded') {
        const enhanced = extractEnhancedPrompt(current)
        if (enhanced) {
          setPreviousPromptBeforeEnhance(base)
          setPrompt(enhanced)
          setNotice(t('已优化画面提示词，可直接微调或点击“生成图像”'))
        } else {
          setError(new Error(t('提示词增强未返回有效内容，请检查模型槽位配置')))
        }
      } else if (current.status === 'failed' || current.status === 'cancelled') {
        setError(new Error(current.error_message || t('提示词增强失败，请稍后重试')))
      } else {
        setError(new Error(t('提示词增强超时，请检查 Worker 与模型服务状态')))
      }
    } catch (err) {
      if (mountedRef.current) setError(err)
    } finally {
      if (mountedRef.current) setEnhancing(false)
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

  const handleSubmit = async () => {
    if (!prompt.trim() || !slotCode) return
    const count = Math.min(4, Math.max(1, Number(batchCount) || 1))
    setBusy(true)
    setError(null)
    try {
      const created: TaskItem[] = []
      const baseSeed = seed.trim() ? Number(seed.trim()) : undefined
      for (let i = 0; i < count; i += 1) {
        const task = await submitTask({
          idempotency_key: `img_${Date.now()}_${i}`,
          workspace_id: workspaceId,
          slot_code: slotCode,
          capability_id: activeSlot?.primary?.id ?? undefined,
          params: {
            prompt: prompt.trim(),
            aspect_ratio: aspectRatio,
            resolution,
            reference_image_count: refImages.length,
            extra: {
              negative_prompt: negativePrompt.trim() || undefined,
              seed: baseSeed !== undefined && !Number.isNaN(baseSeed) ? baseSeed + i : undefined,
              reference_urls: refImages.map((r) => r.url),
              reference_versions: refImages
                .map((r) => r.version)
                .filter((v): v is number => typeof v === 'number'),
            },
          },
        })
        created.push(task)
      }
      setTasks((prev) => [...created, ...prev])
      if (created[0]) {
        setSelectedTaskId(created[0].id)
      }
      setHistoryPage(1)
      setNotice(`${t('已提交图像生成任务')}: ${created.length}`)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleReuseTask = (task: TaskItem) => {
    const payload = (task.payload_json ?? {}) as Record<string, unknown>
    const params = (payload.params as Record<string, unknown> | undefined) ?? payload
    if (typeof params.prompt === 'string') setPrompt(params.prompt)
    if (typeof params.aspect_ratio === 'string' && allowedRatios.includes(params.aspect_ratio)) {
      setAspectRatio(params.aspect_ratio)
    }
    if (typeof params.resolution === 'string' && allowedResolutions.includes(params.resolution)) {
      setResolution(params.resolution)
    }
    setSlotCode(task.slot_code)
    setNotice(t('已回填该任务创作参数'))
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

  const handleSendToCanvas = async (task: TaskItem) => {
    const payload = (task.payload_json ?? {}) as Record<string, unknown>
    const params = (payload.params as Record<string, unknown> | undefined) ?? payload
    const taskPrompt = String(params.prompt ?? task.slot_code)
    const ratio = String(params.aspect_ratio ?? '16:9')
    const res = String(params.resolution ?? '1k')
    const resultUrl = extractTaskMediaUrl(task)
    const taskIdx = Math.max(0, tasks.findIndex((item) => item.id === task.id))

    setSendingTaskId(task.id)
    setError(null)
    try {
      const boards = await listCanvasBoards(workspaceId)
      const targetBoard =
        boards[0] ?? (await createCanvasBoard({ workspace_id: workspaceId, title: t('默认创作画板') }))
      await createCanvasNode(targetBoard.id, {
        node_type: 'image_artboard',
        title: taskPrompt.slice(0, 28) || task.id,
        pos_x: 120 + (taskIdx % 4) * 60,
        pos_y: 100 + (taskIdx % 3) * 60,
        width: 320,
        height: 280,
        data_json: {
          task_id: task.id,
          slot_code: task.slot_code,
          model_label: task.slot_code,
          status: task.status,
          prompt: taskPrompt,
          aspect_ratio: ratio,
          resolution: res,
          asset_name: taskPrompt.slice(0, 40),
          ...(resultUrl ? { asset_url: resultUrl, image_url: resultUrl } : {}),
        },
      })
      setPreviewTask(null)
      navigate(`/studio/canvas?boardId=${encodeURIComponent(targetBoard.id)}`)
    } catch (err) {
      setError(err)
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
      setSelectedTaskId((prev) => (prev === task.id ? null : prev))
      setPreviewTask((prev) => (prev?.id === task.id ? null : prev))
      setNotice(`${t('已删除历史记录')}: ${task.id}`)
    } catch (err) {
      setError(err)
    } finally {
      setDeletingTaskId(null)
    }
  }

  const activePreviewTask = useMemo(() => {
    if (selectedTaskId) {
      const explicit = tasks.find((tk) => tk.id === selectedTaskId)
      if (explicit) return explicit
    }
    const firstRenderable = tasks.find((tk) => isRenderableMediaUrl(extractTaskMediaUrl(tk)))
    return firstRenderable ?? tasks[0] ?? null
  }, [selectedTaskId, tasks])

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

  const renderableTasks = useMemo(
    () => tasks.filter((tk) => isRenderableMediaUrl(extractTaskMediaUrl(tk))),
    [tasks],
  )

  const activePreviewMeta = activePreviewTask ? extractTaskMeta(activePreviewTask) : null
  const activePreviewUrl = activePreviewTask ? extractTaskMediaUrl(activePreviewTask) : ''
  const activePreviewRenderable = isRenderableMediaUrl(activePreviewUrl)

  const lightboxIndex = previewTask
    ? renderableTasks.findIndex((tk) => tk.id === previewTask.id)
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
        <StudioCard
          title={t('图像生成控制台')}
          eyebrow={activeSlot?.model_code || slotCode || t('未绑定')}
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
                loading={enhancing}
                disabled={!prompt.trim() || !enhanceSlotBound || busy || enhancing}
                title={
                  enhanceSlotBound
                    ? t('调用大模型将简短描述扩写为包含光影、构图与材质细节的画面提示词并自动回填')
                    : t('提示词增强能力未配置')
                }
                onClick={() => void handleEnhancePrompt()}
              >
                {enhancing
                  ? t('增强中…')
                  : enhanceSlotBound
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
              </div>
            </div>

            <StudioField label={t('画面提示词')} required>
              {(props) => (
                <StudioTextArea
                  {...props}
                  rows={3}
                  value={prompt}
                  onChange={setPrompt}
                  placeholder={t('描述画面主体、场景材质、光线构图与摄影风格')}
                />
              )}
            </StudioField>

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

            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, minmax(0, 1fr))', gap: 8 }}>
              <StudioField label={t('画幅比例')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={aspectRatio}
                    options={allowedRatios.map((r) => ({ label: r, value: r }))}
                    onChange={setAspectRatio}
                  />
                )}
              </StudioField>
              <StudioField label={t('输出分辨率')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={resolution}
                    options={allowedResolutions.map((r) => ({ label: r.toUpperCase(), value: r }))}
                    onChange={setResolution}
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
                  placeholder="s3://studio/assets/ref.png"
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
              disabled={!prompt.trim() || !slotCode}
              onClick={() => void handleSubmit()}
            >
              {t('生成图像')}
            </StudioButton>
          </div>
        </StudioCard>

        <div className="studio-image-right-col">
          <StudioCard
            title={t('图像实时预览')}
            eyebrow={activePreviewTask ? activePreviewTask.id : t('等待生成')}
            extra={
              activePreviewTask && activePreviewRenderable ? (
                <StudioButton size="small" onClick={() => setPreviewTask(activePreviewTask)}>
                  {t('查看大图')}
                </StudioButton>
              ) : undefined
            }
          >
            <div className="studio-image-preview-panel" data-testid="image-active-preview">
              {!activePreviewTask ? (
                <StudioEmpty
                  title={t('暂无可预览图像')}
                  description={t('生成后的图像将在此实时预览')}
                />
              ) : (
                <>
                  <div className="studio-image-preview-stage">
                    {activePreviewRenderable ? (
                      <button
                        type="button"
                        className="studio-image-stage-btn"
                        aria-label={`${t('查看大图')} ${activePreviewTask.id}`}
                        onClick={() => setPreviewTask(activePreviewTask)}
                      >
                        <img
                          src={activePreviewUrl}
                          alt={activePreviewMeta?.prompt ?? activePreviewTask.id}
                          className="studio-image-stage-img"
                        />
                        <span className="studio-image-thumb-badge">{t('查看大图')}</span>
                      </button>
                    ) : activePreviewTask.status === 'queued' ||
                      activePreviewTask.status === 'leased' ||
                      activePreviewTask.status === 'running' ? (
                      <div className="studio-image-stage-placeholder">
                        <StudioTag tone="warning">{activePreviewTask.status}</StudioTag>
                        <div>{t('图像正在生成中，完成后将自动在此展示实时预览…')}</div>
                      </div>
                    ) : activePreviewTask.status === 'failed' ? (
                      <div className="studio-image-stage-placeholder">
                        <StudioTag tone="error">{activePreviewTask.status}</StudioTag>
                        <div>{activePreviewTask.error_message || t('图像生成失败')}</div>
                      </div>
                    ) : (
                      <div className="studio-image-unrenderable">
                        {activePreviewUrl && <div className="studio-mono">{activePreviewUrl}</div>}
                        <div>
                          {t(
                            '当前结果地址无法在浏览器中直接预览，请重新生成图像以获取可预览图片。',
                          )}
                        </div>
                        <div>
                          <StudioButton
                            size="small"
                            variant="primary"
                            onClick={() => handleReuseTask(activePreviewTask)}
                          >
                            {t('复用参数重新生成')}
                          </StudioButton>
                        </div>
                      </div>
                    )}
                  </div>

                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }}>
                    <StudioTag>{activePreviewTask.slot_code}</StudioTag>
                    <StudioTag>{`${activePreviewMeta?.ratio ?? '16:9'} · ${activePreviewMeta?.resolution ?? '1k'}`}</StudioTag>
                    <StudioTag
                      tone={
                        activePreviewTask.status === 'succeeded'
                          ? 'success'
                          : activePreviewTask.status === 'failed'
                            ? 'error'
                            : 'warning'
                      }
                    >
                      {activePreviewTask.status}
                    </StudioTag>
                    {(() => {
                      const storageLabel = extractStorageLabel(activePreviewTask, activePreviewUrl)
                      return storageLabel ? (
                        <StudioTag tone={storageLabel === '临时外链' ? 'warning' : 'success'}>
                          {t(storageLabel)}
                        </StudioTag>
                      ) : null
                    })()}
                  </div>
                  <div style={{ fontSize: 13 }}>{activePreviewMeta?.prompt}</div>
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                    <StudioButton size="small" onClick={() => handleReuseTask(activePreviewTask)}>
                      {t('复用参数')}
                    </StudioButton>
                    <StudioButton
                      size="small"
                      disabled={!activePreviewUrl}
                      onClick={() => void handleSaveToAssets(activePreviewTask)}
                    >
                      {t('保存至素材库')}
                    </StudioButton>
                    {activePreviewUrl && (
                      <a href={activePreviewUrl} download={`${activePreviewTask.id}.png`}>
                        <StudioButton size="small">{t('下载结果')}</StudioButton>
                      </a>
                    )}
                    <StudioButton
                      size="small"
                      variant="primary"
                      loading={sendingTaskId === activePreviewTask.id}
                      disabled={sendingTaskId !== null && sendingTaskId !== activePreviewTask.id}
                      onClick={() => void handleSendToCanvas(activePreviewTask)}
                    >
                      {sendingTaskId === activePreviewTask.id
                        ? t('正在送入画布…')
                        : t('送入无限画布')}
                    </StudioButton>
                    <StudioButton
                      size="small"
                      variant="danger"
                      data-testid="image-active-preview-delete"
                      loading={deletingTaskId === activePreviewTask.id}
                      disabled={deletingTaskId !== null && deletingTaskId !== activePreviewTask.id}
                      onClick={() => void handleDeleteTask(activePreviewTask)}
                    >
                      {t('删除')}
                    </StudioButton>
                  </div>
                </>
              )}
            </div>
          </StudioCard>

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
                <div className="studio-image-task-list">
                  {paginatedTasks.map((task) => {
                    const { prompt: taskPrompt, ratio, resolution: res } = extractTaskMeta(task)
                    const resultUrl = extractTaskMediaUrl(task)
                    const isRenderable = isRenderableMediaUrl(resultUrl)
                    const isSelected = activePreviewTask?.id === task.id
                    return (
                      <div
                        key={task.id}
                        className={`studio-image-task-card${isSelected ? ' is-selected' : ''}`}
                        data-testid={`image-history-card-${task.id}`}
                      >
                        <div
                          style={{
                            display: 'flex',
                            justifyContent: 'space-between',
                            alignItems: 'center',
                            gap: 8,
                          }}
                        >
                          <span className="studio-mono" style={{ fontSize: 12 }}>
                            {task.id}
                          </span>
                          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                            <StudioTag>{task.slot_code}</StudioTag>
                            <StudioTag>{`${ratio} · ${res}`}</StudioTag>
                            <StudioTag
                              tone={
                                task.status === 'succeeded'
                                  ? 'success'
                                  : task.status === 'failed'
                                    ? 'error'
                                    : 'warning'
                              }
                            >
                              {task.status}
                            </StudioTag>
                            {(() => {
                              const storageLabel = extractStorageLabel(task, resultUrl)
                              return storageLabel ? (
                                <StudioTag tone={storageLabel === '临时外链' ? 'warning' : 'success'}>
                                  {t(storageLabel)}
                                </StudioTag>
                              ) : null
                            })()}
                          </div>
                        </div>
                        {isRenderable ? (
                          <button
                            type="button"
                            className="studio-image-thumb-btn"
                            data-testid={`image-preview-thumb-${task.id}`}
                            aria-label={`${t('预览大图')} ${task.id}`}
                            onClick={() => {
                              setSelectedTaskId(task.id)
                              setPreviewTask(task)
                            }}
                          >
                            <img src={resultUrl} alt={taskPrompt} className="studio-image-thumb-img" />
                            <span className="studio-image-thumb-badge">{t('查看大图')}</span>
                          </button>
                        ) : (
                          task.status === 'succeeded' && (
                            <div className="studio-image-unrenderable">
                              {resultUrl && <div className="studio-mono">{resultUrl}</div>}
                              <div>
                                {t(
                                  '当前结果地址无法在浏览器中直接预览，请重新生成图像以获取可预览图片。',
                                )}
                              </div>
                            </div>
                          )
                        )}
                        {task.status === 'failed' && task.error_message && (
                          <div style={{ fontSize: 12, color: 'var(--studio-danger)' }}>
                            {task.error_message}
                          </div>
                        )}
                        <div style={{ fontSize: 13 }}>{taskPrompt}</div>
                        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                          <StudioButton
                            size="small"
                            data-testid={`image-select-preview-${task.id}`}
                            onClick={() => setSelectedTaskId(task.id)}
                          >
                            {isSelected ? t('正在预览') : t('在预览区查看')}
                          </StudioButton>
                          <StudioButton size="small" onClick={() => handleReuseTask(task)}>
                            {t('复用参数')}
                          </StudioButton>
                          {isRenderable && (
                            <StudioButton size="small" onClick={() => setPreviewTask(task)}>
                              {t('预览大图')}
                            </StudioButton>
                          )}
                          <StudioButton
                            size="small"
                            disabled={!resultUrl}
                            onClick={() => void handleSaveToAssets(task)}
                          >
                            {t('保存至素材库')}
                          </StudioButton>
                          {resultUrl && (
                            <a href={resultUrl} download={`${task.id}.png`}>
                              <StudioButton size="small">{t('下载结果')}</StudioButton>
                            </a>
                          )}
                          <StudioButton
                            size="small"
                            loading={sendingTaskId === task.id}
                            disabled={sendingTaskId !== null && sendingTaskId !== task.id}
                            onClick={() => void handleSendToCanvas(task)}
                          >
                            {sendingTaskId === task.id ? t('正在送入画布…') : t('送入无限画布')}
                          </StudioButton>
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
                      </div>
                    )
                  })}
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
                          { label: `4 ${t('条/页')}`, value: '4' },
                          { label: `8 ${t('条/页')}`, value: '8' },
                          { label: `12 ${t('条/页')}`, value: '12' },
                        ]}
                        onChange={(val) => {
                          setHistoryPageSize(Number(val) || 4)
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
          title={`${t('图像预览')} · ${previewTask.id}`}
          onClose={() => setPreviewTask(null)}
          width={880}
        >
          {(() => {
            const { prompt: taskPrompt, ratio, resolution: res } = extractTaskMeta(previewTask)
            const previewUrl = extractTaskMediaUrl(previewTask)
            return (
              <div className="studio-dialog-body studio-image-lightbox" data-testid="image-preview-dialog">
                {isRenderableMediaUrl(previewUrl) && (
                  <img src={previewUrl} alt={taskPrompt} className="studio-image-lightbox-img" />
                )}
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                  <StudioTag>{previewTask.slot_code}</StudioTag>
                  <StudioTag>{`${ratio} · ${res}`}</StudioTag>
                  <StudioTag tone={previewTask.status === 'succeeded' ? 'success' : 'warning'}>
                    {previewTask.status}
                  </StudioTag>
                  {(() => {
                    const storageLabel = extractStorageLabel(previewTask, previewUrl)
                    return storageLabel ? (
                      <StudioTag tone={storageLabel === '临时外链' ? 'warning' : 'success'}>
                        {t(storageLabel)}
                      </StudioTag>
                    ) : null
                  })()}
                </div>
                <div style={{ fontSize: 13 }}>{taskPrompt}</div>
                <div style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', gap: 8 }}>
                  <div style={{ display: 'flex', gap: 8 }}>
                    {renderableTasks.length > 1 && lightboxIndex >= 0 && (
                      <>
                        <StudioButton
                          size="small"
                          disabled={lightboxIndex <= 0}
                          onClick={() => setPreviewTask(renderableTasks[lightboxIndex - 1])}
                        >
                          {t('上一张')}
                        </StudioButton>
                        <StudioButton
                          size="small"
                          disabled={lightboxIndex >= renderableTasks.length - 1}
                          onClick={() => setPreviewTask(renderableTasks[lightboxIndex + 1])}
                        >
                          {t('下一张')}
                        </StudioButton>
                      </>
                    )}
                  </div>
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                    <StudioButton size="small" onClick={() => handleReuseTask(previewTask)}>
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
                      <a href={previewUrl} download={`${previewTask.id}.png`}>
                        <StudioButton size="small">{t('下载结果')}</StudioButton>
                      </a>
                    )}
                    <StudioButton
                      size="small"
                      variant="primary"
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
                    <StudioButton size="small" onClick={() => setPreviewTask(null)}>
                      {t('关闭')}
                    </StudioButton>
                  </div>
                </div>
              </div>
            )
          })()}
        </StudioDialog>
      )}
    </div>
  )
}
