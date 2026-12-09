import { Alert, Switch } from 'antd'
import { useCallback, useEffect, useState } from 'react'
import { ConnectorPickerModal } from '../components/ConnectorPickerModal'
import '../components/connectors.css'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import {
  installAdminConnector,
  listAdminConnectors,
  updateAdminConnectorConfig,
  type ConnectorStatusReport,
} from '../services/connectors'

export function ConnectorsAdminPage() {
  const { t } = useI18n()
  const load = useCallback(() => listAdminConnectors(), [])
  const { data, error, loading, reload } = useLoad(load)

  const [busyCode, setBusyCode] = useState<string | null>(null)
  const [notice, setNotice] = useState('')
  const [actionError, setActionError] = useState<unknown>(undefined)
  const [overrides, setOverrides] = useState<Record<string, string>>({})
  const [oauthAppIds, setOauthAppIds] = useState<Record<string, string>>({})
  const [oauthSecrets, setOauthSecrets] = useState<Record<string, string>>({})
  const [oauthRedirects, setOauthRedirects] = useState<Record<string, string>>({})
  const [debugModal, setDebugModal] = useState<{ open: boolean; connector?: string }>({
    open: false,
  })

  useEffect(() => {
    if (!data) return
    setOverrides((prev) => {
      const next = { ...prev }
      for (const c of data) {
        if (next[c.code] === undefined) {
          next[c.code] = c.binary_override ?? ''
        }
      }
      return next
    })
    setOauthAppIds((prev) => {
      const next = { ...prev }
      for (const c of data) {
        if (next[c.code] === undefined) {
          next[c.code] = c.oauth_app_id ?? ''
        }
      }
      return next
    })
    setOauthRedirects((prev) => {
      const next = { ...prev }
      for (const c of data) {
        if (next[c.code] === undefined) {
          next[c.code] = c.oauth_redirect_uri ?? ''
        }
      }
      return next
    })
  }, [data])

  const connectors: ConnectorStatusReport[] = data ?? []
  const installedCount = connectors.filter((c) => c.installed).length
  const enabledCount = connectors.filter((c) => c.enabled).length
  const updateCount = connectors.filter((c) => c.update_available).length

  async function handleInstall(code: string) {
    setBusyCode(code)
    setNotice('')
    setActionError(undefined)
    try {
      const updated = await installAdminConnector(code)
      setNotice(`${t(updated.name)} · ${t('CLI 部署就绪')} v${updated.version ?? ''}`.trim())
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusyCode(null)
    }
  }

  async function handleToggleEnabled(c: ConnectorStatusReport, enabled: boolean) {
    setBusyCode(c.code)
    setNotice('')
    setActionError(undefined)
    try {
      await updateAdminConnectorConfig(c.code, { enabled })
      setNotice(
        `${t(c.name)} ${enabled ? t('已启用') : t('已停用')}`,
      )
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusyCode(null)
    }
  }

  async function handleSaveOverride(code: string) {
    setBusyCode(code)
    setNotice('')
    setActionError(undefined)
    try {
      const updated = await updateAdminConnectorConfig(code, {
        binary_override: (overrides[code] ?? '').trim(),
      })
      setOverrides((prev) => ({ ...prev, [code]: updated.binary_override ?? '' }))
      setNotice(`${t(updated.name)} · ${t('二进制路径覆盖已保存')}`)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusyCode(null)
    }
  }

  async function handleSaveOAuth(code: string) {
    setBusyCode(code)
    setNotice('')
    setActionError(undefined)
    try {
      const updated = await updateAdminConnectorConfig(code, {
        oauth_app_id: (oauthAppIds[code] ?? '').trim(),
        oauth_app_secret: (oauthSecrets[code] ?? '').trim() || undefined,
        oauth_redirect_uri: (oauthRedirects[code] ?? '').trim(),
      })
      setOauthAppIds((prev) => ({ ...prev, [code]: updated.oauth_app_id ?? '' }))
      setOauthSecrets((prev) => ({ ...prev, [code]: '' }))
      setOauthRedirects((prev) => ({ ...prev, [code]: updated.oauth_redirect_uri ?? '' }))
      setNotice(`${t(updated.name)} · ${t('平台扫码 OAuth 凭据已保存')}`)
      await reload()
    } catch (err) {
      setActionError(err)
    } finally {
      setBusyCode(null)
    }
  }

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1360, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('连接器与 CLI 运维')}</h1>
          <p>
            {t(
              '统一维护抖音、飞书与小红书等外部平台 CLI 驱动的安装、升级、路径覆盖、启停开关与多租户授权隔离。',
            )}
          </p>
        </div>
        <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap' }}>
          <StudioButton size="small" onClick={reload}>
            {t('刷新')}
          </StudioButton>
          <StudioButton
            size="small"
            variant="primary"
            onClick={() =>
              setDebugModal({ open: true, connector: connectors[0]?.code ?? 'douyin' })
            }
          >
            {t('打开连接器调试台')}
          </StudioButton>
        </div>
      </header>

      <section className="studio-stat-strip" aria-label={t('连接器运维概览')}>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('已注册连接器')}</span>
          <strong className="studio-stat-value studio-tabular">
            {loading && !data ? '—' : connectors.length}
          </strong>
        </div>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('已安装 CLI')}</span>
          <strong className="studio-stat-value studio-tabular">
            {loading && !data ? '—' : installedCount}
          </strong>
        </div>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('已启用平台')}</span>
          <strong className="studio-stat-value studio-tabular">
            {loading && !data ? '—' : enabledCount}
          </strong>
        </div>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('可升级版本')}</span>
          <strong className="studio-stat-value studio-tabular">
            {loading && !data ? '—' : updateCount}
          </strong>
        </div>
      </section>

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {notice && <Alert type="success" showIcon title={notice} />}
      {loading && !data && <StudioSkeleton shape="card" rows={4} />}

      {data && (
        <div className="connector-hub-grid" data-testid="admin-connectors-grid">
          {connectors.map((c) => {
            const isBusy = busyCode === c.code
            return (
              <article
                key={c.code}
                className="connector-card"
                data-ready={c.enabled && c.installed ? 'true' : 'false'}
                data-enabled={c.enabled ? 'true' : 'false'}
                data-testid={`admin-connector-card-${c.code}`}
              >
                <div className="connector-card-head">
                  <div className="connector-card-identity">
                    <h2 className="connector-card-title">{t(c.name)}</h2>
                    <span className="connector-card-vendor">{c.vendor}</span>
                  </div>
                  <div className="connector-card-status-group">
                    <StudioTag tone={c.installed ? 'success' : 'warning'}>
                      {c.installed
                        ? `${t('已安装就绪')} ${c.version ?? ''}`.trim()
                        : t('未安装')}
                    </StudioTag>
                    {c.update_available && c.latest_version && (
                      <StudioTag tone="warning">
                        {t('可升级')} {c.latest_version}
                      </StudioTag>
                    )}
                    <Switch
                      size="small"
                      checked={c.enabled}
                      loading={isBusy}
                      aria-label={`${t('启用连接器')} ${t(c.name)}`}
                      data-testid={`admin-connector-toggle-${c.code}`}
                      onChange={(checked) => void handleToggleEnabled(c, checked)}
                    />
                  </div>
                </div>

                <p className="connector-card-desc">{c.description}</p>

                <div className="connector-meta-rows">
                  <div className="connector-meta-cell">
                    <span className="connector-meta-label">{t('安装方式')}</span>
                    <span className="connector-meta-val studio-tabular">{c.install_method}</span>
                  </div>
                  <div className="connector-meta-cell">
                    <span className="connector-meta-label">{t('当前 / 最新发布版本')}</span>
                    <span className="connector-meta-val studio-tabular">
                      {c.version || '—'} / {c.latest_version || '—'}
                    </span>
                  </div>
                  <div className="connector-meta-cell">
                    <span className="connector-meta-label">{t('凭据隔离模式')}</span>
                    <span className="connector-meta-val studio-tabular">{c.auth_isolation_mode}</span>
                  </div>
                  <div className="connector-meta-cell">
                    <span className="connector-meta-label">{t('配套 Agent Skill')}</span>
                    <span className="connector-meta-val studio-tabular">
                      {c.skill_slug ? `@${c.skill_slug}` : '—'}
                    </span>
                  </div>
                  <div className="connector-meta-cell" style={{ gridColumn: '1 / -1' }}>
                    <span className="connector-meta-label">{t('服务端二进制路径')}</span>
                    <span className="connector-meta-val studio-tabular">{c.binary_path || '—'}</span>
                  </div>
                </div>

                {c.prereq_hint && <p className="connector-prereq-note">{c.prereq_hint}</p>}

                <div className="connector-admin-override-row">
                  <div className="connector-admin-override-input">
                    <StudioField
                      label={
                        c.env_override_key
                          ? `${t('二进制路径覆盖')} (${c.env_override_key})`
                          : t('二进制路径覆盖')
                      }
                    >
                      {(p) => (
                        <StudioInput
                          {...p}
                          value={overrides[c.code] ?? ''}
                          onChange={(val) =>
                            setOverrides((prev) => ({ ...prev, [c.code]: val }))
                          }
                          placeholder="/usr/local/bin/..."
                        />
                      )}
                    </StudioField>
                  </div>
                  <StudioButton
                    size="small"
                    disabled={isBusy}
                    data-testid={`admin-connector-save-${c.code}`}
                    onClick={() => void handleSaveOverride(c.code)}
                  >
                    {t('保存配置')}
                  </StudioButton>
                </div>

                {c.code === 'feishu' && (
                  <div className="connector-admin-oauth-box">
                    <div className="connector-admin-oauth-head">
                      <span>{t('个人用户扫码登录 · 平台级飞书应用配置')}</span>
                      <StudioTag tone={c.oauth_configured ? 'success' : 'warning'}>
                        {c.oauth_configured ? t('已配置扫码登录') : t('未配置平台应用')}
                      </StudioTag>
                    </div>
                    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: 8 }}>
                      <StudioField label={t('平台飞书 App ID')}>
                        {(p) => (
                          <StudioInput
                            {...p}
                            name="admin_feishu_oauth_app_id"
                            autoComplete="off"
                            value={oauthAppIds[c.code] ?? ''}
                            onChange={(val) =>
                              setOauthAppIds((prev) => ({ ...prev, [c.code]: val }))
                            }
                            placeholder="cli_xxxxxxxxxx"
                          />
                        )}
                      </StudioField>
                      <StudioField label={t('平台飞书 App Secret')}>
                        {(p) => (
                          <StudioInput
                            {...p}
                            name="admin_feishu_oauth_app_secret"
                            type="password"
                            autoComplete="new-password"
                            value={oauthSecrets[c.code] ?? ''}
                            onChange={(val) =>
                              setOauthSecrets((prev) => ({ ...prev, [c.code]: val }))
                            }
                            placeholder={c.oauth_configured ? t('留空则保持已保存密钥') : t('填写 App Secret')}
                          />
                        )}
                      </StudioField>
                    </div>
                    <div className="connector-admin-override-row">
                      <div className="connector-admin-override-input">
                        <StudioField label={t('OAuth 回调地址（可选，默认匹配当前域名）')}>
                          {(p) => (
                            <StudioInput
                              {...p}
                              name="admin_feishu_oauth_redirect"
                              autoComplete="off"
                              value={oauthRedirects[c.code] ?? ''}
                              onChange={(val) =>
                                setOauthRedirects((prev) => ({ ...prev, [c.code]: val }))
                              }
                              placeholder="https://studio.example.com/api/v1/connectors/feishu/oauth/callback"
                            />
                          )}
                        </StudioField>
                      </div>
                      <StudioButton
                        size="small"
                        disabled={isBusy}
                        data-testid="admin-connector-save-oauth-feishu"
                        onClick={() => void handleSaveOAuth(c.code)}
                      >
                        {t('保存 OAuth')}
                      </StudioButton>
                    </div>
                  </div>
                )}

                <div className="connector-card-foot">
                  <StudioButton
                    size="small"
                    onClick={() => setDebugModal({ open: true, connector: c.code })}
                  >
                    {t('测试与授权调试')}
                  </StudioButton>
                  <StudioButton
                    size="small"
                    variant="primary"
                    loading={isBusy}
                    disabled={isBusy}
                    data-testid={`admin-connector-install-${c.code}`}
                    onClick={() => void handleInstall(c.code)}
                  >
                    {c.installed ? t('检查并升级 CLI') : t('一键安装 CLI')}
                  </StudioButton>
                </div>
              </article>
            )
          })}
        </div>
      )}

      <ConnectorPickerModal
        open={debugModal.open}
        initialConnector={debugModal.connector}
        onClose={() => {
          setDebugModal({ open: false })
          void reload()
        }}
      />
    </div>
  )
}
