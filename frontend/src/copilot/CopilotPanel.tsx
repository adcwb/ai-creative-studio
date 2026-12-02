import { Alert } from 'antd'
import { useEffect, useMemo, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../design-system/components/StudioInput'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import {
  listVisibleMCPServers,
  listVisibleSkills,
  rejectCopilotRun,
  resumeCopilotRun,
  startCopilotRun,
  type CopilotEvent,
  type CopilotRun,
  type MCPServerItem,
  type SkillItem,
} from '../services/agent'
import { useShellStore } from '../stores/shell'

export function CopilotPanel({
  studioDomain,
  workspaceId,
}: {
  studioDomain: string
  workspaceId: string
}) {
  const { t } = useI18n()
  const selectedSkillSlug = useShellStore((s) => s.selectedSkillSlug)
  const setSelectedSkillSlug = useShellStore((s) => s.setSelectedSkillSlug)

  const [skills, setSkills] = useState<SkillItem[]>([])
  const [mcps, setMcps] = useState<MCPServerItem[]>([])
  const [prompt, setPrompt] = useState('')
  const [inputs, setInputs] = useState<Record<string, string>>({})
  const [running, setRunning] = useState(false)
  const [streamEvents, setStreamEvents] = useState<CopilotEvent[]>([])
  const [activeRun, setActiveRun] = useState<CopilotRun | null>(null)
  const [error, setError] = useState<unknown>(undefined)

  useEffect(() => {
    let mounted = true
    void Promise.all([listVisibleSkills(), listVisibleMCPServers()])
      .then(([sk, mp]) => {
        if (!mounted) return
        setSkills(sk ?? [])
        setMcps(mp ?? [])
      })
      .catch(() => {
        /* Safe fallback when running offline or in unit tests without mocked endpoints */
      })
    return () => {
      mounted = false
    }
  }, [])

  const activeSkill = useMemo(
    () => skills.find((s) => s.slug === selectedSkillSlug) ?? null,
    [selectedSkillSlug, skills],
  )

  const schemaFields = useMemo(() => {
    const props = activeSkill?.active_version?.input_schema_json?.properties ?? {}
    return Object.entries(props).map(([key, def]) => ({
      key,
      label: def.title || key,
    }))
  }, [activeSkill])

  function onSelectSkill(slug: string) {
    setSelectedSkillSlug(slug || null)
    setInputs({})
  }

  async function onSend() {
    if (!prompt.trim() && !selectedSkillSlug) return
    setRunning(true)
    setError(undefined)
    setStreamEvents([])
    try {
      const run = await startCopilotRun(
        {
          workspace_id: workspaceId || 'ws_default',
          studio_domain: studioDomain || 'home',
          skill_slug: selectedSkillSlug ?? undefined,
          prompt: prompt.trim() || activeSkill?.description || '',
          inputs_json: inputs,
        },
        (eventType, data) => {
          const ev = data as CopilotEvent
          setStreamEvents((prev) => [...prev, { ...ev, type: eventType as CopilotEvent['type'] }])
        },
      )
      setActiveRun(run)
    } catch (err) {
      setError(err)
    } finally {
      setRunning(false)
    }
  }

  async function onApproveInterrupt() {
    if (!activeRun?.pending_interrupt) return
    setRunning(true)
    setError(undefined)
    try {
      const next = await resumeCopilotRun(
        activeRun.id,
        { checkpoint_id: activeRun.pending_interrupt.checkpoint_id },
        (eventType, data) => {
          const ev = data as CopilotEvent
          setStreamEvents((prev) => [...prev, { ...ev, type: eventType as CopilotEvent['type'] }])
        },
      )
      setActiveRun(next)
    } catch (err) {
      setError(err)
    } finally {
      setRunning(false)
    }
  }

  async function onRejectInterrupt() {
    if (!activeRun?.pending_interrupt) return
    setRunning(true)
    setError(undefined)
    try {
      const next = await rejectCopilotRun(activeRun.id, {
        checkpoint_id: activeRun.pending_interrupt.checkpoint_id,
        note: 'user_rejected',
      })
      setActiveRun(next)
    } catch (err) {
      setError(err)
    } finally {
      setRunning(false)
    }
  }

  return (
    <div className="studio-form-stack" data-testid="ai-copilot-panel">
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }}>
        <StudioTag tone="success">Eino ADK</StudioTag>
        {mcps.map((m) => (
          <StudioTag key={m.id}>MCP: {m.server_code}</StudioTag>
        ))}
      </div>

      <StudioField label={t('调用 @Skill 技能')}>
        {(p) => (
          <StudioSelect
            {...p}
            aria-label={t('调用 @Skill 技能')}
            value={selectedSkillSlug ?? ''}
            onChange={onSelectSkill}
            options={[
              { value: '', label: t('自由导演对话（不使用特定 Skill）') },
              ...skills.map((s) => ({ value: s.slug, label: `@${s.slug} · ${s.name}` })),
            ]}
          />
        )}
      </StudioField>

      {schemaFields.map((field) => (
        <StudioField key={field.key} label={field.label}>
          {(p) => (
            <StudioInput
              {...p}
              value={inputs[field.key] ?? ''}
              onChange={(val) => setInputs((prev) => ({ ...prev, [field.key]: val }))}
            />
          )}
        </StudioField>
      ))}

      <StudioField label={t('导演指令')}>
        {(p) => (
          <StudioTextArea
            {...p}
            value={prompt}
            onChange={setPrompt}
            rows={3}
            placeholder={t('输入创作要求、分镜拆解指令或批量修改要求…')}
          />
        )}
      </StudioField>

      <StudioButton variant="primary" disabled={running} onClick={() => void onSend()}>
        {running ? t('AI 导演思考中…') : t('发送给 AI 导演')}
      </StudioButton>

      {error !== undefined && <StudioError error={error} />}

      {activeRun?.pending_interrupt && (
        <StudioCard
          title={activeRun.pending_interrupt.title}
          eyebrow={activeRun.pending_interrupt.tool_name}
        >
          <div className="studio-form-stack" data-testid="copilot-interrupt-card">
            <Alert
              type="warning"
              showIcon
              title={t('写入/批量算力操作需人工确认')}
              description={activeRun.pending_interrupt.summary}
            />
            <div style={{ display: 'flex', gap: 8, justifyContent: 'flex-end' }}>
              <StudioButton size="small" disabled={running} onClick={() => void onRejectInterrupt()}>
                {t('拒绝执行')}
              </StudioButton>
              <StudioButton
                size="small"
                variant="primary"
                disabled={running}
                onClick={() => void onApproveInterrupt()}
              >
                {t('确认执行')}
              </StudioButton>
            </div>
          </div>
        </StudioCard>
      )}

      {(streamEvents.length > 0 || activeRun?.output_text) && (
        <div
          className="studio-form-stack"
          data-testid="copilot-output-log"
          style={{
            padding: 10,
            borderRadius: 6,
            border: '1px solid var(--studio-hairline)',
            background: 'var(--studio-surface-2)',
            fontSize: 12,
          }}
        >
          {streamEvents.map((ev, idx) => (
            <div key={idx} style={{ color: ev.type === 'token' ? 'var(--studio-ink)' : 'var(--studio-muted)' }}>
              {ev.tool_name && <StudioTag>{ev.tool_name}</StudioTag>} {ev.text || ev.step}
            </div>
          ))}
          {activeRun?.output_text && (
            <div style={{ whiteSpace: 'pre-wrap', marginTop: 4 }}>{activeRun.output_text}</div>
          )}
        </div>
      )}
    </div>
  )
}
