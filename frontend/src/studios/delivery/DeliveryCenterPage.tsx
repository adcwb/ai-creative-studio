import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useOutletContext } from 'react-router-dom'
import { isLegacyS3Url, isRenderableMediaUrl, resolveMediaUrl } from '../../api'
import { ConfirmDialog } from '../../design-system/components/ConfirmDialog'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioCard } from '../../design-system/components/StudioCard'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioInput } from '../../design-system/components/StudioInput'
import { StudioSegmented } from '../../design-system/components/StudioSegmented'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import { deleteLibraryAsset, listLibraryAssets } from '../../services/assets'
import { deleteTask, listOwnTasks } from '../../services/catalog'
import { deleteEditorProject, exportJianYingDraft, listEditorProjects } from '../../services/editor'
import { useShellStore } from '../../stores/shell'
import { downloadBlob } from '../download'

type DeliveryCategory = 'all' | 'video' | 'image' | 'audio'

interface DeliverableItem {
  id: string
  rawId: string
  category: Exclude<DeliveryCategory, 'all'>
  title: string
  source: 'editor' | 'task' | 'asset'
  mediaUrl: string
  editorProjectId?: string
  createdAt?: string
  healthy: boolean
  legacy: boolean
}

function inferCategory(slotOrKind: string, url: string): Exclude<DeliveryCategory, 'all'> {
  if (/\.(mp4|webm|mov|m4v)(?:$|[?#])/i.test(url) || /video|render_mp4|lipsync/.test(slotOrKind)) {
    return 'video'
  }
  if (/\.(mp3|wav|ogg|m4a|aac)(?:$|[?#])/i.test(url) || slotOrKind.startsWith('audio')) {
    return 'audio'
  }
  return 'image'
}

export function DeliveryCenterPage() {
  const { t, formatDate } = useI18n()
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [items, setItems] = useState<DeliverableItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<unknown>(undefined)
  const [notice, setNotice] = useState('')
  const [category, setCategory] = useState<DeliveryCategory>('all')
  const [searchQuery, setSearchQuery] = useState('')
  const [namePrefix, setNamePrefix] = useState('delivery')
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [exportingId, setExportingId] = useState<string | null>(null)
  const [deletingId, setDeletingId] = useState<string | null>(null)
  const [batchDeleting, setBatchDeleting] = useState(false)
  const [confirmDeleteItems, setConfirmDeleteItems] = useState<DeliverableItem[] | null>(null)
  const loadSeqRef = useRef(0)
  const hasItemsRef = useRef(false)

  const loadDeliverables = useCallback(async () => {
    const seq = ++loadSeqRef.current
    setLoading(true)
    setError(undefined)
    try {
      const [projectsRes, tasksRes, assetsRes] = await Promise.allSettled([
        listEditorProjects(workspaceId),
        listOwnTasks(),
        listLibraryAssets(workspaceId),
      ])
      if (seq !== loadSeqRef.current) return

      const allRejected =
        projectsRes.status === 'rejected' &&
        tasksRes.status === 'rejected' &&
        assetsRes.status === 'rejected'
      if (allRejected) {
        if (!hasItemsRef.current) {
          setError(projectsRes.reason)
        }
        return
      }

      const projects = projectsRes.status === 'fulfilled' ? projectsRes.value : []
      const tasks = tasksRes.status === 'fulfilled' ? tasksRes.value : []
      const assets = assetsRes.status === 'fulfilled' ? assetsRes.value : []
      const collected: DeliverableItem[] = []
      const seenUrls = new Set<string>()

      for (const p of projects) {
        if (!p.last_render_url) continue
        seenUrls.add(p.last_render_url)
        collected.push({
          id: `proj_${p.id}`,
          rawId: p.id,
          category: 'video',
          title: p.title,
          source: 'editor',
          mediaUrl: p.last_render_url,
          editorProjectId: p.id,
          createdAt: p.updated_at,
          healthy: isRenderableMediaUrl(p.last_render_url),
          legacy: isLegacyS3Url(p.last_render_url),
        })
      }

      for (const task of tasks) {
        if (task.status !== 'succeeded') continue
        const res = task.result_json ?? {}
        const url = String(res.media_url ?? res.output_url ?? res.image_url ?? '').trim()
        if (!url || seenUrls.has(url)) continue
        seenUrls.add(url)
        const payload = (task.payload_json?.params ?? task.payload_json ?? {}) as Record<string, unknown>
        const label = String(payload.prompt ?? task.slot_code).slice(0, 40)
        collected.push({
          id: `task_${task.id}`,
          rawId: task.id,
          category: inferCategory(task.slot_code, url),
          title: label || task.id,
          source: 'task',
          mediaUrl: url,
          createdAt: task.created_at,
          healthy: isRenderableMediaUrl(url),
          legacy: isLegacyS3Url(url),
        })
      }

      for (const a of assets) {
        if (!a.media_url || seenUrls.has(a.media_url)) continue
        seenUrls.add(a.media_url)
        collected.push({
          id: `asset_${a.id}`,
          rawId: a.id,
          category: inferCategory(a.kind, a.media_url),
          title: a.name,
          source: 'asset',
          mediaUrl: a.media_url,
          createdAt: a.updated_at,
          healthy: isRenderableMediaUrl(a.media_url),
          legacy: isLegacyS3Url(a.media_url),
        })
      }

      hasItemsRef.current = collected.length > 0
      setItems(collected)
    } catch (err) {
      if (seq === loadSeqRef.current && !hasItemsRef.current) {
        setError(err)
      }
    } finally {
      if (seq === loadSeqRef.current) {
        setLoading(false)
      }
    }
  }, [workspaceId])

  useEffect(() => {
    void loadDeliverables()
  }, [loadDeliverables])

  const filtered = useMemo(() => {
    const q = searchQuery.trim().toLowerCase()
    return items.filter((item) => {
      if (category !== 'all' && item.category !== category) return false
      if (q && !item.title.toLowerCase().includes(q) && !item.id.toLowerCase().includes(q)) return false
      return true
    })
  }, [category, items, searchQuery])

  const triggerDownload = (item: DeliverableItem, idx: number) => {
    if (!item.healthy) return
    const safePrefix = (namePrefix.trim() || 'delivery').replace(/[^a-zA-Z0-9_-]/g, '_')
    const ext = item.category === 'video' ? 'mp4' : item.category === 'audio' ? 'wav' : 'png'
    const a = document.createElement('a')
    a.href = resolveMediaUrl(item.mediaUrl)
    a.download = `${safePrefix}-${idx + 1}-${item.id}.${ext}`
    a.target = '_blank'
    a.rel = 'noopener noreferrer'
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
  }

  const handleBatchDownload = () => {
    const targets = filtered.filter((item) => selectedIds.includes(item.id) && item.healthy)
    targets.forEach((item, idx) => triggerDownload(item, idx))
    if (targets.length > 0) {
      setNotice(`${t('已触发批量下载')} · ${targets.length}`)
    }
  }

  const handleExportManifest = () => {
    const targets = selectedIds.length > 0 ? filtered.filter((i) => selectedIds.includes(i.id)) : filtered
    const manifest = {
      workspace_id: workspaceId,
      exported_at: new Date().toISOString(),
      prefix: namePrefix.trim() || 'delivery',
      count: targets.length,
      items: targets,
    }
    const blob = new Blob([JSON.stringify(manifest, null, 2)], { type: 'application/json' })
    downloadBlob(blob, `${namePrefix.trim() || 'delivery'}-manifest.json`)
    setNotice(t('已导出交付清单 JSON'))
  }

  const handleExportJianYing = async (projectId: string, title: string) => {
    setExportingId(projectId)
    setError(undefined)
    try {
      const zip = await exportJianYingDraft(projectId)
      downloadBlob(zip, `${title || projectId}-jianying.zip`)
      setNotice(`${t('已导出剪映草稿包')}: ${title}`)
    } catch (err) {
      setError(err)
    } finally {
      setExportingId(null)
    }
  }

  const toggleSelect = (id: string) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]))
  }

  const executeDeleteItems = async (targets: DeliverableItem[]) => {
    if (targets.length === 0) return
    const isBatch = targets.length > 1
    if (isBatch) setBatchDeleting(true)
    else setDeletingId(targets[0].id)
    setError(undefined)
    const deletedIds = new Set<string>()
    let firstError: unknown = undefined
    try {
      for (const item of targets) {
        try {
          if (item.source === 'editor') {
            await deleteEditorProject(item.rawId)
          } else if (item.source === 'task') {
            await deleteTask(item.rawId)
          } else {
            await deleteLibraryAsset(item.rawId)
          }
          deletedIds.add(item.id)
        } catch (err) {
          if (firstError === undefined) firstError = err
        }
      }
      if (deletedIds.size > 0) {
        setItems((prev) => {
          const next = prev.filter((item) => !deletedIds.has(item.id))
          hasItemsRef.current = next.length > 0
          return next
        })
        setSelectedIds((prev) => prev.filter((id) => !deletedIds.has(id)))
        setNotice(
          deletedIds.size === 1 ? t('已删除成品') : `${t('已批量删除成品')} · ${deletedIds.size}`,
        )
      }
      if (firstError !== undefined) {
        setError(firstError)
      }
    } finally {
      setDeletingId(null)
      setBatchDeleting(false)
      setConfirmDeleteItems(null)
    }
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('成品交付中心')}</h1>
          <p>{t('集中汇总成片视频、图像设计与音频资产，完成完整性体检、自定义命名下载与剪映草稿交付。')}</p>
        </div>
        <StudioButton onClick={() => void loadDeliverables()}>{t('刷新')}</StudioButton>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {notice && (
        <div>
          <StudioTag tone="success">{notice}</StudioTag>
        </div>
      )}

      <StudioCard title={t('交付筛选与批量导出')}>
        <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap', alignItems: 'center' }}>
          <StudioSegmented<DeliveryCategory>
            size="small"
            value={category}
            onChange={setCategory}
            options={[
              { label: t('全部成品'), value: 'all' },
              { label: t('成片视频'), value: 'video' },
              { label: t('图像设计'), value: 'image' },
              { label: t('音频配音'), value: 'audio' },
            ]}
          />
          <div style={{ flex: '1 1 200px', minWidth: 160 }}>
            <StudioInput
              aria-label={t('搜索成品')}
              placeholder={t('搜索作品名称或编号')}
              value={searchQuery}
              onChange={setSearchQuery}
            />
          </div>
          <div style={{ width: 150 }}>
            <StudioInput
              aria-label={t('命名前缀')}
              placeholder={t('命名前缀')}
              value={namePrefix}
              onChange={setNamePrefix}
            />
          </div>
          <StudioButton disabled={selectedIds.length === 0} onClick={handleBatchDownload}>
            {`${t('批量下载')} (${selectedIds.length})`}
          </StudioButton>
          <StudioButton
            variant="danger"
            disabled={selectedIds.length === 0 || batchDeleting}
            loading={batchDeleting}
            onClick={() => {
              const targets = filtered.filter((item) => selectedIds.includes(item.id))
              if (targets.length > 0) setConfirmDeleteItems(targets)
            }}
          >
            {`${t('批量删除')} (${selectedIds.length})`}
          </StudioButton>
          <StudioButton variant="primary" disabled={filtered.length === 0} onClick={handleExportManifest}>
            {t('导出交付清单')}
          </StudioButton>
        </div>
      </StudioCard>

      {!loading && filtered.length === 0 ? (
        <StudioEmpty title={t('暂无可交付成品')} description={t('完成图像生成、配音合成或剪辑渲染后，作品会自动汇总至此')} />
      ) : (
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))', gap: 12 }}>
          {filtered.map((item, idx) => (
            <div
              key={item.id}
              style={{
                minWidth: 0,
                border: '1px solid var(--studio-hairline)',
                borderRadius: 8,
                padding: 12,
                display: 'flex',
                flexDirection: 'column',
                gap: 8,
                background: 'var(--studio-surface-2)',
              }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6 }}>
                <strong style={{ minWidth: 0, flex: 1, fontSize: 13, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {item.title}
                </strong>
                <StudioTag tone={item.healthy ? 'success' : 'warning'} className="studio-tag-nowrap">
                  {item.legacy ? t('旧版外链') : item.healthy ? t('可交付') : t('需检查')}
                </StudioTag>
              </div>
              {item.healthy && item.category === 'video' && (
                <video controls preload="metadata" src={resolveMediaUrl(item.mediaUrl)} style={{ width: '100%', maxHeight: 160, borderRadius: 6, background: 'black' }} />
              )}
              {item.healthy && item.category === 'image' && (
                <img src={resolveMediaUrl(item.mediaUrl)} alt={item.title} style={{ width: '100%', height: 150, objectFit: 'cover', borderRadius: 6 }} />
              )}
              {item.healthy && item.category === 'audio' && (
                <audio controls preload="metadata" src={resolveMediaUrl(item.mediaUrl)} style={{ width: '100%' }} />
              )}
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 11, color: 'var(--studio-muted)' }}>
                <span>{item.source}</span>
                <span className="studio-tabular">{item.createdAt ? formatDate(item.createdAt) : ''}</span>
              </div>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', marginTop: 'auto' }}>
                <StudioButton
                  size="small"
                  variant={selectedIds.includes(item.id) ? 'primary' : 'default'}
                  onClick={() => toggleSelect(item.id)}
                >
                  {selectedIds.includes(item.id) ? t('已选') : t('选择')}
                </StudioButton>
                <StudioButton size="small" disabled={!item.healthy} onClick={() => triggerDownload(item, idx)}>
                  {t('下载')}
                </StudioButton>
                {item.editorProjectId && (
                  <StudioButton
                    size="small"
                    loading={exportingId === item.editorProjectId}
                    onClick={() => void handleExportJianYing(item.editorProjectId!, item.title)}
                  >
                    {t('导出剪映草稿')}
                  </StudioButton>
                )}
                <StudioButton
                  size="small"
                  variant="danger"
                  loading={deletingId === item.id}
                  disabled={batchDeleting || deletingId === item.id}
                  onClick={() => setConfirmDeleteItems([item])}
                >
                  {t('删除')}
                </StudioButton>
              </div>
            </div>
          ))}
        </div>
      )}

      {confirmDeleteItems && confirmDeleteItems.length > 0 && (
        <ConfirmDialog
          title={confirmDeleteItems.length === 1 ? t('确认删除该成品？') : t('确认批量删除所选成品？')}
          message={
            confirmDeleteItems.length === 1
              ? `${t('删除后将移除对应的工程、任务记录或资产，且无法恢复：')}${confirmDeleteItems[0].title}`
              : `${t('即将永久删除所选成品数量：')}${confirmDeleteItems.length}`
          }
          cancelLabel={t('取消')}
          confirmLabel={t('确认删除')}
          busy={batchDeleting || Boolean(deletingId)}
          onCancel={() => setConfirmDeleteItems(null)}
          onConfirm={() => void executeDeleteItems(confirmDeleteItems)}
        />
      )}
    </div>
  )
}
