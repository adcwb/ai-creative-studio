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

      <main className="auth-canvas">
        <img
          src="/brand/generated/login-backdrop.jpg"
          alt=""
          aria-hidden="true"
          className="auth-backdrop-photo"
        />
        <div className="auth-backdrop-scrim" aria-hidden="true" />

        <div className="auth-container">
          <div>
            <span className="auth-kicker">
              <span className="auth-kicker-dot" aria-hidden="true" />
              <span>{t('映创 · 企业级私有 AI 创作平台')}</span>
            </span>

            <h1 className="auth-hero-title">{t('暗房沉静聚焦，日光通透明朗')}</h1>

            <p className="auth-hero-copy">
              {t('员工仅通过注册页自主注册，后台不提供批量导入或代建账号')}
            </p>

            <div className="auth-points-grid">
              <div className="auth-point-card">
                <strong>{t('四层模型自动同步')}</strong>
                <span>{t('供应商一键拉取上游可用模型并推断能力契约')}</span>
              </div>
              <div className="auth-point-card">
                <strong>{t('五级企业资产隔离')}</strong>
                <span>{t('个人、项目组与部门权限边界严格受控')}</span>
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
