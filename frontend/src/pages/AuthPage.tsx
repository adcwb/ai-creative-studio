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
import { StudioTag } from '../design-system/components/StudioTag'
import { ThemeToggle } from '../design-system/components/ThemeToggle'
import { useI18n } from '../i18n'
import { LanguagePicker } from '../i18n/LanguagePicker'
import { useSessionStore } from '../stores/session'
import '../shells/shells.css'

type AuthMode = 'login' | 'register'

const AUTH_SCENES = [
  { src: '/brand/scenes/vision.webp', label: '视觉与无限画布' },
  { src: '/brand/scenes/sequence.webp', label: '漫剧与剪辑序列' },
  { src: '/brand/scenes/presence.webp', label: '声音与数字人演播' },
] as const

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

  const brandHeader = (
    <>
      <BrandMark size={28} />
      <span>{t('映创 Studio v2')}</span>
    </>
  )

  return (
    <div className="auth-page">
      <section className="auth-showcase">
        <img
          src="/brand/generated/login-backdrop.jpg"
          alt=""
          aria-hidden="true"
          className="auth-showcase-backdrop"
        />
        <div className="auth-showcase-scrim" aria-hidden="true" />

        <div className="auth-showcase-layer auth-showcase-header">
          {inRouter ? (
            <Link to="/" className="studio-brand">
              {brandHeader}
            </Link>
          ) : (
            <a href="/" className="studio-brand">
              {brandHeader}
            </a>
          )}
          <div style={{ display: 'flex', gap: 10, alignItems: 'center' }}>
            <ThemeToggle />
            <LanguagePicker />
          </div>
        </div>

        <div className="auth-showcase-layer" style={{ maxWidth: 520 }}>
          <span className="auth-showcase-eyebrow">{t('映创 · 企业级私有 AI 创作平台')}</span>
          <h1 className="auth-showcase-title">
            {t('光学零偏色暗房与多模态影视创作中台')}
          </h1>
          <p className="auth-showcase-copy">
            {t('员工仅通过注册页自主注册，后台不提供批量导入或代建账号')}
          </p>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginTop: 18 }}>
            <StudioTag>{t('无限设计画布')}</StudioTag>
            <StudioTag>{t('漫剧工坊')}</StudioTag>
            <StudioTag>{t('剪辑合成')}</StudioTag>
            <StudioTag>{t('声音实验室')}</StudioTag>
          </div>
        </div>

        <div className="auth-showcase-layer auth-scenes-strip">
          {AUTH_SCENES.map((scene) => (
            <div key={scene.src} className="auth-scene-tile">
              <img src={scene.src} alt={t(scene.label)} />
              <span>{t(scene.label)}</span>
            </div>
          ))}
        </div>
      </section>

      <section className="auth-panel-wrap">
        <div className="auth-panel-nav">
          <span>{t('映创 Studio v2')}</span>
          {inRouter ? (
            <Link to="/" className="auth-panel-home-link">
              {t('返回官网首页')}
            </Link>
          ) : (
            <a href="/" className="auth-panel-home-link">
              {t('返回官网首页')}
            </a>
          )}
        </div>

        <div className="auth-panel">
          <StudioCard title={t('登录映创')}>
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
      </section>
    </div>
  )
}
