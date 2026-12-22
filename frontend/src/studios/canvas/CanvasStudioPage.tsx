import {
  Background,
  Controls,
  MarkerType,
  MiniMap,
  Panel,
  ReactFlow,
  applyNodeChanges,
  type Connection,
  type Edge,
  type EdgeChange,
  type NodeChange,
  type ReactFlowInstance,
} from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import { useOutletContext, useSearchParams } from 'react-router-dom'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import { STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../../asset-drawer/AssetDrawer'
import { ConfirmDialog } from '../../design-system/components/ConfirmDialog'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioDialog } from '../../design-system/components/StudioDialog'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../../design-system/components/StudioInput'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioSkeleton } from '../../design-system/components/StudioSkeleton'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useStudioTheme } from '../../design-system/themeContext'
import { useI18n } from '../../i18n'
import {
  createCanvasBoard,
  createCanvasEdge,
  createCanvasNode,
  deleteCanvasBoard,
  deleteCanvasEdge,
  deleteCanvasNode,
  duplicateCanvasBoard,
  exportCanvasBoardPackage,
  exportCanvasBoardZip,
  generateCanvasMultiModel,
  getCanvasBoardSnapshot,
  listCanvasBoards,
  renameCanvasBoard,
  replacePosterLayers,
  runCanvasComfyNode,
  triggerCanvasInpaintOrCutout,
  updateCanvasNode,
  type CanvasBoard,
  type CanvasEdge,
  type CanvasEdgeKind,
  type CanvasNode,
  type CanvasNodeType,
  type LayeredExportPackage,
  type PosterLayer,
} from '../../services/canvas'
import { listPublicSlots, type ResolvedSlotView } from '../../services/catalog'
import { useShellStore } from '../../stores/shell'
import { downloadBlob, downloadDataUrl } from '../download'
import { MaskInpaintModal } from './MaskInpaintModal'
import {
  ComfyAppNode,
  ImageArtboardNode,
  PosterComposerNode,
  PromptGeneratorNode,
  StickyNoteNode,
  type CanvasFlowNode,
} from './canvasNodes'
import { CanvasPortContext } from './canvasPorts'
import './canvas.css'

const canvasNodeTypes = {
  prompt_generator: PromptGeneratorNode,
  image_artboard: ImageArtboardNode,
  poster_composer: PosterComposerNode,
  comfy_app: ComfyAppNode,
  sticky_note: StickyNoteNode,
}

const DEFAULT_ASPECT_RATIOS = ['1:1', '16:9', '9:16']
const DEFAULT_RESOLUTIONS = ['1K', '2K']

const REF_EDGE_KINDS = new Set<string>([
  'character_ref',
  'style_ref',
  'composition_ref',
  'reference',
  'comfy_input',
])
const EDGE_LABELS: Record<string, string> = {
  character_ref: '角色参考连线',
  style_ref: '风格参考连线',
  composition_ref: '构图参考连线',
  comfy_input: 'Comfy 输入连线',
  reference: '参考连线',
  generated_from: '生成来源',
}

function isSlotBound(slot: ResolvedSlotView): boolean {
  return Boolean(slot.primary?.id) && slot.primary?.enabled !== false
}

function intersectOrdered(lists: string[][]): string[] {
  if (lists.length === 0) return []
  return lists[0].filter((item) => lists.slice(1).every((other) => other.includes(item)))
}

function intersectResolutions(lists: string[][]): string[] {
  if (lists.length === 0) return []
  const out: string[] = []
  for (const cand of lists[0]) {
    if (
      lists.slice(1).every((other) => other.some((o) => o.toLowerCase() === cand.toLowerCase())) &&
      !out.some((x) => x.toLowerCase() === cand.toLowerCase())
    ) {
      out.push(cand)
    }
  }
  return out
}

async function loadPosterDrawable(rawUrl: string): Promise<CanvasImageSource> {
  const trimmed = rawUrl.trim()
  if (!trimmed || isLegacyS3Url(trimmed)) {
    throw new Error(`海报素材地址不可在浏览器读取: ${trimmed || '(空)'}`)
  }
  const resolved = resolveMediaUrl(trimmed)
  if (!resolved.startsWith('data:')) {
    const resp = await fetch(resolved, { credentials: 'include' })
    if (!resp.ok) {
      throw new Error(`读取海报素材失败 (HTTP ${resp.status}): ${trimmed}`)
    }
    const blob = await resp.blob()
    if (typeof createImageBitmap === 'function') {
      return createImageBitmap(blob)
    }
    const objUrl = URL.createObjectURL(blob)
    try {
      return await new Promise<HTMLImageElement>((resolve, reject) => {
        const img = new Image()
        img.onload = () => resolve(img)
        img.onerror = () => reject(new Error(`解码海报素材失败: ${trimmed}`))
        img.src = objUrl
      })
    } finally {
      URL.revokeObjectURL(objUrl)
    }
  }
  return new Promise<HTMLImageElement>((resolve, reject) => {
    const img = new Image()
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error(`解码海报素材失败: ${trimmed}`))
    img.src = resolved
  })
}

export function CanvasStudioPage() {
  const { t } = useI18n()
  const { appearance } = useStudioTheme()
  const [searchParams, setSearchParams] = useSearchParams()
  const requestedBoardId = searchParams.get('boardId') ?? ''
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string; name?: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const pendingUiAction = useShellStore((state) => state.pendingUiAction)
  const consumeUiAction = useShellStore((state) => state.consumeUiAction)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [boards, setBoards] = useState<CanvasBoard[]>([])
  const [boardsLoaded, setBoardsLoaded] = useState(false)
  const [activeBoardId, setActiveBoardId] = useState<string>('')
  const [newBoardTitle, setNewBoardTitle] = useState('')
  const [renameOpen, setRenameOpen] = useState(false)
  const [renameTitle, setRenameTitle] = useState('')
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false)
  const [backendNodes, setBackendNodes] = useState<CanvasNode[]>([])
  const [flowNodes, setFlowNodes] = useState<CanvasFlowNode[]>([])
  const [backendEdges, setBackendEdges] = useState<CanvasEdge[]>([])
  const [error, setError] = useState<unknown>(null)
  const [notice, setNotice] = useState<string>('')
  const [busy, setBusy] = useState(false)
  const [exportingPng, setExportingPng] = useState(false)
  const [dropActive, setDropActive] = useState(false)
  const [composerOpen, setComposerOpen] = useState(true)

  // Dynamic image generation slots from /api/v1/catalog/slots
  const [imageSlots, setImageSlots] = useState<ResolvedSlotView[]>([])
  const [slotsLoaded, setSlotsLoaded] = useState(false)

  // Multi-model compare state (1-4 concurrent models)
  const [prompt, setPrompt] = useState('')
  const [aspectRatio, setAspectRatio] = useState('16:9')
  const [resolution, setResolution] = useState('1K')
  const [selectedSlots, setSelectedSlots] = useState<string[]>([])
  const [edgeKind, setEdgeKind] = useState<CanvasEdgeKind>('character_ref')
  const [selectedEdgeIds, setSelectedEdgeIds] = useState<Set<string>>(() => new Set())
  const [keyboardSource, setKeyboardSource] = useState<{ board: string; node: string } | null>(null)

  // Poster non-destructive layer editor state
  const [editingPosterNode, setEditingPosterNode] = useState<CanvasNode | null>(null)
  const [draftPosterBaseUrl, setDraftPosterBaseUrl] = useState('')
  const [draftLayers, setDraftLayers] = useState<PosterLayer[]>([])
  const [posterModalError, setPosterModalError] = useState<unknown>(null)
  const [posterExportPreset, setPosterExportPreset] = useState('1280x720')
  const [posterExportScale, setPosterExportScale] = useState('1')
  const [posterExportWidth, setPosterExportWidth] = useState('1280')
  const [posterExportHeight, setPosterExportHeight] = useState('720')
  const [exportPkg, setExportPkg] = useState<LayeredExportPackage | null>(null)
  const [exportingZip, setExportingZip] = useState(false)
  const [undoStack, setUndoStack] = useState<CanvasNode[][]>([])
  const [redoStack, setRedoStack] = useState<CanvasNode[][]>([])
  const [inpaintingNode, setInpaintingNode] = useState<CanvasNode | null>(null)
  const [inpaintError, setInpaintError] = useState<unknown>(null)

  const mountedRef = useRef(true)
  const nodesRef = useRef<CanvasNode[]>([])
  const edgesRef = useRef<CanvasEdge[]>([])
  const activeBoardIdRef = useRef<string>('')
  const workspaceSeqRef = useRef(0)
  const boardSeqRef = useRef(0)
  const rfInstanceRef = useRef<ReactFlowInstance<CanvasFlowNode, Edge> | null>(null)
  const batchKeyRef = useRef<{ signature: string; key: string } | null>(null)
  const pendingEdgeWrites = useRef(new Set<string>())
  const pendingCutouts = useRef(new Set<string>())

  activeBoardIdRef.current = activeBoardId
  edgesRef.current = backendEdges

  useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
    }
  }, [])

  // Load public catalog slots once on mount
  useEffect(() => {
    let active = true
    listPublicSlots()
      .then((all) => {
        if (!active) return
        const genSlots = all.filter((s) => s.binding.modality === 'image_generation')
        setImageSlots(genSlots)
        const boundDefaults = genSlots.filter(isSlotBound).slice(0, 2).map((s) => s.binding.slot_code)
        setSelectedSlots((prev) => {
          const kept = prev.filter((code) => genSlots.some((s) => s.binding.slot_code === code && isSlotBound(s)))
          return kept.length > 0 ? kept : boundDefaults
        })
        setSlotsLoaded(true)
      })
      .catch(() => {
        if (active) setSlotsLoaded(true)
      })
    return () => {
      active = false
    }
  }, [])

  const activeCompareSlots = useMemo(
    () =>
      selectedSlots
        .map((code) => imageSlots.find((s) => s.binding.slot_code === code))
        .filter((s): s is ResolvedSlotView => Boolean(s) && isSlotBound(s!)),
    [imageSlots, selectedSlots],
  )

  const commonAspectRatios = useMemo(() => {
    if (activeCompareSlots.length === 0) return DEFAULT_ASPECT_RATIOS
    const lists = activeCompareSlots.map((s) =>
      s.primary?.capability_spec.aspectRatios && s.primary.capability_spec.aspectRatios.length > 0
        ? s.primary.capability_spec.aspectRatios
        : DEFAULT_ASPECT_RATIOS,
    )
    return intersectOrdered(lists)
  }, [activeCompareSlots])

  const commonResolutions = useMemo(() => {
    if (activeCompareSlots.length === 0) return DEFAULT_RESOLUTIONS
    const lists = activeCompareSlots.map((s) =>
      s.primary?.capability_spec.resolutions && s.primary.capability_spec.resolutions.length > 0
        ? s.primary.capability_spec.resolutions
        : DEFAULT_RESOLUTIONS,
    )
    return intersectResolutions(lists)
  }, [activeCompareSlots])

  const commonMaxRefImages = useMemo(() => {
    if (activeCompareSlots.length === 0) return 0
    return Math.min(
      ...activeCompareSlots.map((s) => s.primary?.capability_spec.maxReferenceImages ?? 4),
    )
  }, [activeCompareSlots])

  useEffect(() => {
    if (commonAspectRatios.length > 0 && !commonAspectRatios.includes(aspectRatio)) {
      setAspectRatio(commonAspectRatios[0])
    }
  }, [aspectRatio, commonAspectRatios])

  useEffect(() => {
    if (commonResolutions.length > 0) {
      const matched = commonResolutions.find((r) => r.toLowerCase() === resolution.toLowerCase())
      if (!matched) {
        setResolution(commonResolutions[0])
      } else if (matched !== resolution) {
        setResolution(matched)
      }
    }
  }, [commonResolutions, resolution])

  const connectedRefUrls = useMemo(() => {
    const promptNode = backendNodes.find((n) => n.node_type === 'prompt_generator')
    if (!promptNode) return [] as string[]
    const urls: string[] = []
    for (const edge of backendEdges) {
      if (edge.target_node_id === promptNode.id && REF_EDGE_KINDS.has(edge.edge_kind)) {
        const src = backendNodes.find((n) => n.id === edge.source_node_id)
        const u = String(
          src?.data_json?.asset_url ??
            src?.data_json?.image_url ??
            src?.data_json?.original_asset_url ??
            '',
        ).trim()
        if (u && !urls.includes(u)) urls.push(u)
      }
    }
    return urls
  }, [backendEdges, backendNodes])

  const capabilityConflict = useMemo(() => {
    if (slotsLoaded && activeCompareSlots.length === 0) {
      return t('当前暂无可用生图模型槽位，请先在管理后台绑定或启用模型')
    }
    if (activeCompareSlots.length > 0 && commonAspectRatios.length === 0) {
      return t('所选多个模型没有共同支持的画幅比例，请调整模型组合')
    }
    if (activeCompareSlots.length > 0 && commonResolutions.length === 0) {
      return t('所选多个模型没有共同支持的分辨率档位，请调整模型组合')
    }
    if (activeCompareSlots.length > 0 && connectedRefUrls.length > commonMaxRefImages) {
      return `${t('连线参考图数量超出共同模型上限')}: ${connectedRefUrls.length} / ${commonMaxRefImages}`
    }
    return ''
  }, [
    activeCompareSlots.length,
    commonAspectRatios.length,
    commonMaxRefImages,
    commonResolutions.length,
    connectedRefUrls.length,
    slotsLoaded,
    t,
  ])

  const persistDeleteNodes = useCallback(async (nodeIds: string[]) => {
    const boardId = activeBoardIdRef.current
    if (!boardId || nodeIds.length === 0) return
    const uniqueIds = Array.from(new Set(nodeIds))
    setError(null)
    try {
      await Promise.all(uniqueIds.map((id) => deleteCanvasNode(boardId, id)))
      const deletedSet = new Set(uniqueIds)
      setBackendNodes((prev) => {
        const next = prev.filter((n) => !deletedSet.has(n.id))
        nodesRef.current = next
        return next
      })
      setFlowNodes((prev) => prev.filter((n) => !deletedSet.has(n.id)))
      setBackendEdges((prev) =>
        prev.filter((e) => !deletedSet.has(e.source_node_id) && !deletedSet.has(e.target_node_id)),
      )
      setKeyboardSource((prev) => (prev && deletedSet.has(prev.node) ? null : prev))
      setEditingPosterNode((prev) => (prev && deletedSet.has(prev.id) ? null : prev))
      setInpaintingNode((prev) => (prev && deletedSet.has(prev.id) ? null : prev))
    } catch (err) {
      setError(err)
      // Re-sync snapshot on failure so UI doesn't diverge from persisted state
      void getCanvasBoardSnapshot(boardId)
        .then((snap) => {
          if (activeBoardIdRef.current === boardId) {
            nodesRef.current = snap.nodes ?? []
            setBackendNodes(snap.nodes ?? [])
            setBackendEdges(snap.edges ?? [])
          }
        })
        .catch(() => {})
    }
  }, [])

  const handleDeleteNode = useCallback(
    async (nodeId: string) => {
      await persistDeleteNodes([nodeId])
    },
    [persistDeleteNodes],
  )

  const handleTriggerInpaint = useCallback(
    async (nodeId: string, mode: 'inpaint' | 'cutout' | 'upscale' | 'outpaint' | 'erase') => {
      const boardId = activeBoardIdRef.current
      if (!boardId) return
      if (mode === 'inpaint' || mode === 'erase') {
        const target = nodesRef.current.find((n) => n.id === nodeId)
        setInpaintingNode(target ?? ({ id: nodeId, title: nodeId } as CanvasNode))
        return
      }
      const cutoutKey = JSON.stringify([boardId, nodeId, mode])
      if (pendingCutouts.current.has(cutoutKey)) return
      pendingCutouts.current.add(cutoutKey)
      setError(null)
      try {
        const res = await triggerCanvasInpaintOrCutout(boardId, nodeId, {
          mode,
          prompt: '',
        })
        if (!mountedRef.current || activeBoardIdRef.current !== boardId) return
        if (res.node) {
          setBackendNodes((prev) => {
            const next = [...prev, res.node!]
            nodesRef.current = next
            return next
          })
        }
        if (res.edge) {
          setBackendEdges((prev) => [...prev, res.edge!])
        }
        setNotice(`${t('已提交局部处理任务')}: ${res.task_id}`)
      } catch (err) {
        if (mountedRef.current && activeBoardIdRef.current === boardId) setError(err)
      } finally {
        pendingCutouts.current.delete(cutoutKey)
      }
    },
    [t],
  )

  const handleRunComfyNode = useCallback(
    async (nodeId: string, payload: { prompt?: string; workflow_json?: Record<string, unknown> }) => {
      const boardId = activeBoardIdRef.current
      if (!boardId) return
      setError(null)
      try {
        const res = await runCanvasComfyNode(boardId, nodeId, payload)
        if (!mountedRef.current || activeBoardIdRef.current !== boardId) return
        if (res.node) {
          setBackendNodes((prev) => {
            const next = [...prev, res.node!]
            nodesRef.current = next
            return next
          })
        }
        if (res.edge) {
          setBackendEdges((prev) => [...prev, res.edge!])
        }
        setNotice(`${t('已提交 ComfyUI 工作流任务')}: ${res.task_id}`)
      } catch (err) {
        if (mountedRef.current && activeBoardIdRef.current === boardId) setError(err)
      }
    },
    [t],
  )

  const handleOpenLayerEditor = useCallback((nodeId: string) => {
    const target = nodesRef.current.find((n) => n.id === nodeId)
    if (!target) return
    const rawLayers = Array.isArray(target.data_json?.layers)
      ? (target.data_json.layers as PosterLayer[])
      : []
    setEditingPosterNode(target)
    setDraftPosterBaseUrl(String(target.data_json?.original_asset_url ?? ''))
    setDraftLayers(rawLayers.map((l) => ({ ...l })))
    setPosterModalError(null)
  }, [])

  const handleUpdateNodeData = useCallback(async (nodeId: string, patch: Record<string, unknown>) => {
    const boardId = activeBoardIdRef.current
    const target = nodesRef.current.find((n) => n.id === nodeId)
    if (!boardId || !target) return
    setError(null)
    setUndoStack((prev) => [...prev.slice(-19), nodesRef.current.map((n) => ({ ...n, data_json: { ...(n.data_json ?? {}) } }))])
    setRedoStack([])
    try {
      const nextData = { ...(target.data_json ?? {}), ...patch }
      const updated = await updateCanvasNode(boardId, nodeId, { data_json: nextData })
      setBackendNodes((prev) => {
        const next = prev.map((n) => (n.id === nodeId ? updated : n))
        nodesRef.current = next
        return next
      })
      setFlowNodes((prev) =>
        prev.map((n) =>
          n.id === nodeId
            ? { ...n, data: { ...n.data, rawData: updated.data_json ?? nextData } }
            : n,
        ),
      )
    } catch (err) {
      setError(err)
    }
  }, [])

  const applyCanvasSnapshot = useCallback(
    async (snapshot: CanvasNode[]) => {
      const boardId = activeBoardIdRef.current
      if (!boardId) return
      nodesRef.current = snapshot
      setBackendNodes(snapshot)
      for (const n of snapshot) {
        void updateCanvasNode(boardId, n.id, {
          pos_x: n.pos_x,
          pos_y: n.pos_y,
          data_json: n.data_json,
        }).catch(() => {})
      }
    },
    [],
  )

  const handleUndoCanvas = useCallback(() => {
    setUndoStack((prev) => {
      if (prev.length === 0) return prev
      const previous = prev[prev.length - 1]
      setRedoStack((r) => [...r.slice(-19), nodesRef.current.map((n) => ({ ...n, data_json: { ...(n.data_json ?? {}) } }))])
      void applyCanvasSnapshot(previous)
      return prev.slice(0, -1)
    })
  }, [applyCanvasSnapshot])

  const handleRedoCanvas = useCallback(() => {
    setRedoStack((prev) => {
      if (prev.length === 0) return prev
      const nextState = prev[prev.length - 1]
      setUndoStack((u) => [...u.slice(-19), nodesRef.current.map((n) => ({ ...n, data_json: { ...(n.data_json ?? {}) } }))])
      void applyCanvasSnapshot(nextState)
      return prev.slice(0, -1)
    })
  }, [applyCanvasSnapshot])

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (!(event.ctrlKey || event.metaKey)) return
      const tag = (event.target as HTMLElement | null)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA') return
      if (event.key.toLowerCase() === 'z' && event.shiftKey) {
        event.preventDefault()
        handleRedoCanvas()
      } else if (event.key.toLowerCase() === 'z') {
        event.preventDefault()
        handleUndoCanvas()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [handleRedoCanvas, handleUndoCanvas])

  const syncFlowNodes = useCallback(
    (items: CanvasNode[]) => {
      nodesRef.current = items
      setBackendNodes(items)
      setFlowNodes(
        items.map((node) => ({
          id: node.id,
          type: node.node_type,
          position: { x: node.pos_x, y: node.pos_y },
          initialWidth: node.width || 280,
          initialHeight: node.height || 200,
          data: {
            title: node.title || node.node_type,
            nodeType: node.node_type,
            rawData: node.data_json ?? {},
            onTriggerInpaint: handleTriggerInpaint,
            onRunComfy: handleRunComfyNode,
            onOpenLayerEditor: handleOpenLayerEditor,
            onDeleteNode: handleDeleteNode,
            onUpdateNodeData: handleUpdateNodeData,
          },
        })),
      )
    },
    [handleDeleteNode, handleOpenLayerEditor, handleRunComfyNode, handleTriggerInpaint, handleUpdateNodeData],
  )

  // Keep flowNodes synced whenever backendNodes updates from inpaint/cutout responses
  useEffect(() => {
    setFlowNodes(
      backendNodes.map((node) => ({
        id: node.id,
        type: node.node_type,
        position: { x: node.pos_x, y: node.pos_y },
        initialWidth: node.width || 280,
        initialHeight: node.height || 200,
        data: {
          title: node.title || node.node_type,
          nodeType: node.node_type,
          rawData: node.data_json ?? {},
          onTriggerInpaint: handleTriggerInpaint,
          onRunComfy: handleRunComfyNode,
          onOpenLayerEditor: handleOpenLayerEditor,
          onDeleteNode: handleDeleteNode,
          onUpdateNodeData: handleUpdateNodeData,
        },
      })),
    )
  }, [
    backendNodes,
    handleDeleteNode,
    handleOpenLayerEditor,
    handleRunComfyNode,
    handleTriggerInpaint,
    handleUpdateNodeData,
  ])

  const loadSnapshot = useCallback(
    async (boardId: string, expectedWsSeq?: number) => {
      const wsSeq = expectedWsSeq ?? workspaceSeqRef.current
      boardSeqRef.current += 1
      const brdSeq = boardSeqRef.current
      if (!boardId) {
        syncFlowNodes([])
        setBackendEdges([])
        return
      }
      setError(null)
      try {
        const snap = await getCanvasBoardSnapshot(boardId)
        if (!mountedRef.current || wsSeq !== workspaceSeqRef.current || brdSeq !== boardSeqRef.current) {
          return
        }
        syncFlowNodes(snap.nodes ?? [])
        setBackendEdges(snap.edges ?? [])
      } catch (err) {
        if (!mountedRef.current || wsSeq !== workspaceSeqRef.current || brdSeq !== boardSeqRef.current) {
          return
        }
        setError(err)
      }
    },
    [syncFlowNodes],
  )

  useEffect(() => {
    workspaceSeqRef.current += 1
    const seq = workspaceSeqRef.current
    boardSeqRef.current += 1

    setBoards([])
    setBoardsLoaded(false)
    setActiveBoardId('')
    syncFlowNodes([])
    setBackendEdges([])
    setSelectedEdgeIds(new Set())
    setKeyboardSource(null)
    setEditingPosterNode(null)
    setPosterModalError(null)
    setInpaintingNode(null)
    setInpaintError(null)
    setExportPkg(null)
    setNotice('')
    setError(null)

    listCanvasBoards(workspaceId)
      .then((items) => {
        if (!mountedRef.current || seq !== workspaceSeqRef.current) return
        setBoards(items)
        setBoardsLoaded(true)
        const matched = requestedBoardId ? items.find((item) => item.id === requestedBoardId) : undefined
        const nextId = matched?.id ?? items[0]?.id ?? ''
        setActiveBoardId(nextId)
        if (nextId) {
          void loadSnapshot(nextId, seq)
        }
      })
      .catch((err) => {
        if (mountedRef.current && seq === workspaceSeqRef.current) {
          setBoardsLoaded(true)
          setError(err)
        }
      })
  }, [loadSnapshot, requestedBoardId, syncFlowNodes, workspaceId])

  const hasActiveBoardTasks = useMemo(
    () =>
      backendNodes.some((n) => {
        if (n.node_type !== 'image_artboard' || !n.data_json?.task_id) return false
        const st = String(n.data_json?.status ?? '')
        return st === 'queued' || st === 'leased' || st === 'running'
      }),
    [backendNodes],
  )

  useEffect(() => {
    if (!activeBoardId || !hasActiveBoardTasks) return undefined
    const wsSeq = workspaceSeqRef.current
    const brdId = activeBoardId
    const timer = window.setInterval(() => {
      void getCanvasBoardSnapshot(brdId)
        .then((snap) => {
          if (!mountedRef.current || wsSeq !== workspaceSeqRef.current || activeBoardIdRef.current !== brdId) {
            return
          }
          syncFlowNodes(snap.nodes ?? [])
          setBackendEdges(snap.edges ?? [])
        })
        .catch(() => {
          // keep polling resilient while tasks run
        })
    }, 3000)
    return () => window.clearInterval(timer)
  }, [activeBoardId, hasActiveBoardTasks, syncFlowNodes])

  const handleSubmitMaskInpaint = async (input: { prompt: string; maskData: string }) => {
    if (!activeBoardId || !inpaintingNode) return
    const boardId = activeBoardId
    setBusy(true)
    setInpaintError(null)
    try {
      const res = await triggerCanvasInpaintOrCutout(boardId, inpaintingNode.id, {
        mode: 'inpaint',
        prompt: input.prompt,
        mask_data: input.maskData,
      })
      if (res.node && activeBoardIdRef.current === boardId) {
        syncFlowNodes([...nodesRef.current, res.node])
      }
      if (res.edge && activeBoardIdRef.current === boardId) {
        setBackendEdges((prev) => [...prev, res.edge!])
      }
      setNotice(`${t('已提交局部处理任务')}: ${res.task_id}`)
      setInpaintingNode(null)
    } catch (err) {
      setInpaintError(err)
    } finally {
      setBusy(false)
    }
  }

  const flowEdges = useMemo<Edge[]>(
    () =>
      backendEdges.map((edge) => ({
        id: edge.id,
        source: edge.source_node_id,
        target: edge.target_node_id,
        label: edge.label || t(EDGE_LABELS[edge.edge_kind] ?? edge.edge_kind),
        selected: selectedEdgeIds.has(edge.id),
        markerEnd: { type: MarkerType.ArrowClosed, color: 'var(--studio-accent)' },
        interactionWidth: 24,
        style: { stroke: 'var(--studio-accent)', strokeWidth: 2 },
        labelStyle: { fill: 'var(--studio-ink)', fontSize: 11, fontWeight: 600 },
        labelBgStyle: { fill: 'var(--studio-surface-2)' },
      })),
    [backendEdges, selectedEdgeIds, t],
  )

  const handleDeleteEdge = useCallback(async (edgeId: string) => {
    const boardId = activeBoardIdRef.current
    const key = JSON.stringify([boardId, edgeId])
    if (!boardId || pendingEdgeWrites.current.has(key)) return
    pendingEdgeWrites.current.add(key)
    setError(null)
    try {
      await deleteCanvasEdge(boardId, edgeId)
      if (!mountedRef.current || activeBoardIdRef.current !== boardId) return
      setBackendEdges((prev) => prev.filter((e) => e.id !== edgeId))
      setSelectedEdgeIds((prev) => new Set([...prev].filter((id) => id !== edgeId)))
    } catch (err) {
      if (mountedRef.current && activeBoardIdRef.current === boardId) setError(err)
    } finally {
      pendingEdgeWrites.current.delete(key)
    }
  }, [])

  const handleCreateBoard = async (customTitle?: string) => {
    const title = (customTitle ?? newBoardTitle).trim() || `${t('默认画板')} ${boards.length + 1}`
    const startWsSeq = workspaceSeqRef.current
    setBusy(true)
    setError(null)
    try {
      const created = await createCanvasBoard({ workspace_id: workspaceId, title })
      if (!mountedRef.current || startWsSeq !== workspaceSeqRef.current) return
      setBoards((prev) => [created, ...prev])
      setActiveBoardId(created.id)
      if (!customTitle) setNewBoardTitle('')
      if (requestedBoardId) {
        setSearchParams({ boardId: created.id }, { replace: true })
      }
      await loadSnapshot(created.id, startWsSeq)
    } catch (err) {
      if (mountedRef.current && startWsSeq === workspaceSeqRef.current) setError(err)
    } finally {
      if (mountedRef.current) setBusy(false)
    }
  }

  const handleRenameBoard = async () => {
    const title = renameTitle.trim()
    if (!activeBoardId || !title) return
    setBusy(true)
    setError(null)
    try {
      const updated = await renameCanvasBoard(activeBoardId, title)
      if (!mountedRef.current) return
      setBoards((prev) => prev.map((b) => (b.id === updated.id ? updated : b)))
      setRenameOpen(false)
      setNotice(`${t('已重命名画板')}: ${updated.title}`)
    } catch (err) {
      if (mountedRef.current) setError(err)
    } finally {
      if (mountedRef.current) setBusy(false)
    }
  }

  const handleDuplicateBoard = async () => {
    if (!activeBoardId) return
    const current = boards.find((b) => b.id === activeBoardId)
    setBusy(true)
    setError(null)
    try {
      const created = await duplicateCanvasBoard(
        activeBoardId,
        current ? `${current.title} (${t('副本')})` : undefined,
      )
      if (!mountedRef.current) return
      setBoards((prev) => [created, ...prev])
      setActiveBoardId(created.id)
      if (requestedBoardId) {
        setSearchParams({ boardId: created.id }, { replace: true })
      }
      await loadSnapshot(created.id)
      setNotice(`${t('已复制画板')}: ${created.title}`)
    } catch (err) {
      if (mountedRef.current) setError(err)
    } finally {
      if (mountedRef.current) setBusy(false)
    }
  }

  const handleDeleteBoard = async () => {
    if (!activeBoardId) return
    const deletingId = activeBoardId
    setBusy(true)
    setError(null)
    try {
      await deleteCanvasBoard(deletingId)
      if (!mountedRef.current) return
      const remaining = boards.filter((b) => b.id !== deletingId)
      setBoards(remaining)
      const nextId = remaining[0]?.id ?? ''
      setActiveBoardId(nextId)
      setDeleteConfirmOpen(false)
      if (requestedBoardId) {
        if (nextId) setSearchParams({ boardId: nextId }, { replace: true })
        else setSearchParams({}, { replace: true })
      }
      if (nextId) {
        await loadSnapshot(nextId)
      } else {
        syncFlowNodes([])
        setBackendEdges([])
      }
      setNotice(t('已删除画板'))
    } catch (err) {
      if (mountedRef.current) setError(err)
    } finally {
      if (mountedRef.current) setBusy(false)
    }
  }

  const computeNextNodePosition = useCallback((existing: CanvasNode[], width = 300, height = 240) => {
    const overlaps = (x: number, y: number) =>
      existing.some((n) => {
        const nw = n.width > 0 ? n.width : 300
        const nh = n.height > 0 ? n.height : 240
        return x < n.pos_x + nw + 24 && x + width + 24 > n.pos_x && y < n.pos_y + nh + 24 && y + height + 24 > n.pos_y
      })
    let x = 80
    let y = 80
    for (let idx = 0; idx < 24; idx += 1) {
      if (!overlaps(x, y)) return { x, y }
      x += 340
      if (idx % 4 === 3) {
        x = 80
        y += 280
      }
    }
    return { x: 80 + (existing.length % 4) * 340, y: 80 + Math.floor(existing.length / 4) * 280 }
  }, [])

  useEffect(() => {
    const onInsertAsset = (event: Event) => {
      const asset = (event as CustomEvent<StudioAssetItem>).detail
      const boardId = activeBoardIdRef.current
      if (!asset?.media_url || !boardId) return
      const pos = computeNextNodePosition(nodesRef.current, 320, 280)
      void createCanvasNode(boardId, {
        node_type: 'image_artboard',
        title: asset.name,
        pos_x: pos.x,
        pos_y: pos.y,
        width: 320,
        height: 280,
        data_json: {
          asset_id: asset.id,
          asset_name: asset.name,
          asset_url: asset.media_url,
          image_url: asset.media_url,
          asset_version: asset.locked_version,
        },
      })
        .then((created) => {
          if (mountedRef.current && activeBoardIdRef.current === boardId) {
            syncFlowNodes([...nodesRef.current, created])
            setNotice(`${t('已插入资产节点')}: ${asset.name}`)
          }
        })
        .catch((err) => {
          if (mountedRef.current) setError(err)
        })
    }
    window.addEventListener('studio-asset-insert', onInsertAsset)
    return () => window.removeEventListener('studio-asset-insert', onInsertAsset)
  }, [computeNextNodePosition, syncFlowNodes, t])

  const handleAddNode = async (nodeType: CanvasNodeType) => {
    if (!activeBoardId) return
    setError(null)
    const pos = computeNextNodePosition(backendNodes)
    const firstArtboardUrl =
      backendNodes
        .filter((n) => n.node_type === 'image_artboard')
        .map((n) => String(n.data_json?.asset_url ?? n.data_json?.image_url ?? '').trim())
        .find((u) => isRenderableMediaUrl(u)) ?? ''
    const defaultData: Record<string, unknown> =
      nodeType === 'poster_composer'
        ? {
            original_asset_url: firstArtboardUrl,
            layers: [
              {
                id: `layer_${Date.now()}`,
                kind: 'text',
                text: '映创品牌主视觉标题',
                x: 40,
                y: 40,
                width: 320,
                height: 60,
                font_size: 32,
                color: '#ffffff',
                locked: false,
                z_index: 1,
              },
            ],
          }
        : nodeType === 'sticky_note'
          ? { text: '' }
          : {}
    try {
      const created = await createCanvasNode(activeBoardId, {
        node_type: nodeType,
        pos_x: pos.x,
        pos_y: pos.y,
        data_json: defaultData,
      })
      syncFlowNodes([...backendNodes, created])
    } catch (err) {
      setError(err)
    }
  }

  const handleToggleSlot = (slotCode: string) => {
    const slot = imageSlots.find((s) => s.binding.slot_code === slotCode)
    if (slot && !isSlotBound(slot)) return
    setSelectedSlots((prev) => {
      if (prev.includes(slotCode)) {
        return prev.length > 1 ? prev.filter((item) => item !== slotCode) : prev
      }
      if (prev.length >= 4) return prev
      return [...prev, slotCode]
    })
  }

  const handleGenerateMultiModel = async () => {
    if (!activeBoardId || !prompt.trim() || capabilityConflict) return
    if (activeCompareSlots.length === 0) return
    const signature = JSON.stringify({
      boardId: activeBoardId,
      prompt: prompt.trim(),
      aspectRatio,
      resolution,
      slots: activeCompareSlots.map((s) => s.binding.slot_code),
      refs: connectedRefUrls,
    })
    if (!batchKeyRef.current || batchKeyRef.current.signature !== signature) {
      batchKeyRef.current = {
        signature,
        key: `cmp_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`,
      }
    }

    setBusy(true)
    setError(null)
    try {
      const promptNode = backendNodes.find((n) => n.node_type === 'prompt_generator')
      const targets = activeCompareSlots.map((slot) => ({
        slot_code: slot.binding.slot_code,
        capability_id: slot.primary?.id ?? undefined,
        label: slot.model_code || slot.binding.display_name || slot.binding.slot_code,
      }))
      const result = await generateCanvasMultiModel(activeBoardId, {
        idempotency_key: batchKeyRef.current.key,
        source_node_id: promptNode?.id,
        prompt: prompt.trim(),
        aspect_ratio: aspectRatio,
        resolution,
        reference_image_count: connectedRefUrls.length,
        reference_urls: connectedRefUrls,
        targets,
      })
      batchKeyRef.current = null
      const existingIds = new Set(backendNodes.map((n) => n.id))
      const newNodes = (result.nodes ?? []).filter((n) => !existingIds.has(n.id))
      if (newNodes.length > 0) {
        syncFlowNodes([...backendNodes, ...newNodes])
      }
      const existingEdgeIds = new Set(backendEdges.map((e) => e.id))
      const newEdges = (result.edges ?? []).filter((e) => !existingEdgeIds.has(e.id))
      if (newEdges.length > 0) {
        setBackendEdges((prev) => [...prev, ...newEdges])
      }
      setNotice(`${t('已并发下发模型对比任务')}: ${(result.task_ids ?? []).length}`)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  useEffect(() => {
    if (
      !pendingUiAction ||
      pendingUiAction.kind !== 'canvas_generate' ||
      !activeBoardId ||
      !slotsLoaded ||
      activeCompareSlots.length === 0
    ) {
      return
    }
    const action = pendingUiAction
    consumeUiAction(action.id)
    const p = action.params ?? {}
    const reqPrompt = String(p.prompt ?? '').trim()
    const rawRatio = String(p.aspect_ratio ?? '').trim()
    const nextRatio =
      rawRatio && commonAspectRatios.includes(rawRatio)
        ? rawRatio
        : commonAspectRatios[0] || aspectRatio
    if (reqPrompt) setPrompt(reqPrompt)
    if (nextRatio) setAspectRatio(nextRatio)
    setComposerOpen(true)
    if (!reqPrompt || p.auto_submit === false || capabilityConflict) return
    const promptNode = backendNodes.find((n) => n.node_type === 'prompt_generator')
    const targets = activeCompareSlots.map((slot) => ({
      slot_code: slot.binding.slot_code,
      capability_id: slot.primary?.id ?? undefined,
      label: slot.model_code || slot.binding.display_name || slot.binding.slot_code,
    }))
    setBusy(true)
    setError(null)
    void generateCanvasMultiModel(activeBoardId, {
      idempotency_key: `cmp_ai_${Date.now()}`,
      source_node_id: promptNode?.id,
      prompt: reqPrompt,
      aspect_ratio: nextRatio,
      resolution,
      reference_image_count: connectedRefUrls.length,
      reference_urls: connectedRefUrls,
      targets,
    })
      .then((result) => {
        const existingIds = new Set(backendNodes.map((n) => n.id))
        const newNodes = (result.nodes ?? []).filter((n) => !existingIds.has(n.id))
        if (newNodes.length > 0) syncFlowNodes([...backendNodes, ...newNodes])
        const existingEdgeIds = new Set(backendEdges.map((e) => e.id))
        const newEdges = (result.edges ?? []).filter((e) => !existingEdgeIds.has(e.id))
        if (newEdges.length > 0) setBackendEdges((prev) => [...prev, ...newEdges])
        setNotice(`${t('AI 导演已跳转画布并提交多模型并行生成')}: ${(result.task_ids ?? []).length}`)
      })
      .catch((err) => setError(err))
      .finally(() => setBusy(false))
  }, [
    activeBoardId,
    activeCompareSlots,
    aspectRatio,
    backendEdges,
    backendNodes,
    capabilityConflict,
    commonAspectRatios,
    connectedRefUrls,
    consumeUiAction,
    pendingUiAction,
    resolution,
    slotsLoaded,
    syncFlowNodes,
    t,
  ])

  const handleNodesChange = useCallback(
    (changes: NodeChange<CanvasFlowNode>[]) => {
      const removedIds = changes
        .filter((c): c is { id: string; type: 'remove' } => c.type === 'remove')
        .map((c) => c.id)
      setFlowNodes((nds) => applyNodeChanges(changes, nds))
      if (removedIds.length > 0) {
        void persistDeleteNodes(removedIds)
      }
    },
    [persistDeleteNodes],
  )

  const handleEdgesChange = useCallback(
    (changes: EdgeChange[]) => {
      if (changes.some((change) => change.type === 'select')) {
        setSelectedEdgeIds((current) => {
          const next = new Set(current)
          for (const change of changes) {
            if (change.type !== 'select') continue
            if (change.selected) next.add(change.id)
            else next.delete(change.id)
          }
          return next
        })
      }
      for (const change of changes) if (change.type === 'remove') void handleDeleteEdge(change.id)
    },
    [handleDeleteEdge],
  )

  const handleNodeDragStop = useCallback(
    async (_event: unknown, node: CanvasFlowNode) => {
      if (!activeBoardId) return
      try {
        const updated = await updateCanvasNode(activeBoardId, node.id, {
          pos_x: Math.round(node.position.x),
          pos_y: Math.round(node.position.y),
        })
        setBackendNodes((prev) => prev.map((n) => (n.id === updated.id ? updated : n)))
      } catch (err) {
        setError(err)
      }
    },
    [activeBoardId],
  )

  const canConnect = useCallback(({ source, target }: Pick<Connection, 'source' | 'target'>) =>
    Boolean(source && target && source !== target) &&
    !edgesRef.current.some((edge) =>
      edge.source_node_id === source && edge.target_node_id === target && edge.edge_kind === edgeKind),
  [edgeKind])

  const handleConnect = useCallback(
    async (connection: Pick<Connection, 'source' | 'target'>) => {
      if (!activeBoardId || !connection.source || !connection.target || !canConnect(connection)) return
      const key = JSON.stringify([activeBoardId, connection.source, connection.target, edgeKind])
      if (pendingEdgeWrites.current.has(key)) return
      pendingEdgeWrites.current.add(key)
      setError(null)
      try {
        const edge = await createCanvasEdge(activeBoardId, {
          source_node_id: connection.source,
          target_node_id: connection.target,
          edge_kind: edgeKind,
        })
        if (!mountedRef.current || activeBoardIdRef.current !== activeBoardId) return
        setBackendEdges((prev) => prev.some((item) => item.id === edge.id) ? prev : [...prev, edge])
        setNotice(t('已创建节点连线'))
      } catch (err) {
        if (mountedRef.current && activeBoardIdRef.current === activeBoardId) setError(err)
      } finally {
        pendingEdgeWrites.current.delete(key)
      }
    },
    [activeBoardId, canConnect, edgeKind, t],
  )

  const sourcePort = keyboardSource?.board === activeBoardId ? keyboardSource?.node : undefined
  const keyboardPort = useCallback((node: string, kind: 'source' | 'target') => {
    if (kind === 'source') {
      setKeyboardSource(sourcePort === node ? null : { board: activeBoardId, node })
    } else if (sourcePort && canConnect({ source: sourcePort, target: node })) {
      setKeyboardSource(null)
      void handleConnect({ source: sourcePort, target: node })
    }
  }, [activeBoardId, canConnect, handleConnect, sourcePort])
  const portControls = useMemo(() => ({
    source: sourcePort,
    activate: keyboardPort,
    cancel: () => setKeyboardSource(null),
  }), [keyboardPort, sourcePort])
  const selectedEdges = backendEdges.filter((edge) => selectedEdgeIds.has(edge.id))

  const handleDragOver = (event: DragEvent<HTMLDivElement>) => {
    if (event.dataTransfer?.types?.includes(STUDIO_ASSET_DRAG_MIME)) {
      event.preventDefault()
      event.dataTransfer.dropEffect = 'copy'
      setDropActive(true)
    }
  }

  const handleDrop = async (event: DragEvent<HTMLDivElement>) => {
    setDropActive(false)
    const raw = event.dataTransfer?.getData(STUDIO_ASSET_DRAG_MIME)
    if (!raw || !activeBoardId) return
    event.preventDefault()
    try {
      const asset = JSON.parse(raw) as StudioAssetItem
      if (!asset.media_url) {
        setNotice(t('该资产缺少有效媒体地址，无法引用'))
        return
      }
      let posX = 80
      let posY = 80
      if (rfInstanceRef.current) {
        const flowPos = rfInstanceRef.current.screenToFlowPosition({
          x: event.clientX,
          y: event.clientY,
        })
        posX = Math.round(flowPos.x)
        posY = Math.round(flowPos.y)
      } else {
        const rect = event.currentTarget.getBoundingClientRect()
        posX = Math.max(40, Math.round(event.clientX - rect.left))
        posY = Math.max(40, Math.round(event.clientY - rect.top))
      }
      const created = await createCanvasNode(activeBoardId, {
        node_type:
          (asset.meta as Record<string, unknown> | undefined)?.node_type === 'comfy_app'
            ? 'comfy_app'
            : 'image_artboard',
        title: asset.name,
        pos_x: posX,
        pos_y: posY,
        data_json: {
          asset_id: asset.id,
          asset_name: asset.name,
          asset_kind: asset.kind,
          asset_url: asset.media_url,
          asset_version: asset.locked_version,
        },
      })
      syncFlowNodes([...backendNodes, created])
      setNotice(`${t('已从左侧资产抽屉拖入画布')}: ${asset.name}`)
    } catch (err) {
      setError(err)
    }
  }

  const handleSavePosterLayers = async () => {
    if (!activeBoardId || !editingPosterNode) return
    setBusy(true)
    setError(null)
    try {
      const trimmedBase = draftPosterBaseUrl.trim()
      if (trimmedBase !== String(editingPosterNode.data_json?.original_asset_url ?? '')) {
        await updateCanvasNode(activeBoardId, editingPosterNode.id, {
          data_json: {
            ...(editingPosterNode.data_json ?? {}),
            original_asset_url: trimmedBase,
            layers: draftLayers,
          },
        })
      }
      const updated = await replacePosterLayers(activeBoardId, editingPosterNode.id, draftLayers)
      syncFlowNodes(backendNodes.map((n) => (n.id === updated.id ? updated : n)))
      setPosterModalError(null)
      setEditingPosterNode(null)
    } catch (err) {
      setPosterModalError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleExportPackage = async () => {
    if (!activeBoardId) return
    setError(null)
    try {
      const pkg = await exportCanvasBoardPackage(activeBoardId)
      setExportPkg(pkg)
    } catch (err) {
      setError(err)
    }
  }

  const handleExportLayeredZip = async () => {
    if (!activeBoardId) return
    setExportingZip(true)
    setError(null)
    try {
      const zipBlob = await exportCanvasBoardZip(activeBoardId)
      downloadBlob(zipBlob, `canvas-layered-${activeBoardId}.zip`)
      setNotice(t('已导出真分层设计包 (.zip)'))
    } catch (err) {
      setError(err)
    } finally {
      setExportingZip(false)
    }
  }

  const renderPosterToSize = async (
    baseDrawable: CanvasImageSource | null,
    logoDrawables: Map<string, CanvasImageSource>,
    sortedLayers: PosterLayer[],
    targetW: number,
    targetH: number,
    nodeId: string,
  ) => {
    const sx = targetW / 1280
    const sy = targetH / 720
    const fontScale = Math.min(sx, sy)
    const offscreen = document.createElement('canvas')
    offscreen.width = targetW
    offscreen.height = targetH
    const ctx = offscreen.getContext('2d')
    if (!ctx) return
    ctx.fillStyle = '#0f172a'
    ctx.fillRect(0, 0, offscreen.width, offscreen.height)
    if (baseDrawable) {
      ctx.drawImage(baseDrawable, 0, 0, offscreen.width, offscreen.height)
    }
    for (const layer of sortedLayers) {
      if (layer.hidden) continue
      ctx.save()
      ctx.globalAlpha = layer.opacity === undefined ? 1 : Math.max(0, Math.min(1, layer.opacity))
      if (layer.kind === 'logo') {
        const img = logoDrawables.get(layer.id)
        if (img) {
          ctx.drawImage(
            img,
            (layer.x || 48) * sx,
            (layer.y || 48) * sy,
            (layer.width > 0 ? layer.width : 160) * sx,
            (layer.height > 0 ? layer.height : 64) * sy,
          )
        }
      } else if (layer.kind === 'shape') {
        ctx.fillStyle = layer.color || 'rgba(15, 23, 42, 0.72)'
        ctx.fillRect(
          (layer.x || 40) * sx,
          (layer.y || 40) * sy,
          (layer.width || 240) * sx,
          (layer.height || 80) * sy,
        )
      } else if (layer.text) {
        const fs = Math.max(10, Math.round((layer.font_size || 28) * fontScale))
        ctx.fillStyle = layer.color || '#ffffff'
        ctx.font = `600 ${fs}px sans-serif`
        ctx.fillText(layer.text, (layer.x || 48) * sx, (layer.y || 48) * sy + fs)
      }
      ctx.restore()
    }
    const dataUrl = offscreen.toDataURL('image/png')
    if (dataUrl) {
      downloadDataUrl(dataUrl, `poster-${nodeId}-${targetW}x${targetH}.png`)
    }
  }

  const handleExportMultiSizePosters = async () => {
    if (!editingPosterNode) return
    setPosterModalError(null)
    setExportingPng(true)
    try {
      const sortedLayers = [...draftLayers].sort((a, b) => a.z_index - b.z_index)
      const baseDrawable = draftPosterBaseUrl.trim() ? await loadPosterDrawable(draftPosterBaseUrl.trim()) : null
      const logoDrawables = new Map<string, CanvasImageSource>()
      for (const layer of sortedLayers) {
        if (layer.kind === 'logo' && !layer.hidden) {
          if (!layer.asset_url || !layer.asset_url.trim()) {
            throw new Error(t('存在未填写图片地址的 Logo 图层，请补充有效素材或移除该图层'))
          }
          logoDrawables.set(layer.id, await loadPosterDrawable(layer.asset_url))
        }
      }
      const sizes: Array<[number, number]> = [
        [1920, 1080],
        [1080, 1920],
        [1080, 1080],
      ]
      for (const [w, h] of sizes) {
        await renderPosterToSize(baseDrawable, logoDrawables, sortedLayers, w, h, editingPosterNode.id)
      }
      setNotice(t('已导出横版、竖版、方图 3 套海报 PNG'))
    } catch (err) {
      setPosterModalError(err)
    } finally {
      setExportingPng(false)
    }
  }

  const handleDownloadPosterPng = async () => {
    if (!editingPosterNode) return
    setPosterModalError(null)
    setExportingPng(true)
    try {
      const sortedLayers = [...draftLayers].sort((a, b) => a.z_index - b.z_index)
      const baseDrawable = draftPosterBaseUrl.trim()
        ? await loadPosterDrawable(draftPosterBaseUrl.trim())
        : null
      const logoDrawables = new Map<string, CanvasImageSource>()
      for (const layer of sortedLayers) {
        if (layer.kind === 'logo') {
          if (!layer.asset_url || !layer.asset_url.trim()) {
            throw new Error(t('存在未填写图片地址的 Logo 图层，请补充有效素材或移除该图层'))
          }
          logoDrawables.set(layer.id, await loadPosterDrawable(layer.asset_url))
        }
      }

      let baseW = 1280
      let baseH = 720
      if (posterExportPreset === '1920x1080') {
        baseW = 1920
        baseH = 1080
      } else if (posterExportPreset === '1080x1920') {
        baseW = 1080
        baseH = 1920
      } else if (posterExportPreset === '1080x1080') {
        baseW = 1080
        baseH = 1080
      } else if (posterExportPreset === 'original') {
        if (baseDrawable && 'naturalWidth' in baseDrawable && baseDrawable.naturalWidth > 0 && baseDrawable.naturalHeight > 0) {
          baseW = baseDrawable.naturalWidth
          baseH = baseDrawable.naturalHeight
        }
      } else if (posterExportPreset === 'custom') {
        baseW = Math.max(64, Math.min(4096, Math.round(Number(posterExportWidth) || 1280)))
        baseH = Math.max(64, Math.min(4096, Math.round(Number(posterExportHeight) || 720)))
      }
      const scale = Math.max(1, Math.min(3, Number(posterExportScale) || 1))
      const targetW = Math.max(64, Math.min(4096, Math.round(baseW * scale)))
      const targetH = Math.max(64, Math.min(4096, Math.round(baseH * scale)))
      await renderPosterToSize(baseDrawable, logoDrawables, sortedLayers, targetW, targetH, editingPosterNode.id)
      setNotice(`${t('已导出合成海报 PNG')}: poster-${editingPosterNode.id}-${targetW}x${targetH}.png`)
    } catch (err) {
      setPosterModalError(err)
    } finally {
      setExportingPng(false)
    }
  }

  const handleDownloadExportJson = () => {
    if (!exportPkg) return
    const payload = new Blob([JSON.stringify(exportPkg, null, 2)], { type: 'application/json' })
    downloadBlob(payload, `canvas-${exportPkg.board.id}-layers.json`)
    setNotice(`${t('已下载分层设计包 JSON')}: canvas-${exportPkg.board.id}-layers.json`)
  }

  const boardImageCandidates = useMemo(
    () =>
      backendNodes
        .filter((n) => n.node_type === 'image_artboard')
        .map((n) => ({
          label: `${n.title} (${String(n.data_json?.asset_url ?? n.data_json?.image_url ?? '')})`,
          value: String(n.data_json?.asset_url ?? n.data_json?.image_url ?? '').trim(),
        }))
        .filter((item) => isRenderableMediaUrl(item.value)),
    [backendNodes],
  )

  return (
    <div className="studio-canvas-page">
      <div className="studio-canvas-topbar">
        <div className="studio-canvas-topbar-group">
          <StudioSelect
            value={activeBoardId}
            aria-label={t('选择画板')}
            placeholder={boardsLoaded ? t('暂无画板，请先新建') : t('加载画板中…')}
            options={boards.map((b) => ({ label: b.title, value: b.id }))}
            onChange={(id) => {
              setSelectedEdgeIds(new Set())
              setKeyboardSource(null)
              setActiveBoardId(id)
              if (requestedBoardId) {
                setSearchParams({ boardId: id }, { replace: true })
              }
              void loadSnapshot(id)
            }}
          />
          <StudioInput
            value={newBoardTitle}
            onChange={setNewBoardTitle}
            placeholder={t('输入新画板名称')}
            aria-label={t('输入新画板名称')}
          />
          <StudioButton size="small" variant="primary" loading={busy} onClick={() => void handleCreateBoard()}>
            {t('新建画板')}
          </StudioButton>
          {activeBoardId && (
            <>
              <StudioButton
                size="small"
                disabled={busy}
                onClick={() => {
                  const cur = boards.find((b) => b.id === activeBoardId)
                  setRenameTitle(cur?.title ?? '')
                  setRenameOpen(true)
                }}
              >
                {t('重命名')}
              </StudioButton>
              <StudioButton size="small" disabled={busy} onClick={() => void handleDuplicateBoard()}>
                {t('复制画板')}
              </StudioButton>
              <StudioButton
                size="small"
                variant="danger"
                disabled={busy}
                onClick={() => setDeleteConfirmOpen(true)}
              >
                {t('删除画板')}
              </StudioButton>
            </>
          )}
        </div>

        <div className="studio-canvas-topbar-group">
          <StudioButton size="small" disabled={undoStack.length === 0} onClick={handleUndoCanvas}>
            {t('撤销')}
          </StudioButton>
          <StudioButton size="small" disabled={redoStack.length === 0} onClick={handleRedoCanvas}>
            {t('重做')}
          </StudioButton>
          <StudioButton size="small" onClick={() => setComposerOpen((v) => !v)}>
            {composerOpen ? t('收起生成栏') : t('展开生成栏')}
          </StudioButton>
          <StudioButton
            size="small"
            loading={exportingZip}
            disabled={!activeBoardId}
            onClick={() => void handleExportLayeredZip()}
          >
            {t('导出分层 ZIP')}
          </StudioButton>
          <StudioButton size="small" variant="primary" disabled={!activeBoardId} onClick={() => void handleExportPackage()}>
            {t('导出分层设计包')}
          </StudioButton>
        </div>
      </div>

      {error ? <StudioError error={error} /> : null}
      {notice && (
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <StudioTag tone="success">{notice}</StudioTag>
        </div>
      )}

      {composerOpen && (
        <div className="studio-canvas-composer">
          <div className="studio-canvas-composer-prompt">
            <div className="studio-canvas-composer-head">
              <label htmlFor="canvas-multi-prompt" className="studio-canvas-composer-label">
                {t('多模型并发生成提示词')}
              </label>
              <StudioTag tone={activeCompareSlots.length > 0 ? 'success' : 'default'}>
                {`${t('已选模型')}: ${activeCompareSlots.length}`}
              </StudioTag>
            </div>
            <StudioTextArea
              id="canvas-multi-prompt"
              rows={3}
              value={prompt}
              onChange={setPrompt}
              placeholder={t('描述画面主体、光影与品牌构图，将在下方画布同时输出 1 至 4 组模型结果')}
            />
          </div>

          <div className="studio-canvas-composer-controls">
            <div className="studio-canvas-composer-head">
              <span className="studio-canvas-composer-label">{t('并行对比模型槽位')}</span>
            </div>
            <div className="studio-canvas-slot-pills">
              {imageSlots.length === 0 && slotsLoaded ? (
                <StudioTag tone="warning">{t('未绑定生图模型槽位')}</StudioTag>
              ) : (
                imageSlots.map((slot) => {
                  const code = slot.binding.slot_code
                  const bound = isSlotBound(slot)
                  const active = selectedSlots.includes(code)
                  const label = slot.model_code
                    ? `${slot.binding.display_name || code} · ${slot.model_code}`
                    : slot.binding.display_name || code
                  return (
                    <StudioButton
                      key={code}
                      size="small"
                      disabled={!bound}
                      variant={active ? 'primary' : 'default'}
                      active={active}
                      onClick={() => handleToggleSlot(code)}
                    >
                      {bound ? label : `${label} (${t('未绑定')})`}
                    </StudioButton>
                  )
                })
              )}
            </div>
            {capabilityConflict && <StudioTag tone="error">{capabilityConflict}</StudioTag>}
            <div className="studio-canvas-composer-footer">
              <div className="studio-canvas-composer-params">
                <StudioSelect
                  value={aspectRatio}
                  aria-label={t('画幅比例')}
                  options={commonAspectRatios.map((r) => ({ label: r, value: r }))}
                  onChange={setAspectRatio}
                />
                <StudioSelect
                  value={resolution}
                  aria-label={t('输出分辨率')}
                  options={commonResolutions.map((r) => ({ label: r.toUpperCase(), value: r }))}
                  onChange={setResolution}
                />
                {activeCompareSlots.length > 0 && (
                  <StudioTag>
                    {commonMaxRefImages > 0
                      ? `${t('参考图上限')}: ${connectedRefUrls.length}/${commonMaxRefImages}`
                      : t('当前模型不支持参考图')}
                  </StudioTag>
                )}
              </div>
              <StudioButton
                size="small"
                variant="primary"
                loading={busy}
                disabled={!activeBoardId || !prompt.trim() || Boolean(capabilityConflict) || activeCompareSlots.length === 0}
                onClick={() => void handleGenerateMultiModel()}
              >
                {t('并发生成对比')}
              </StudioButton>
            </div>
          </div>
        </div>
      )}

      <div
        className={`studio-canvas-stage${dropActive ? ' is-drop-active' : ''}`}
        data-testid="canvas-drop-zone"
        onDragOver={handleDragOver}
        onDragLeave={() => setDropActive(false)}
        onDrop={(e) => void handleDrop(e)}
      >
        {!boardsLoaded ? (
          <div style={{ padding: 48 }}>
            <StudioSkeleton shape="card" rows={4} />
          </div>
        ) : !activeBoardId ? (
          <div style={{ padding: 48 }}>
            <StudioEmpty
              title={t('暂无画板')}
              description={t('在上方输入名称创建一个无限设计画板，或从左侧资产抽屉直接拖入资产')}
              action={
                <StudioButton variant="primary" loading={busy} onClick={() => void handleCreateBoard(t('默认创作画板'))}>
                  {t('新建默认画板')}
                </StudioButton>
              }
            />
          </div>
        ) : (
          <>
            <CanvasPortContext.Provider value={portControls}>
              <ReactFlow
                key={activeBoardId}
                colorMode={appearance}
                nodes={flowNodes}
                edges={flowEdges}
                nodeTypes={canvasNodeTypes}
                onInit={(inst) => {
                  rfInstanceRef.current = inst
                }}
                onNodesChange={handleNodesChange}
                onEdgesChange={handleEdgesChange}
                deleteKeyCode={['Backspace', 'Delete']}
                onNodeDragStop={handleNodeDragStop}
                onConnect={(connection) => {
                  setKeyboardSource(null)
                  void handleConnect(connection)
                }}
                isValidConnection={canConnect}
                onPaneClick={() => setKeyboardSource(null)}
                fitView
              >
                <Panel position="top-left" className="studio-canvas-connection-tools">
                  <StudioSelect
                    value={edgeKind}
                    aria-label={t('参考连线类型')}
                    options={[
                      { label: t('角色参考连线'), value: 'character_ref' },
                      { label: t('风格参考连线'), value: 'style_ref' },
                      { label: t('构图参考连线'), value: 'composition_ref' },
                      { label: t('Comfy 输入连线'), value: 'comfy_input' },
                    ]}
                    onChange={(val) => setEdgeKind(val as CanvasEdgeKind)}
                  />
                  <span role="status">{sourcePort ? t('请选择另一个节点的输入端口') : t('拖动节点端口连线')}</span>
                  {sourcePort && <StudioButton size="small" onClick={portControls.cancel}>{t('取消连线')}</StudioButton>}
                  {selectedEdges.length > 0 && (
                    <StudioButton size="small" variant="danger"
                      onClick={() => selectedEdges.forEach((edge) => void handleDeleteEdge(edge.id))}>
                      {t('删除所选连线')}
                    </StudioButton>
                  )}
                </Panel>
                <Background color={appearance === 'dark' ? '#323438' : '#b8bec9'} gap={20} size={1.5} />
                <Controls />
                <MiniMap
                  bgColor={appearance === 'dark' ? '#151516' : '#f4f4f6'}
                  maskColor={appearance === 'dark' ? 'rgba(14, 14, 15, 0.72)' : 'rgba(250, 250, 251, 0.72)'}
                  nodeColor={appearance === 'dark' ? '#1F8362' : '#186A4E'}
                />
              </ReactFlow>
            </CanvasPortContext.Provider>
            <div className="studio-canvas-quick-dock" data-testid="canvas-quick-add-dock">
              <StudioButton size="small" onClick={() => void handleAddNode('prompt_generator')}>
                {`+ ${t('提示词节点')}`}
              </StudioButton>
              <StudioButton size="small" onClick={() => void handleAddNode('image_artboard')}>
                {`+ ${t('图像画板')}`}
              </StudioButton>
              <StudioButton size="small" onClick={() => void handleAddNode('poster_composer')}>
                {`+ ${t('海报分层合成')}`}
              </StudioButton>
              <StudioButton size="small" onClick={() => void handleAddNode('comfy_app')}>
                {`+ ${t('ComfyUI 应用')}`}
              </StudioButton>
              <StudioButton size="small" onClick={() => void handleAddNode('sticky_note')}>
                {`+ ${t('便签')}`}
              </StudioButton>
            </div>
          </>
        )}
      </div>

      {editingPosterNode && (
        <StudioDialog
          title={t('海报非破坏性分层编辑器')}
          onClose={() => {
            setPosterModalError(null)
            setEditingPosterNode(null)
          }}
          busy={busy}
          width={680}
        >
          <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            {posterModalError ? <StudioError error={posterModalError} /> : null}
            {isLegacyS3Url(draftPosterBaseUrl) ? (
              <StudioTag tone="warning">
                {`${t('旧版占位地址不可直接渲染，请先选择或填写有效底图')}: ${draftPosterBaseUrl}`}
              </StudioTag>
            ) : (
              <StudioTag tone="success">
                {`${t('已锁定原始底图（不破坏像素）')}: ${draftPosterBaseUrl || t('未设置')}`}
              </StudioTag>
            )}
            {boardImageCandidates.length > 0 && (
              <StudioField label={t('从当前画板选择底图')}>
                {(props) => (
                  <StudioSelect
                    id={props.id}
                    value={boardImageCandidates.some((c) => c.value === draftPosterBaseUrl) ? draftPosterBaseUrl : ''}
                    placeholder={t('选择画板已有图像作为底图')}
                    options={boardImageCandidates}
                    onChange={setDraftPosterBaseUrl}
                  />
                )}
              </StudioField>
            )}
            <StudioField label={t('海报底图地址')}>
              {(props) => (
                <StudioInput
                  {...props}
                  value={draftPosterBaseUrl}
                  placeholder={t('上传本地文件或粘贴媒体链接')}
                  onChange={setDraftPosterBaseUrl}
                />
              )}
            </StudioField>
            {draftLayers.map((layer, index) => (
              <div
                key={layer.id}
                style={{
                  display: 'grid',
                  gridTemplateColumns: '76px 1fr 90px 100px auto 64px auto',
                  gap: 8,
                  alignItems: 'center',
                }}
              >
                <StudioTag>{layer.kind}</StudioTag>
                {layer.kind === 'logo' ? (
                  <StudioInput
                    value={layer.asset_url ?? ''}
                    placeholder={t('上传本地文件或粘贴媒体链接')}
                    aria-label={`${t('Logo 地址')} ${index + 1}`}
                    onChange={(val) =>
                      setDraftLayers((prev) =>
                        prev.map((item) => (item.id === layer.id ? { ...item, asset_url: val } : item)),
                      )
                    }
                  />
                ) : (
                  <StudioInput
                    value={layer.text ?? ''}
                    aria-label={`${t('图层文字')} ${index + 1}`}
                    onChange={(val) =>
                      setDraftLayers((prev) =>
                        prev.map((item) => (item.id === layer.id ? { ...item, text: val } : item)),
                      )
                    }
                  />
                )}
                <StudioInput
                  type="number"
                  value={String(layer.kind === 'logo' ? layer.width : layer.font_size ?? 24)}
                  aria-label={layer.kind === 'logo' ? t('宽度') : t('字号')}
                  onChange={(val) =>
                    setDraftLayers((prev) =>
                      prev.map((item) =>
                        item.id === layer.id
                          ? layer.kind === 'logo'
                            ? { ...item, width: Number(val) || 160 }
                            : { ...item, font_size: Number(val) || 24 }
                          : item,
                      ),
                    )
                  }
                />
                <StudioInput
                  value={layer.kind === 'logo' ? String(layer.height || 64) : layer.color ?? '#ffffff'}
                  aria-label={layer.kind === 'logo' ? t('高度') : t('颜色')}
                  onChange={(val) =>
                    setDraftLayers((prev) =>
                      prev.map((item) =>
                        item.id === layer.id
                          ? layer.kind === 'logo'
                            ? { ...item, height: Number(val) || 64 }
                            : { ...item, color: val }
                          : item,
                      ),
                    )
                  }
                />
                <StudioButton
                  size="small"
                  variant={layer.hidden ? 'default' : 'text'}
                  onClick={() =>
                    setDraftLayers((prev) =>
                      prev.map((item) => (item.id === layer.id ? { ...item, hidden: !item.hidden } : item)),
                    )
                  }
                >
                  {layer.hidden ? t('显示') : t('隐藏')}
                </StudioButton>
                <div style={{ width: 64 }}>
                  <StudioInput
                    type="number"
                    aria-label={`${t('透明度')} ${index + 1}`}
                    value={String(layer.opacity ?? 1)}
                    onChange={(val) =>
                      setDraftLayers((prev) =>
                        prev.map((item) =>
                          item.id === layer.id
                            ? { ...item, opacity: Math.max(0, Math.min(1, Number(val))) }
                            : item,
                        ),
                      )
                    }
                  />
                </div>
                <StudioButton
                  size="small"
                  variant="danger"
                  disabled={layer.locked}
                  onClick={() => setDraftLayers((prev) => prev.filter((item) => item.id !== layer.id))}
                >
                  {t('删除')}
                </StudioButton>
              </div>
            ))}
            <div style={{ display: 'flex', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8, marginTop: 8 }}>
              <div style={{ display: 'flex', gap: 8 }}>
                <StudioButton
                  onClick={() =>
                    setDraftLayers((prev) => [
                      ...prev,
                      {
                        id: `layer_${Date.now()}`,
                        kind: 'text',
                        text: t('新增海报文案层'),
                        x: 48,
                        y: 48 + prev.length * 44,
                        width: 280,
                        height: 48,
                        font_size: 28,
                        color: '#ffffff',
                        locked: false,
                        z_index: prev.length + 1,
                      },
                    ])
                  }
                >
                  {t('新增文字图层')}
                </StudioButton>
                <StudioButton
                  onClick={() =>
                    setDraftLayers((prev) => [
                      ...prev,
                      {
                        id: `logo_${Date.now()}`,
                        kind: 'logo',
                        asset_url: boardImageCandidates[0]?.value ?? '',
                        x: 48,
                        y: 48,
                        width: 160,
                        height: 64,
                        locked: false,
                        z_index: prev.length + 1,
                      },
                    ])
                  }
                >
                  {t('新增 Logo 图层')}
                </StudioButton>
              </div>
              <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
                <div style={{ width: 138 }}>
                  <StudioSelect
                    size="small"
                    aria-label={t('导出尺寸')}
                    value={posterExportPreset}
                    onChange={setPosterExportPreset}
                    options={[
                      { label: '1280×720 (HD)', value: '1280x720' },
                      { label: '1920×1080 (FHD)', value: '1920x1080' },
                      { label: '1080×1920 (竖屏)', value: '1080x1920' },
                      { label: '1080×1080 (方图)', value: '1080x1080' },
                      { label: t('原始尺寸'), value: 'original' },
                      { label: t('自定义尺寸'), value: 'custom' },
                    ]}
                  />
                </div>
                {posterExportPreset === 'custom' && (
                  <>
                    <div style={{ width: 84 }}>
                      <StudioInput
                        type="number"
                        aria-label={t('导出宽度')}
                        value={posterExportWidth}
                        onChange={setPosterExportWidth}
                      />
                    </div>
                    <div style={{ width: 84 }}>
                      <StudioInput
                        type="number"
                        aria-label={t('导出高度')}
                        value={posterExportHeight}
                        onChange={setPosterExportHeight}
                      />
                    </div>
                  </>
                )}
                <div style={{ width: 72 }}>
                  <StudioSelect
                    size="small"
                    aria-label={t('导出倍率')}
                    value={posterExportScale}
                    onChange={setPosterExportScale}
                    options={[
                      { label: '1x', value: '1' },
                      { label: '2x', value: '2' },
                      { label: '3x', value: '3' },
                    ]}
                  />
                </div>
                <StudioButton onClick={() => void handleExportMultiSizePosters()} loading={exportingPng}>
                  {t('多尺寸导出')}
                </StudioButton>
                <StudioButton onClick={() => void handleDownloadPosterPng()} loading={exportingPng}>
                  {t('下载合成 PNG')}
                </StudioButton>
                <StudioButton variant="primary" loading={busy} onClick={() => void handleSavePosterLayers()}>
                  {t('保存图层结构')}
                </StudioButton>
              </div>
            </div>
          </div>
        </StudioDialog>
      )}

      {inpaintingNode && (
        <MaskInpaintModal
          nodeTitle={inpaintingNode.title || inpaintingNode.id}
          imageUrl={resolveMediaUrl(
            String(inpaintingNode.data_json?.asset_url || inpaintingNode.data_json?.image_url || inpaintingNode.data_json?.original_asset_url || ''),
          )}
          defaultPrompt={prompt}
          busy={busy}
          error={inpaintError}
          onClose={() => {
            setInpaintError(null)
            setInpaintingNode(null)
          }}
          onSubmit={handleSubmitMaskInpaint}
        />
      )}

      {exportPkg && (
        <StudioDialog title={t('分层设计包导出预览')} onClose={() => setExportPkg(null)}>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8 }}>
              <StudioTag tone="success">
                {`${exportPkg.format_version} · ${exportPkg.nodes.length} ${t('节点')} · ${exportPkg.edges.length} ${t('连线')}`}
              </StudioTag>
              <StudioButton size="small" variant="primary" onClick={handleDownloadExportJson}>
                {t('下载分层 JSON')}
              </StudioButton>
            </div>
            <pre className="studio-mono" style={{ maxHeight: 320, overflow: 'auto', fontSize: 12 }}>
              {JSON.stringify(exportPkg, null, 2)}
            </pre>
          </div>
        </StudioDialog>
      )}

      {renameOpen && (
        <StudioDialog
          title={t('重命名画板')}
          onClose={() => setRenameOpen(false)}
          busy={busy}
          width={440}
        >
          <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <StudioField label={t('画板名称')}>
              {(props) => (
                <StudioInput
                  {...props}
                  value={renameTitle}
                  onChange={setRenameTitle}
                  placeholder={t('输入新的画板名称')}
                />
              )}
            </StudioField>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <StudioButton size="small" disabled={busy} onClick={() => setRenameOpen(false)}>
                {t('取消')}
              </StudioButton>
              <StudioButton
                size="small"
                variant="primary"
                loading={busy}
                disabled={!renameTitle.trim()}
                onClick={() => void handleRenameBoard()}
              >
                {t('保存')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}

      {deleteConfirmOpen && (
        <ConfirmDialog
          title={t('确认删除画板')}
          message={t('删除画板将同时清理其节点与连线数据且不可恢复，是否继续？')}
          confirmLabel={t('确认删除')}
          cancelLabel={t('取消')}
          busy={busy}
          onConfirm={() => void handleDeleteBoard()}
          onCancel={() => setDeleteConfirmOpen(false)}
        />
      )}
    </div>
  )
}
