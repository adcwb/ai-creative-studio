import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { StudioTheme } from '../design-system/StudioTheme'
import { useSessionStore } from '../stores/session'
import { DocsPage } from './DocsPage'
import { GITHUB_REPO_URL } from './docsContent'
import { HomePage } from './HomePage'

function seedAnonSession() {
  useSessionStore.setState({
    status: 'ready',
    session: {
      authenticated: false,
      permissions: [],
      data_scope: 0,
      is_super_admin: false,
      csrf_token: 'csrf_anon',
      workspaces: [],
      registration_enabled: true,
      allowed_email_domains: ['studio.corp'],
    },
    error: undefined,
  })
}

describe('HomePage docs & GitHub links and DocsPage', () => {
  it('renders /docs links and GitHub repository icon link on HomePage', () => {
    seedAnonSession()
    render(
      <StudioTheme appearance="light">
        <MemoryRouter>
          <HomePage />
        </MemoryRouter>
      </StudioTheme>,
    )

    const docsNav = screen.getByRole('link', { name: '使用文档' })
    expect(docsNav.getAttribute('href')).toBe('/docs')

    const docsHero = screen.getByRole('link', { name: '阅读使用文档' })
    expect(docsHero.getAttribute('href')).toBe('/docs')

    const githubIconLink = screen.getByRole('link', { name: '访问 GitHub 仓库' })
    expect(githubIconLink.getAttribute('href')).toBe(GITHUB_REPO_URL)
    expect(githubIconLink.getAttribute('target')).toBe('_blank')
    expect(githubIconLink.getAttribute('rel')).toContain('noopener')
  })

  it('renders all feature guides on DocsPage and supports keyword filtering', () => {
    seedAnonSession()
    render(
      <StudioTheme appearance="dark">
        <MemoryRouter initialEntries={['/docs']}>
          <DocsPage />
        </MemoryRouter>
      </StudioTheme>,
    )

    expect(screen.getByRole('heading', { name: '映创 Studio v2 功能使用指南' })).toBeTruthy()
    expect(screen.getByRole('heading', { name: /漫剧工坊/ })).toBeTruthy()
    expect(screen.getByRole('heading', { name: /剪辑合成/ })).toBeTruthy()

    const githubBtn = screen.getByRole('link', { name: '查看 GitHub 仓库' })
    expect(githubBtn.getAttribute('href')).toBe(GITHUB_REPO_URL)

    const filterInput = screen.getByLabelText('筛选文档章节…')
    fireEvent.change(filterInput, { target: { value: 'wan3.0-video' } })

    expect(screen.getByRole('heading', { name: /漫剧工坊/ })).toBeTruthy()
    expect(screen.queryByRole('heading', { name: /图像创作/ })).toBeNull()

    fireEvent.change(filterInput, { target: { value: 'non-existent-keyword-xyz' } })
    expect(screen.getByText('未找到匹配的文档章节')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '清除筛选' }))
    expect(screen.getByRole('heading', { name: /图像创作/ })).toBeTruthy()
  })
})
