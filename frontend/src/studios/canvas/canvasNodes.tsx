import { Handle, Position, type Node, type NodeProps } from '@xyflow/react'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import type { PosterLayer } from '../../services/canvas'

export interface CanvasFlowNodeData extends Record<string, unknown> {
  title: string
  nodeType: string
  rawData: Record<string, unknown>
  onTriggerInpaint?: (nodeId: string, mode: 'inpaint' | 'cutout') => void
  onOpenLayerEditor?: (nodeId: string) => void
  onDeleteNode?: (nodeId: string) => void
}

export type CanvasFlowNode = Node<CanvasFlowNodeData>

export function PromptGeneratorNode({ id, data }: NodeProps<CanvasFlowNode>) {
  const { t } = useI18n()
  const raw = data.rawData ?? {}
  const prompt = String(raw.prompt ?? '')
  const aspectRatio = String(raw.aspect_ratio ?? '16:9')
  return (
    <div className="studio-canvas-node">
      <Handle type="target" position={Position.Left} />
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        <StudioTag>{t('提示词节点')}</StudioTag>
      </div>
      <div style={{ color: 'var(--studio-muted)' }}>
        {prompt || t('输入创意描述后可一键多模型并发对比生成')}
      </div>
      <div className="studio-canvas-node-meta">
        <StudioTag>{aspectRatio}</StudioTag>
        {typeof data.onDeleteNode === 'function' && (
          <StudioButton size="small" variant="text" onClick={() => data.onDeleteNode?.(id)}>
            {t('删除')}
          </StudioButton>
        )}
      </div>
      <Handle type="source" position={Position.Right} />
    </div>
  )
}

export function ImageArtboardNode({ id, data }: NodeProps<CanvasFlowNode>) {
  const { t } = useI18n()
  const raw = data.rawData ?? {}
  const slotCode = String(raw.slot_code ?? '')
  const modelLabel = String(raw.model_label ?? '')
  const latencyMs = typeof raw.latency_ms === 'number' ? raw.latency_ms : null
  const taskStatus = String(raw.status ?? '')
  const assetName = String(raw.asset_name ?? '')
  const imageUrl = String(raw.asset_url ?? raw.image_url ?? '')

  return (
    <div className="studio-canvas-node is-artboard">
      <Handle type="target" position={Position.Left} id="ref_in" />
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        {taskStatus ? <StudioTag tone="warning">{taskStatus}</StudioTag> : <StudioTag>{t('图像画板')}</StudioTag>}
      </div>
      {imageUrl && (
        <div
          className="studio-mono"
          style={{
            padding: '4px 6px',
            borderRadius: 6,
            background: 'var(--studio-bg)',
            marginBottom: 6,
            overflow: 'hidden',
            textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
          }}
        >
          {imageUrl}
        </div>
      )}
      {assetName && <div style={{ color: 'var(--studio-muted)' }}>{assetName}</div>}
      <div className="studio-canvas-node-meta">
        {(modelLabel || slotCode) && <StudioTag tone="success">{modelLabel || slotCode}</StudioTag>}
        {latencyMs !== null && <StudioTag>{`${latencyMs} ms`}</StudioTag>}
      </div>
      <div className="studio-canvas-node-actions">
        <StudioButton size="small" onClick={() => data.onTriggerInpaint?.(id, 'inpaint')}>
          {t('局部重绘')}
        </StudioButton>
        <StudioButton size="small" onClick={() => data.onTriggerInpaint?.(id, 'cutout')}>
          {t('主体抠图')}
        </StudioButton>
        {typeof data.onDeleteNode === 'function' && (
          <StudioButton size="small" variant="text" onClick={() => data.onDeleteNode?.(id)}>
            {t('删除')}
          </StudioButton>
        )}
      </div>
      <Handle type="source" position={Position.Right} id="ref_out" />
    </div>
  )
}

export function PosterComposerNode({ id, data }: NodeProps<CanvasFlowNode>) {
  const { t } = useI18n()
  const raw = data.rawData ?? {}
  const originalUrl = String(raw.original_asset_url ?? '')
  const layers = Array.isArray(raw.layers) ? (raw.layers as PosterLayer[]) : []

  return (
    <div className="studio-canvas-node is-poster">
      <Handle type="target" position={Position.Left} />
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        <StudioTag tone="success">{t('海报分层合成')}</StudioTag>
      </div>
      <div className="studio-canvas-poster-preview">
        <div style={{ fontSize: 11, color: 'var(--studio-muted)' }}>
          {originalUrl ? `${t('原图底图')}: ${originalUrl}` : t('非破坏性文字与标志图层')}
        </div>
        {layers.slice(0, 3).map((layer) => (
          <div key={layer.id} style={{ fontSize: 12, fontWeight: 600, marginTop: 4 }}>
            {layer.text || layer.asset_url || layer.kind}
          </div>
        ))}
      </div>
      <div className="studio-canvas-node-actions">
        <StudioButton size="small" variant="primary" onClick={() => data.onOpenLayerEditor?.(id)}>
          {t('编辑海报图层')}
        </StudioButton>
        <StudioTag>{`${layers.length} ${t('层')}`}</StudioTag>
      </div>
      <Handle type="source" position={Position.Right} />
    </div>
  )
}

export function ComfyAppNode({ id, data }: NodeProps<CanvasFlowNode>) {
  const { t } = useI18n()
  const raw = data.rawData ?? {}
  const workflowSlug = String(raw.workflow_slug ?? raw.asset_name ?? 'comfyui_default')
  return (
    <div className="studio-canvas-node is-comfy">
      <Handle type="target" position={Position.Left} />
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        <StudioTag>{t('ComfyUI 应用')}</StudioTag>
      </div>
      <div className="studio-mono" style={{ color: 'var(--studio-muted)' }}>
        {workflowSlug}
      </div>
      <div className="studio-canvas-node-actions">
        {typeof data.onDeleteNode === 'function' && (
          <StudioButton size="small" variant="text" onClick={() => data.onDeleteNode?.(id)}>
            {t('删除')}
          </StudioButton>
        )}
      </div>
      <Handle type="source" position={Position.Right} />
    </div>
  )
}

export function StickyNoteNode({ id, data }: NodeProps<CanvasFlowNode>) {
  const { t } = useI18n()
  const raw = data.rawData ?? {}
  const text = String(raw.text ?? '')
  return (
    <div className="studio-canvas-node is-sticky">
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        <StudioTag tone="warning">{t('便签')}</StudioTag>
      </div>
      <div>{text || t('记录创作批注或评审意见')}</div>
      <div className="studio-canvas-node-actions">
        {typeof data.onDeleteNode === 'function' && (
          <StudioButton size="small" variant="text" onClick={() => data.onDeleteNode?.(id)}>
            {t('删除')}
          </StudioButton>
        )}
      </div>
    </div>
  )
}
