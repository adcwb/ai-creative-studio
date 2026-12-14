import { useRef, useState, type PointerEvent } from 'react'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioDialog } from '../../design-system/components/StudioDialog'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioTextArea } from '../../design-system/components/StudioInput'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'

interface MaskInpaintModalProps {
  nodeTitle: string
  imageUrl?: string
  defaultPrompt?: string
  busy?: boolean
  error?: unknown
  onClose: () => void
  onSubmit: (input: { prompt: string; maskData: string }) => Promise<void>
}

/**
 * Interactive Canvas brush modal for painting white-on-black inpainting masks over an optional reference image.
 */
export function MaskInpaintModal({
  nodeTitle,
  imageUrl = '',
  defaultPrompt = '',
  busy = false,
  error,
  onClose,
  onSubmit,
}: MaskInpaintModalProps) {
  const { t } = useI18n()
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const drawingRef = useRef(false)
  const [brushSize, setBrushSize] = useState(28)
  const [size, setSize] = useState<{ width: number; height: number }>()
  const [hasMask, setHasMask] = useState(false)
  const [imageError, setImageError] = useState(false)
  const [prompt, setPrompt] = useState(defaultPrompt)
  const isRenderableImage = Boolean(
    imageUrl && /^(https?:\/\/|blob:|data:image\/|\/)/i.test(imageUrl),
  )

  const resetMaskCanvas = () => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    ctx.clearRect(0, 0, canvas.width, canvas.height)
    setHasMask(false)
  }

  const paintAt = (event: PointerEvent<HTMLCanvasElement>) => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    const rect = canvas.getBoundingClientRect()
    const scaleX = rect.width > 0 ? canvas.width / rect.width : 1
    const scaleY = rect.height > 0 ? canvas.height / rect.height : 1
    const x = (event.clientX - rect.left) * scaleX
    const y = (event.clientY - rect.top) * scaleY
    ctx.fillStyle = '#ffffff'
    ctx.beginPath()
    ctx.arc(x, y, brushSize * scaleX / 2, 0, Math.PI * 2)
    ctx.fill()
    setHasMask(true)
  }

  const handleSubmit = async () => {
    const canvas = canvasRef.current
    if (!canvas || !hasMask || !prompt.trim()) return
    const context = canvas.getContext('2d')
    if (!context) return
    const mask = context.getImageData(0, 0, canvas.width, canvas.height)
    for (let i = 0; i < mask.data.length; i += 4) {
      const color = mask.data[i + 3] >= 127 ? 255 : 0
      mask.data[i] = color
      mask.data[i + 1] = color
      mask.data[i + 2] = color
      mask.data[i + 3] = 255
    }
    const exported = document.createElement('canvas')
    exported.width = canvas.width
    exported.height = canvas.height
    exported.getContext('2d')?.putImageData(mask, 0, 0)
    await onSubmit({ prompt: prompt.trim(), maskData: exported.toDataURL('image/png') })
  }

  return (
    <StudioDialog title={`${t('局部涂抹重绘蒙版')} · ${nodeTitle}`} onClose={onClose} busy={busy}>
      <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <StudioTag tone="warning">{t('白色笔刷区域将作为 AI 重绘蒙版')}</StudioTag>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <span style={{ fontSize: 12 }}>{`${t('笔刷粗细')}: ${brushSize}px`}</span>
            <input
              type="range"
              aria-label={t('笔刷粗细')}
              min={12}
              max={64}
              step={2}
              value={brushSize}
              onChange={(e) => setBrushSize(Number(e.target.value) || 28)}
            />
          </div>
        </div>

        <div
          style={{
            position: 'relative',
            width: size ? `min(100%, ${360 * size.width / size.height}px)` : '100%',
            marginInline: 'auto',
            aspectRatio: size ? `${size.width} / ${size.height}` : '16 / 9',
            borderRadius: 8,
            border: '1px solid var(--studio-hairline)',
            background: 'var(--studio-canvas)',
            overflow: 'hidden',
          }}
        >
          {isRenderableImage && (
            <img
              src={imageUrl}
              alt={nodeTitle}
              onLoad={(event) => {
                const { naturalWidth: width, naturalHeight: height } = event.currentTarget
                if (Math.min(width, height) < 512 || Math.max(width, height) > 4096) {
                  setImageError(true)
                  return
                }
                setSize({ width, height })
              }}
              onError={() => setImageError(true)}
              style={{
                position: 'absolute',
                inset: 0,
                width: '100%',
                height: '100%',
                objectFit: 'contain',
                pointerEvents: 'none',
              }}
            />
          )}
          <canvas
            ref={canvasRef}
            data-testid="inpaint-mask-canvas"
            width={size?.width ?? 1}
            height={size?.height ?? 1}
            onPointerDown={(e) => {
              if (!size) return
              e.currentTarget.setPointerCapture?.(e.pointerId)
              drawingRef.current = true
              paintAt(e)
            }}
            onPointerMove={(e) => {
              if (drawingRef.current) paintAt(e)
            }}
            onPointerUp={() => {
              drawingRef.current = false
            }}
            onPointerCancel={() => {
              drawingRef.current = false
            }}
            style={{
              position: 'absolute',
              inset: 0,
              width: '100%',
              height: '100%',
              background: 'transparent',
              cursor: 'crosshair',
              touchAction: 'none',
            }}
          />
        </div>

        {(!isRenderableImage || imageError) && <div role="alert">
          {t('无法载入符合蒙版模型要求的原图，宽高均需为 512–4096 像素。')}
        </div>}

        {error ? <StudioError error={error} /> : null}

        <StudioField label={t('重绘提示词')}>
          {(props) => (
            <StudioTextArea
              {...props}
              rows={2}
              value={prompt}
              onChange={setPrompt}
              placeholder={t('描述希望在蒙版区域替换或细化的视觉元素')}
            />
          )}
        </StudioField>

        <div style={{ display: 'flex', justifyContent: 'space-between', gap: 8 }}>
          <StudioButton onClick={resetMaskCanvas}>{t('清除蒙版')}</StudioButton>
          <StudioButton variant="primary" loading={busy} disabled={!size || !hasMask || !prompt.trim()} onClick={() => void handleSubmit()}>
            {t('提交局部重绘')}
          </StudioButton>
        </div>
      </div>
    </StudioDialog>
  )
}
