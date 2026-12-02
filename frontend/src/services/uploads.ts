import { request } from '../api'
import type {
  LibraryAssetKind,
  LibraryAssetRecord,
  LibraryAssetScope,
} from './assets'

export const DEFAULT_UPLOAD_CHUNK_SIZE = 5 * 1024 * 1024

export type UploadStatus =
  | 'pending'
  | 'uploading'
  | 'completed'
  | 'cancelled'
  | 'failed'

export interface UploadSession {
  id: string
  workspace_id: string
  owner_user_id: string
  scope_level: number
  scope: LibraryAssetScope
  asset_kind: LibraryAssetKind
  asset_name: string
  filename: string
  content_type: string
  total_size: number
  chunk_size: number
  total_parts: number
  expected_sha256?: string
  storage_key: string
  status: UploadStatus
  asset_id?: string
  asset_version?: number
  created_at: string
  updated_at: string
}

export interface UploadPart {
  upload_id: string
  part_number: number
  byte_offset: number
  size_bytes: number
  sha256?: string
  storage_key: string
  created_at: string
}

export interface UploadSessionDetail {
  session: UploadSession
  uploaded_parts: UploadPart[]
  asset?: LibraryAssetRecord
}

export interface UploadProgress {
  uploadId: string
  loadedBytes: number
  totalBytes: number
  uploadedParts: number
  totalParts: number
  percent: number
  phase: 'hashing' | 'uploading' | 'completing' | 'completed' | 'cancelled' | 'failed'
}

export async function computeBlobSha256Hex(blob: Blob): Promise<string | undefined> {
  const subtle =
    typeof globalThis !== 'undefined' && globalThis.crypto && 'subtle' in globalThis.crypto
      ? globalThis.crypto.subtle
      : undefined
  if (!subtle) {
    return undefined
  }
  try {
    const buf = await blob.arrayBuffer()
    const digest = await subtle.digest('SHA-256', buf)
    return Array.from(new Uint8Array(digest))
      .map((b) => b.toString(16).padStart(2, '0'))
      .join('')
  } catch {
    return undefined
  }
}

export async function initAssetUpload(input: {
  workspace_id: string
  group_id?: string
  scope?: LibraryAssetScope
  kind: LibraryAssetKind
  name?: string
  filename: string
  content_type?: string
  total_size: number
  chunk_size?: number
  expected_sha256?: string
}): Promise<UploadSessionDetail> {
  return request<UploadSessionDetail>('/assets/uploads', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function getAssetUpload(uploadId: string): Promise<UploadSessionDetail> {
  return request<UploadSessionDetail>(`/assets/uploads/${encodeURIComponent(uploadId)}`)
}

export async function uploadAssetPart(
  uploadId: string,
  partNumber: number,
  chunk: Blob,
  opts?: { chunkSha256?: string; signal?: AbortSignal },
): Promise<UploadPart> {
  const headers: Record<string, string> = {}
  if (opts?.chunkSha256) {
    headers['X-Chunk-SHA256'] = opts.chunkSha256
  }
  return request<UploadPart>(
    `/assets/uploads/${encodeURIComponent(uploadId)}/parts/${partNumber}`,
    {
      method: 'PUT',
      headers,
      body: chunk,
      signal: opts?.signal,
      timeoutMs: 300000,
    },
  )
}

export async function completeAssetUpload(
  uploadId: string,
  signal?: AbortSignal,
): Promise<LibraryAssetRecord> {
  return request<LibraryAssetRecord>(
    `/assets/uploads/${encodeURIComponent(uploadId)}/complete`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{}',
      signal,
      timeoutMs: 300000,
    },
  )
}

export async function cancelAssetUpload(uploadId: string): Promise<void> {
  await request<{ cancelled: boolean }>(
    `/assets/uploads/${encodeURIComponent(uploadId)}`,
    { method: 'DELETE' },
  )
}

export async function uploadFileChunked(params: {
  file: File
  workspaceId: string
  kind: LibraryAssetKind
  scope?: LibraryAssetScope
  groupId?: string
  name?: string
  chunkSize?: number
  resumeUploadId?: string
  signal?: AbortSignal
  onSessionReady?: (uploadId: string) => void
  onProgress?: (progress: UploadProgress) => void
}): Promise<{ asset: LibraryAssetRecord; uploadId: string }> {
  const chunkSize = Math.max(1, params.chunkSize ?? DEFAULT_UPLOAD_CHUNK_SIZE)
  const totalBytes = params.file.size

  params.onProgress?.({
    uploadId: params.resumeUploadId ?? '',
    loadedBytes: 0,
    totalBytes,
    uploadedParts: 0,
    totalParts: Math.max(1, Math.ceil(totalBytes / chunkSize)),
    percent: 0,
    phase: 'hashing',
  })

  let detail: UploadSessionDetail | null = null
  if (params.resumeUploadId) {
    try {
      const existing = await getAssetUpload(params.resumeUploadId)
      if (existing.session.status === 'completed' && existing.asset) {
        return { asset: existing.asset, uploadId: existing.session.id }
      }
      if (
        existing.session.status === 'uploading' ||
        existing.session.status === 'pending' ||
        existing.session.status === 'failed'
      ) {
        detail = existing
      }
    } catch {
      detail = null
    }
  }

  if (!detail) {
    const fileSha = await computeBlobSha256Hex(params.file)
    detail = await initAssetUpload({
      workspace_id: params.workspaceId,
      group_id: params.groupId,
      scope: params.scope ?? 'self',
      kind: params.kind,
      name: params.name?.trim() || params.file.name,
      filename: params.file.name,
      content_type: params.file.type || 'application/octet-stream',
      total_size: totalBytes,
      chunk_size: chunkSize,
      expected_sha256: fileSha,
    })
  }

  const uploadId = detail.session.id
  const effectiveChunkSize = detail.session.chunk_size || chunkSize
  const totalParts = detail.session.total_parts
  params.onSessionReady?.(uploadId)

  const uploadedNumbers = new Set(detail.uploaded_parts.map((p) => p.part_number))
  let loadedBytes = detail.uploaded_parts.reduce((acc, p) => acc + p.size_bytes, 0)
  let uploadedCount = uploadedNumbers.size

  params.onProgress?.({
    uploadId,
    loadedBytes,
    totalBytes,
    uploadedParts: uploadedCount,
    totalParts,
    percent: Math.min(99, Math.round((loadedBytes / Math.max(1, totalBytes)) * 100)),
    phase: 'uploading',
  })

  for (let partNumber = 1; partNumber <= totalParts; partNumber += 1) {
    if (params.signal?.aborted) {
      throw new DOMException('Upload aborted', 'AbortError')
    }
    if (uploadedNumbers.has(partNumber)) {
      continue
    }
    const start = (partNumber - 1) * effectiveChunkSize
    const end = Math.min(totalBytes, start + effectiveChunkSize)
    const slice = params.file.slice(start, end)
    const chunkSha = await computeBlobSha256Hex(slice)

    let attempt = 0
    while (true) {
      try {
        await uploadAssetPart(uploadId, partNumber, slice, {
          chunkSha256: chunkSha,
          signal: params.signal,
        })
        break
      } catch (err) {
        if (params.signal?.aborted || (err instanceof Error && err.name === 'AbortError')) {
          throw err
        }
        attempt += 1
        if (attempt >= 3) {
          throw err
        }
        await new Promise((r) => setTimeout(r, 250 * attempt))
      }
    }

    loadedBytes += end - start
    uploadedCount += 1
    params.onProgress?.({
      uploadId,
      loadedBytes,
      totalBytes,
      uploadedParts: uploadedCount,
      totalParts,
      percent: Math.min(99, Math.round((loadedBytes / Math.max(1, totalBytes)) * 100)),
      phase: 'uploading',
    })
  }

  params.onProgress?.({
    uploadId,
    loadedBytes: totalBytes,
    totalBytes,
    uploadedParts: totalParts,
    totalParts,
    percent: 99,
    phase: 'completing',
  })

  const asset = await completeAssetUpload(uploadId, params.signal)

  params.onProgress?.({
    uploadId,
    loadedBytes: totalBytes,
    totalBytes,
    uploadedParts: totalParts,
    totalParts,
    percent: 100,
    phase: 'completed',
  })

  if (typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent('studio-assets-updated', { detail: asset }))
  }

  return { asset, uploadId }
}
