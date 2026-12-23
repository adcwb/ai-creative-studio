import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate, useOutletContext } from 'react-router-dom'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioCard } from '../../design-system/components/StudioCard'
import { StudioEmpty } from '../../design-system/components/StudioEmpty'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioField } from '../../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../../design-system/components/StudioInput'
import { StudioSelect } from '../../design-system/components/StudioSelect'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useI18n } from '../../i18n'
import {
  checkCopywritingCompliance,
  createCopywritingDraft,
  deleteCopywritingDraft,
  listCopywritingDrafts,
  startCopilotRun,
  type ComplianceIssue,
  type CopywritingDraft,
} from '../../services/agent'
import { createDubbingProject, listVoices } from '../../services/audio'
import { useShellStore } from '../../stores/shell'

const TEMPLATES = [
  { value: 'marketing', label: '营销文案' },
  { value: 'selling_points', label: '商品卖点' },
  { value: 'short_video', label: '短视频脚本' },
  { value: 'xiaohongshu', label: '小红书笔记' },
  { value: 'livestream', label: '直播口播稿' },
  { value: 'explainer', label: '科普讲解稿' },
  { value: 'novel_to_script', label: '小说拆剧本' },
  { value: 'rewrite', label: '多语言改写' },
] as const

export function CopywritingStudioPage() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const outletContext = useOutletContext<{ activeWorkspace?: { id: string } } | null>()
  const storeWorkspaceId = useShellStore((state) => state.workspaceId)
  const workspaceId = outletContext?.activeWorkspace?.id ?? storeWorkspaceId ?? 'ws_default'

  const [template, setTemplate] = useState<string>('short_video')
  const [topic, setTopic] = useState('')
  const [audience, setAudience] = useState('')
  const [targetLength, setTargetLength] = useState('300')
  const [referenceText, setReferenceText] = useState('')
  const [outputText, setOutputText] = useState('')
  const [busy, setBusy] = useState(false)
  const [checking, setChecking] = useState(false)
  const [complianceIssues, setComplianceIssues] = useState<ComplianceIssue[] | null>(null)
  const [pushingAudio, setPushingAudio] = useState(false)
  const [error, setError] = useState<unknown>(undefined)
  const [notice, setNotice] = useState('')
  const [noticeTone, setNoticeTone] = useState<'success' | 'warning'>('success')
  const [drafts, setDrafts] = useState<CopywritingDraft[]>([])

  const loadDrafts = useCallback(async () => {
    try {
      const items = await listCopywritingDrafts(workspaceId)
      setDrafts(items)
    } catch {
      // keep silent if backend unavailable during initial mount
    }
  }, [workspaceId])

  useEffect(() => {
    void loadDrafts()
  }, [loadDrafts])

  const templateLabel = useMemo(
    () => TEMPLATES.find((item) => item.value === template)?.label ?? template,
    [template],
  )

  const handleGenerate = async () => {
    if (!topic.trim()) return
    setBusy(true)
    setError(undefined)
    setNotice('')
    setComplianceIssues(null)
    try {
      const prompt = [
        `请按「${templateLabel}」体裁创作中文文案。`,
        `主题/产品：${topic.trim()}`,
        audience.trim() ? `目标受众与语气：${audience.trim()}` : '',
        targetLength.trim() ? `目标字数：约 ${targetLength.trim()} 字` : '',
        referenceText.trim() ? `参考素材：\n${referenceText.trim()}` : '',
        '请直接输出可用正文，结构清晰，方便直接配音或拆解为分镜。',
      ]
        .filter(Boolean)
        .join('\n')
      const res = await startCopilotRun({
        workspace_id: workspaceId,
        studio_domain: 'copywriting',
        prompt,
      })
      const text = (res.output_text ?? '').trim()
      if (!text) {
        throw new Error(t('未返回有效文案内容'))
      }
      setOutputText(text)
      const saved = await createCopywritingDraft({
        workspace_id: workspaceId,
        template: templateLabel,
        topic: topic.trim().slice(0, 80),
        audience: audience.trim(),
        target_length: Math.max(50, Number(targetLength) || 300),
        reference_text: referenceText,
        output_text: text,
      })
      setDrafts((prev) => [saved, ...prev.filter((d) => d.id !== saved.id)].slice(0, 50))
      setNoticeTone('success')
      setNotice(t('文案生成并已保存至云端草稿'))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const handleComplianceCheck = async () => {
    if (!outputText.trim()) return
    setChecking(true)
    setError(undefined)
    try {
      const res = await checkCopywritingCompliance(outputText)
      setComplianceIssues(res.issues)
      setNoticeTone(res.passed ? 'success' : 'warning')
      setNotice(res.passed ? t('广告法合规检测通过') : `${t('发现合规风险项')}: ${res.issues.length}`)
    } catch (err) {
      setError(err)
    } finally {
      setChecking(false)
    }
  }

  const handleDeleteDraft = async (id: string) => {
    setError(undefined)
    try {
      await deleteCopywritingDraft(id)
      setDrafts((prev) => prev.filter((d) => d.id !== id))
      setNoticeTone('success')
      setNotice(t('已删除草稿'))
    } catch (err) {
      setError(err)
    }
  }

  const handleCopy = async () => {
    if (!outputText.trim()) return
    try {
      await navigator.clipboard.writeText(outputText)
      setNoticeTone('success')
      setNotice(t('已复制文案'))
    } catch {
      setNoticeTone('warning')
      setNotice(t('复制失败，请手动选中复制'))
    }
  }

  const handleSendToAudio = async () => {
    const lines = outputText
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean)
    if (lines.length === 0) return
    setPushingAudio(true)
    setError(undefined)
    try {
      const voices = await listVoices(workspaceId).catch(() => [])
      const defaultVoice = voices[0]?.id ?? 'voice_corp_narrator'
      await createDubbingProject({
        workspace_id: workspaceId,
        title: topic.trim().slice(0, 24) || t(templateLabel),
        lines_json: lines.slice(0, 20).map((text, idx) => ({
          id: `copy_line_${Date.now()}_${idx}`,
          character_name: t('旁白'),
          voice_id: defaultVoice,
          text,
          emotion: 'neutral',
          speed: 1,
          pause_ms: 200,
        })),
      })
      navigate('/studio/audio')
    } catch (err) {
      setError(err)
    } finally {
      setPushingAudio(false)
    }
  }

  const handleSendToDrama = () => {
    if (!outputText.trim()) return
    try {
      window.sessionStorage.setItem('studio.drama.prefillScript', outputText.trim())
    } catch {
      // ignore unavailable sessionStorage
    }
    navigate('/studio/drama')
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('文案与脚本工作台')}</h1>
          <p>{t('面向营销文案、短视频脚本、口播稿与漫剧剧本，支持广告法合规检查并云端持久化保存。')}</p>
        </div>
        <StudioTag className="studio-tabular studio-tag-nowrap">{`${outputText.length} ${t('字')}`}</StudioTag>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {notice && (
        <div>
          <StudioTag tone={noticeTone}>{notice}</StudioTag>
        </div>
      )}

      <div style={{ display: 'grid', gridTemplateColumns: 'minmax(280px, 380px) minmax(0, 1fr)', gap: 16, alignItems: 'start' }}>
        <StudioCard title={t('创作参数')}>
          <div className="studio-form-stack">
            <StudioField label={t('文案体裁')}>
              {(props) => (
                <StudioSelect
                  {...props}
                  aria-label={t('文案体裁')}
                  value={template}
                  options={TEMPLATES.map((item) => ({ label: t(item.label), value: item.value }))}
                  onChange={setTemplate}
                />
              )}
            </StudioField>
            <StudioField label={t('主题或产品信息')} required>
              {(props) => (
                <StudioTextArea
                  {...props}
                  rows={3}
                  value={topic}
                  onChange={setTopic}
                  placeholder={t('例如：新款轻量化降噪耳机，通勤 40 小时续航')}
                />
              )}
            </StudioField>
            <StudioField label={t('目标受众与语气')}>
              {(props) => (
                <StudioInput
                  {...props}
                  value={audience}
                  onChange={setAudience}
                  placeholder={t('例如：都市通勤族，真诚克制有画面感')}
                />
              )}
            </StudioField>
            <StudioField label={t('目标字数')}>
              {(props) => (
                <StudioInput {...props} type="number" value={targetLength} onChange={setTargetLength} />
              )}
            </StudioField>
            <StudioField label={t('参考素材')}>
              {(props) => (
                <StudioTextArea
                  {...props}
                  rows={3}
                  value={referenceText}
                  onChange={setReferenceText}
                  placeholder={t('可粘贴对标文案、卖点清单或小说段落')}
                />
              )}
            </StudioField>
            <StudioButton variant="primary" loading={busy} disabled={!topic.trim()} onClick={() => void handleGenerate()}>
              {t('生成文案')}
            </StudioButton>
          </div>
        </StudioCard>

        <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <StudioCard
            title={t('正文编辑与跨模块交接')}
            extra={
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                <StudioButton size="small" loading={checking} disabled={!outputText.trim()} onClick={() => void handleComplianceCheck()}>
                  {t('广告法合规检查')}
                </StudioButton>
                <StudioButton size="small" disabled={!outputText.trim()} onClick={() => void handleCopy()}>
                  {t('复制文案')}
                </StudioButton>
                <StudioButton
                  size="small"
                  disabled={!outputText.trim()}
                  loading={pushingAudio}
                  onClick={() => void handleSendToAudio()}
                >
                  {t('送入配音')}
                </StudioButton>
                <StudioButton size="small" variant="primary" disabled={!outputText.trim()} onClick={handleSendToDrama}>
                  {t('送入漫剧')}
                </StudioButton>
              </div>
            }
          >
            <StudioTextArea
              aria-label={t('文案正文')}
              rows={12}
              value={outputText}
              onChange={(val) => {
                setOutputText(val)
                setComplianceIssues(null)
              }}
              placeholder={t('生成的文案将显示在这里，可自由编辑后一键送入配音或漫剧分镜')}
            />
            {complianceIssues !== null && (
              <div style={{ marginTop: 10, display: 'flex', flexDirection: 'column', gap: 6 }}>
                {complianceIssues.length === 0 ? (
                  <StudioTag tone="success">{t('未检测到常见广告法禁用/绝对化用语')}</StudioTag>
                ) : (
                  complianceIssues.map((issue, idx) => (
                    <div
                      key={`${issue.term}_${issue.position}_${idx}`}
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: 8,
                        flexWrap: 'wrap',
                        fontSize: 12,
                        padding: '6px 10px',
                        borderRadius: 6,
                        border: '1px solid var(--studio-hairline)',
                      }}
                    >
                      <StudioTag tone={issue.severity === 'error' ? 'error' : 'warning'}>{issue.term}</StudioTag>
                      <span style={{ color: 'var(--studio-muted)' }}>{issue.category}</span>
                      <span>{issue.suggestion}</span>
                    </div>
                  ))
                )}
              </div>
            )}
          </StudioCard>

          <StudioCard title={t('云端草稿')}>
            {drafts.length === 0 ? (
              <StudioEmpty title={t('暂无草稿')} description={t('生成文案后会自动保存至服务端数据库')} />
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {drafts.map((d) => (
                  <div
                    key={d.id}
                    style={{
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      gap: 10,
                      padding: '8px 10px',
                      borderRadius: 8,
                      border: '1px solid var(--studio-hairline)',
                    }}
                  >
                    <div style={{ minWidth: 0, flex: 1 }}>
                      <div style={{ fontSize: 13, fontWeight: 600, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{d.topic}</div>
                      <div style={{ fontSize: 12, color: 'var(--studio-muted)' }}>{t(d.template || 'short_video')}</div>
                    </div>
                    <div style={{ flexShrink: 0, display: 'flex', gap: 6 }}>
                      <StudioButton size="small" onClick={() => { setOutputText(d.output_text); setTopic(d.topic) }}>
                        {t('载入')}
                      </StudioButton>
                      <StudioButton size="small" variant="text" onClick={() => void handleDeleteDraft(d.id)}>
                        {t('删除')}
                      </StudioButton>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </StudioCard>
        </div>
      </div>
    </div>
  )
}
