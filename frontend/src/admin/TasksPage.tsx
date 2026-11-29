import { Alert, Table } from 'antd'
import { useCallback, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioStatusTag, type StudioTaskStatus } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  listAllTasks,
  listUsageSummaries,
  reclaimExpiredTasks,
  type TaskItem,
  type UsageSummaryItem,
} from '../services/catalog'

function normalizeTagStatus(st: TaskItem['status']): StudioTaskStatus {
  return st === 'leased' ? 'running' : st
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
        <div style={{ display: 'flex', gap: 10 }}>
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
          <StudioCard title={t('全平台异步任务队列')} eyebrow={`${data.tasks.length}`}>
            <Table<TaskItem>
              rowKey="id"
              size="small"
              pagination={false}
              dataSource={data.tasks}
              columns={[
                { title: t('任务编号'), dataIndex: 'id' },
                { title: t('业务槽位'), dataIndex: 'slot_code' },
                {
                  title: t('状态'),
                  dataIndex: 'status',
                  render: (val: TaskItem['status']) => <StudioStatusTag status={normalizeTagStatus(val)} />,
                },
                {
                  title: t('重试次数'),
                  key: 'att',
                  render: (_, r) => (
                    <span className="studio-tabular">
                      {r.attempt} / {r.max_attempts}
                    </span>
                  ),
                },
                {
                  title: t('异常码'),
                  dataIndex: 'error_code',
                  render: (val?: string) => <code className="studio-tabular">{val || '—'}</code>,
                },
                {
                  title: t('创建时间'),
                  dataIndex: 'created_at',
                  render: (val: string) => <span className="studio-tabular">{formatDate(val)}</span>,
                },
              ]}
            />
          </StudioCard>

          <StudioCard title={t('部门用量台账汇总')} eyebrow={`${data.usage.length}`}>
            <Table<UsageSummaryItem>
              rowKey={(r) => `${r.dept_id}-${r.slot_code}-${r.model_id}`}
              size="small"
              pagination={false}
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
    </div>
  )
}
