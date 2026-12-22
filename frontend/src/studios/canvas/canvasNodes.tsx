import { useContext, useState } from 'react'
import { Handle, Position, type Node, type NodeProps } from '@xyflow/react'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import type { PosterLayer } from '../../services/canvas'
import { CanvasPortContext } from './canvasPorts'

export interface CanvasFlowNodeData extends Record<string, unknown> {
  title: string
  nodeType: string
  rawData: Record<string, unknown>
  onTriggerInpaint?: (nodeId: string, mode: 'inpaint' | 'cutout' | 'upscale' | 'outpaint' | 'erase') => void
  onRunComfy?: (nodeId: string, payload: { prompt?: string; workflow_json?: Record<string, unknown> }) => void
  onOpenLayerEditor?: (nodeId: string) => void
  onDeleteNode?: (nodeId: string) => void
  onUpdateNodeData?: (nodeId: string, patch: Record<string, unknown>) => void
}

export type CanvasFlowNode = Node<CanvasFlowNodeData>

function CanvasPort({ node, title, type, handleId }: {
  node: string; title: string; type: 'source' | 'target'; handleId?: string
}) {
  const { t } = useI18n()
  const controls = useContext(CanvasPortContext)
  const isSource = type === 'source'
  const active = isSource && controls?.source === node
  return (
    <Handle id={handleId} type={type} position={isSource ? Position.Right : Position.Left}
      className={active ? 'is-connection-source' : undefined}>
      {controls && (
        <button type="button" className="studio-canvas-port-key nodrag"
          aria-label={`${t(isSource ? '输出端口' : '输入端口')} · ${title}`}
          aria-pressed={isSource ? active : undefined}
          disabled={!isSource && (!controls.source || controls.source === node)}
          onClick={(event) => {
            event.stopPropagation()
            controls.activate(node, type)
          }}
          onKeyDown={(event) => {
            if (event.key === 'Enter' || event.key === ' ') event.stopPropagation()
            if (event.key === 'Escape') {
              event.stopPropagation()
              controls.cancel()
            }
          }} />
      )}
    </Handle>
  )
}

export function PromptGeneratorNode({ id, data }: NodeProps<CanvasFlowNode>) {
  const { t } = useI18n()
  const raw = data.rawData ?? {}
  const prompt = String(raw.prompt ?? '')
  const aspectRatio = String(raw.aspect_ratio ?? '16:9')
  return (
    <div className="studio-canvas-node">
      <CanvasPort node={id} title={data.title} type="target" />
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
      <CanvasPort node={id} title={data.title} type="source" />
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
  const fromCutout = raw.mode === 'cutout'
  const cutoutTimedOut = fromCutout && /deadline exceeded|请求超时|响应超时/i.test(errorMessage)
  const sourceNode = typeof raw.source_node_id === 'string' ? raw.source_node_id : ''
  const assetName = String(raw.asset_name ?? '')
  const imageUrl = String(raw.asset_url ?? raw.image_url ?? '')
  const seedValue =
    raw.seed !== undefined && raw.seed !== null && String(raw.seed) !== '' ? String(raw.seed) : ''
  const [failedUrl, setFailedUrl] = useState('')
  const isRenderable = isRenderableMediaUrl(imageUrl)
  const imgFailed = Boolean(imageUrl && failedUrl === imageUrl)
  const statusTone =
    taskStatus === 'succeeded' ? 'success' : taskStatus === 'failed' || taskStatus === 'cancelled' ? 'error' : 'warning'

  return (
    <div className="studio-canvas-node is-artboard">
      <CanvasPort node={id} title={data.title} type="target" handleId="ref_in" />
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        {taskStatus ? <StudioTag tone={statusTone}>{taskStatus}</StudioTag> : <StudioTag>{t('图像画板')}</StudioTag>}
      </div>
      {isRenderable && !imgFailed ? (
        <img
          src={resolveMediaUrl(imageUrl)}
          alt={data.title}
          className={fromCutout ? 'studio-cutout-preview' : undefined}
          onError={() => setFailedUrl(imageUrl)}
          style={{ width: '100%', height: 110, objectFit: fromCutout ? 'contain' : 'cover', borderRadius: 6, marginBottom: 6 }}
        />
      ) : imgFailed ? (
        <div className="studio-canvas-node-warn">
          {t('预览图片已过期或无法加载')}
        </div>
      ) : (
        imageUrl && (
          <div
            className="studio-mono"
            style={{
              padding: '4px 6px',
              borderRadius: 6,
              background: 'var(--studio-canvas)',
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
      {errorMessage && (cutoutTimedOut ? (
        <details className="studio-canvas-node-error nodrag nopan">
          <summary>{t('主体抠图超时，可从原图重试')}</summary>
          {errorMessage}
        </details>
      ) : <div className="studio-canvas-node-error">{errorMessage}</div>)}
      {assetName && <div style={{ color: 'var(--studio-muted)' }}>{assetName}</div>}
      <div className="studio-canvas-node-meta">
        {(modelLabel || slotCode) && <StudioTag tone="success">{modelLabel || slotCode}</StudioTag>}
        {seedValue && <StudioTag>{`seed ${seedValue}`}</StudioTag>}
        {latencyMs !== null && <StudioTag>{`${latencyMs} ms`}</StudioTag>}
      </div>
      <div className="studio-canvas-node-actions">
        {isRenderable && (
          <>
            <StudioButton size="small" onClick={() => data.onTriggerInpaint?.(id, 'inpaint')}>
              {t('局部重绘')}
            </StudioButton>
            <StudioButton size="small" onClick={() => data.onTriggerInpaint?.(id, 'cutout')}>
              {t('主体抠图')}
            </StudioButton>
            <StudioButton size="small" onClick={() => data.onTriggerInpaint?.(id, 'upscale')}>
              {t('超分 2x')}
            </StudioButton>
            <StudioButton size="small" onClick={() => data.onTriggerInpaint?.(id, 'outpaint')}>
              {t('智能扩图')}
            </StudioButton>
          </>
        )}
        {fromCutout && taskStatus === 'failed' && sourceNode && (
          <StudioButton size="small" onClick={() => data.onTriggerInpaint?.(sourceNode, 'cutout')}>
            {t('从原图重试')}
          </StudioButton>
        )}
        {typeof data.onDeleteNode === 'function' && (
          <StudioButton size="small" variant="text" onClick={() => data.onDeleteNode?.(id)}>
            {t('删除')}
          </StudioButton>
        )}
      </div>
      <CanvasPort node={id} title={data.title} type="source" handleId="ref_out" />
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
      <CanvasPort node={id} title={data.title} type="target" />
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
          <div className={isLegacyS3Url(originalUrl) || imgError ? 'studio-canvas-node-warn' : 'studio-canvas-node-hint'}>
            {originalUrl
              ? isLegacyS3Url(originalUrl)
                ? t('历史底图不可预览，请点击下方重新选择底图')
                : imgError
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
      <CanvasPort node={id} title={data.title} type="source" />
    </div>
  )
}

export function ComfyAppNode({ id, data }: NodeProps<CanvasFlowNode>) {
  const { t } = useI18n()
  const raw = data.rawData ?? {}
  const workflowSlug = String(raw.workflow_slug ?? raw.asset_name ?? 'comfyui_default')
  const savedPrompt = String(raw.prompt ?? '')
  const savedWf = raw.workflow_json ? JSON.stringify(raw.workflow_json, null, 2) : ''
  const [promptDraft, setPromptDraft] = useState(savedPrompt)
  const [wfDraft, setWfDraft] = useState(savedWf)
  const [wfErr, setWfErr] = useState('')
  const [showWf, setShowWf] = useState(false)

  const handleRun = () => {
    setWfErr('')
    let parsed: Record<string, unknown> | undefined
    if (wfDraft.trim()) {
      try {
        parsed = JSON.parse(wfDraft) as Record<string, unknown>
      } catch {
        setWfErr(t('工作流 JSON 格式无效'))
        return
      }
    }
    data.onRunComfy?.(id, { prompt: promptDraft.trim() || undefined, workflow_json: parsed })
  }

  return (
    <div className="studio-canvas-node is-comfy">
      <CanvasPort node={id} title={data.title} type="target" handleId="comfy_in" />
      <div className="studio-canvas-node-head">
        <span>{data.title}</span>
        <StudioTag>{t('ComfyUI 应用')}</StudioTag>
      </div>
      <div className="studio-mono" style={{ color: 'var(--studio-muted)', fontSize: 11, marginBottom: 6 }}>
        {workflowSlug}
      </div>
      <input
        className="nodrag"
        aria-label={t('ComfyUI 提示词')}
        value={promptDraft}
        placeholder={t('覆盖工作流正向提示词')}
        onChange={(e) => setPromptDraft(e.target.value)}
        onBlur={() => {
          if (promptDraft !== savedPrompt) {
            data.onUpdateNodeData?.(id, { prompt: promptDraft })
          }
        }}
        style={{
          width: '100%',
          borderRadius: 6,
          border: '1px solid var(--studio-hairline)',
          background: 'transparent',
          color: 'inherit',
          padding: '4px 6px',
          fontSize: 12,
          marginBottom: 6,
        }}
      />
      {showWf && (
        <textarea
          className="nodrag studio-mono"
          aria-label={t('ComfyUI 工作流 JSON')}
          rows={4}
          value={wfDraft}
          placeholder='{"6":{"class_type":"CLIPTextEncode","inputs":{"text":""}}}'
          onChange={(e) => setWfDraft(e.target.value)}
          style={{
            width: '100%',
            borderRadius: 6,
            border: '1px solid var(--studio-hairline)',
            background: 'transparent',
            color: 'inherit',
            padding: 6,
            fontSize: 11,
            marginBottom: 6,
          }}
        />
      )}
      {wfErr && <div className="studio-canvas-node-error">{wfErr}</div>}
      <div className="studio-canvas-node-actions">
        <StudioButton size="small" variant="primary" onClick={handleRun}>
          {t('运行 ComfyUI')}
        </StudioButton>
        <StudioButton size="small" onClick={() => setShowWf((v) => !v)}>
          {showWf ? t('收起 JSON') : t('配置工作流')}
        </StudioButton>
        {typeof data.onDeleteNode === 'function' && (
          <StudioButton size="small" variant="text" onClick={() => data.onDeleteNode?.(id)}>
            {t('删除')}
          </StudioButton>
        )}
      </div>
      <CanvasPort node={id} title={data.title} type="source" />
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
      <CanvasPort node={id} title={data.title} type="target" />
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
          border: '1px solid var(--studio-hairline)',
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
      <CanvasPort node={id} title={data.title} type="source" />
    </div>
  )
}
