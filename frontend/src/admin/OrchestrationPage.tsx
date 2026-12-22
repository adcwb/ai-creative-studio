import { Table } from 'antd'
import { useCallback, useState } from 'react'
import { Link } from 'react-router-dom'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../design-system/components/StudioInput'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  createAgentProfile,
  deleteAgentProfile,
  listAdminMCPServers,
  listAdminSkills,
  listAgentProfiles,
  updateAgentProfile,
  type AgentProfileRecord,
} from '../services/agent'
import { listAdminSlots, type ResolvedSlotView } from '../services/catalog'

const AGENT_SLOTS = ['copilot.planner', 'drama.script_writer', 'drama.storyboard_director']

export function OrchestrationPage() {
  const { t } = useI18n()
  const loadAll = useCallback(async () => {
    const [slots, skills, mcps, profiles] = await Promise.all([
      listAdminSlots(),
      listAdminSkills(),
      listAdminMCPServers(),
      listAgentProfiles().catch(() => [] as AgentProfileRecord[]),
    ])
    return {
      agentSlots: slots.filter((s) => AGENT_SLOTS.includes(s.binding.slot_code)),
      skills,
      mcps,
      profiles,
    }
  }, [])
  const { data, error, loading, reload } = useLoad(loadAll)

  const [editingId, setEditingId] = useState<string | null>(null)
  const [slug, setSlug] = useState('')
  const [name, setName] = useState('')
  const [studioDomain, setStudioDomain] = useState('general')
  const [slotCode, setSlotCode] = useState('copilot.planner')
  const [temperature, setTemperature] = useState('0.7')
  const [systemPrompt, setSystemPrompt] = useState('')
  const [skillInput, setSkillInput] = useState('')
  const [mcpInput, setMcpInput] = useState('')
  const [saving, setSaving] = useState(false)
  const [saveErr, setSaveErr] = useState<unknown>(undefined)

  const resetForm = () => {
    setEditingId(null)
    setSlug('')
    setName('')
    setStudioDomain('general')
    setSlotCode('copilot.planner')
    setTemperature('0.7')
    setSystemPrompt('')
    setSkillInput('')
    setMcpInput('')
  }

  const handleEditProfile = (p: AgentProfileRecord) => {
    setEditingId(p.id)
    setSlug(p.slug)
    setName(p.name)
    setStudioDomain(p.studio_domain)
    setSlotCode(p.slot_code)
    setTemperature(String(p.temperature))
    setSystemPrompt(p.system_prompt)
    setSkillInput((p.bound_skill_slugs ?? []).join(', '))
    setMcpInput((p.bound_mcp_codes ?? []).join(', '))
  }

  const handleSaveProfile = async () => {
    if (!slug.trim() || !name.trim()) return
    setSaving(true)
    setSaveErr(undefined)
    const payload = {
      slug: slug.trim(),
      name: name.trim(),
      studio_domain: studioDomain,
      slot_code: slotCode,
      temperature: Number(temperature) || 0.7,
      system_prompt: systemPrompt,
      bound_skill_slugs: skillInput.split(',').map((s) => s.trim()).filter(Boolean),
      bound_mcp_codes: mcpInput.split(',').map((s) => s.trim()).filter(Boolean),
    }
    try {
      if (editingId) {
        await updateAgentProfile(editingId, payload)
      } else {
        await createAgentProfile(payload)
      }
      resetForm()
      reload()
    } catch (err) {
      setSaveErr(err)
    } finally {
      setSaving(false)
    }
  }

  const handleDeleteProfile = async (id: string) => {
    setSaveErr(undefined)
    try {
      await deleteAgentProfile(id)
      reload()
    } catch (err) {
      setSaveErr(err)
    }
  }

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
      {saveErr !== undefined && <StudioError error={saveErr} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <>
          <section className="studio-stat-strip" aria-label={t('智能体编排概览')}>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('Agent 推理槽位')}</span>
              <strong className="studio-stat-value studio-tabular">{data.agentSlots.length}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('专职 Agent 配置')}</span>
              <strong className="studio-stat-value studio-tabular">{data.profiles.length}</strong>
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

          <StudioCard title={editingId ? t('编辑 Agent 配置') : t('新建 Agent 配置')}>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 10 }}>
              <StudioField label={t('Agent 标识 (slug)')} required>
                {(props) => <StudioInput {...props} value={slug} onChange={setSlug} placeholder="copywriter-pro" />}
              </StudioField>
              <StudioField label={t('Agent 名称')} required>
                {(props) => <StudioInput {...props} value={name} onChange={setName} placeholder={t('品牌文案专家')} />}
              </StudioField>
              <StudioField label={t('所属工作台')}>
                {(props) => (
                  <StudioSelect
                    {...props}
                    value={studioDomain}
                    onChange={setStudioDomain}
                    options={[
                      { label: t('通用导演'), value: 'general' },
                      { label: t('文案工坊'), value: 'copywriting' },
                      { label: t('漫剧工坊'), value: 'drama' },
                      { label: t('无限画布'), value: 'canvas' },
                      { label: t('有声剪辑台'), value: 'editor' },
                    ]}
                  />
                )}
              </StudioField>
              <StudioField label={t('推理槽位')}>
                {(props) => (
                  <StudioSelect
                    {...props}
                    value={slotCode}
                    onChange={setSlotCode}
                    options={AGENT_SLOTS.map((s) => ({ label: s, value: s }))}
                  />
                )}
              </StudioField>
              <StudioField label={t('温度 (0-2)')}>
                {(props) => <StudioInput {...props} type="number" value={temperature} onChange={setTemperature} />}
              </StudioField>
              <StudioField label={t('绑定 Skills (逗号分隔)')}>
                {(props) => <StudioInput {...props} value={skillInput} onChange={setSkillInput} placeholder="hook-writer, ad-law" />}
              </StudioField>
              <StudioField label={t('绑定 MCP (逗号分隔)')}>
                {(props) => <StudioInput {...props} value={mcpInput} onChange={setMcpInput} placeholder="douyin, feishu" />}
              </StudioField>
            </div>
            <div style={{ marginTop: 10 }}>
              <StudioField label={t('系统提示词')}>
                {(props) => <StudioTextArea {...props} rows={3} value={systemPrompt} onChange={setSystemPrompt} placeholder={t('定义该 Agent 的职责边界、输出格式与合规要求')} />}
              </StudioField>
            </div>
            <div style={{ display: 'flex', gap: 8, marginTop: 10 }}>
              <StudioButton variant="primary" loading={saving} disabled={!slug.trim() || !name.trim()} onClick={() => void handleSaveProfile()}>
                {editingId ? t('保存修改') : t('创建 Agent')}
              </StudioButton>
              {editingId && (
                <StudioButton onClick={resetForm}>{t('取消编辑')}</StudioButton>
              )}
            </div>
          </StudioCard>

          <StudioCard title={t('已保存的专职 Agent 列表')} eyebrow={`${data.profiles.length}`}>
            <Table<AgentProfileRecord>
              rowKey="id"
              size="small"
              pagination={false}
              scroll={{ x: 760 }}
              dataSource={data.profiles}
              columns={[
                { title: t('名称'), key: 'name', width: 160, render: (_, r) => <strong>{r.name}</strong> },
                { title: 'Slug', key: 'slug', width: 140, render: (_, r) => <code>{r.slug}</code> },
                { title: t('所属工作台'), key: 'domain', width: 120, render: (_, r) => r.studio_domain },
                { title: t('推理槽位'), key: 'slot', width: 180, render: (_, r) => <code>{r.slot_code}</code> },
                {
                  title: t('操作'),
                  key: 'actions',
                  width: 140,
                  render: (_, r) => (
                    <div style={{ display: 'flex', gap: 6 }}>
                      <StudioButton size="small" onClick={() => handleEditProfile(r)}>{t('编辑')}</StudioButton>
                      <StudioButton size="small" variant="text" onClick={() => void handleDeleteProfile(r.id)}>{t('删除')}</StudioButton>
                    </div>
                  ),
                },
              ]}
            />
          </StudioCard>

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
