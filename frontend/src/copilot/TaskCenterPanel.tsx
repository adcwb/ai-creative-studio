import { Table } from 'antd'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { isRenderableMediaUrl, resolveMediaUrl } from '../api'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioError } from '../design-system/components/StudioError'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioStatusTag, StudioTag, type StudioTaskStatus } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import { cancelTask, retryTask, listOwnTasks, type TaskItem } from '../services/catalog'
import {
  extractTaskLatencyMs,
  extractTaskUsage,
  formatLatency,
  formatTaskUsageSummary,
} from '../utils/taskUsage'

function mapStatus(st: TaskItem['status']): StudioTaskStatus {
  return st === 'leased' ? 'running' : st
}

function extractTaskPrompt(task: TaskItem): string {
  const payload = task.payload_json ?? {}
  const params =
    payload.params && typeof payload.params === 'object'
      ? (payload.params as Record<string, unknown>)
      : payload
  const raw = params.prompt ?? payload.prompt ?? params.script ?? params.text
  return typeof raw === 'string' && raw.trim() ? raw.trim() : ''
}

function extractTaskMedia(task: TaskItem): string {
  const res = task.result_json
  if (!res || typeof res !== 'object') return ''
  for (const k of ['media_url', 'image_url', 'output_url'] as const) {
    const val = res[k]
    if (typeof val === 'string' && val.trim()) return val.trim()
  }
  return ''
}

function resolveTaskSourceRoute(task: TaskItem): string {
  const slot = task.slot_code
  const extra = (task.payload_json?.extra ?? {}) as Record<string, unknown>
  if (slot.startsWith('editor.')) {
    const pid = typeof extra.project_id === 'string' ? extra.project_id : ''
    return pid ? `/studio/editor?project=${encodeURIComponent(pid)}` : '/studio/editor'
  }
  if (slot.startsWith('canvas.')) {
    const bid = typeof extra.board_id === 'string' ? extra.board_id : ''
    return bid ? `/studio/canvas?boardId=${encodeURIComponent(bid)}` : '/studio/canvas'
  }
  if (slot.startsWith('drama.')) return '/studio/drama'
  if (slot.startsWith('audio.')) return '/studio/audio'
  if (slot.startsWith('avatar.')) return '/studio/avatar'
  return '/studio/image'
}

export function TaskCenterPanel() {
  const { t, formatDate } = useI18n()
  const navigate = useNavigate()
  const prevActiveIdsRef = useRef<Set<string>>(new Set())
  const [completionNotice, setCompletionNotice] = useState('')
  const loadTasks = useCallback(async () => {
    const list = await listOwnTasks()
    const prev = prevActiveIdsRef.current
    const finished = list.filter((item) => prev.has(item.id) && (item.status === 'succeeded' || item.status === 'failed'))
    if (finished.length > 0) {
      setCompletionNotice(`${finished.length}`)
    }
    prevActiveIdsRef.current = new Set(
      list.filter((item) => item.status === 'queued' || item.status === 'leased' || item.status === 'running').map((item) => item.id),
    )
    return list
  }, [])
  const { data, error, loading, reload } = useLoad(loadTasks)
  const [busyID, setBusyID] = useState<string | null>(null)
  const [batchBusy, setBatchBusy] = useState(false)
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [actionError, setActionError] = useState<unknown>(undefined)
  const [searchQuery, setSearchQuery] = useState('')
  const [statusFilter, setStatusFilter] = useState<'all' | 'succeeded' | 'active' | 'failed'>('all')
  const [detailID, setDetailID] = useState<string | null>(null)
  const detailTask = data?.find((item) => item.id === detailID)
  useEffect(() => {
    if (loading || !data?.some((item) => ['queued', 'leased', 'running'].includes(item.status))) return
    const timer = window.setTimeout(reload, 2500)
    return () => window.clearTimeout(timer)
  }, [data, loading, reload])

  const queueRanks = useMemo(() => {
    const ranks = new Map<string, number>()
    let idx = 1
    for (const item of data ?? []) {
      if (item.status === 'queued') ranks.set(item.id, idx++)
    }
    return ranks
  }, [data])

  const filteredData = useMemo(() => {
    const list = data ?? []
    const q = searchQuery.trim().toLowerCase()
    return list.filter((item) => {
      if (statusFilter === 'succeeded' && item.status !== 'succeeded') return false
      if (
        statusFilter === 'active' &&
        item.status !== 'queued' &&
        item.status !== 'leased' &&
        item.status !== 'running'
      ) {
        return false
      }
      if (statusFilter === 'failed' && item.status !== 'failed' && item.status !== 'cancelled') {
        return false
      }
      if (!q) return true
      const promptText = extractTaskPrompt(item).toLowerCase()
      return (
        item.id.toLowerCase().includes(q) ||
        item.slot_code.toLowerCase().includes(q) ||
        promptText.includes(q)
      )
    })
  }, [data, searchQuery, statusFilter])

  async function changeTask(id: string, action: typeof cancelTask) {
    setBusyID(id)
    setActionError(undefined)
    try {
      await action(id)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusyID(null)
    }
  }

  return (
    <div className="studio-form-stack">
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
        <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
          {t('展示当前账户提交至模型与 GPU 算力任务队列的异步作业。')}
        </span>
        <StudioButton size="small" onClick={reload}>
          {t('刷新')}
        </StudioButton>
      </div>

      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
        <div style={{ flex: '1 1 200px', minWidth: 160 }}>
          <StudioInput
            value={searchQuery}
            aria-label={t('搜索历史记录')}
            placeholder={t('搜索提示词、任务 ID 或槽位…')}
            onChange={setSearchQuery}
          />
        </div>
        <div style={{ width: 128 }}>
          <StudioSelect
            size="small"
            aria-label={t('按状态筛选')}
            value={statusFilter}
            options={[
              { label: t('全部状态'), value: 'all' },
              { label: t('已完成'), value: 'succeeded' },
              { label: t('进行中'), value: 'active' },
              { label: t('已失败'), value: 'failed' },
            ]}
            onChange={(val) => setStatusFilter(val as 'all' | 'succeeded' | 'active' | 'failed')}
          />
        </div>
      </div>

      {completionNotice && (
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
          <StudioTag tone="success">{`${t('任务状态已更新')} · ${completionNotice}`}</StudioTag>
          <StudioButton size="small" variant="text" onClick={() => setCompletionNotice('')}>
            {t('关闭')}
          </StudioButton>
        </div>
      )}

      {selectedIds.length > 0 && (
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 8,
            flexWrap: 'wrap',
            padding: '8px 10px',
            borderRadius: 8,
            border: '1px solid var(--studio-hairline)',
            background: 'var(--studio-surface-2)',
          }}
        >
          <span className="studio-tabular" style={{ fontSize: 12 }}>
            {`${t('已选')} ${selectedIds.length}`}
          </span>
          <div style={{ display: 'flex', gap: 6 }}>
            <StudioButton
              size="small"
              loading={batchBusy}
              onClick={async () => {
                const targets = (data ?? []).filter((item) => selectedIds.includes(item.id) && (item.status === 'failed' || item.status === 'cancelled'))
                if (!targets.length) return
                setBatchBusy(true)
                setActionError(undefined)
                try {
                  for (const item of targets) await retryTask(item.id)
                  setSelectedIds([])
                  await reload()
                } catch (err) {
                  setActionError(err)
                } finally {
                  setBatchBusy(false)
                }
              }}
            >
              {t('批量重试')}
            </StudioButton>
            <StudioButton
              size="small"
              loading={batchBusy}
              onClick={async () => {
                const targets = (data ?? []).filter((item) => selectedIds.includes(item.id) && ['queued', 'leased', 'running'].includes(item.status))
                if (!targets.length) return
                setBatchBusy(true)
                setActionError(undefined)
                try {
                  for (const item of targets) await cancelTask(item.id)
                  setSelectedIds([])
                  await reload()
                } catch (err) {
                  setActionError(err)
                } finally {
                  setBatchBusy(false)
                }
              }}
            >
              {t('批量取消')}
            </StudioButton>
            <StudioButton size="small" variant="text" onClick={() => setSelectedIds([])}>
              {t('清空选择')}
            </StudioButton>
          </div>
        </div>
      )}

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {loading && !data && <StudioSkeleton shape="card" rows={4} />}

      {data && (
        <Table<TaskItem>
          rowKey="id"
          size="small"
          pagination={{ pageSize: 8, showSizeChanger: true, pageSizeOptions: ['8', '15', '30'], size: 'small' }}
          scroll={{ x: 980, y: 400 }}
          rowSelection={{
            selectedRowKeys: selectedIds,
            onChange: (keys) => setSelectedIds(keys.map(String)),
          }}
          dataSource={filteredData}
          columns={[
            {
              title: t('业务槽位'),
              dataIndex: 'slot_code',
              width: 140,
              ellipsis: true,
            },
            {
              title: t('提示词 / 摘要'),
              key: 'summary',
              width: 220,
              ellipsis: true,
              render: (_, r) => extractTaskPrompt(r) || r.error_message || '—',
            },
            {
              title: t('状态'),
              dataIndex: 'status',
              width: 120,
              render: (val: TaskItem['status'], r) => (
                <div style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
                  <StudioStatusTag status={mapStatus(val)} />
                  {val === 'queued' && queueRanks.has(r.id) && (
                    <span className="studio-tabular" style={{ fontSize: 11, color: 'var(--studio-muted)' }}>
                      #{queueRanks.get(r.id)}
                    </span>
                  )}
                </div>
              ),
            },
            {
              title: t('Token / 用量'),
              key: 'usage',
              width: 150,
              ellipsis: true,
              render: (_, r) => (
                <span className="studio-tabular">
                  {formatTaskUsageSummary(extractTaskUsage(r.result_json), t, r.status)}
                </span>
              ),
            },
            {
              title: t('创建时间'),
              dataIndex: 'created_at',
              width: 140,
              render: (val: string) => <span className="studio-tabular">{formatDate(val)}</span>,
            },
            {
              title: t('操作'),
              key: 'actions',
              width: 156,
              fixed: 'right',
              render: (_, r) => {
                const isActive =
                  r.status === 'queued' || r.status === 'leased' || r.status === 'running'
                return (
                  <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                    <StudioButton
                      size="small"
                      data-testid={`task-center-detail-${r.id}`}
                      onClick={() => setDetailID(r.id)}
                    >
                      {t('详情')}
                    </StudioButton>
                    <StudioButton
                      size="small"
                      variant="text"
                      onClick={() => navigate(resolveTaskSourceRoute(r))}
                    >
                      {t('来源')}
                    </StudioButton>
                    {(r.status === 'failed' || r.status === 'cancelled') && (
                      <StudioButton size="small" disabled={busyID === r.id} onClick={() => void changeTask(r.id, retryTask)}>
                        {t('重试')}
                      </StudioButton>
                    )}
                    {isActive && (
                      <StudioButton
                        size="small"
                        disabled={busyID === r.id}
                        onClick={() => void changeTask(r.id, cancelTask)}
                      >
                        {t('取消')}
                      </StudioButton>
                    )}
                  </div>
                )
              },
            },
          ]}
        />
      )}

      {detailTask && (
        <StudioDialog
          title={`${t('任务详情')} · ${detailTask.id}`}
          width={760}
          onClose={() => setDetailID(null)}
        >
          {(() => {
            const promptText = extractTaskPrompt(detailTask)
            const mediaUrl = extractTaskMedia(detailTask)
            const isActive =
              detailTask.status === 'queued' ||
              detailTask.status === 'leased' ||
              detailTask.status === 'running'
            return (
              <div
                data-testid="task-center-detail-dialog"
                style={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, overflow: 'hidden' }}
              >
                <div className="studio-dialog-body" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center' }}>
                    <StudioStatusTag status={mapStatus(detailTask.status)} />
                    <StudioTag>{detailTask.slot_code}</StudioTag>
                    <StudioTag>{`${t('重试次数')}: ${detailTask.attempt} / ${detailTask.max_attempts}`}</StudioTag>
                  </div>

                  <dl className="studio-detail-kv">
                    <div className="studio-detail-kv-item">
                      <dt>{t('任务编号')}</dt>
                      <dd className="studio-mono">{detailTask.id}</dd>
                    </div>
                    <div className="studio-detail-kv-item">
                      <dt>{t('执行耗时')}</dt>
                      <dd className="studio-tabular">
                        {formatLatency(extractTaskLatencyMs(detailTask.result_json))}
                      </dd>
                    </div>
                    <div className="studio-detail-kv-item" style={{ gridColumn: 'span 2' }}>
                      <dt>{t('Token / 用量')}</dt>
                      <dd className="studio-tabular">
                        {formatTaskUsageSummary(
                          extractTaskUsage(detailTask.result_json),
                          t,
                          detailTask.status,
                        )}
                      </dd>
                    </div>
                    <div className="studio-detail-kv-item" style={{ gridColumn: 'span 2' }}>
                      <dt>{t('创建时间')}</dt>
                      <dd className="studio-tabular">{detailTask.created_at ? formatDate(detailTask.created_at) : '—'}</dd>
                    </div>
                  </dl>

                  {promptText && (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                      <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                        {t('提示词 / 摘要')}
                      </span>
                      <div className="studio-detail-prompt-box">{promptText}</div>
                    </div>
                  )}

                  {isRenderableMediaUrl(mediaUrl) && (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                      <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                        {t('结果预览')}
                      </span>
                      {/\.(mp4|webm|mov|m4v)(?:$|[?#])/i.test(mediaUrl) || /video|render_mp4|lipsync/.test(detailTask.slot_code) ? (
                        <video
                          controls
                          preload="metadata"
                          src={resolveMediaUrl(mediaUrl)}
                          style={{
                            display: 'block',
                            maxWidth: '100%',
                            maxHeight: 320,
                            borderRadius: 8,
                            border: '1px solid var(--studio-hairline)',
                            background: 'var(--studio-canvas)',
                          }}
                        />
                      ) : /\.(mp3|wav|ogg|m4a|aac)(?:$|[?#])/i.test(mediaUrl) || detailTask.slot_code.startsWith('audio.') ? (
                        <audio controls preload="metadata" src={resolveMediaUrl(mediaUrl)} style={{ width: '100%' }} />
                      ) : <img
                        src={resolveMediaUrl(mediaUrl)}
                        alt={promptText || detailTask.id}
                        style={{
                          display: 'block',
                          maxWidth: '100%',
                          maxHeight: 280,
                          objectFit: 'contain',
                          borderRadius: 8,
                          border: '1px solid var(--studio-hairline)',
                          background: 'var(--studio-canvas)',
                        }}
                      />}
                    </div>
                  )}

                  {(detailTask.error_message || detailTask.error_code) && (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                      <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-danger)' }}>
                        {t('异常信息')}
                      </span>
                      <div
                        className="studio-detail-prompt-box"
                        style={{ borderColor: 'var(--studio-danger)', color: 'var(--studio-danger)' }}
                      >
                        {detailTask.error_code ? `[${detailTask.error_code}] ` : ''}
                        {detailTask.error_message || ''}
                      </div>
                    </div>
                  )}

                  <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                    <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                      {t('输入/输出参数')}
                    </span>
                    <pre className="studio-detail-prompt-box studio-mono" style={{ margin: 0, fontSize: 11 }}>
                      {JSON.stringify(
                        { payload: detailTask.payload_json ?? {}, result: detailTask.result_json ?? {} },
                        null,
                        2,
                      )}
                    </pre>
                  </div>
                </div>
                <div className="studio-dialog-actions">
                  {(detailTask.status === 'failed' || detailTask.status === 'cancelled') && (
                      <StudioButton size="small" disabled={busyID === detailTask.id} onClick={() => void changeTask(detailTask.id, retryTask)}>
                        {t('重试')}
                      </StudioButton>
                    )}
                    {isActive && (
                    <StudioButton
                      size="small"
                      variant="danger"
                      disabled={busyID === detailTask.id}
                      onClick={() => {
                        void changeTask(detailTask.id, cancelTask)
                        setDetailID(null)
                      }}
                    >
                      {t('取消')}
                    </StudioButton>
                  )}
                  <StudioButton size="small" onClick={() => setDetailID(null)}>
                    {t('关闭')}
                  </StudioButton>
                </div>
              </div>
            )
          })()}
        </StudioDialog>
      )}
    </div>
  )
}
