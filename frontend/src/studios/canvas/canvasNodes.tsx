import { useState } from 'react'
import { Handle, Position, type Node, type NodeProps } from '@xyflow/react'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../../api'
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
  onUpdateNodeData?: (nodeId: string, patch: Record<string, unknown>) => void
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
  const errorMessage = String(raw.error_message ?? '')
  const assetName = String(raw.asset_name ?? '')
  const imageUrl = String(raw.asset_url ?? raw.image_url ?? '')
  const seedValue =
    raw.seed !== undefined && raw.seed !== null && String(raw.seed) !== '' ? String(raw.seed) : ''
  const isRenderable = isRenderableMediaUrl(imageUrl)
  const statusTone =
    taskStatus === 'succeeded' ? 'success' : taskStatus === 'failed' || taskStatus === 'cancelled' ? 'error' : 'warning'

  return (
    <div className="studio-canvas-node is-artboard">
      <Handle type="target" position={Position.Left} id="ref_in" />
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        {taskStatus ? <StudioTag tone={statusTone}>{taskStatus}</StudioTag> : <StudioTag>{t('图像画板')}</StudioTag>}
      </div>
      {isRenderable ? (
        <img
          src={resolveMediaUrl(imageUrl)}
          alt={data.title}
          style={{ width: '100%', height: 110, objectFit: 'cover', borderRadius: 6, marginBottom: 6 }}
        />
      ) : (
        imageUrl && (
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
        )
      )}
      {errorMessage && (
        <div style={{ fontSize: 11, color: 'var(--studio-danger, #ef4444)', marginBottom: 6 }}>
          {errorMessage}
        </div>
      )}
      {assetName && <div style={{ color: 'var(--studio-muted)' }}>{assetName}</div>}
      <div className="studio-canvas-node-meta">
        {(modelLabel || slotCode) && <StudioTag tone="success">{modelLabel || slotCode}</StudioTag>}
        {seedValue && <StudioTag>{`seed ${seedValue}`}</StudioTag>}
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
  const [failedUrl, setFailedUrl] = useState('')
  const imgError = Boolean(originalUrl) && failedUrl === originalUrl

  const renderableBase = isRenderableMediaUrl(originalUrl) && !imgError

  return (
    <div className="studio-canvas-node is-poster">
      <Handle type="target" position={Position.Left} />
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        <StudioTag tone="success">{t('海报分层合成')}</StudioTag>
      </div>
      <div className="studio-canvas-poster-preview">
        {renderableBase ? (
          <img
            src={resolveMediaUrl(originalUrl)}
            alt={data.title}
            onError={() => setFailedUrl(originalUrl)}
            style={{ width: '100%', height: 84, objectFit: 'cover', borderRadius: 6, marginBottom: 4 }}
          />
        ) : (
          <div style={{ fontSize: 11, color: isLegacyS3Url(originalUrl) || imgError ? 'var(--studio-danger, #ef4444)' : 'var(--studio-muted)' }}>
            {originalUrl
              ? isLegacyS3Url(originalUrl) || imgError
                ? `${t('底图不可读取')}: ${originalUrl}`
                : `${t('原图底图')}: ${originalUrl}`
              : t('尚未绑定底图，请在编辑弹窗选择画板或素材库图片')}
          </div>
        )}
        {layers.slice(0, 3).map((layer) => (
          <div key={layer.id} style={{ fontSize: 12, fontWeight: 600, marginTop: 4, display: 'flex', alignItems: 'center', gap: 6 }}>
            {layer.kind === 'logo' && isRenderableMediaUrl(layer.asset_url) ? (
              <img
                src={resolveMediaUrl(layer.asset_url)}
                alt="logo"
                style={{ width: 18, height: 18, objectFit: 'contain', borderRadius: 3 }}
              />
            ) : null}
            <span>{layer.text || layer.asset_url || layer.kind}</span>
          </div>
        ))}
      </div>
      <div className="studio-canvas-node-actions">
        <StudioButton size="small" variant="primary" onClick={() => data.onOpenLayerEditor?.(id)}>
          {t('编辑海报图层')}
        </StudioButton>
        <StudioTag>{`${layers.length} ${t('层')}`}</StudioTag>
        {typeof data.onDeleteNode === 'function' && (
          <StudioButton
            size="small"
            variant="text"
            data-testid={`poster-delete-${id}`}
            onClick={() => data.onDeleteNode?.(id)}
          >
            {t('删除')}
          </StudioButton>
        )}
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
  const [prevText, setPrevText] = useState(text)
  const [draft, setDraft] = useState(text)
  if (text !== prevText) {
    setPrevText(text)
    setDraft(text)
  }

  return (
    <div className="studio-canvas-node is-sticky">
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        <StudioTag tone="warning">{t('便签')}</StudioTag>
      </div>
      <textarea
        className="nodrag"
        aria-label={t('便签内容')}
        rows={3}
        value={draft}
        placeholder={t('记录创作批注或评审意见')}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={() => {
          if (draft !== text) {
            data.onUpdateNodeData?.(id, { text: draft })
          }
        }}
        style={{
          width: '100%',
          resize: 'vertical',
          borderRadius: 6,
          border: '1px solid var(--studio-border)',
          background: 'transparent',
          color: 'inherit',
          padding: 6,
          fontSize: 12,
        }}
      />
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
