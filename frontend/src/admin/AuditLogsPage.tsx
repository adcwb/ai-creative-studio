import { Table } from 'antd'
import { useCallback, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import { listAuditLogs, type AuditLogEntry } from '../services/iam'

export function AuditLogsPage() {
  const { t, formatDate } = useI18n()
  const [actionFilter, setActionFilter] = useState('')

  const loadLogs = useCallback(
    () => listAuditLogs({ action: actionFilter.trim() || undefined, limit: 100 }),
    [actionFilter],
  )
  const { data, error, loading, reload } = useLoad(loadLogs)

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('用量台账与安全审计')}</h1>
          <p>{t('追踪 IAM 自主注册、部门调整、项目组变更与角色权限修改的安全审计流水。')}</p>
        </div>
        <div className="studio-header-actions">
          <div style={{ width: 240 }}>
            <StudioInput
              value={actionFilter}
              onChange={setActionFilter}
              placeholder={t('按动作过滤（如 iam.role.update）')}
              aria-label={t('按动作过滤（如 iam.role.update）')}
            />
          </div>
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <StudioCard title={t('IAM 安全审计日志')} eyebrow={`${data.total}`}>
          <Table<AuditLogEntry>
            rowKey="id"
            size="small"
            pagination={{ pageSize: 10, showSizeChanger: true, pageSizeOptions: ['10', '20', '50'] }}
            scroll={{ x: 880 }}
            dataSource={data.items}
            columns={[
              {
                title: t('时间'),
                dataIndex: 'created_at',
                width: 170,
                render: (val: string) => <span className="studio-tabular">{formatDate(val)}</span>,
              },
              {
                title: t('动作'),
                dataIndex: 'action',
                width: 170,
                render: (val: string) => <StudioTag className="studio-slot-code">{val}</StudioTag>,
              },
              {
                title: t('操作人'),
                key: 'actor',
                width: 190,
                ellipsis: true,
                render: (_, r) => r.actor_email || r.actor_user_id,
              },
              {
                title: t('目标对象'),
                key: 'target',
                render: (_, r) => (
                  <code className="studio-tabular">
                    {r.target_type}:{r.target_id}
                  </code>
                ),
              },
              {
                title: t('请求编号'),
                dataIndex: 'request_id',
                render: (val: string) => <code className="studio-tabular">{val || '—'}</code>,
              },
              {
                title: t('来源地址'),
                dataIndex: 'ip_address',
                render: (val?: string | null) => (
                  <span className="studio-tabular">{val || '—'}</span>
                ),
              },
            ]}
          />
        </StudioCard>
      )}
    </div>
  )
}
