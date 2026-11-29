import { useState, type FormEvent } from 'react'
import { ApiError } from '../api'
import { StudioButton } from '../design-system/components/StudioButton'
import { StudioCard } from '../design-system/components/StudioCard'
import { StudioError } from '../design-system/components/StudioError'
import { StudioField } from '../design-system/components/StudioField'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioSegmented } from '../design-system/components/StudioSegmented'
import { StudioTag } from '../design-system/components/StudioTag'
import { useStudioTheme } from '../design-system/themeContext'
import type { StudioThemeMode } from '../design-system/tokens'
import { useI18n } from '../i18n'
import { LanguagePicker } from '../i18n/LanguagePicker'
import { useSessionStore } from '../stores/session'
import '../shells/shells.css'

type AuthMode = 'login' | 'register'

export function AuthPage() {
  const { t } = useI18n()
  const { appearance, setAppearance } = useStudioTheme()
  const session = useSessionStore((state) => state.session)
  const login = useSessionStore((state) => state.login)
  const register = useSessionStore((state) => state.register)

  const [mode, setMode] = useState<AuthMode>('login')
  const [identifier, setIdentifier] = useState('')
  const [email, setEmail] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [employeeNo, setEmployeeNo] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(undefined)

  const registrationEnabled = session?.registration_enabled !== false
  const allowedDomains = session?.allowed_email_domains ?? []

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

  return (
    <div className="auth-page">
      <section className="auth-showcase">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <div className="studio-brand">
            <span className="studio-brand-mark" aria-hidden="true">
              Y
            </span>
            <span>{t('映创 Studio v2')}</span>
          </div>
          <div style={{ display: 'flex', gap: 12, alignItems: 'center' }}>
            <StudioSegmented<StudioThemeMode>
              size="small"
              aria-label={t('主题模式')}
              value={appearance}
              onChange={setAppearance}
              options={[
                { label: t('黑曜石暗房'), value: 'dark' },
                { label: t('D65 日光'), value: 'light' },
              ]}
            />
            <LanguagePicker />
          </div>
        </div>

        <div style={{ maxWidth: 520 }}>
          <span className="eyebrow">{t('映创 · 企业级私有 AI 创作平台')}</span>
          <h1 style={{ fontSize: 32, margin: '8px 0 16px' }}>
            {t('光学零偏色主题切换、等宽数字排版与 Ant Design 6 桌面级原语。')}
          </h1>
          <p style={{ color: 'var(--studio-muted)', lineHeight: 1.7 }}>
            {t('员工仅通过注册页自主注册，后台不提供批量导入或代建账号')}
          </p>
        </div>

        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <StudioTag>{t('无限设计画布')}</StudioTag>
          <StudioTag>{t('漫剧工坊')}</StudioTag>
          <StudioTag>{t('剪辑合成')}</StudioTag>
          <StudioTag>{t('声音实验室')}</StudioTag>
        </div>
      </section>

      <section className="auth-panel-wrap">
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
