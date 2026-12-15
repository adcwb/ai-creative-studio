import { Alert } from 'antd'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../design-system/components/StudioInput'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioTag } from '../design-system/components/StudioTag'
import { useI18n } from '../i18n'
import {
  listCopilotRuns,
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
import { useShellStore, type StudioUIAction, type StudioUIActionKind } from '../stores/shell'

const VALID_ACTION_KINDS = new Set<StudioUIActionKind>([
  'navigate',
  'create_image',
  'canvas_generate',
  'create_drama',
  'editor_action',
  'audio_generate',
])

function extractUiAction(ev: CopilotEvent): Omit<StudioUIAction, 'id' | 'createdAt'> | null {
  if (ev.type !== 'tool_result' || !ev.tool_result) return null
  const raw = ev.tool_result.ui_action
  if (!raw || typeof raw !== 'object') return null
  const obj = raw as Record<string, unknown>
  const kind = String(obj.kind ?? '') as StudioUIActionKind
  const route = String(obj.route ?? '')
  if (!VALID_ACTION_KINDS.has(kind) || !route.startsWith('/studio')) return null
  return {
    kind,
    route,
    label: typeof obj.label === 'string' && obj.label.trim() ? obj.label.trim() : route,
    params:
      obj.params && typeof obj.params === 'object' ? (obj.params as Record<string, unknown>) : {},
  }
}

export function CopilotPanel({
  studioDomain,
  workspaceId,
  userId = '',
  onNavigate,
}: {
  studioDomain: string
  workspaceId: string
  userId?: string
  onNavigate?: (to: string) => void
}) {
  const { t } = useI18n()
  const selectedSkillSlug = useShellStore((s) => s.selectedSkillSlug)
  const setSelectedSkillSlug = useShellStore((s) => s.setSelectedSkillSlug)
  const enqueueUiAction = useShellStore((s) => s.enqueueUiAction)
  const setAutopilotStatus = useShellStore((s) => s.setAutopilotStatus)

  const [skills, setSkills] = useState<SkillItem[]>([])
  const [mcps, setMcps] = useState<MCPServerItem[]>([])
  const [prompt, setPrompt] = useState('')
  const [inputs, setInputs] = useState<Record<string, string>>({})
  const [running, setRunning] = useState(false)
  const [streamEvents, setStreamEvents] = useState<CopilotEvent[]>([])
  const [runs, setRuns] = useState<CopilotRun[]>([])
  const activeRun = runs.at(-1)
  const logEnd = useRef<HTMLDivElement>(null)
  const userPickedSkillRef = useRef(false)
  const bannerTimerRef = useRef<number | null>(null)
  const storageKey = `studio:director:${userId}:${workspaceId}`

  useEffect(() => {
    const ids = sessionStorage.getItem(storageKey)?.split(',')
    if (!ids) return
    let mounted = true
    void listCopilotRuns().then((items) => {
      if (!mounted) return
      const saved = ids.flatMap((id) => items.filter((run) =>
        run.id === id && run.workspace_id === workspaceId,
      ))
      setRuns((current) => current.length ? current : saved)
    }).catch(() => {})
    return () => { mounted = false }
  }, [storageKey, workspaceId])

  useEffect(() => {
    logEnd.current?.scrollIntoView?.({ block: 'nearest' })
  }, [runs, streamEvents])

  useEffect(() => {
    return () => {
      if (bannerTimerRef.current !== null) {
        window.clearTimeout(bannerTimerRef.current)
      }
    }
  }, [])

  const dispatchUiActionFromEvent = useCallback(
    (ev: CopilotEvent) => {
      const action = extractUiAction(ev)
      if (!action) return
      const id = `act_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`
      enqueueUiAction({ ...action, id, createdAt: Date.now() })
      setAutopilotStatus(action.label)
      if (bannerTimerRef.current !== null) {
        window.clearTimeout(bannerTimerRef.current)
      }
      bannerTimerRef.current = window.setTimeout(() => {
        setAutopilotStatus(null)
      }, 8000)
      onNavigate?.(action.route)
    },
    [enqueueUiAction, onNavigate, setAutopilotStatus],
  )

  function recordRun(run: CopilotRun, streamedCount: number) {
    if (streamedCount === 0 && Array.isArray(run.events_json)) {
      for (const ev of run.events_json) {
        dispatchUiActionFromEvent(ev)
      }
    }
    const next = [...runs.filter((previous) => previous.id !== run.id), run]
    sessionStorage.setItem(storageKey, next.slice(-9).map((item) => item.id).join(','))
    setRuns(next)
    setStreamEvents([])
  }
  const [error, setError] = useState<unknown>(undefined)

  useEffect(() => {
    let mounted = true
    void Promise.all([listVisibleSkills(), listVisibleMCPServers()])
      .then(([sk, mp]) => {
        if (!mounted) return
        const skillList = sk ?? []
        setSkills(skillList)
        setMcps(mp ?? [])
        if (
          !userPickedSkillRef.current &&
          !useShellStore.getState().selectedSkillSlug &&
          skillList.some((item) => item.slug === 'studio-autopilot')
        ) {
          setSelectedSkillSlug('studio-autopilot')
        }
      })
      .catch(() => {
        /* Safe fallback when running offline or in unit tests without mocked endpoints */
      })
    return () => {
      mounted = false
    }
  }, [setSelectedSkillSlug])

  const orderedSkills = [...skills].sort((a, b) => {
    if (a.slug === 'studio-autopilot' && b.slug !== 'studio-autopilot') return -1
    if (b.slug === 'studio-autopilot' && a.slug !== 'studio-autopilot') return 1
    return Number(b.studio_domain === studioDomain) - Number(a.studio_domain === studioDomain)
  })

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
    userPickedSkillRef.current = true
    setSelectedSkillSlug(slug || null)
    setInputs({})
  }

  async function onSend() {
    if (running || activeRun?.pending_interrupt || (!prompt.trim() && (!selectedSkillSlug || runs.length))) return
    setRunning(true)
    setError(undefined)
    setStreamEvents([])
    let streamedActionCount = 0
    try {
      const run = await startCopilotRun(
        {
          workspace_id: workspaceId || 'ws_default',
          studio_domain: studioDomain || 'home',
          skill_slug: selectedSkillSlug ?? undefined,
          prompt: prompt.trim() || activeSkill?.description || '',
          inputs_json: inputs,
          history_run_ids: runs.filter((run) => run.status === 'completed' || run.status === 'rejected')
            .slice(-8).map((run) => run.id),
        },
        (eventType, data) => {
          const ev = { ...(data as CopilotEvent), type: eventType as CopilotEvent['type'] }
          if (extractUiAction(ev)) {
            streamedActionCount += 1
            dispatchUiActionFromEvent(ev)
          }
          setStreamEvents((prev) => [...prev, ev])
        },
      )
      recordRun(run, streamedActionCount)
      setPrompt('')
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
    let streamedActionCount = 0
    try {
      const next = await resumeCopilotRun(
        activeRun.id,
        { checkpoint_id: activeRun.pending_interrupt.checkpoint_id },
        (eventType, data) => {
          const ev = { ...(data as CopilotEvent), type: eventType as CopilotEvent['type'] }
          if (extractUiAction(ev)) {
            streamedActionCount += 1
            dispatchUiActionFromEvent(ev)
          }
          setStreamEvents((prev) => [...prev, ev])
        },
      )
      recordRun(next, streamedActionCount)
    } catch (err) {
      setError(err)
      const refreshed = await listCopilotRuns().catch(() => [])
      const updated = refreshed?.find((run) => run.id === activeRun.id)
      if (updated) recordRun(updated, streamedActionCount)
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
      recordRun(next, 0)
    } catch (err) {
      setError(err)
    } finally {
      setRunning(false)
    }
  }

  return (
    <div className="studio-form-stack" data-testid="ai-copilot-panel">
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, alignItems: 'center' }}>
        <StudioTag tone="success">{t('AI 导演就绪')}</StudioTag>
        {selectedSkillSlug === 'studio-autopilot' && (
          <StudioTag tone="success">{t('自动操盘开启')}</StudioTag>
        )}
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
              ...orderedSkills.map((s) => ({ value: s.slug, label: `@${s.slug} · ${s.name}` })),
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

      {(runs.length > 0 || streamEvents.length > 0) && (
        <div className="studio-form-stack studio-scroll-panel studio-director-log"
          data-testid="copilot-output-log" role="log" aria-label={t('AI 导演')} tabIndex={0}>
          {runs.map((run) => {
            const runActions = (run.events_json ?? [])
              .map(extractUiAction)
              .filter((act): act is NonNullable<typeof act> => act !== null)
            return (
              <div className="studio-form-stack studio-director-turn" key={run.id}>
                <div className="studio-director-user">{run.prompt}</div>
                {runActions.map((act, idx) => (
                  <StudioTag key={`${run.id}-act-${idx}`} tone="success">
                    {act.label}
                  </StudioTag>
                ))}
                {run.output_text && <div className="studio-director-reply">{run.output_text}</div>}
                {run.status === 'rejected' && <StudioTag>{t('已取消执行')}</StudioTag>}
              </div>
            )
          })}
          {streamEvents.length > 0 && (
            <div className="studio-form-stack">
              {streamEvents
                .map(extractUiAction)
                .filter((act): act is NonNullable<typeof act> => act !== null)
                .map((act, idx) => (
                  <StudioTag key={`stream-act-${idx}`} tone="success">
                    {act.label}
                  </StudioTag>
                ))}
              {streamEvents.some((ev) => ev.type === 'token') && (
                <div className="studio-director-reply">
                  {streamEvents.filter((ev) => ev.type === 'token').map((ev) => ev.text).join('')}
                </div>
              )}
            </div>
          )}
          <div ref={logEnd} />
        </div>
      )}

      <div className="studio-director-composer">
        <StudioField label={runs.length ? t('回复 AI 导演') : t('导演指令')}>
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

        <div className="studio-director-actions">
          <StudioButton variant="primary" disabled={running || !!activeRun?.pending_interrupt || (!prompt.trim() && (!selectedSkillSlug || runs.length > 0))} onClick={() => void onSend()}>
            {running ? t('AI 导演思考中…') : t('发送给 AI 导演')}
          </StudioButton>
          {runs.length > 0 && <StudioButton disabled={running || !!activeRun?.pending_interrupt} onClick={() => {
            sessionStorage.removeItem(storageKey)
            setRuns([])
            setPrompt('')
            setStreamEvents([])
            setError(undefined)
          }}>{t('新对话')}</StudioButton>}
        </div>
      </div>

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

    </div>
  )
}
