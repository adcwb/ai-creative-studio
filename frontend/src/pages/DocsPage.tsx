import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { BrandMark } from '../design-system/components/BrandMark'
import { Icon } from '../design-system/components/Icon'
import { StudioButton } from '../design-system/components/StudioButton'
import { ThemeToggle } from '../design-system/components/ThemeToggle'
import { isLocaleLoaded, useI18n, type Locale } from '../i18n'
import { LanguagePicker } from '../i18n/LanguagePicker'
import { canOpenAdminConsole } from '../permissions'
import { useSessionStore } from '../stores/session'
import {
  DOC_SECTIONS,
  DOC_WORKFLOW_STEPS,
  GITHUB_REPO_URL,
  type BilingualText,
} from './docsContent'
import { GitHubMark, GitHubRepoLink } from './GitHubRepoLink'
import './landing.css'
import './docs.css'

function pickLocale(locale: Locale, text: BilingualText): string {
  return locale === 'en' && isLocaleLoaded(locale) ? text.en : text.zh
}

export function DocsPage() {
  const { locale, t } = useI18n()
  const session = useSessionStore((state) => state.session)
  const [query, setQuery] = useState('')
  const [activeId, setActiveId] = useState<string>(DOC_SECTIONS[0].id)
  const [headerScrolled, setHeaderScrolled] = useState(false)

  useEffect(() => {
    const onScroll = () => {
      setHeaderScrolled(window.scrollY > 12)
    }
    onScroll()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  const filteredSections = useMemo(() => {
    const needle = query.trim().toLowerCase()
    if (!needle) return DOC_SECTIONS
    return DOC_SECTIONS.filter((sec) => {
      const chunks = [
        sec.badge.zh,
        sec.badge.en,
        sec.title.zh,
        sec.title.en,
        sec.summary.zh,
        sec.summary.en,
        sec.route ?? '',
        ...sec.steps.flatMap((s) => [s.title.zh, s.title.en, s.detail.zh, s.detail.en]),
        ...sec.tips.flatMap((tip) => [tip.zh, tip.en]),
      ]
      return chunks.some((item) => item.toLowerCase().includes(needle))
    })
  }, [query])

  const authenticated = Boolean(session?.authenticated)
  const showAdmin = canOpenAdminConsole(session)

  return (
    <div className="landing-root">
      <a href="#docs-main" className="studio-skip-link">
        {t('跳转至主要内容')}
      </a>
      <div className="landing-ambient" aria-hidden="true" />

      <header className="landing-header" data-scrolled={headerScrolled ? 'true' : 'false'}>
        <div className="landing-header-inner">
          <Link to="/" className="studio-brand">
            <BrandMark size={28} />
            <span>{t('映创 Studio v2')}</span>
          </Link>

          <nav className="landing-nav" aria-label={t('功能导航')}>
            <Link to="/">{t('官网首页')}</Link>
            <Link to="/docs" aria-current="page" style={{ color: 'var(--brand-ink)' }}>
              {t('使用文档')}
            </Link>
            <a href={GITHUB_REPO_URL} target="_blank" rel="noopener noreferrer">
              GitHub
            </a>
          </nav>

          <div className="landing-header-actions">
            <GitHubRepoLink />
            <ThemeToggle />
            <LanguagePicker />
            {authenticated ? (
              <>
                {showAdmin && (
                  <Link to="/admin/iam/departments">
                    <StudioButton size="small">{t('管理后台')}</StudioButton>
                  </Link>
                )}
                <Link to="/studio">
                  <StudioButton size="small" variant="primary">
                    {t('进入创作端')}
                  </StudioButton>
                </Link>
              </>
            ) : (
              <Link to="/login">
                <StudioButton size="small" variant="primary">
                  {t('登录')}
                </StudioButton>
              </Link>
            )}
          </div>
        </div>
      </header>

      <main id="docs-main" tabIndex={-1} className="landing-main">
        <div className="docs-layout">
          <aside className="docs-sidebar" aria-label={t('目录导航')}>
            <div className="docs-sidebar-heading">{t('目录导航')}</div>

            <div className="docs-search-wrap">
              <span className="docs-search-icon">
                <Icon name="search" />
              </span>
              <input
                type="search"
                className="docs-search-input"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={t('筛选文档章节…')}
                aria-label={t('筛选文档章节…')}
              />
            </div>

            <nav className="docs-toc">
              {filteredSections.map((sec) => (
                <a
                  key={sec.id}
                  href={`#${sec.id}`}
                  className={`docs-toc-link${activeId === sec.id ? ' is-active' : ''}`}
                  onClick={() => setActiveId(sec.id)}
                >
                  <Icon name={sec.icon} />
                  <span>{pickLocale(locale, sec.badge)}</span>
                </a>
              ))}
            </nav>
          </aside>

          <div className="docs-content">
            <section className="docs-hero-card">
              <span className="docs-hero-kicker">{t('产品使用文档')}</span>
              <h1 className="docs-hero-title">{t('映创 Studio v2 功能使用指南')}</h1>
              <p className="docs-hero-desc">
                {t(
                  '覆盖从模型供应商接入、图像创作、无限画布、漫剧分镜与动态视频、多轨剪辑合成、声音实验室到生态连接器与私有化治理的全流程操作指引。',
                )}
              </p>

              <div className="docs-hero-actions">
                <Link to={authenticated ? '/studio' : '/login'}>
                  <StudioButton size="large" variant="primary">
                    {t('进入创作工作台')}
                  </StudioButton>
                </Link>
                <a
                  href={GITHUB_REPO_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="docs-github-btn"
                >
                  <GitHubMark size={16} />
                  <span>{t('查看 GitHub 仓库')}</span>
                </a>
                <Link to="/">
                  <StudioButton size="large">{t('返回官网首页')}</StudioButton>
                </Link>
              </div>

              <div className="docs-workflow-strip">
                <div className="docs-workflow-label">{t('完整创作工作流')}</div>
                <div className="docs-workflow-chips">
                  {DOC_WORKFLOW_STEPS.map((step, idx) => (
                    <span key={idx} className="docs-workflow-chip">
                      {pickLocale(locale, step)}
                    </span>
                  ))}
                </div>
              </div>
            </section>

            {filteredSections.length === 0 ? (
              <div className="docs-empty-card">
                <div>{t('未找到匹配的文档章节')}</div>
                <StudioButton onClick={() => setQuery('')}>{t('清除筛选')}</StudioButton>
              </div>
            ) : (
              filteredSections.map((sec) => (
                <article key={sec.id} id={sec.id} className="docs-section-card">
                  <div className="docs-section-head">
                    <div className="docs-section-title-group">
                      <span className="docs-section-icon">
                        <Icon name={sec.icon} />
                      </span>
                      <div>
                        <span className="docs-section-badge">{pickLocale(locale, sec.badge)}</span>
                        <h2 className="docs-section-title">{pickLocale(locale, sec.title)}</h2>
                      </div>
                    </div>

                    {sec.route && (
                      <div className="docs-route-chip">
                        <span>{t('适用页面')}</span>
                        <code>{sec.route}</code>
                      </div>
                    )}
                  </div>

                  <p className="docs-section-summary">{pickLocale(locale, sec.summary)}</p>

                  {sec.highlights && sec.highlights.length > 0 && (
                    <div className="docs-highlights-grid">
                      {sec.highlights.map((item, idx) => (
                        <div key={idx} className="docs-highlight-item">
                          <div className="docs-highlight-label">{pickLocale(locale, item.label)}</div>
                          <div className="docs-highlight-value">{pickLocale(locale, item.value)}</div>
                        </div>
                      ))}
                    </div>
                  )}

                  <div className="docs-subhead">{t('操作步骤')}</div>
                  <ol className="docs-steps-list">
                    {sec.steps.map((step, idx) => (
                      <li key={idx} className="docs-step-item">
                        <span className="docs-step-num">{idx + 1}</span>
                        <div>
                          <div className="docs-step-title">{pickLocale(locale, step.title)}</div>
                          <div className="docs-step-detail">{pickLocale(locale, step.detail)}</div>
                        </div>
                      </li>
                    ))}
                  </ol>

                  {sec.tips.length > 0 && (
                    <div className="docs-tips-box">
                      <div className="docs-tips-title">{t('实用建议')}</div>
                      <ul className="docs-tips-list">
                        {sec.tips.map((tip, idx) => (
                          <li key={idx}>{pickLocale(locale, tip)}</li>
                        ))}
                      </ul>
                    </div>
                  )}
                </article>
              ))
            )}
          </div>
        </div>
      </main>
    </div>
  )
}
