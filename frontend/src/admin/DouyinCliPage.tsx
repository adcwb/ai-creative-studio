import { Alert } from 'antd'
import { useCallback, useState } from 'react'
import { DouyinBridgeModal } from '../components/DouyinBridgeModal'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioSkeleton } from '../design-system/components/StudioSkeleton'
import { StudioTag } from '../design-system/components/StudioTag'
import { useLoad } from '../hooks/useLoad'
import { useI18n } from '../i18n'
import { getDouyinAdminStatus, installDouyinCli } from '../services/douyin'

export function DouyinCliPage() {
  const { t } = useI18n()
  const loadStatus = useCallback(() => getDouyinAdminStatus(), [])
  const { data, error, loading, reload } = useLoad(loadStatus)

  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const [actionError, setActionError] = useState<unknown>(undefined)
  const [bridgeOpen, setBridgeOpen] = useState(false)

  async function handleInstall() {
    setBusy(true)
    setNotice('')
    setActionError(undefined)
    try {
      const updated = await installDouyinCli()
      setNotice(`${t('内置 douyin-open-cli 部署成功')}: v${updated.version ?? ''}`)
      await reload()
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
          <h1>{t('抖音 CLI 集成')}</h1>
          <p>
            {t('内置管理抖音开放平台官方 douyin-open-cli，支持 SHA-256 官方校验安装、按用户隔离扫码授权目录及 Eino Agent 技能联动。')}
          </p>
        </div>
        <div style={{ display: 'flex', gap: 10 }}>
          <StudioButton onClick={reload}>{t('刷新')}</StudioButton>
          <StudioButton onClick={() => setBridgeOpen(true)}>{t('打开扫码与调试面板')}</StudioButton>
          <StudioButton
            variant="primary"
            loading={busy}
            disabled={busy}
            data-testid="admin-douyin-install-btn"
            onClick={() => void handleInstall()}
          >
            {data?.installed ? t('检查并升级官方 CLI') : t('一键官方校验安装 CLI')}
          </StudioButton>
        </div>
      </header>

      {error !== undefined && <StudioError error={error} />}
      {actionError !== undefined && <StudioError error={actionError} />}
      {notice && <Alert type="success" showIcon title={notice} />}
      {loading && !data && <StudioSkeleton shape="card" rows={4} />}

      {data && (
        <>
          <section className="studio-stat-strip" aria-label={t('抖音 CLI 运行状态摘要')}>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('二进制部署状态')}</span>
              <strong className="studio-stat-value">
                {data.installed ? t('已安装就绪') : t('未安装')}
              </strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('当前内置版本')}</span>
              <strong className="studio-stat-value studio-tabular">{data.version || '—'}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('官方最新版本')}</span>
              <strong className="studio-stat-value studio-tabular">{data.latest_version || '—'}</strong>
            </div>
            <div className="studio-stat-cell">
              <span className="studio-stat-label">{t('多租户鉴权隔离')}</span>
              <strong className="studio-stat-value studio-tabular">{data.auth_isolation_mode}</strong>
            </div>
          </section>

          <StudioCard
            title={t('平台二进制与配套 Skill 详情')}
            eyebrow={data.update_available ? t('发现新版本') : t('官方发行校验')}
          >
            <dl className="studio-detail-kv">
              <div className="studio-detail-kv-item">
                <dt>{t('服务端二进制路径')}</dt>
                <dd className="studio-tabular">{data.binary_path || '—'}</dd>
              </div>
              <div className="studio-detail-kv-item">
                <dt>{t('配套 SKILL.md 路径')}</dt>
                <dd className="studio-tabular">{data.skill_path || '—'}</dd>
              </div>
              <div className="studio-detail-kv-item">
                <dt>{t('当前管理员授权状态')}</dt>
                <dd>
                  <StudioTag tone={data.logged_in ? 'success' : 'default'}>
                    {data.logged_in ? `${t('已登录')} (${data.open_id || 'OpenID'})` : t('未扫码登录')}
                  </StudioTag>
                </dd>
              </div>
              <div className="studio-detail-kv-item">
                <dt>{t('直接投稿写权限')}</dt>
                <dd>
                  <StudioTag tone={data.write_publish_ready ? 'success' : 'warning'}>
                    {data.write_publish_ready ? t('支持 CLI 直接投稿') : t('只读与剪映草稿桥接')}
                  </StudioTag>
                </dd>
              </div>
            </dl>
          </StudioCard>

          <StudioCard title={t('已打通平台能力矩阵')} eyebrow={`${data.capabilities.length}`}>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
              {data.capabilities.map((cap) => (
                <StudioTag key={cap} tone="success">
                  {cap}
                </StudioTag>
              ))}
            </div>
            <p style={{ margin: '12px 0 0', fontSize: 13, color: 'var(--studio-muted)', lineHeight: 1.7 }}>
              {t('创作端用户可通过顶部「抖音连接」、漫剧工坊「抖音文案导入」与剪辑台「抖音发布衔接」直接调用已隔离的个人抖音授权目录；AI 导演内置 @douyin-assistant 技能也可直接拉取账号作品与官方逐字稿。')}
            </p>
          </StudioCard>
        </>
      )}

      <DouyinBridgeModal open={bridgeOpen} onClose={() => setBridgeOpen(false)} />
    </div>
  )
}
