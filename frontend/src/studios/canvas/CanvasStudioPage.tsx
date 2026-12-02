import {
  Background,
  Controls,
  MiniMap,
  ReactFlow,
  type Connection,
  type Edge,
  type NodeChange,
  applyNodeChanges,
} from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import { useOutletContext, useSearchParams } from 'react-router-dom'
import { STUDIO_ASSET_DRAG_MIME, type StudioAssetItem } from '../../asset-drawer/AssetDrawer'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioDialog } from '../../design-system/components/StudioDialog'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../../design-system/components/StudioInput'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useStudioTheme } from '../../design-system/themeContext'
import { useI18n } from '../../i18n'
import {
  createCanvasBoard,
  createCanvasEdge,
  createCanvasNode,
  deleteCanvasEdge,
  deleteCanvasNode,
  exportCanvasBoardPackage,
  generateCanvasMultiModel,
  getCanvasBoardSnapshot,
  listCanvasBoards,
  replacePosterLayers,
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
import './canvas.css'

const canvasNodeTypes = {
  prompt_generator: PromptGeneratorNode,
  image_artboard: ImageArtboardNode,
  poster_composer: PosterComposerNode,
  comfy_app: ComfyAppNode,
  sticky_note: StickyNoteNode,
}

const COMPARE_SLOTS = [
  { slot_code: 'canvas.image_fast', label: 'Flux / SDXL' },
  { slot_code: 'canvas.image_hq', label: 'Seedream 3.0' },
  { slot_code: 'canvas.image_inpaint', label: 'Inpaint / Edit' },
  { slot_code: 'canvas.image_cutout', label: 'Cutout' },
]

export function CanvasStudioPage() {
  const { t } = useI18n()
  const { appearance } = useStudioTheme()
  const [searchParams, setSearchParams] = useSearchParams()
  const requestedBoardId = searchParams.get('boardId') ?? ''
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string; name?: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [boards, setBoards] = useState<CanvasBoard[]>([])
  const [activeBoardId, setActiveBoardId] = useState<string>('')
  const [newBoardTitle, setNewBoardTitle] = useState('')
  const [backendNodes, setBackendNodes] = useState<CanvasNode[]>([])
  const [flowNodes, setFlowNodes] = useState<CanvasFlowNode[]>([])
  const [backendEdges, setBackendEdges] = useState<CanvasEdge[]>([])
  const [error, setError] = useState<unknown>(null)
  const [notice, setNotice] = useState<string>('')
  const [busy, setBusy] = useState(false)
  const [dropActive, setDropActive] = useState(false)

  // Multi-model compare state (1-4 concurrent models)
  const [prompt, setPrompt] = useState('')
  const [aspectRatio, setAspectRatio] = useState('16:9')
  const [resolution, setResolution] = useState('1k')
  const [selectedSlots, setSelectedSlots] = useState<string[]>([
    'canvas.image_fast',
    'canvas.image_hq',
  ])
  const [edgeKind, setEdgeKind] = useState<CanvasEdgeKind>('character_ref')
  const [sourceNodeId, setSourceNodeId] = useState('')
  const [targetNodeId, setTargetNodeId] = useState('')

  // Poster non-destructive layer editor state
  const [editingPosterNode, setEditingPosterNode] = useState<CanvasNode | null>(null)
  const [draftLayers, setDraftLayers] = useState<PosterLayer[]>([])
  const [exportPkg, setExportPkg] = useState<LayeredExportPackage | null>(null)
  const [inpaintingNode, setInpaintingNode] = useState<CanvasNode | null>(null)
  const nodesRef = useRef<CanvasNode[]>([])
  const activeBoardIdRef = useRef<string>('')
  activeBoardIdRef.current = activeBoardId

  const handleTriggerInpaint = useCallback(
    async (nodeId: string, mode: 'inpaint' | 'cutout') => {
      const boardId = activeBoardIdRef.current
      if (!boardId) return
      if (mode === 'inpaint') {
        const target = nodesRef.current.find((n) => n.id === nodeId)
        setInpaintingNode(target ?? ({ id: nodeId, title: nodeId } as CanvasNode))
        return
      }
      setError(null)
      try {
        const res = await triggerCanvasInpaintOrCutout(boardId, nodeId, {
          mode,
          prompt: '',
        })
        setNotice(`${t('已提交局部处理任务')}: ${res.task_id}`)
      } catch (err) {
        setError(err)
      }
    },
    [t],
  )

  const handleSubmitMaskInpaint = async (input: { prompt: string; maskData: string }) => {
    if (!activeBoardId || !inpaintingNode) return
    setBusy(true)
    setError(null)
    try {
      const res = await triggerCanvasInpaintOrCutout(activeBoardId, inpaintingNode.id, {
        mode: 'inpaint',
        prompt: input.prompt,
        mask_data: input.maskData,
      })
      setNotice(`${t('已提交局部处理任务')}: ${res.task_id}`)
      setInpaintingNode(null)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleOpenLayerEditor = useCallback(
    (nodeId: string) => {
      const target = nodesRef.current.find((n) => n.id === nodeId)
      if (!target) return
      const rawLayers = Array.isArray(target.data_json?.layers)
        ? (target.data_json.layers as PosterLayer[])
        : []
      setEditingPosterNode(target)
      setDraftLayers(rawLayers.map((l) => ({ ...l })))
    },
    [],
  )

  const handleDeleteNode = useCallback(
    async (nodeId: string) => {
      const boardId = activeBoardIdRef.current
      if (!boardId) return
      setError(null)
      try {
        await deleteCanvasNode(boardId, nodeId)
        setBackendNodes((prev) => {
          const next = prev.filter((n) => n.id !== nodeId)
          nodesRef.current = next
          return next
        })
        setFlowNodes((prev) => prev.filter((n) => n.id !== nodeId))
        setBackendEdges((prev) =>
          prev.filter((e) => e.source_node_id !== nodeId && e.target_node_id !== nodeId),
        )
      } catch (err) {
        setError(err)
      }
    },
    [],
  )

  const handleUpdateNodeData = useCallback(
    async (nodeId: string, patch: Record<string, unknown>) => {
      const boardId = activeBoardIdRef.current
      const target = nodesRef.current.find((n) => n.id === nodeId)
      if (!boardId || !target) return
      setError(null)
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
    },
    [],
  )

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
            onOpenLayerEditor: handleOpenLayerEditor,
            onDeleteNode: handleDeleteNode,
            onUpdateNodeData: handleUpdateNodeData,
          },
        })),
      )
    },
    [handleDeleteNode, handleOpenLayerEditor, handleTriggerInpaint, handleUpdateNodeData],
  )

  const loadSnapshot = useCallback(
    async (boardId: string) => {
      if (!boardId) {
        syncFlowNodes([])
        setBackendEdges([])
        return
      }
      setError(null)
      try {
        const snap = await getCanvasBoardSnapshot(boardId)
        syncFlowNodes(snap.nodes ?? [])
        setBackendEdges(snap.edges ?? [])
      } catch (err) {
        setError(err)
      }
    },
    [syncFlowNodes],
  )

  useEffect(() => {
    let active = true
    setError(null)
    listCanvasBoards(workspaceId)
      .then((items) => {
        if (!active) return
        setBoards(items)
        const matched = requestedBoardId ? items.find((item) => item.id === requestedBoardId) : undefined
        const nextId = matched?.id ?? items[0]?.id ?? ''
        setActiveBoardId(nextId)
        if (nextId) {
          void loadSnapshot(nextId)
        } else {
          syncFlowNodes([])
          setBackendEdges([])
        }
      })
      .catch((err) => {
        if (active) setError(err)
      })
    return () => {
      active = false
    }
  }, [loadSnapshot, requestedBoardId, syncFlowNodes, workspaceId])

  const flowEdges = useMemo<Edge[]>(
    () =>
      backendEdges.map((edge) => ({
        id: edge.id,
        source: edge.source_node_id,
        target: edge.target_node_id,
        label: edge.label || edge.edge_kind,
        animated: true,
        style: { stroke: 'var(--studio-accent)', strokeWidth: 2 },
        labelStyle: { fill: 'var(--studio-ink)', fontSize: 11, fontWeight: 600 },
        labelBgStyle: { fill: 'var(--studio-surface-2)' },
      })),
    [backendEdges],
  )

  const handleQuickConnect = async () => {
    if (!activeBoardId || !sourceNodeId || !targetNodeId || sourceNodeId === targetNodeId) return
    setError(null)
    try {
      const edge = await createCanvasEdge(activeBoardId, {
        source_node_id: sourceNodeId,
        target_node_id: targetNodeId,
        edge_kind: edgeKind,
      })
      setBackendEdges((prev) => [...prev, edge])
      setNotice(`${t('已创建节点连线')}: ${edge.edge_kind}`)
    } catch (err) {
      setError(err)
    }
  }

  const handleDeleteEdge = async (edgeId: string) => {
    if (!activeBoardId) return
    setError(null)
    try {
      await deleteCanvasEdge(activeBoardId, edgeId)
      setBackendEdges((prev) => prev.filter((e) => e.id !== edgeId))
    } catch (err) {
      setError(err)
    }
  }

  const handleCreateBoard = async (customTitle?: string) => {
    const title = (customTitle ?? newBoardTitle).trim() || `${t('默认画板')} ${boards.length + 1}`
    setBusy(true)
    setError(null)
    try {
      const created = await createCanvasBoard({ workspace_id: workspaceId, title })
      setBoards((prev) => [created, ...prev])
      setActiveBoardId(created.id)
      if (!customTitle) setNewBoardTitle('')
      if (requestedBoardId) {
        setSearchParams({ boardId: created.id }, { replace: true })
      }
      await loadSnapshot(created.id)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleAddNode = async (nodeType: CanvasNodeType) => {
    if (!activeBoardId) return
    setError(null)
    const offset = backendNodes.length * 40
    const defaultData: Record<string, unknown> =
      nodeType === 'poster_composer'
        ? {
            original_asset_url: 's3://studio/assets/poster-base-default.png',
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
        pos_x: 80 + offset,
        pos_y: 80 + (offset % 160),
        data_json: defaultData,
      })
      syncFlowNodes([...backendNodes, created])
    } catch (err) {
      setError(err)
    }
  }

  const handleToggleSlot = (slotCode: string) => {
    setSelectedSlots((prev) => {
      if (prev.includes(slotCode)) {
        return prev.length > 1 ? prev.filter((item) => item !== slotCode) : prev
      }
      if (prev.length >= 4) return prev
      return [...prev, slotCode]
    })
  }

  const handleGenerateMultiModel = async () => {
    if (!activeBoardId || !prompt.trim()) return
    setBusy(true)
    setError(null)
    try {
      const promptNode = backendNodes.find((n) => n.node_type === 'prompt_generator')
      const targets = selectedSlots.map((slotCode) => {
        const meta = COMPARE_SLOTS.find((s) => s.slot_code === slotCode)
        return { slot_code: slotCode, label: meta?.label ?? slotCode }
      })
      const result = await generateCanvasMultiModel(activeBoardId, {
        source_node_id: promptNode?.id,
        prompt: prompt.trim(),
        aspect_ratio: aspectRatio,
        resolution,
        targets,
      })
      syncFlowNodes([...backendNodes, ...(result.nodes ?? [])])
      setBackendEdges((prev) => [...prev, ...(result.edges ?? [])])
      setNotice(`${t('已并发下发模型对比任务')}: ${(result.task_ids ?? []).length}`)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleNodesChange = useCallback((changes: NodeChange<CanvasFlowNode>[]) => {
    setFlowNodes((nds) => applyNodeChanges(changes, nds))
  }, [])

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

  const handleConnect = useCallback(
    async (connection: Connection) => {
      if (!activeBoardId || !connection.source || !connection.target) return
      try {
        const edge = await createCanvasEdge(activeBoardId, {
          source_node_id: connection.source,
          target_node_id: connection.target,
          edge_kind: edgeKind,
        })
        setBackendEdges((prev) => [...prev, edge])
      } catch (err) {
        setError(err)
      }
    },
    [activeBoardId, edgeKind],
  )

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
      const rect = event.currentTarget.getBoundingClientRect()
      const posX = Math.max(40, Math.round(event.clientX - rect.left))
      const posY = Math.max(40, Math.round(event.clientY - rect.top))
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
      setNotice(`${t('已从右侧资产抽屉拖入画布')}: ${asset.name}`)
    } catch (err) {
      setError(err)
    }
  }

  const handleSavePosterLayers = async () => {
    if (!activeBoardId || !editingPosterNode) return
    setBusy(true)
    setError(null)
    try {
      const updated = await replacePosterLayers(activeBoardId, editingPosterNode.id, draftLayers)
      syncFlowNodes(backendNodes.map((n) => (n.id === updated.id ? updated : n)))
      setEditingPosterNode(null)
    } catch (err) {
      setError(err)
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

  const handleDownloadPosterPng = () => {
    if (!editingPosterNode) return
    const offscreen = document.createElement('canvas')
    offscreen.width = 1280
    offscreen.height = 720
    const ctx = offscreen.getContext('2d')
    if (ctx) {
      ctx.fillStyle = '#0f172a'
      ctx.fillRect(0, 0, offscreen.width, offscreen.height)
      ctx.fillStyle = '#1e293b'
      ctx.fillRect(32, 32, offscreen.width - 64, offscreen.height - 64)
      for (const layer of [...draftLayers].sort((a, b) => a.z_index - b.z_index)) {
        if (layer.text) {
          ctx.fillStyle = layer.color || '#ffffff'
          ctx.font = `600 ${layer.font_size || 28}px sans-serif`
          ctx.fillText(layer.text, layer.x || 48, (layer.y || 48) + (layer.font_size || 28))
        }
      }
      try {
        const dataUrl = offscreen.toDataURL('image/png')
        if (dataUrl) {
          downloadDataUrl(dataUrl, `poster-${editingPosterNode.id}.png`)
        }
      } catch {
        // jsdom without canvas backend ignores PNG encode error
      }
    }
    setNotice(`${t('已导出合成海报 PNG')}: poster-${editingPosterNode.id}.png`)
  }

  const handleDownloadExportJson = () => {
    if (!exportPkg) return
    const payload = new Blob([JSON.stringify(exportPkg, null, 2)], { type: 'application/json' })
    downloadBlob(payload, `canvas-${exportPkg.board.id}-layers.json`)
    setNotice(`${t('已下载分层设计包 JSON')}: canvas-${exportPkg.board.id}-layers.json`)
  }

  return (
    <div className="studio-canvas-page">
      <div className="studio-canvas-topbar">
        <div className="studio-canvas-topbar-group">
          <StudioSelect
            value={activeBoardId}
            aria-label={t('选择画板')}
            placeholder={t('暂无画板，请先新建')}
            options={boards.map((b) => ({ label: b.title, value: b.id }))}
            onChange={(id) => {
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
          <StudioButton variant="primary" loading={busy} onClick={() => void handleCreateBoard()}>
            {t('新建画板')}
          </StudioButton>
        </div>

        <div className="studio-canvas-topbar-group">
          <StudioButton size="small" disabled={!activeBoardId} onClick={() => void handleAddNode('prompt_generator')}>
            {t('添加提示词节点')}
          </StudioButton>
          <StudioButton size="small" disabled={!activeBoardId} onClick={() => void handleAddNode('image_artboard')}>
            {t('添加图像画板')}
          </StudioButton>
          <StudioButton size="small" disabled={!activeBoardId} onClick={() => void handleAddNode('poster_composer')}>
            {t('添加海报合成节点')}
          </StudioButton>
          <StudioButton size="small" disabled={!activeBoardId} onClick={() => void handleAddNode('comfy_app')}>
            {t('添加 ComfyUI 节点')}
          </StudioButton>
          <StudioButton size="small" disabled={!activeBoardId} onClick={() => void handleAddNode('sticky_note')}>
            {t('添加便签')}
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

      <div className="studio-canvas-composer">
        <StudioField label={t('多模型并发生成提示词')}>
          {(props) => (
            <StudioTextArea
              {...props}
              rows={2}
              value={prompt}
              onChange={setPrompt}
              placeholder={t('描述画面主体、光影与品牌构图，将在下方画布同时输出 1 至 4 组模型结果')}
            />
          )}
        </StudioField>

        <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
          <div className="studio-canvas-slot-pills">
            {COMPARE_SLOTS.map((slot) => {
              const active = selectedSlots.includes(slot.slot_code)
              return (
                <StudioButton
                  key={slot.slot_code}
                  size="small"
                  variant={active ? 'primary' : 'default'}
                  active={active}
                  onClick={() => handleToggleSlot(slot.slot_code)}
                >
                  {slot.label}
                </StudioButton>
              )
            })}
          </div>
          <div className="studio-canvas-topbar-group">
            <StudioSelect
              value={aspectRatio}
              aria-label={t('画幅比例')}
              options={[
                { label: '16:9', value: '16:9' },
                { label: '1:1', value: '1:1' },
                { label: '9:16', value: '9:16' },
                { label: '4:3', value: '4:3' },
              ]}
              onChange={setAspectRatio}
            />
            <StudioSelect
              value={resolution}
              aria-label={t('输出分辨率')}
              options={[
                { label: '1K', value: '1k' },
                { label: '2K', value: '2k' },
              ]}
              onChange={setResolution}
            />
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
          </div>
        </div>

        <StudioButton
          variant="primary"
          loading={busy}
          disabled={!activeBoardId || !prompt.trim()}
          onClick={() => void handleGenerateMultiModel()}
        >
          {t('并发生成对比')}
        </StudioButton>
      </div>

      {activeBoardId && (
        <div className="studio-canvas-wirebar" data-testid="canvas-wire-bar">
          <div className="studio-canvas-topbar-group">
            <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
              {t('节点连线')}
            </span>
            <StudioSelect
              size="small"
              aria-label={t('选择起点节点')}
              value={sourceNodeId}
              options={backendNodes.map((n) => ({ label: n.title || n.id, value: n.id }))}
              onChange={setSourceNodeId}
            />
            <span style={{ color: 'var(--studio-muted)' }}>→</span>
            <StudioSelect
              size="small"
              aria-label={t('选择目标节点')}
              value={targetNodeId}
              options={backendNodes.map((n) => ({ label: n.title || n.id, value: n.id }))}
              onChange={setTargetNodeId}
            />
            <StudioButton
              size="small"
              variant="primary"
              disabled={!sourceNodeId || !targetNodeId || sourceNodeId === targetNodeId}
              onClick={() => void handleQuickConnect()}
            >
              {t('连接节点')}
            </StudioButton>
          </div>
          {backendEdges.length > 0 && (
            <div className="studio-canvas-edge-list">
              {backendEdges.map((edge) => {
                const src = backendNodes.find((n) => n.id === edge.source_node_id)?.title || edge.source_node_id
                const tgt = backendNodes.find((n) => n.id === edge.target_node_id)?.title || edge.target_node_id
                return (
                  <StudioButton
                    key={edge.id}
                    size="small"
                    variant="text"
                    onClick={() => void handleDeleteEdge(edge.id)}
                  >
                    {`${src} → ${tgt} (${edge.edge_kind}) ×`}
                  </StudioButton>
                )
              })}
            </div>
          )}
        </div>
      )}

      <div
        className={`studio-canvas-stage${dropActive ? ' is-drop-active' : ''}`}
        data-testid="canvas-drop-zone"
        onDragOver={handleDragOver}
        onDragLeave={() => setDropActive(false)}
        onDrop={(e) => void handleDrop(e)}
      >
        {!activeBoardId ? (
          <div style={{ padding: 48 }}>
            <StudioEmpty
              title={t('暂无画板')}
              description={t('在上方输入名称创建一个无限设计画板，或从右侧资产抽屉直接拖入资产')}
              action={
                <StudioButton variant="primary" loading={busy} onClick={() => void handleCreateBoard(t('默认创作画板'))}>
                  {t('新建默认画板')}
                </StudioButton>
              }
            />
          </div>
        ) : (
          <>
            <ReactFlow
              colorMode={appearance}
              nodes={flowNodes}
              edges={flowEdges}
              nodeTypes={canvasNodeTypes}
              onNodesChange={handleNodesChange}
              onNodeDragStop={handleNodeDragStop}
              onConnect={handleConnect}
              fitView
            >
              <Background color={appearance === 'dark' ? '#2a2b2d' : '#d4d6db'} />
              <Controls />
              <MiniMap
                bgColor={appearance === 'dark' ? '#151516' : '#f4f4f6'}
                maskColor={appearance === 'dark' ? 'rgba(14, 14, 15, 0.72)' : 'rgba(250, 250, 251, 0.72)'}
                nodeColor={appearance === 'dark' ? '#5c68d4' : '#4a55c2'}
              />
            </ReactFlow>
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
          onClose={() => setEditingPosterNode(null)}
          busy={busy}
        >
          <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <StudioTag tone="success">
              {`${t('已锁定原始底图（不破坏像素）')}: ${String(editingPosterNode.data_json?.original_asset_url ?? 'N/A')}`}
            </StudioTag>
            {draftLayers.map((layer, index) => (
              <div
                key={layer.id}
                style={{
                  display: 'grid',
                  gridTemplateColumns: '1fr 90px 100px auto',
                  gap: 8,
                  alignItems: 'center',
                }}
              >
                <StudioInput
                  value={layer.text ?? ''}
                  aria-label={`${t('图层文字')} ${index + 1}`}
                  onChange={(val) =>
                    setDraftLayers((prev) =>
                      prev.map((item) => (item.id === layer.id ? { ...item, text: val } : item)),
                    )
                  }
                />
                <StudioInput
                  type="number"
                  value={String(layer.font_size ?? 24)}
                  aria-label={t('字号')}
                  onChange={(val) =>
                    setDraftLayers((prev) =>
                      prev.map((item) =>
                        item.id === layer.id ? { ...item, font_size: Number(val) || 24 } : item,
                      ),
                    )
                  }
                />
                <StudioInput
                  value={layer.color ?? '#ffffff'}
                  aria-label={t('颜色')}
                  onChange={(val) =>
                    setDraftLayers((prev) =>
                      prev.map((item) => (item.id === layer.id ? { ...item, color: val } : item)),
                    )
                  }
                />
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
            <div style={{ display: 'flex', justifyContent: 'space-between', marginTop: 8 }}>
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
              <div style={{ display: 'flex', gap: 8 }}>
                <StudioButton onClick={handleDownloadPosterPng}>{t('下载合成 PNG')}</StudioButton>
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
          imageUrl={String(
            inpaintingNode.data_json?.asset_url ?? inpaintingNode.data_json?.image_url ?? '',
          )}
          defaultPrompt={prompt}
          busy={busy}
          onClose={() => setInpaintingNode(null)}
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
    </div>
  )
}
