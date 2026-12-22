import { useCallback, useEffect, useMemo, useState } from 'react'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../api'
import { MediaUploadButton } from '../components/MediaUploadButton'
import { StudioButton } from '../design-system/components/StudioButton'
import { ConfirmDialog } from '../design-system/components/ConfirmDialog'
import { StudioEmpty } from '../design-system/components/StudioEmpty'
import { StudioError } from '../design-system/components/StudioError'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { SendToTargetDialog, type HandoffSelection } from '../design-system/components/SendToTargetDialog'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import {
  deleteLibraryAsset,
  listAssetReferences,
  listLibraryAssets,
  type AssetReferenceItem,
  type LibraryAssetKind,
  type LibraryAssetScope,
} from '../services/assets'
import { handoffClipsToEditor, handoffImageToCanvas } from '../services/handoff'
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
  onSend,
  isFavorite = false,
  onToggleFavorite,
  deleting,
}: {
  item: StudioAssetItem
  onDelete?: (id: string) => void
  onSend?: (item: StudioAssetItem) => void
  isFavorite?: boolean
  onToggleFavorite?: (id: string) => void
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
      <div style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0 }}>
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
            title={item.name}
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
        {legacy && (
          <StudioTag tone="warning" className="studio-tag-nowrap">
            s3://
          </StudioTag>
        )}
      </div>
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'flex-end',
          gap: 4,
          flexWrap: 'wrap',
          paddingTop: 6,
          borderTop: '1px solid var(--studio-hairline)',
        }}
      >
        {onToggleFavorite && (
          <StudioButton
            size="small"
            variant="text"
            ariaLabel={`${isFavorite ? t('取消收藏') : t('收藏资产')} ${item.name}`}
            onClick={() => onToggleFavorite(item.id)}
          >
            {isFavorite ? '★' : '☆'}
          </StudioButton>
        )}
        {onSend && renderable && (
          <StudioButton
            size="small"
            variant="text"
            ariaLabel={`${t('发送')} ${item.name}`}
            onClick={() => onSend(item)}
          >
            {t('发送')}
          </StudioButton>
        )}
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
  const [kindFilter, setKindFilter] = useState<'all' | LibraryAssetKind>('all')
  const [searchQuery, setSearchQuery] = useState('')
  const [favoritesOnly, setFavoritesOnly] = useState(false)
  const [favoriteIds, setFavoriteIds] = useState<Set<string>>(() => {
    try {
      const raw = window.localStorage.getItem(`studio.assets.favorites.${workspaceId}`)
      if (raw) return new Set(JSON.parse(raw) as string[])
    } catch {
      // ignore unavailable localStorage
    }
    return new Set()
  })
  const [remoteItems, setRemoteItems] = useState<StudioAssetItem[]>([])
  const [uploadName, setUploadName] = useState('')
  const [uploadKind, setUploadKind] = useState<LibraryAssetKind>('image')
  const [uploadScope, setUploadScope] = useState<LibraryAssetScope>('self')
  const [uploadError, setUploadError] = useState<unknown>(undefined)
  const [deletingId, setDeletingId] = useState('')
  const [confirmDelete, setConfirmDelete] = useState<{ item: StudioAssetItem; refs: AssetReferenceItem[] } | null>(null)
  const [sendingItem, setSendingItem] = useState<StudioAssetItem | null>(null)
  const [sendingBusy, setSendingBusy] = useState(false)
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

  const filtered = useMemo(() => {
    const q = searchQuery.trim().toLowerCase()
    return effectiveItems.filter((item) => {
      if (scope !== 'all' && item.scope !== scope) return false
      if (kindFilter !== 'all' && item.kind !== kindFilter) return false
      if (favoritesOnly && !favoriteIds.has(item.id)) return false
      if (q && !item.name.toLowerCase().includes(q) && !(item.meta ?? '').toLowerCase().includes(q)) return false
      return true
    })
  }, [effectiveItems, favoriteIds, favoritesOnly, kindFilter, scope, searchQuery])

  const toggleFavorite = useCallback(
    (id: string) => {
      setFavoriteIds((prev) => {
        const next = new Set(prev)
        if (next.has(id)) next.delete(id)
        else next.add(id)
        try {
          window.localStorage.setItem(`studio.assets.favorites.${workspaceId}`, JSON.stringify([...next]))
        } catch {
          // ignore unavailable localStorage
        }
        return next
      })
    },
    [workspaceId],
  )

  const performDeleteAsset = async (assetId: string) => {
    setDeletingId(assetId)
    setUploadError(undefined)
    try {
      await deleteLibraryAsset(assetId)
      setRemoteItems((prev) => prev.filter((it) => it.id !== assetId))
      setConfirmDelete(null)
      if (typeof window !== 'undefined') {
        window.dispatchEvent(new CustomEvent('studio-assets-updated', { detail: { deletedId: assetId } }))
      }
    } catch (err) {
      setUploadError(err)
    } finally {
      setDeletingId('')
    }
  }

  const handleDeleteAsset = async (assetId: string) => {
    const target = effectiveItems.find((it) => it.id === assetId)
    if (items === undefined && target) {
      try {
        const refs = await listAssetReferences(assetId)
        if (refs.length > 0) {
          setConfirmDelete({ item: target, refs })
          return
        }
      } catch {
        // proceed with normal delete when reference check fails
      }
    }
    await performDeleteAsset(assetId)
  }

  const handleConfirmSendAsset = async (selection: HandoffSelection) => {
    if (!sendingItem) return
    setSendingBusy(true)
    setUploadError(undefined)
    try {
      const isMediaTimeline = sendingItem.kind === 'audio' || sendingItem.kind === 'video'
      if (isMediaTimeline) {
        await handoffClipsToEditor({
          workspaceId,
          project: selection.project,
          newProjectTitle: selection.newTitle,
          fallbackProjectTitle: sendingItem.name || t('配音快剪工程'),
          trackKind: sendingItem.kind === 'audio' ? 'voice' : 'video',
          trackId: selection.trackId,
          trackName: sendingItem.kind === 'audio' ? t('配音轨') : t('视频轨'),
          insertMode: selection.insertMode,
          customStartMs: selection.customStartMs,
          clips: [
            {
              id: `asset_${sendingItem.id}_${Date.now()}`,
              label: sendingItem.name,
              media_url: sendingItem.media_url,
              duration_ms: 3000,
              trim_in_ms: 0,
              trim_out_ms: 3000,
              volume: 1,
            },
          ],
        })
      } else {
        await handoffImageToCanvas({
          workspaceId,
          boardId: selection.targetId,
          newBoardTitle: selection.newTitle,
          fallbackBoardTitle: t('默认创作画板'),
          nodeTitle: sendingItem.name,
          mediaUrl: sendingItem.media_url,
          dataJson: {
            asset_id: sendingItem.id,
            asset_name: sendingItem.name,
            asset_url: sendingItem.media_url,
            image_url: sendingItem.media_url,
          },
        })
      }
      setSendingItem(null)
    } catch (err) {
      setUploadError(err)
      throw err
    } finally {
      setSendingBusy(false)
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

      <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
        <StudioInput
          aria-label={t('搜索素材')}
          placeholder={t('搜索名称或描述')}
          value={searchQuery}
          onChange={setSearchQuery}
        />
        <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
          <div style={{ flex: 1 }}>
            <StudioSelect
              size="small"
              aria-label={t('素材类型筛选')}
              value={kindFilter}
              options={[
                { label: t('全部类型'), value: 'all' },
                { label: 'image', value: 'image' },
                { label: 'video', value: 'video' },
                { label: 'audio', value: 'audio' },
                { label: 'character', value: 'character' },
                { label: 'scene', value: 'scene' },
                { label: 'prop', value: 'prop' },
                { label: 'brand', value: 'brand' },
              ]}
              onChange={(v) => setKindFilter(v as 'all' | LibraryAssetKind)}
            />
          </div>
          <StudioButton
            size="small"
            variant={favoritesOnly ? 'primary' : 'default'}
            active={favoritesOnly}
            onClick={() => setFavoritesOnly((prev) => !prev)}
          >
            {favoritesOnly ? t('已收藏') : t('收藏')}
          </StudioButton>
        </div>
      </div>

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
              isFavorite={favoriteIds.has(item.id)}
              onToggleFavorite={toggleFavorite}
              onSend={items === undefined ? (it) => setSendingItem(it) : undefined}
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
      {confirmDelete && (
        <ConfirmDialog
          title={t('素材正在被引用')}
          message={`${confirmDelete.item.name} (${confirmDelete.refs.length}): ${confirmDelete.refs
            .map((ref) => `${ref.module}: ${ref.target_title}${ref.detail ? ` (${ref.detail})` : ''}`)
            .join('；')}`}
          confirmLabel={t('仍然删除')}
          busy={deletingId === confirmDelete.item.id}
          error={uploadError ? (uploadError instanceof Error ? uploadError.message : String(uploadError)) : undefined}
          onCancel={() => setConfirmDelete(null)}
          onConfirm={() => void performDeleteAsset(confirmDelete.item.id)}
        />
      )}
      {sendingItem && (
        <SendToTargetDialog
          mode={sendingItem.kind === 'audio' || sendingItem.kind === 'video' ? 'editor' : 'canvas'}
          workspaceId={workspaceId}
          title={t('发送素材')}
          defaultNewTitle={sendingItem.name}
          defaultTrackKind={sendingItem.kind === 'audio' ? 'voice' : 'video'}
          busy={sendingBusy}
          onConfirm={handleConfirmSendAsset}
          onClose={() => setSendingItem(null)}
        />
      )}
    </aside>
  )
}
