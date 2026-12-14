import { useCallback, useEffect, useMemo, useState } from 'react'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../api'
import { MediaUploadButton } from '../components/MediaUploadButton'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioEmpty } from '../design-system/components/StudioEmpty'
import { StudioError } from '../design-system/components/StudioError'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import {
  deleteLibraryAsset,
  listLibraryAssets,
  type LibraryAssetKind,
  type LibraryAssetScope,
} from '../services/assets'
import { useShellStore } from '../stores/shell'

export const STUDIO_ASSET_DRAG_MIME = 'application/x-studio-asset'

export type AssetScopeFilter = 'all' | 'self' | 'group' | 'dept' | 'company'

export interface StudioAssetItem {
  id: string
  name: string
  kind: 'character' | 'scene' | 'prop' | 'brand' | 'audio' | 'image' | 'video'
  scope: Exclude<AssetScopeFilter, 'all'>
  media_url: string
  locked_version: number
  meta?: string
}

export function DraggableAssetCard({
  item,
  onDelete,
  deleting,
}: {
  item: StudioAssetItem
  onDelete?: (id: string) => void
  deleting?: boolean
}) {
  const { t } = useI18n()
  const isImageLike =
    item.kind === 'image' ||
    item.kind === 'brand' ||
    item.kind === 'character' ||
    item.kind === 'scene' ||
    item.kind === 'prop'
  const renderable = isRenderableMediaUrl(item.media_url)
  const legacy = isLegacyS3Url(item.media_url)

  return (
    <div
      className="studio-asset-item"
      draggable
      data-testid={`asset-card-${item.id}`}
      onDragStart={(event) => {
        event.dataTransfer?.setData(STUDIO_ASSET_DRAG_MIME, JSON.stringify(item))
        if (event.dataTransfer) {
          event.dataTransfer.effectAllowed = 'copy'
        }
      }}
    >
      {isImageLike && renderable && (
        <img
          src={resolveMediaUrl(item.media_url)}
          alt={item.name}
          style={{
            width: 36,
            height: 36,
            objectFit: 'cover',
            borderRadius: 4,
            flexShrink: 0,
            border: '1px solid var(--studio-hairline)',
          }}
        />
      )}
      <div style={{ minWidth: 0, flex: 1 }}>
        <div
          style={{
            fontSize: 13,
            fontWeight: 600,
            overflow: 'hidden',
            textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
          }}
        >
          {item.name}
        </div>
        {item.meta && (
          <div
            title={item.meta}
            style={{
              fontSize: 11,
              color: 'var(--studio-muted)',
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
            }}
          >
            {item.meta}
          </div>
        )}
      </div>
      <div style={{ display: 'flex', alignItems: 'center', gap: 4, flexShrink: 0 }}>
        {legacy && <StudioTag tone="warning">s3://</StudioTag>}
        <StudioButton
          size="small"
          ariaLabel={`${t('插入引用')} ${item.name}`}
          onClick={() => {
            window.dispatchEvent(new CustomEvent<StudioAssetItem>('studio-asset-insert', { detail: item }))
          }}
        >
          {t('插入引用')}
        </StudioButton>
        {onDelete && (
          <StudioButton
            size="small"
            variant="text"
            disabled={deleting}
            ariaLabel={`${t('删除资产')} ${item.name}`}
            onClick={() => onDelete(item.id)}
          >
            {t('删除')}
          </StudioButton>
        )}
      </div>
    </div>
  )
}

export function AssetDrawer({
  items,
  workspaceId = 'ws_default',
}: {
  items?: readonly StudioAssetItem[]
  workspaceId?: string
}) {
  const { t } = useI18n()
  const open = useShellStore((state) => state.assetDrawerOpen)
  const setAssetDrawerOpen = useShellStore((state) => state.setAssetDrawerOpen)
  const [scope, setScope] = useState<AssetScopeFilter>('all')
  const [remoteItems, setRemoteItems] = useState<StudioAssetItem[]>([])
  const [uploadName, setUploadName] = useState('')
  const [uploadKind, setUploadKind] = useState<LibraryAssetKind>('image')
  const [uploadScope, setUploadScope] = useState<LibraryAssetScope>('self')
  const [uploadError, setUploadError] = useState<unknown>(undefined)
  const [deletingId, setDeletingId] = useState('')
  const [reloadTick, setReloadTick] = useState(0)

  const refreshAssets = useCallback(() => {
    setReloadTick((v) => v + 1)
  }, [])

  useEffect(() => {
    if (typeof window === 'undefined') return
    const handleUpdated = () => refreshAssets()
    window.addEventListener('studio-assets-updated', handleUpdated)
    return () => window.removeEventListener('studio-assets-updated', handleUpdated)
  }, [refreshAssets])

  useEffect(() => {
    if (!open || items !== undefined) return
    let active = true
    listLibraryAssets(workspaceId)
      .then((list) => {
        if (!active) return
        setRemoteItems(
          list.map((a) => ({
            id: a.id,
            name: a.name,
            kind: a.kind,
            scope: a.scope,
            media_url: a.media_url,
            locked_version: a.locked_version,
            meta: a.meta || `v${a.locked_version}`,
          })),
        )
      })
      .catch(() => {
        if (active) setRemoteItems([])
      })
    return () => {
      active = false
    }
  }, [items, open, reloadTick, workspaceId])

  const effectiveItems = useMemo(() => items ?? remoteItems, [items, remoteItems])

  const filtered = useMemo(
    () => (scope === 'all' ? effectiveItems : effectiveItems.filter((item) => item.scope === scope)),
    [effectiveItems, scope],
  )

  const handleDeleteAsset = async (assetId: string) => {
    setDeletingId(assetId)
    setUploadError(undefined)
    try {
      await deleteLibraryAsset(assetId)
      setRemoteItems((prev) => prev.filter((it) => it.id !== assetId))
      if (typeof window !== 'undefined') {
        window.dispatchEvent(new CustomEvent('studio-assets-updated', { detail: { deletedId: assetId } }))
      }
    } catch (err) {
      setUploadError(err)
    } finally {
      setDeletingId('')
    }
  }

  if (!open) return null

  return (
    <aside
      className="studio-asset-drawer"
      aria-label={t('企业资产抽屉')}
      data-testid="asset-drawer"
    >
      <div className="studio-asset-drawer-head">
        <h2>{t('企业资产抽屉')}</h2>
        <StudioButton
          size="small"
          variant="text"
          ariaLabel={t('关闭')}
          onClick={() => setAssetDrawerOpen(false)}
        >
          {t('关闭')}
        </StudioButton>
      </div>

      {items === undefined && (
        <div
          style={{
            display: 'flex',
            flexDirection: 'column',
            gap: 6,
            padding: 8,
            borderRadius: 8,
            border: '1px solid var(--studio-hairline)',
            background: 'var(--studio-surface-2)',
          }}
        >
          <StudioInput
            aria-label={t('资产名称（默认使用文件名）')}
            placeholder={t('资产名称（默认使用文件名）')}
            value={uploadName}
            onChange={setUploadName}
          />
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 6 }}>
            <StudioSelect
              aria-label={t('资产分类')}
              value={uploadKind}
              options={[
                { label: 'image', value: 'image' },
                { label: 'brand', value: 'brand' },
                { label: 'character', value: 'character' },
                { label: 'scene', value: 'scene' },
                { label: 'prop', value: 'prop' },
                { label: 'audio', value: 'audio' },
                { label: 'video', value: 'video' },
              ]}
              onChange={(v) => setUploadKind(v as LibraryAssetKind)}
            />
            <StudioSelect
              aria-label={t('发布范围')}
              value={uploadScope}
              options={[
                { label: t('仅本人'), value: 'self' },
                { label: t('项目组'), value: 'group' },
                { label: t('本部门'), value: 'dept' },
                { label: t('企业公开'), value: 'company' },
              ]}
              onChange={(v) => setUploadScope(v as LibraryAssetScope)}
            />
          </div>
          <MediaUploadButton
            workspaceId={workspaceId}
            kind={uploadKind}
            scope={uploadScope}
            name={uploadName}
            testId="asset-drawer-upload"
            onUploaded={() => {
              setUploadName('')
              setUploadError(undefined)
              refreshAssets()
            }}
            onError={setUploadError}
          />
          {uploadError !== undefined && <StudioError error={uploadError} />}
        </div>
      )}

      <StudioSegmented<AssetScopeFilter>
        size="small"
        value={scope}
        onChange={setScope}
        aria-label={t('数据范围')}
        options={[
          { label: t('全部范围'), value: 'all' },
          { label: t('仅本人'), value: 'self' },
          { label: t('项目组'), value: 'group' },
          { label: t('本部门'), value: 'dept' },
          { label: t('企业公开'), value: 'company' },
        ]}
      />

      {filtered.length > 0 ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
          {filtered.map((item) => (
            <DraggableAssetCard
              key={item.id}
              item={item}
              deleting={deletingId === item.id}
              onDelete={items === undefined ? (id) => void handleDeleteAsset(id) : undefined}
            />
          ))}
        </div>
      ) : (
        <StudioEmpty
          icon="folder"
          title={t('暂无企业资产')}
          description={t('拖拽素材至画布或时间轴')}
        />
      )}
    </aside>
  )
}
