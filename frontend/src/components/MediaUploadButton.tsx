import { useRef, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { useI18n } from '../i18n'
import type {
  LibraryAssetKind,
  LibraryAssetRecord,
  LibraryAssetScope,
} from '../services/assets'
import {
  cancelAssetUpload,
  uploadFileChunked,
  type UploadProgress,
} from '../services/uploads'

interface MediaUploadButtonProps {
  workspaceId: string
  kind: LibraryAssetKind
  scope?: LibraryAssetScope
  groupId?: string
  name?: string
  accept?: string
  buttonLabel?: string
  disabled?: boolean
  chunkSize?: number
  testId?: string
  onUploaded: (asset: LibraryAssetRecord, file: File) => void
  onError?: (err: unknown) => void
}

export function MediaUploadButton({
  workspaceId,
  kind,
  scope = 'self',
  groupId,
  name,
  accept,
  buttonLabel,
  disabled,
  chunkSize,
  testId,
  onUploaded,
  onError,
}: MediaUploadButtonProps) {
  const { t } = useI18n()
  const inputRef = useRef<HTMLInputElement | null>(null)
  const abortRef = useRef<AbortController | null>(null)
  const [activeFile, setActiveFile] = useState<File | null>(null)
  const [uploadId, setUploadId] = useState('')
  const [uploading, setUploading] = useState(false)
  const [failed, setFailed] = useState(false)
  const [progress, setProgress] = useState<UploadProgress | null>(null)
  const [statusMessage, setStatusMessage] = useState('')

  const startUpload = async (file: File, resumeUploadId?: string) => {
    abortRef.current?.abort()
    const controller = new AbortController()
    abortRef.current = controller
    setActiveFile(file)
    setUploading(true)
    setFailed(false)
    setStatusMessage('')

    try {
      const result = await uploadFileChunked({
        file,
        workspaceId,
        kind,
        scope,
        groupId,
        name: name?.trim() || file.name,
        chunkSize,
        resumeUploadId: resumeUploadId || undefined,
        signal: controller.signal,
        onSessionReady: (id) => setUploadId(id),
        onProgress: (p) => {
          setProgress(p)
          if (p.phase === 'completing') {
            setStatusMessage(t('正在校验分片与合成资产…'))
          } else if (p.phase === 'uploading') {
            setStatusMessage(`${t('上传进度')} ${p.uploadedParts}/${p.totalParts} (${p.percent}%)`)
          }
        },
      })
      setUploadId('')
      setStatusMessage(`${t('上传完成')}: ${result.asset.name}`)
      onUploaded(result.asset, file)
    } catch (err) {
      if (controller.signal.aborted || (err instanceof Error && err.name === 'AbortError')) {
        setStatusMessage(t('上传已取消'))
        setFailed(false)
      } else {
        setFailed(true)
        onError?.(err)
      }
    } finally {
      setUploading(false)
    }
  }

  const handleCancel = async () => {
    abortRef.current?.abort()
    const pendingId = uploadId
    setUploadId('')
    setUploading(false)
    setFailed(false)
    setStatusMessage(t('上传已取消'))
    if (pendingId) {
      try {
        await cancelAssetUpload(pendingId)
      } catch {
        // best effort
      }
    }
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
      <input
        ref={inputRef}
        type="file"
        accept={accept}
        data-testid={testId ? `${testId}-input` : undefined}
        style={{ display: 'none' }}
        onChange={(e) => {
          const file = e.target.files?.[0]
          e.target.value = ''
          if (!file) return
          setUploadId('')
          void startUpload(file)
        }}
      />
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }}>
        <StudioButton
          size="small"
          disabled={disabled || uploading}
          data-testid={testId}
          onClick={() => inputRef.current?.click()}
        >
          {buttonLabel ?? t('上传本地文件')}
        </StudioButton>
        {uploading && (
          <StudioButton size="small" onClick={() => void handleCancel()}>
            {t('取消上传')}
          </StudioButton>
        )}
        {failed && activeFile && !uploading && (
          <StudioButton size="small" variant="primary" onClick={() => void startUpload(activeFile, uploadId)}>
            {t('断点重试')}
          </StudioButton>
        )}
      </div>

      {progress && (uploading || progress.phase === 'completed') && (
        <progress
          aria-label={t('上传进度')}
          max={100}
          value={progress.percent}
          style={{ width: '100%', height: 6 }}
        />
      )}
      {statusMessage && (
        <div role="status" aria-live="polite" style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
          {statusMessage}
        </div>
      )}
    </div>
  )
}
