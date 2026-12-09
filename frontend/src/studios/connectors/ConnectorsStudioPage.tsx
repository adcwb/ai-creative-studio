import { useCallback, useState } from 'react'
import {
  ConnectorPickerModal,
  type ConnectorPickerTab,
} from '../../components/ConnectorPickerModal'
import '../../components/connectors.css'
import { StudioButton } from '../../design-system/components/StudioButton'
import { StudioError } from '../../design-system/components/StudioError'
import { StudioSkeleton } from '../../design-system/components/StudioSkeleton'
import { StudioTag } from '../../design-system/components/StudioTag'
import { useLoad } from '../../hooks/useLoad'
import { useI18n } from '../../i18n'
import { listUserConnectors, type ConnectorStatusReport } from '../../services/connectors'

export function ConnectorsStudioPage() {
  const { t } = useI18n()
  const load = useCallback(() => listUserConnectors(), [])
  const { data, error, loading, reload } = useLoad(load)

  const [modalState, setModalState] = useState<{
    open: boolean
    connector?: string
    tab: ConnectorPickerTab
  }>({ open: false, tab: 'auth' })

  const connectors: ConnectorStatusReport[] = data ?? []
  const installedCount = connectors.filter((c) => c.installed).length
  const authorizedCount = connectors.filter((c) => c.logged_in).length
  const skillCount = connectors.filter((c) => Boolean(c.skill_slug)).length

  return (
    <div className="studio-admin-grid" style={{ maxWidth: 1320, margin: '0 auto' }}>
      <header className="studio-page-header">
        <div>
          <h1>{t('连接器中心')}</h1>
          <p>
            {t(
              '统一管理个人隔离的外部平台 CLI 授权状态，直接在工作台检索并导入抖音、飞书文档与小红书笔记素材。',
            )}
          </p>
        </div>
        <div style={{ display: 'flex', gap: 10, alignItems: 'center', flexWrap: 'wrap' }}>
          <StudioButton size="small" onClick={reload}>
            {t('刷新')}
          </StudioButton>
          <StudioButton
            size="small"
            variant="primary"
            onClick={() =>
              setModalState({
                open: true,
                connector: connectors[0]?.code ?? 'douyin',
                tab: 'resources',
              })
            }
          >
            {t('打开素材检索器')}
          </StudioButton>
        </div>
      </header>

      <section className="studio-stat-strip" aria-label={t('连接器概览')}>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('可用连接器')}</span>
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
          <span className="studio-stat-label">{t('已授权账号')}</span>
          <strong className="studio-stat-value studio-tabular">
            {loading && !data ? '—' : authorizedCount}
          </strong>
        </div>
        <div className="studio-stat-cell">
          <span className="studio-stat-label">{t('已挂载 Agent 技能')}</span>
          <strong className="studio-stat-value studio-tabular">
            {loading && !data ? '—' : skillCount}
          </strong>
        </div>
      </section>

      {error !== undefined && <StudioError error={error} />}
      {loading && !data && <StudioSkeleton shape="card" rows={4} />}

      {data && (
        <div className="connector-hub-grid" data-testid="studio-connectors-grid">
          {connectors.map((c) => (
            <article
              key={c.code}
              className="connector-card"
              data-ready={c.enabled && c.installed ? 'true' : 'false'}
              data-enabled={c.enabled ? 'true' : 'false'}
              data-testid={`studio-connector-card-${c.code}`}
            >
              <div className="connector-card-head">
                <div className="connector-card-identity">
                  <h2 className="connector-card-title">{t(c.name)}</h2>
                  <span className="connector-card-vendor">{c.vendor}</span>
                </div>
                <div className="connector-card-status-group">
                  {!c.enabled && <StudioTag tone="error">{t('已停用')}</StudioTag>}
                  <StudioTag tone={c.installed ? 'success' : 'warning'}>
                    {c.installed ? t('已安装就绪') : t('未安装')}
                  </StudioTag>
                  <StudioTag tone={c.logged_in ? 'success' : 'default'}>
                    {c.logged_in ? t('已授权') : t('未授权')}
                  </StudioTag>
                </div>
              </div>

              <p className="connector-card-desc">{c.description}</p>

              <div className="connector-meta-rows">
                <div className="connector-meta-cell">
                  <span className="connector-meta-label">{t('CLI 版本')}</span>
                  <span className="connector-meta-val studio-tabular">{c.version || '—'}</span>
                </div>
                <div className="connector-meta-cell">
                  <span className="connector-meta-label">{t('绑定账号')}</span>
                  <span className="connector-meta-val studio-tabular">{c.account_label || '—'}</span>
                </div>
                <div className="connector-meta-cell">
                  <span className="connector-meta-label">{t('凭据隔离')}</span>
                  <span className="connector-meta-val studio-tabular">
                    {c.auth_isolation_mode === 'per_user_auth_dir'
                      ? t('个人独立隔离')
                      : c.auth_isolation_mode}
                  </span>
                </div>
                <div className="connector-meta-cell">
                  <span className="connector-meta-label">{t('Agent 技能')}</span>
                  <span className="connector-meta-val studio-tabular">
                    {c.skill_slug ? `@${c.skill_slug}` : '—'}
                  </span>
                </div>
              </div>

              <div className="connector-card-foot">
                <StudioButton
                  size="small"
                  disabled={!c.enabled}
                  onClick={() =>
                    setModalState({ open: true, connector: c.code, tab: 'resources' })
                  }
                >
                  {t('浏览与导入')}
                </StudioButton>
                <StudioButton
                  size="small"
                  variant="primary"
                  disabled={!c.enabled}
                  data-testid={`studio-connector-auth-${c.code}`}
                  onClick={() =>
                    setModalState({ open: true, connector: c.code, tab: 'auth' })
                  }
                >
                  {t('账号授权')}
                </StudioButton>
              </div>
            </article>
          ))}
        </div>
      )}

      <ConnectorPickerModal
        open={modalState.open}
        initialConnector={modalState.connector}
        initialTab={modalState.tab}
        onClose={() => {
          setModalState((prev) => ({ ...prev, open: false }))
          void reload()
        }}
      />
    </div>
  )
}
