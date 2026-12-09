import { Alert, Table } from 'antd'
import { useCallback, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput, StudioTextArea } from '../design-system/components/StudioInput'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  createSkill,
  dryRunSkill,
  listAdminSkills,
  publishSkillVersion,
  type CopilotRun,
  type SkillItem,
} from '../services/agent'

const DEFAULT_SKILL_MD = `---
name: 品牌视觉辅助
slug: brand-helper
category: canvas
studio_domain: canvas
description: 检查品牌视觉规范并生成分层构图建议
tools: [inspect_canvas_layers]
---

# 执行指令
1. 先检查画布构图比例与安全边距。
2. 输出可执行的设计建议与参数清单。`

export function SkillsPage() {
  const { t } = useI18n()
  const loadSkills = useCallback(() => listAdminSkills(), [])
  const { data, error, loading, reload } = useLoad(loadSkills)

  const [createOpen, setCreateOpen] = useState(false)
  const [slug, setSlug] = useState('')
  const [markdown, setMarkdown] = useState(DEFAULT_SKILL_MD)
  const [schemaText, setSchemaText] = useState(
    '{"type":"object","properties":{"topic":{"type":"string","title":"主题"}}}',
  )

  const [publishTarget, setPublishTarget] = useState<SkillItem | null>(null)
  const [semver, setSemver] = useState('1.1.0')

  const [dryTarget, setDryTarget] = useState<SkillItem | null>(null)
  const [dryPrompt, setDryPrompt] = useState('')
  const [dryResult, setDryResult] = useState<CopilotRun | null>(null)

  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState<unknown>(undefined)

  async function onCreateSkill() {
    setBusy(true)
    setActionError(undefined)
    try {
      const parsedSchema = schemaText.trim()
        ? (JSON.parse(schemaText) as Record<string, unknown>)
        : {}
      await createSkill({
        slug: slug.trim(),
        skill_markdown: markdown,
        input_schema_json: parsedSchema,
      })
      setCreateOpen(false)
      setSlug('')
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onPublishVersion() {
    if (!publishTarget) return
    setBusy(true)
    setActionError(undefined)
    try {
      const parsedSchema = schemaText.trim()
        ? (JSON.parse(schemaText) as Record<string, unknown>)
        : {}
      await publishSkillVersion(publishTarget.id, {
        semver: semver.trim(),
        skill_markdown: markdown,
        input_schema_json: parsedSchema,
      })
      setPublishTarget(null)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onRunDryTest() {
    if (!dryTarget) return
    setBusy(true)
    setActionError(undefined)
    try {
      const run = await dryRunSkill(dryTarget.id, { prompt: dryPrompt.trim() || dryTarget.name })
      setDryResult(run)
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
          <h1>{t('Skills 技能仓库')}</h1>
          <p>{t('管理标准 YAML Frontmatter + Markdown 的企业 SKILL.md 技能包，支持不可变版本发布与在线试跑。')}</p>
        </div>
        <div className="studio-header-actions">
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <StudioButton
            variant="primary"
            onClick={() => {
              setMarkdown(DEFAULT_SKILL_MD)
              setCreateOpen(true)
            }}
          >
            {t('新增 Skill 技能')}
          </StudioButton>
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {loading && !data && <StudioSkeleton shape="card" rows={5} />}

      {data && (
        <StudioCard title={t('已发布企业技能包')} eyebrow={`${data.length}`}>
          <Table<SkillItem>
            rowKey="id"
            size="small"
            pagination={false}
            scroll={{ x: 890 }}
            dataSource={data}
            columns={[
              {
                title: 'Slug',
                dataIndex: 'slug',
                width: 200,
                render: (val: string) => <code className="studio-tabular studio-slot-code">@{val}</code>,
              },
              { title: t('名称'), dataIndex: 'name', width: 140 },
              {
                title: t('工作台'),
                dataIndex: 'studio_domain',
                width: 110,
                render: (val: string) => <StudioTag>{val}</StudioTag>,
              },
              {
                title: t('当前版本'),
                key: 'semver',
                width: 100,
                render: (_, r) => (
                  <StudioTag tone="success">{r.active_version?.semver ?? '—'}</StudioTag>
                ),
              },
              {
                title: t('绑定工具'),
                key: 'tools',
                width: 170,
                render: (_, r) => (
                  <div style={{ display: 'flex', gap: 4, flexWrap: 'wrap' }}>
                    {(r.active_version?.bound_tool_names ?? []).map((toolName) => (
                      <StudioTag key={toolName}>{toolName}</StudioTag>
                    ))}
                  </div>
                ),
              },
              {
                title: t('操作'),
                key: 'actions',
                width: 170,
                render: (_, r) => (
                  <div style={{ display: 'flex', gap: 8 }}>
                    <StudioButton
                      size="small"
                      onClick={() => {
                        setPublishTarget(r)
                        setMarkdown(r.active_version?.skill_markdown ?? DEFAULT_SKILL_MD)
                        setSchemaText(
                          JSON.stringify(r.active_version?.input_schema_json ?? {}, null, 2),
                        )
                      }}
                    >
                      {t('发布新版本')}
                    </StudioButton>
                    <StudioButton
                      size="small"
                      onClick={() => {
                        setDryTarget(r)
                        setDryPrompt(r.description)
                        setDryResult(null)
                      }}
                    >
                      {t('在线试跑')}
                    </StudioButton>
                  </div>
                ),
              },
            ]}
          />
        </StudioCard>
      )}

      {createOpen && (
        <StudioDialog title={t('新增 Skill 技能')} onClose={() => setCreateOpen(false)} busy={busy} width={680}>
          <div className="studio-dialog-body studio-form-stack">
            <StudioField label="Slug">
              {(p) => <StudioInput {...p} value={slug} onChange={setSlug} placeholder="brand-helper" />}
            </StudioField>
            <StudioField label={t('SKILL.md 正文（含 YAML Frontmatter）')}>
              {(p) => <StudioTextArea {...p} value={markdown} onChange={setMarkdown} rows={8} />}
            </StudioField>
            <StudioField label={t('输入参数 JSON Schema')}>
              {(p) => <StudioTextArea {...p} value={schemaText} onChange={setSchemaText} rows={4} />}
            </StudioField>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <StudioButton onClick={() => setCreateOpen(false)}>{t('取消')}</StudioButton>
              <StudioButton variant="primary" disabled={busy} onClick={() => void onCreateSkill()}>
                {t('保存')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}

      {publishTarget && (
        <StudioDialog
          title={`${t('发布新版本')} · @${publishTarget.slug}`}
          onClose={() => setPublishTarget(null)}
          busy={busy}
          width={680}
        >
          <div className="studio-dialog-body studio-form-stack">
            <StudioField label={t('语义化版本号 (Semver)')}>
              {(p) => <StudioInput {...p} value={semver} onChange={setSemver} placeholder="1.1.0" />}
            </StudioField>
            <StudioField label={t('SKILL.md 正文（含 YAML Frontmatter）')}>
              {(p) => <StudioTextArea {...p} value={markdown} onChange={setMarkdown} rows={8} />}
            </StudioField>
            <StudioField label={t('输入参数 JSON Schema')}>
              {(p) => <StudioTextArea {...p} value={schemaText} onChange={setSchemaText} rows={4} />}
            </StudioField>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <StudioButton onClick={() => setPublishTarget(null)}>{t('取消')}</StudioButton>
              <StudioButton variant="primary" disabled={busy} onClick={() => void onPublishVersion()}>
                {t('发布并激活')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}

      {dryTarget && (
        <StudioDialog
          title={`${t('在线试跑')} · @${dryTarget.slug}`}
          onClose={() => setDryTarget(null)}
          busy={busy}
          width={640}
        >
          <div className="studio-dialog-body studio-form-stack">
            <StudioField label={t('测试提示词')}>
              {(p) => <StudioTextArea {...p} value={dryPrompt} onChange={setDryPrompt} rows={3} />}
            </StudioField>
            {dryResult && (
              <Alert
                type={dryResult.status === 'interrupted' ? 'warning' : 'success'}
                showIcon
                title={`${t('执行状态')}: ${dryResult.status}`}
                description={dryResult.pending_interrupt?.title ?? dryResult.output_text}
              />
            )}
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <StudioButton onClick={() => setDryTarget(null)}>{t('关闭')}</StudioButton>
              <StudioButton variant="primary" disabled={busy} onClick={() => void onRunDryTest()}>
                {t('运行试跑')}
              </StudioButton>
            </div>
          </div>
        </StudioDialog>
      )}
    </div>
  )
}
