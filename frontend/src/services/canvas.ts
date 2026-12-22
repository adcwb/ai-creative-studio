import { baseURL, request } from '../api'

export type CanvasNodeType =
  | 'prompt_generator'
  | 'image_artboard'
  | 'poster_composer'
  | 'comfy_app'
  | 'sticky_note'

export type CanvasEdgeKind =
  | 'character_ref'
  | 'style_ref'
  | 'composition_ref'
  | 'generated_from'
  | 'comfy_input'
  | 'reference'

export interface CanvasBoard {
  id: string
  workspace_id: string
  owner_user_id: string
  dept_id: string
  group_id?: string | null
  title: string
  viewport_json: { x: number; y: number; zoom: number }
  created_at: string
  updated_at: string
}

export interface PosterLayer {
  id: string
  kind: 'text' | 'logo' | 'shape'
  text?: string
  asset_url?: string
  x: number
  y: number
  width: number
  height: number
  font_size?: number
  color?: string
  letter_spacing?: number
  line_height?: number
  opacity?: number
  hidden?: boolean
  locked: boolean
  z_index: number
}

export interface CanvasNode {
  id: string
  board_id: string
  node_type: CanvasNodeType
  title: string
  pos_x: number
  pos_y: number
  width: number
  height: number
  data_json: Record<string, unknown>
  locked: boolean
  created_at: string
  updated_at: string
}

export interface CanvasEdge {
  id: string
  board_id: string
  source_node_id: string
  target_node_id: string
  edge_kind: CanvasEdgeKind | string
  label?: string
  created_at: string
}

export interface CanvasBoardSnapshot {
  board: CanvasBoard
  nodes: CanvasNode[]
  edges: CanvasEdge[]
}

export interface ModelTargetInput {
  slot_code: string
  capability_id?: string | null
  label?: string
}

export interface MultiModelGenerateResult {
  task_ids: string[]
  nodes: CanvasNode[]
  edges: CanvasEdge[]
}

export interface LayeredExportPackage {
  format_version: string
  board: CanvasBoard
  nodes: CanvasNode[]
  edges: CanvasEdge[]
  exported_at: string
}

export async function listCanvasBoards(workspaceId: string): Promise<CanvasBoard[]> {
  const res = await request<{ items: CanvasBoard[] }>(
    `/canvas/boards?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export async function createCanvasBoard(input: {
  workspace_id: string
  title: string
}): Promise<CanvasBoard> {
  return request<CanvasBoard>('/canvas/boards', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function getCanvasBoardSnapshot(boardId: string): Promise<CanvasBoardSnapshot> {
  return request<CanvasBoardSnapshot>(`/canvas/boards/${encodeURIComponent(boardId)}`)
}

export async function createCanvasNode(
  boardId: string,
  input: {
    node_type: CanvasNodeType
    title?: string
    pos_x: number
    pos_y: number
    width?: number
    height?: number
    data_json?: Record<string, unknown>
  },
): Promise<CanvasNode> {
  return request<CanvasNode>(`/canvas/boards/${encodeURIComponent(boardId)}/nodes`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function updateCanvasNode(
  boardId: string,
  nodeId: string,
  input: {
    title?: string
    pos_x?: number
    pos_y?: number
    width?: number
    height?: number
    data_json?: Record<string, unknown>
    locked?: boolean
  },
): Promise<CanvasNode> {
  return request<CanvasNode>(
    `/canvas/boards/${encodeURIComponent(boardId)}/nodes/${encodeURIComponent(nodeId)}`,
    {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
    },
  )
}

export async function deleteCanvasNode(
  boardId: string,
  nodeId: string,
): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(
    `/canvas/boards/${encodeURIComponent(boardId)}/nodes/${encodeURIComponent(nodeId)}`,
    { method: 'DELETE' },
  )
}

export async function replacePosterLayers(
  boardId: string,
  nodeId: string,
  layers: PosterLayer[],
): Promise<CanvasNode> {
  return request<CanvasNode>(
    `/canvas/boards/${encodeURIComponent(boardId)}/nodes/${encodeURIComponent(nodeId)}/layers`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ layers }),
    },
  )
}

export async function createCanvasEdge(
  boardId: string,
  input: {
    source_node_id: string
    target_node_id: string
    edge_kind?: CanvasEdgeKind
    label?: string
  },
): Promise<CanvasEdge> {
  return request<CanvasEdge>(`/canvas/boards/${encodeURIComponent(boardId)}/edges`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function deleteCanvasEdge(
  boardId: string,
  edgeId: string,
): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(
    `/canvas/boards/${encodeURIComponent(boardId)}/edges/${encodeURIComponent(edgeId)}`,
    { method: 'DELETE' },
  )
}

export async function generateCanvasMultiModel(
  boardId: string,
  input: {
    idempotency_key?: string
    source_node_id?: string
    prompt: string
    aspect_ratio?: string
    resolution?: string
    reference_image_count?: number
    reference_urls?: string[]
    targets: ModelTargetInput[]
  },
): Promise<MultiModelGenerateResult> {
  return request<MultiModelGenerateResult>(
    `/canvas/boards/${encodeURIComponent(boardId)}/generate`,
    {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        ...(input.idempotency_key ? { 'Idempotency-Key': input.idempotency_key } : {}),
      },
      body: JSON.stringify(input),
    },
  )
}

export async function triggerCanvasInpaintOrCutout(
  boardId: string,
  nodeId: string,
  input: {
    mode: 'inpaint' | 'cutout' | 'upscale' | 'outpaint' | 'erase'
    prompt?: string
    mask_data?: string
    slot_code?: string
  },
): Promise<{ task_id: string; slot_code?: string; node?: CanvasNode; edge?: CanvasEdge }> {
  return request<{ task_id: string; slot_code?: string; node?: CanvasNode; edge?: CanvasEdge }>(
    `/canvas/boards/${encodeURIComponent(boardId)}/nodes/${encodeURIComponent(nodeId)}/inpaint`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
    },
  )
}

export async function runCanvasComfyNode(
  boardId: string,
  nodeId: string,
  input: {
    prompt?: string
    negative_prompt?: string
    seed?: number
    workflow_json?: Record<string, unknown>
    node_overrides?: Record<string, unknown>
  },
): Promise<{ task_id: string; slot_code?: string; node?: CanvasNode; edge?: CanvasEdge }> {
  return request<{ task_id: string; slot_code?: string; node?: CanvasNode; edge?: CanvasEdge }>(
    `/canvas/boards/${encodeURIComponent(boardId)}/nodes/${encodeURIComponent(nodeId)}/run-comfy`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
    },
  )
}

export async function exportCanvasBoardPackage(
  boardId: string,
): Promise<LayeredExportPackage> {
  return request<LayeredExportPackage>(
    `/canvas/boards/${encodeURIComponent(boardId)}/export`,
  )
}

export async function exportCanvasBoardZip(boardId: string): Promise<Blob> {
  const resp = await fetch(`${baseURL}/api/v1/canvas/boards/${encodeURIComponent(boardId)}/export?format=zip`, {
    credentials: 'include',
  })
  if (!resp.ok) {
    throw new Error(`HTTP ${resp.status}`)
  }
  return resp.blob()
}

export async function renameCanvasBoard(boardId: string, title: string): Promise<CanvasBoard> {
  return request<CanvasBoard>(`/canvas/boards/${encodeURIComponent(boardId)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ title }),
  })
}

export async function duplicateCanvasBoard(boardId: string, title?: string): Promise<CanvasBoard> {
  return request<CanvasBoard>(`/canvas/boards/${encodeURIComponent(boardId)}/duplicate`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(title ? { title } : {}),
  })
}

export async function deleteCanvasBoard(boardId: string): Promise<{ deleted: boolean; id: string }> {
  return request<{ deleted: boolean; id: string }>(`/canvas/boards/${encodeURIComponent(boardId)}`, {
    method: 'DELETE',
  })
}
