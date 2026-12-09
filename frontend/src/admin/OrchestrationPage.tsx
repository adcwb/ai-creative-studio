import { Table } from 'antd'
import { useCallback } from 'react'
import { Link } from 'react-router-dom'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import { listAdminMCPServers, listAdminSkills } from '../services/agent'
import { listAdminSlots, type ResolvedSlotView } from '../services/catalog'

const AGENT_SLOTS = ['copilot.planner', 'drama.script_writer', 'drama.storyboard_director']

export function OrchestrationPage() {
  const { t } = useI18n()
  const loadAll = useCallback(async () => {
    const [slots, skills, mcps] = await Promise.all([
      listAdminSlots(),
      listAdminSkills(),
      listAdminMCPServers(),
    ])
    return {
      agentSlots: slots.filter((s) => AGENT_SLOTS.includes(s.binding.slot_code)),
      skills,
      mcps,
    }
  }, [])
  const { data, error, loading, reload } = useLoad(loadAll)

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('专职 Agent 编排配置')}</h1>
          <p>{t('统筹 CloudWeGo Eino ADK 智能体推理槽位、SKILL.md 动态装载列表与受控 MCP 工具网关。')}</p>
        </div>
        <div className="studio-header-actions">
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <Link to="/admin/agent/connectors">
            <StudioButton>{t('连接器与 CLI 运维')}</StudioButton>
          </Link>
          <Link to="/admin/catalog/slots">
            <StudioButton variant="primary">{t('前往槽位绑定')}</StudioButton>
          </Link>
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <>
          <section className="studio-stat-strip" aria-label={t('智能体编排概览')}>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('Agent 推理槽位')}</span>
              <strong className="studio-stat-value studio-tabular">{data.agentSlots.length}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('已激活 Skills')}</span>
              <strong className="studio-stat-value studio-tabular">{data.skills.length}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('已挂载 MCP 网关')}</span>
              <strong className="studio-stat-value studio-tabular">{data.mcps.length}</strong>
            </div>
          </section>

          <StudioCard title={t('Agent 推理槽位绑定')} eyebrow={`${data.agentSlots.length}`}>
            <Table<ResolvedSlotView>
              rowKey={(r) => r.binding.slot_code}
              size="small"
              pagination={false}
              scroll={{ x: 680 }}
              dataSource={data.agentSlots}
              columns={[
                {
                  title: t('槽位编码'),
                  key: 'slot',
                  width: 220,
                  render: (_, r) => <code className="studio-tabular studio-slot-code">{r.binding.slot_code}</code>,
                },
                {
                  title: t('业务用途'),
                  key: 'desc',
                  width: 220,
                  render: (_, r) => r.binding.display_name,
                },
                {
                  title: t('当前主模型'),
                  key: 'model',
                  width: 240,
                  render: (_, r) =>
                    r.model_code ? (
                      <StudioTag tone="success" className="studio-slot-code">
                        {r.provider_code}/{r.model_code}
                      </StudioTag>
                    ) : (
                      <StudioTag tone="warning">{t('内置规划降级模式')}</StudioTag>
                    ),
                },
              ]}
            />
          </StudioCard>

          <StudioCard title={t('已挂载 Skills 与 MCP 摘要')} eyebrow={`${data.skills.length} Skills · ${data.mcps.length} MCP`}>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
              {data.skills.map((sk) => (
                <StudioTag key={sk.id} tone="success">
                  @{sk.slug} ({sk.active_version?.semver ?? '—'})
                </StudioTag>
              ))}
              {data.mcps.map((m) => (
                <StudioTag key={m.id}>
                  MCP: {m.server_code} ({m.transport})
                </StudioTag>
              ))}
            </div>
          </StudioCard>
        </>
      )}
    </div>
  )
}
