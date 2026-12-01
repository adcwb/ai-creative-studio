import { useEffect, useMemo, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioEmpty } from '../design-system/components/StudioEmpty'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import { listLibraryAssets } from '../services/assets'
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

export function DraggableAssetCard({ item }: { item: StudioAssetItem }) {
  const { t } = useI18n()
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
      <div style={{ minWidth: 0 }}>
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
          <div style={{ fontSize: 11, color: 'var(--studio-muted)' }}>{item.meta}</div>
        )}
      </div>
      <StudioTag>{t('插入引用')}</StudioTag>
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
  }, [items, open, workspaceId])

  const effectiveItems = useMemo(() => items ?? remoteItems, [items, remoteItems])

  const filtered = useMemo(
    () => (scope === 'all' ? effectiveItems : effectiveItems.filter((item) => item.scope === scope)),
    [effectiveItems, scope],
  )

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
            <DraggableAssetCard key={item.id} item={item} />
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
