import { Table } from 'antd'
import { useCallback, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioError } from '../design-system/components/StudioError'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioStatusTag, type StudioTaskStatus } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import { cancelTask, listOwnTasks, type TaskItem } from '../services/catalog'

function mapStatus(st: TaskItem['status']): StudioTaskStatus {
  return st === 'leased' ? 'running' : st
}

export function TaskCenterPanel() {
  const { t, formatDate } = useI18n()
  const loadTasks = useCallback(() => listOwnTasks(), [])
  const { data, error, loading, reload } = useLoad(loadTasks)
  const [busyID, setBusyID] = useState<string | null>(null)
  const [actionError, setActionError] = useState<unknown>(undefined)

  async function onCancel(id: string) {
    setBusyID(id)
    setActionError(undefined)
    try {
      await cancelTask(id)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusyID(null)
    }
  }

  return (
    <div className="studio-form-stack">
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <span style={{ fontSize: 12, color: 'var(--studio-muted)' }}>
          {t('展示当前账户提交至模型与 GPU 算力任务队列的异步作业。')}
        </span>
        <StudioButton size="small" onClick={reload}>
          {t('刷新')}
        </StudioButton>
      </div>

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {loading && !data && <StudioSkeleton shape="card" rows={4} />}

      {data && (
        <Table<TaskItem>
          rowKey="id"
          size="small"
          pagination={false}
          dataSource={data}
          columns={[
            { title: t('业务槽位'), dataIndex: 'slot_code' },
            {
              title: t('状态'),
              dataIndex: 'status',
              render: (val: TaskItem['status']) => <StudioStatusTag status={mapStatus(val)} />,
            },
            {
              title: t('创建时间'),
              dataIndex: 'created_at',
              render: (val: string) => <span className="studio-tabular">{formatDate(val)}</span>,
            },
            {
              title: t('操作'),
              key: 'actions',
              render: (_, r) =>
                r.status === 'queued' || r.status === 'leased' || r.status === 'running' ? (
                  <StudioButton size="small" disabled={busyID === r.id} onClick={() => void onCancel(r.id)}>
                    {t('取消')}
                  </StudioButton>
                ) : (
                  '—'
                ),
            },
          ]}
        />
      )}
    </div>
  )
}
