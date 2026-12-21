import { request } from '../api'

export type LibraryAssetScope = 'self' | 'group' | 'dept' | 'company'
export type LibraryAssetKind = 'character' | 'scene' | 'prop' | 'brand' | 'audio' | 'image' | 'video'

export interface LibraryAssetRecord {
  id: string
  workspace_id: string
  owner_user_id: string
  dept_id: string
  group_id?: string | null
  scope_level: number
  scope: LibraryAssetScope
  kind: LibraryAssetKind
  name: string
  media_url: string
  storage_key?: string
  sha256?: string
  size_bytes?: number
  content_type?: string
  meta?: string
  locked_version: number
  created_at: string
  updated_at: string
}

export async function listLibraryAssets(workspaceId: string): Promise<LibraryAssetRecord[]> {
  const res = await request<{ items: LibraryAssetRecord[] }>(
    `/assets?workspace_id=${encodeURIComponent(workspaceId)}`,
  )
  return res.items ?? []
}

export async function createLibraryAsset(input: {
  workspace_id: string
  group_id?: string
  scope: LibraryAssetScope
  kind: LibraryAssetKind
  name: string
  media_url: string
  meta?: string
}): Promise<LibraryAssetRecord> {
  return request<LibraryAssetRecord>('/assets', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

export async function deleteLibraryAsset(id: string): Promise<void> {
  await request<{ deleted: boolean }>(`/assets/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

export interface AssetReferenceItem {
  module: 'canvas' | 'drama_asset' | 'drama_shot' | 'editor'
  target_id: string
  target_title: string
  detail?: string
}

export async function listAssetReferences(id: string): Promise<AssetReferenceItem[]> {
  const res = await request<{ items: AssetReferenceItem[] }>(
    `/assets/references?id=${encodeURIComponent(id)}`,
  )
  return res.items ?? []
}
