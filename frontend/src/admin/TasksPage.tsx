import { Alert, Table } from 'antd'
import { useCallback, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioError } from '../design-system/components/StudioError'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioStatusTag, StudioTag, type StudioTaskStatus } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  listAllTasks,
  listUsageSummaries,
  reclaimExpiredTasks,
  type TaskItem,
  type UsageSummaryItem,
} from '../services/catalog'
import {
  extractTaskLatencyMs,
  extractTaskUsage,
  formatLatency,
  formatTaskUsageSummary,
} from '../utils/taskUsage'

function normalizeTagStatus(st: TaskItem['status']): StudioTaskStatus {
  return st === 'leased' ? 'running' : st
}

function extractAdminTaskSummary(task: TaskItem): string {
  const payload = task.payload_json ?? {}
  const params =
    payload.params && typeof payload.params === 'object'
      ? (payload.params as Record<string, unknown>)
      : payload
  const raw = params.prompt ?? payload.prompt ?? params.script ?? params.text
  if (typeof raw === 'string' && raw.trim()) return raw.trim()
  return task.error_message || '—'
}

export function TasksPage() {
  const { t, formatDate } = useI18n()
  const loadAll = useCallback(async () => {
    const [tasks, usage] = await Promise.all([listAllTasks(), listUsageSummaries()])
    return { tasks, usage }
  }, [])
  const { data, error, loading, reload } = useLoad(loadAll)

  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const [actionError, setActionError] = useState<unknown>(undefined)
  const [detailTask, setDetailTask] = useState<TaskItem | null>(null)

  async function onReclaim() {
    setBusy(true)
    setNotice('')
    setActionError(undefined)
    try {
      const res = await reclaimExpiredTasks()
      setNotice(`${t('已回收过期租约任务数')}: ${res.reclaimed}`)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('异步任务与异常补偿')}</h1>
          <p>{t('监控 PostgreSQL 单事务租约任务队列表状态、超期租约自动/手动回收及部门级算力用量台账。')}</p>
        </div>
        <div className="studio-header-actions">
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <StudioButton variant="primary" disabled={busy} onClick={() => void onReclaim()}>
            {t('回收超时租约')}
          </StudioButton>
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {notice && <Alert type="info" showIcon title={notice} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <>
          <section className="studio-stat-strip" aria-label={t('任务队列状态摘要')}>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('平台总任务')}</span>
              <strong className="studio-stat-value studio-tabular">{data.tasks.length}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('运行与排队')}</span>
              <strong className="studio-stat-value studio-tabular">
                {data.tasks.filter((x) => x.status === 'queued' || x.status === 'leased' || x.status === 'running').length}
              </strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('执行成功')}</span>
              <strong className="studio-stat-value studio-tabular">
                {data.tasks.filter((x) => x.status === 'succeeded').length}
              </strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('失败异常')}</span>
              <strong className="studio-stat-value studio-tabular">
                {data.tasks.filter((x) => x.status === 'failed').length}
              </strong>
            </div>
          </section>

          <StudioCard title={t('全平台异步任务队列')} eyebrow={`${data.tasks.length}`}>
            <Table<TaskItem>
              rowKey="id"
              size="small"
              pagination={{ pageSize: 10, showSizeChanger: true, pageSizeOptions: ['10', '20', '50'] }}
              scroll={{ x: 960 }}
              dataSource={data.tasks}
              columns={[
                { title: t('任务编号'), dataIndex: 'id', width: 170, ellipsis: true },
                { title: t('业务槽位'), dataIndex: 'slot_code', width: 160, ellipsis: true },
                {
                  title: t('提示词 / 摘要'),
                  key: 'summary',
                  ellipsis: true,
                  render: (_, r) => extractAdminTaskSummary(r),
                },
                {
                  title: t('状态'),
                  dataIndex: 'status',
                  width: 100,
                  render: (val: TaskItem['status']) => <StudioStatusTag status={normalizeTagStatus(val)} />,
                },
                {
                  title: t('重试次数'),
                  key: 'att',
                  width: 90,
                  render: (_, r) => (
                    <span className="studio-tabular">
                      {r.attempt} / {r.max_attempts}
                    </span>
                  ),
                },
                {
                  title: t('异常码'),
                  dataIndex: 'error_code',
                  width: 120,
                  ellipsis: true,
                  render: (val?: string) => <code className="studio-tabular">{val || '—'}</code>,
                },
                {
                  title: t('创建时间'),
                  dataIndex: 'created_at',
                  width: 160,
                  render: (val: string) => <span className="studio-tabular">{formatDate(val)}</span>,
                },
                {
                  title: t('操作'),
                  key: 'actions',
                  width: 84,
                  render: (_, r) => (
                    <StudioButton
                      size="small"
                      data-testid={`admin-task-detail-${r.id}`}
                      onClick={() => setDetailTask(r)}
                    >
                      {t('详情')}
                    </StudioButton>
                  ),
                },
              ]}
            />
          </StudioCard>

          <StudioCard title={t('部门用量台账汇总')} eyebrow={`${data.usage.length}`}>
            <Table<UsageSummaryItem>
              rowKey={(r) => `${r.dept_id}-${r.slot_code}-${r.model_id}`}
              size="small"
              pagination={{ pageSize: 10, showSizeChanger: true, pageSizeOptions: ['10', '20', '50'] }}
              scroll={{ x: 780 }}
              dataSource={data.usage}
              columns={[
                { title: t('部门编号'), dataIndex: 'dept_id' },
                { title: t('业务槽位'), dataIndex: 'slot_code' },
                { title: t('模型'), dataIndex: 'model_id' },
                {
                  title: t('调用次数'),
                  dataIndex: 'request_count',
                  render: (val: number) => <span className="studio-tabular">{val}</span>,
                },
                {
                  title: t('Token 计数'),
                  key: 'tokens',
                  render: (_, r) => (
                    <span className="studio-tabular">
                      {r.input_tokens} / {r.output_tokens}
                    </span>
                  ),
                },
                {
                  title: t('媒体秒数'),
                  dataIndex: 'media_seconds',
                  render: (val: number) => <span className="studio-tabular">{val.toFixed(1)}s</span>,
                },
              ]}
            />
          </StudioCard>
        </>
      )}

      {detailTask && (
        <StudioDialog
          title={`${t('任务详情')} · ${detailTask.id}`}
          width={780}
          onClose={() => setDetailTask(null)}
        >
          <div
            data-testid="admin-task-detail-dialog"
            style={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, overflow: 'hidden' }}
          >
            <div className="studio-dialog-body" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center' }}>
                <StudioStatusTag status={normalizeTagStatus(detailTask.status)} />
                <StudioTag>{detailTask.slot_code}</StudioTag>
                <StudioTag>{`${t('重试次数')}: ${detailTask.attempt} / ${detailTask.max_attempts}`}</StudioTag>
              </div>
              <dl className="studio-detail-kv">
                <div className="studio-detail-kv-item">
                  <dt>{t('任务编号')}</dt>
                  <dd className="studio-mono">{detailTask.id}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('部门编号')}</dt>
                  <dd className="studio-mono">{detailTask.dept_id || '—'}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('创建时间')}</dt>
                  <dd className="studio-tabular">
                    {detailTask.created_at ? formatDate(detailTask.created_at) : '—'}
                  </dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('异常码')}</dt>
                  <dd className="studio-mono">{detailTask.error_code || '—'}</dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('Token / 用量')}</dt>
                  <dd className="studio-tabular">
                    {formatTaskUsageSummary(
                      extractTaskUsage(detailTask.result_json),
                      t,
                      detailTask.status,
                    )}
                  </dd>
                </div>
                <div className="studio-detail-kv-item">
                  <dt>{t('执行耗时')}</dt>
                  <dd className="studio-tabular">
                    {formatLatency(extractTaskLatencyMs(detailTask.result_json))}
                  </dd>
                </div>
              </dl>
              {(detailTask.error_message || detailTask.error_code) && (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                  <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-danger)' }}>
                    {t('异常信息')}
                  </span>
                  <div
                    className="studio-detail-prompt-box"
                    style={{ borderColor: 'var(--studio-danger)', color: 'var(--studio-danger)' }}
                  >
                    {detailTask.error_message || detailTask.error_code}
                  </div>
                </div>
              )}
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                  {t('原始参数 (JSON)')}
                </span>
                <pre className="studio-detail-prompt-box studio-mono" style={{ margin: 0, fontSize: 11 }}>
                  {JSON.stringify(detailTask.payload_json ?? {}, null, 2)}
                </pre>
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <span style={{ fontSize: 12, fontWeight: 600, color: 'var(--studio-muted)' }}>
                  {t('返回结果 (JSON)')}
                </span>
                <pre className="studio-detail-prompt-box studio-mono" style={{ margin: 0, fontSize: 11 }}>
                  {JSON.stringify(detailTask.result_json ?? {}, null, 2)}
                </pre>
              </div>
            </div>
            <div className="studio-dialog-actions">
              <StudioButton size="small" onClick={() => setDetailTask(null)}>
                {t('关闭')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
