import { Alert } from 'antd'
import { useState, type FormEvent } from 'react'
import { Link, Navigate, useInRouterContext } from 'react-router-dom'
import { ApiError } from '../api'
import { BrandMark } from '../design-system/components/BrandMark'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { ThemeToggle } from '../design-system/components/ThemeToggle'
import { useI18n } from '../i18n'
import { LanguagePicker } from '../i18n/LanguagePicker'
import { useSessionStore } from '../stores/session'
import '../shells/shells.css'

type AuthMode = 'login' | 'register'

export function AuthPage({ initialMode = 'login' }: { initialMode?: AuthMode }) {
  const inRouter = useInRouterContext()
  const session = useSessionStore((state) => state.session)

  if (inRouter && session?.authenticated) {
    return <Navigate to="/studio" replace />
  }

  return <AuthPageInner initialMode={initialMode} inRouter={inRouter} />
}

function AuthPageInner({
  initialMode,
  inRouter,
}: {
  initialMode: AuthMode
  inRouter: boolean
}) {
  const { t } = useI18n()
  const session = useSessionStore((state) => state.session)
  const expiredReason = useSessionStore((state) => state.expiredReason)
  const login = useSessionStore((state) => state.login)
  const register = useSessionStore((state) => state.register)

  const registrationEnabled = session?.registration_enabled !== false
  const allowedDomains = session?.allowed_email_domains ?? []

  const [mode, setMode] = useState<AuthMode>(
    initialMode === 'register' && registrationEnabled ? 'register' : 'login',
  )
  const [prevInitialMode, setPrevInitialMode] = useState<AuthMode>(initialMode)
  if (initialMode !== prevInitialMode) {
    setPrevInitialMode(initialMode)
    setMode(initialMode === 'register' && registrationEnabled ? 'register' : 'login')
  }

  const [identifier, setIdentifier] = useState('')
  const [email, setEmail] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [employeeNo, setEmployeeNo] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(undefined)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError(undefined)
    setBusy(true)
    try {
      if (mode === 'login') {
        await login({ identifier: identifier.trim(), password })
      } else {
        await register({
          email: email.trim(),
          display_name: displayName.trim(),
          employee_no: employeeNo.trim() ? employeeNo.trim() : null,
          password,
        })
      }
    } catch (reason) {
      setError(reason)
    } finally {
      setBusy(false)
    }
  }

  const fieldError = (name: string) =>
    error instanceof ApiError && error.field === name ? error.message : undefined

  const brandContent = (
    <>
      <BrandMark size={28} />
      <span>{t('映创 Studio v2')}</span>
    </>
  )

  return (
    <div className="auth-page">
      <a href="#auth-main" className="studio-skip-link">
        {t('跳转至主要内容')}
      </a>
      <header className="auth-topbar">
        <div className="auth-topbar-inner">
          {inRouter ? (
            <Link to="/" className="studio-brand">
              {brandContent}
            </Link>
          ) : (
            <a href="/" className="studio-brand">
              {brandContent}
            </a>
          )}

          <div className="auth-topbar-actions">
            <ThemeToggle />
            <LanguagePicker />
            {inRouter ? (
              <Link to="/" className="auth-home-link">
                {t('返回官网首页')}
              </Link>
            ) : (
              <a href="/" className="auth-home-link">
                {t('返回官网首页')}
              </a>
            )}
          </div>
        </div>
      </header>

      <main id="auth-main" tabIndex={-1} className="auth-canvas">
        <img
          src="/brand/generated/login-backdrop.jpg"
          alt=""
          aria-hidden="true"
          className="auth-backdrop-photo"
        />
        <div className="auth-backdrop-scrim" aria-hidden="true" />

        <div className="auth-container">
          <div className="auth-hero-panel">
            <span className="auth-brand-eyebrow">
              <span className="auth-brand-dot" aria-hidden="true" />
              <span>{t('映创 Studio · 企业级 AI 影像与内容创作中台')}</span>
            </span>

            <h1 className="auth-hero-title">{t('让灵感直达电影级成片')}</h1>

            <p className="auth-hero-copy">
              {t('汇聚图像创作、无限画布、漫剧分镜、多轨剪辑与企业声库，为品牌设计与影视制作团队打造统一、高效、私密可控的一站式 AI 创作工作室。')}
            </p>

            <div className="auth-points-list">
              <div className="auth-point-item">
                <strong>{t('全链路多模态创作')}</strong>
                <span>{t('从文生图、无限画布精修到剧本分镜与多轨成片，创意流转无需跨工具割裂。')}</span>
              </div>
              <div className="auth-point-item">
                <strong>{t('品牌视觉高度一致')}</strong>
                <span>{t('沉淀企业级角色、场景与品牌资产库，让团队每一次出品都稳守统一调性。')}</span>
              </div>
              <div className="auth-point-item">
                <strong>{t('AI 导演实时协同')}</strong>
                <span>{t('内建领域创作技能与多平台素材桥接，随时呼出智能导演加速提案与交付。')}</span>
              </div>
              <div className="auth-point-item">
                <strong>{t('企业级私有与安全')}</strong>
                <span>{t('多空间精细权限守护核心商业资产，全链路创作成果始终掌握在企业手中。')}</span>
              </div>
            </div>
          </div>

          <StudioCard className="auth-glass-card" title={t('登录映创')}>
            <form className="studio-form-stack" onSubmit={(e) => void handleSubmit(e)}>
              <StudioSegmented<AuthMode>
                block
                aria-label={t('登录')}
                value={mode}
                onChange={(next) => {
                  setMode(next)
                  setError(undefined)
                }}
                options={[
                  { label: t('登录'), value: 'login' },
                  {
                    label: t('自主注册'),
                    value: 'register',
                    disabled: !registrationEnabled,
                  },
                ]}
              />

              {mode === 'login' ? (
                <StudioField label={t('企业邮箱')} required error={fieldError('identifier')}>
                  {(props) => (
                    <StudioInput
                      {...props}
                      value={identifier}
                      onChange={setIdentifier}
                      autoComplete="username"
                      placeholder="designer@studio.corp"
                    />
                  )}
                </StudioField>
              ) : (
                <>
                  <StudioField
                    label={t('企业邮箱')}
                    required
                    hint={
                      allowedDomains.length > 0
                        ? `${t('允许注册域名')}: ${allowedDomains.join(', ')}`
                        : undefined
                    }
                    error={fieldError('email')}
                  >
                    {(props) => (
                      <StudioInput
                        {...props}
                        type="email"
                        value={email}
                        onChange={setEmail}
                        autoComplete="email"
                        placeholder="designer@studio.corp"
                      />
                    )}
                  </StudioField>

                  <StudioField label={t('姓名 / 昵称')} required error={fieldError('display_name')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        value={displayName}
                        onChange={setDisplayName}
                        placeholder={t('姓名 / 昵称')}
                      />
                    )}
                  </StudioField>

                  <StudioField label={t('工号（选填）')} error={fieldError('employee_no')}>
                    {(props) => (
                      <StudioInput
                        {...props}
                        value={employeeNo}
                        onChange={setEmployeeNo}
                        placeholder="EMP-1024"
                      />
                    )}
                  </StudioField>
                </>
              )}

              <StudioField
                label={t('密码')}
                required
                hint={
                  mode === 'register'
                    ? t('密码至少12字节，最多128字节。请使用独立的长密码。')
                    : undefined
                }
                error={fieldError('password')}
              >
                {(props) => (
                  <StudioInput
                    {...props}
                    type="password"
                    value={password}
                    onChange={setPassword}
                    autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
                  />
                )}
              </StudioField>

              {expiredReason && (
                <Alert
                  type="warning"
                  showIcon
                  data-testid="auth-session-expired-banner"
                  title={t('登录会话已失效')}
                  description={t(expiredReason)}
                />
              )}

              {error !== undefined && <StudioError error={error} />}

              <StudioButton
                variant="primary"
                htmlType="submit"
                block
                loading={busy}
                disabled={mode === 'register' && !registrationEnabled}
              >
                {mode === 'login' ? t('登录') : t('注册并登录')}
              </StudioButton>
            </form>
          </StudioCard>
        </div>
      </main>
    </div>
  )
}
