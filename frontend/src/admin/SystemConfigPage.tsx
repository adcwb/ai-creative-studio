import { Alert, Switch } from 'antd'
import { useCallback, useMemo, useState } from 'react'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSelect } from '../design-system/components/StudioSelect'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { StudioShellEmpty } from '../design-system/StudioShellEmpty'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  getSystemConfig,
  saveSystemConfig,
  type SystemConfigField,
  type SystemConfigReport,
} from '../services/systemConfig'
import { useSessionStore } from '../stores/session'

interface FieldMeta {
  label: string
  hint?: string
  placeholder?: string
  kind?: 'text' | 'secret' | 'boolean' | 'select'
  options?: { value: string; label: string }[]
}

const FIELD_METADATA: Record<string, FieldMeta> = {
  DATABASE_URL: {
    label: 'PostgreSQL 数据库连接串 (DATABASE_URL)',
    hint: '保存后写入私有配置文件，重启后端与 Worker 容器后生效；密文不会回显。',
    placeholder: 'postgresql://user:password@postgresql:5432/ai_creative_studio?sslmode=disable',
    kind: 'secret',
  },
  PG_MAX_CONNS: {
    label: 'PostgreSQL 最大连接池大小 (PG_MAX_CONNS)',
    hint: '范围 1–256，默认 16，修改后需重启生效。',
    placeholder: '16',
  },
  WORKER_CONCURRENCY: {
    label: 'Worker 异步队列并发数 (WORKER_CONCURRENCY)',
    hint: '范围 1–16，默认 4，修改后需重启 Worker 生效。',
    placeholder: '4',
  },
  AUTH_ALLOW_REGISTRATION: {
    label: '开放员工自主注册 (AUTH_ALLOW_REGISTRATION)',
    hint: '保存后即时生效：开启后官网与登录页开放自主注册入口。',
    kind: 'boolean',
  },
  AUTH_ALLOWED_EMAIL_DOMAINS: {
    label: '允许自主注册的企业邮箱域名',
    hint: '保存后即时生效：多个域名以英文逗号分隔，留空表示不限制域名。',
    placeholder: 'corp.example.com, studio.org',
  },
  AUTH_COOKIE_SECURE: {
    label: '仅限 HTTPS 会话 Cookie (AUTH_COOKIE_SECURE)',
    hint: '全站 HTTPS 部署可开启，若前置反向代理以 HTTP 回源或本地 HTTP 调试请保持关闭；修改后需重启生效。',
    kind: 'boolean',
  },
  FRONTEND_ORIGIN: {
    label: '默认前端访问源 (FRONTEND_ORIGIN)',
    placeholder: 'https://studio.example.com',
  },
  AUTH_ALLOWED_ORIGINS: {
    label: '附加允许跨域来源 (AUTH_ALLOWED_ORIGINS)',
    hint: '多个 Origin 以英文逗号分隔。',
    placeholder: 'https://studio.example.com',
  },
  AUTH_TRUSTED_PROXY_CIDRS: {
    label: '可信反向代理网段 (AUTH_TRUSTED_PROXY_CIDRS)',
    hint: 'CIDR 格式，多个网段以逗号分隔（如 172.18.0.0/16）。',
    placeholder: '172.18.0.0/16',
  },
  OIDC_ISSUER: {
    label: 'OIDC Issuer 地址',
    placeholder: 'https://sso.example.com',
  },
  OIDC_CLIENT_ID: {
    label: 'OIDC Client ID',
  },
  OIDC_CLIENT_SECRET: {
    label: 'OIDC Client Secret',
    kind: 'secret',
  },
  OIDC_REDIRECT_URL: {
    label: 'OIDC 回调地址',
    placeholder: 'https://studio.example.com/api/v1/auth/oidc/callback',
  },
  BLOB_S3_ENDPOINT: {
    label: 'S3 / MinIO / Silo 服务端点 (BLOB_S3_ENDPOINT)',
    hint: '对象存储访问地址，留空则回退本地文件存储；修改后需重启生效。',
    placeholder: 'http://minio:9000',
  },
  BLOB_S3_BUCKET: {
    label: 'S3 存储桶名称 (BLOB_S3_BUCKET)',
    placeholder: 'ai-creative-studio',
  },
  BLOB_S3_REGION: {
    label: 'S3 区域（可选，BLOB_S3_REGION）',
    hint: '非必填项：对接 Silo / MinIO 等无区域概念的 S3 兼容存储时可直接留空；使用 AWS S3 / 阿里云 OSS 时再按需填写。',
    placeholder: '留空即可（Silo / MinIO 无需填写，AWS 可填 us-east-1）',
  },
  BLOB_S3_ACCESS_KEY: {
    label: 'S3 Access Key',
    kind: 'secret',
  },
  BLOB_S3_SECRET_KEY: {
    label: 'S3 Secret Key',
    kind: 'secret',
  },
  BLOB_S3_SESSION_TOKEN: {
    label: 'S3 Session Token（可选）',
    kind: 'secret',
  },
  BLOB_S3_USE_PATH_STYLE: {
    label: 'S3 路径风格寻址 (BLOB_S3_USE_PATH_STYLE)',
    hint: '对接 Silo / MinIO / 自建对象存储通常需开启；修改后需重启生效。',
    kind: 'boolean',
  },
  BLOB_S3_ALLOW_LOOPBACK_HTTP: {
    label: '允许 S3 本机环回 HTTP 地址 (BLOB_S3_ALLOW_LOOPBACK_HTTP)',
    kind: 'boolean',
  },
  HTTP_ADDR: {
    label: '后端监听地址 (HTTP_ADDR)',
    placeholder: '0.0.0.0:8080',
  },
  METRICS_ADDR: {
    label: 'Prometheus 指标监听地址 (METRICS_ADDR)',
    placeholder: '127.0.0.1:9090',
  },
  TRACE_MODE: {
    label: '链路追踪导出模式 (TRACE_MODE)',
    kind: 'select',
    options: [
      { value: 'off', label: 'off（关闭）' },
      { value: 'json', label: 'json（本地 JSONL 导出）' },
    ],
  },
  TRACE_JSON_PATH: {
    label: '追踪 JSONL 导出路径 (TRACE_JSON_PATH)',
    placeholder: '/app/data/traces.jsonl',
  },
  DOUYIN_CLI_BIN: {
    label: '抖音官方 CLI 二进制路径覆盖 (DOUYIN_CLI_BIN)',
    hint: '可选：留空时自动使用平台内置下载或系统 PATH 中的 douyin-open-cli。',
    placeholder: '/usr/local/bin/douyin-open-cli',
  },
  FEISHU_CLI_BIN: {
    label: '飞书官方 CLI 二进制路径覆盖 (FEISHU_CLI_BIN)',
    hint: '可选：留空时自动使用管理后台安装的 @larksuite/cli (lark-cli) 或系统 PATH。',
    placeholder: '/usr/local/bin/lark-cli',
  },
  XHS_CLI_BIN: {
    label: '小红书 CLI 二进制路径覆盖 (XHS_CLI_BIN)',
    hint: '可选：留空时自动使用受管 Python venv 中的 xiaohongshu-cli (xhs) 或系统 PATH。',
    placeholder: '/usr/local/bin/xhs',
  },
  STUDIO_CONFIG_FILE: {
    label: '配置文件持久化路径 (STUDIO_CONFIG_FILE)',
    hint: '由部署环境变量只读控制，保存的配置将原子写入此文件。',
  },
  STUDIO_KEK_BASE64: {
    label: '主加密密钥 (STUDIO_KEK_BASE64)',
    hint: '只读部署安全项，不提供前端覆盖。',
    kind: 'secret',
  },
  STUDIO_KEK_FILE: {
    label: '主加密密钥文件路径 (STUDIO_KEK_FILE)',
    hint: '只读部署安全项。',
  },
  MODEL_CONFIG_KEK_BASE64: {
    label: '模型凭据加密密钥 (MODEL_CONFIG_KEK_BASE64)',
    hint: '只读部署安全项。',
    kind: 'secret',
  },
  MODEL_CONFIG_KEK_FILE: {
    label: '模型密钥文件路径 (MODEL_CONFIG_KEK_FILE)',
    hint: '只读部署安全项。',
  },
}

const SECTION_CONFIG: Array<{ key: string; title: string; eyebrow: string; keys: string[] }> = [
  {
    key: 'db',
    title: '数据库与任务并发',
    eyebrow: 'PostgreSQL · Worker',
    keys: ['DATABASE_URL', 'PG_MAX_CONNS', 'WORKER_CONCURRENCY'],
  },
  {
    key: 'auth',
    title: '注册与认证策略',
    eyebrow: 'IAM · Session · OIDC',
    keys: [
      'AUTH_ALLOW_REGISTRATION',
      'AUTH_ALLOWED_EMAIL_DOMAINS',
      'AUTH_COOKIE_SECURE',
      'FRONTEND_ORIGIN',
      'AUTH_ALLOWED_ORIGINS',
      'AUTH_TRUSTED_PROXY_CIDRS',
      'OIDC_ISSUER',
      'OIDC_CLIENT_ID',
      'OIDC_CLIENT_SECRET',
      'OIDC_REDIRECT_URL',
    ],
  },
  {
    key: 's3',
    title: '对象存储（S3 / MinIO / Silo）',
    eyebrow: 'Blob Storage',
    keys: [
      'BLOB_S3_ENDPOINT',
      'BLOB_S3_BUCKET',
      'BLOB_S3_REGION',
      'BLOB_S3_ACCESS_KEY',
      'BLOB_S3_SECRET_KEY',
      'BLOB_S3_SESSION_TOKEN',
      'BLOB_S3_USE_PATH_STYLE',
      'BLOB_S3_ALLOW_LOOPBACK_HTTP',
    ],
  },
  {
    key: 'service',
    title: '服务监听与安全状态',
    eyebrow: 'HTTP · Tracing · KEK',
    keys: [
      'HTTP_ADDR',
      'METRICS_ADDR',
      'TRACE_MODE',
      'TRACE_JSON_PATH',
      'DOUYIN_CLI_BIN',
      'FEISHU_CLI_BIN',
      'XHS_CLI_BIN',
      'STUDIO_CONFIG_FILE',
      'STUDIO_KEK_FILE',
      'STUDIO_KEK_BASE64',
      'MODEL_CONFIG_KEK_FILE',
      'MODEL_CONFIG_KEK_BASE64',
    ],
  },
]

export function SystemConfigPage() {
  const { t } = useI18n()
  const session = useSessionStore((state) => state.session)
  const isSuperAdmin = Boolean(session?.authenticated && session.is_super_admin === true)

  const loadConfig = useCallback(async () => {
    if (!isSuperAdmin) {
      return null
    }
    return getSystemConfig()
  }, [isSuperAdmin])

  const { data, error, loading, reload } = useLoad(loadConfig)

  const [overrideReport, setOverrideReport] = useState<SystemConfigReport | null>(null)
  const [drafts, setDrafts] = useState<Record<string, string | null>>({})
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState<unknown>(undefined)
  const [savedNotice, setSavedNotice] = useState<string | null>(null)

  const report = overrideReport ?? data ?? null

  const fieldMap = useMemo(() => {
    const map = new Map<string, SystemConfigField>()
    for (const f of report?.fields ?? []) {
      map.set(f.key, f)
    }
    return map
  }, [report?.fields])

  const pendingCount = Object.keys(drafts).length

  if (!isSuperAdmin) {
    return (
      <StudioShellEmpty
        kind="no-access"
        badge="403"
        icon="shield"
        title={t('仅限超级管理员访问')}
        description={t('系统配置仅开放给超级管理员用户，用于管理数据库连接、注册策略与对象存储。')}
      />
    )
  }

  function effectiveValue(field: SystemConfigField): string {
    if (Object.prototype.hasOwnProperty.call(drafts, field.key)) {
      return drafts[field.key] ?? ''
    }
    return field.value
  }

  function updateDraft(field: SystemConfigField, next: string | null) {
    setSavedNotice(null)
    setDrafts((prev) => {
      const updated = { ...prev }
      if (!field.secret && next !== null && next === field.value) {
        delete updated[field.key]
      } else if (field.secret && next === '') {
        delete updated[field.key]
      } else {
        updated[field.key] = next
      }
      return updated
    })
  }

  async function onSave() {
    if (!report || pendingCount === 0) return
    setBusy(true)
    setActionError(undefined)
    setSavedNotice(null)
    try {
      const updated = await saveSystemConfig(report.version, drafts)
      setOverrideReport(updated)
      setDrafts({})
      setSavedNotice(
        updated.restart_required
          ? t('系统配置已写入配置文件；注册开关等认证策略已即时生效，数据库 / S3 / 服务监听等变更需重启后端容器后生效。')
          : t('系统配置已保存并生效。'),
      )
      await useSessionStore.getState().load()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusy(false)
    }
  }

  async function onRefresh() {
    setOverrideReport(null)
    setDrafts({})
    setSavedNotice(null)
    setActionError(undefined)
    await reload()
  }

  function renderField(field: SystemConfigField) {
    const meta = FIELD_METADATA[field.key] ?? { label: field.key }
    const isDirty = Object.prototype.hasOwnProperty.call(drafts, field.key)
    const cleared = isDirty && drafts[field.key] === null
    const val = effectiveValue(field)

    const tags = (
      <span style={{ display: 'inline-flex', gap: 6, flexWrap: 'wrap' }}>
        <StudioTag tone="default">
          {field.source === 'file' ? t('配置文件覆盖') : t('环境变量')}
        </StudioTag>
        {field.secret && (
          <StudioTag tone={field.configured ? 'success' : 'default'}>
            {field.configured ? t('已配置密文') : t('未配置')}
          </StudioTag>
        )}
        {field.pending && <StudioTag tone="warning">{t('待重启生效')}</StudioTag>}
        {field.read_only && <StudioTag>{t('只读')}</StudioTag>}
        {cleared && <StudioTag tone="warning">{t('待清除覆盖')}</StudioTag>}
      </span>
    )

    if (meta.kind === 'boolean') {
      const checked = val === 'true'
      return (
        <div
          key={field.key}
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 16,
            padding: '10px 12px',
            borderRadius: 'var(--radius-md)',
            border: '1px solid var(--studio-hairline)',
            background: 'var(--studio-surface-2)',
          }}
        >
          <div style={{ minWidth: 0 }}>
            <div style={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 8, fontSize: 13, fontWeight: 500, color: 'var(--studio-ink)' }}>
              <span>{t(meta.label)}</span>
              {tags}
            </div>
            {meta.hint && (
              <div style={{ fontSize: 12, color: 'var(--studio-muted)', marginTop: 4 }}>
                {t(meta.hint)}
              </div>
            )}
          </div>
          <Switch
            checked={checked}
            disabled={field.read_only || busy}
            aria-label={t(meta.label)}
            onChange={(next) => updateDraft(field, next ? 'true' : 'false')}
          />
        </div>
      )
    }

    if (meta.kind === 'select' && meta.options) {
      return (
        <StudioField
          key={field.key}
          label={t(meta.label)}
          hint={meta.hint ? t(meta.hint) : undefined}
        >
          {(p) => (
            <div style={{ display: 'grid', gap: 6 }}>
              {tags}
              <StudioSelect
                {...p}
                value={val || 'off'}
                disabled={field.read_only || busy}
                options={meta.options}
                onChange={(next) => updateDraft(field, next)}
              />
            </div>
          )}
        </StudioField>
      )
    }

    return (
      <StudioField
        key={field.key}
        label={t(meta.label)}
        hint={meta.hint ? t(meta.hint) : undefined}
      >
        {(p) => (
          <div style={{ display: 'grid', gap: 6 }}>
            {tags}
            <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
              <div style={{ flex: 1, minWidth: 0 }}>
                <StudioInput
                  {...p}
                  type={field.secret || meta.kind === 'secret' ? 'password' : 'text'}
                  value={val}
                  disabled={field.read_only || busy || cleared}
                  placeholder={
                    cleared
                      ? t('保存后将清除配置文件覆盖并回退环境变量')
                      : field.secret && field.configured
                        ? t('已保存（留空保持不变，输入新值将覆盖）')
                        : meta.placeholder
                  }
                  onChange={(next) => updateDraft(field, next)}
                />
              </div>
              {!field.read_only && (field.source === 'file' || isDirty) && (
                <StudioButton
                  size="small"
                  disabled={busy}
                  onClick={() => updateDraft(field, cleared ? '' : null)}
                >
                  {cleared ? t('撤销清除') : t('清除覆盖')}
                </StudioButton>
              )}
            </div>
          </div>
        )}
      </StudioField>
    )
  }

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1120, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('系统配置')}</h1>
          <p>{t('仅限超级管理员管理后端数据库连接串、开放注册策略、S3 对象存储与服务运行参数。')}</p>
        </div>
        <div style={{ display: 'flex', gap: 10 }}>
          <StudioButton disabled={busy} onClick={() => void onRefresh()}>
            {t('刷新')}
          </StudioButton>
          <StudioButton
            variant="primary"
            loading={busy}
            disabled={busy || !report || pendingCount === 0}
            onClick={() => void onSave()}
          >
            {pendingCount > 0 ? `${t('保存配置')} (${pendingCount})` : t('保存配置')}
          </StudioButton>
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {savedNotice && <Alert type="success" showIcon title={savedNotice} />}
      {report?.restart_required && !savedNotice && (
        <Alert
          type="warning"
          showIcon
          title={t('检测到配置文件中有尚未生效的更改（如数据库、S3 或监听地址），请重启后端与 Worker 容器使其生效。')}
        />
      )}
      {loading && !report && <StudioSkeleton shape="card" rows={6} />}

      {report &&
        SECTION_CONFIG.map((section) => {
          const items = section.keys
            .map((key) => fieldMap.get(key))
            .filter((item): item is SystemConfigField => Boolean(item))
          if (items.length === 0) return null
          return (
            <StudioCard key={section.key} title={t(section.title)} eyebrow={section.eyebrow}>
              <div className="studio-form-stack">{items.map(renderField)}</div>
            </StudioCard>
          )
        })}
    </div>
  )
}
