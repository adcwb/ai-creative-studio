import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { ConfigProvider } from 'antd'
import { useContext } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import App from '../App'
import { I18nProvider } from '../i18n/LanguagePicker'
import { StudioTheme } from './StudioTheme'
import { StudioButton } from './components/StudioButton'
import { StudioTag } from './components/StudioTag'
import { useStudioTheme } from './themeContext'

function ThemeHarness() {
  const { appearance, setAppearance, toggleAppearance } = useStudioTheme()
  const config = useContext(ConfigProvider.ConfigContext)
  return (
    <div>
      <span data-testid="appearance">{appearance}</span>
      <span data-testid="antd-locale">{config.locale?.locale ?? 'none'}</span>
      <button type="button" onClick={toggleAppearance}>
        toggle
      </button>
      <button type="button" onClick={() => setAppearance('light')}>
        set-light
      </button>
      <button type="button" onClick={() => setAppearance('dark')}>
        set-dark
      </button>
    </div>
  )
}

describe('StudioTheme provider', () => {
  it('renders Obsidian Darkroom (dark) root with Ant Design 6 primitives', () => {
    const html = renderToStaticMarkup(
      <StudioTheme appearance="dark">
        <StudioTag>Darkroom</StudioTag>
        <StudioButton variant="primary">Create</StudioButton>
      </StudioTheme>,
    )
    expect(html).toContain('class="studio-root"')
    expect(html).toContain('data-theme="dark"')
    expect(html).toContain('data-studio-theme="dark"')
    expect(html).toContain('ant-btn')
    expect(html).toContain('ant-tag')
    expect(html).not.toContain('adm-')
  })

  it('renders D65 Daylight (light) root with Ant Design 6 primitives', () => {
    const html = renderToStaticMarkup(
      <StudioTheme appearance="light">
        <StudioTag tone="warning">Tally</StudioTag>
        <StudioButton>Inspect</StudioButton>
      </StudioTheme>,
    )
    expect(html).toContain('data-theme="light"')
    expect(html).toContain('data-studio-theme="light"')
    expect(html).toContain('ant-btn')
    expect(html).toContain('ant-tag')
    expect(html).not.toContain('adm-')
  })

  it('syncs CSS variables, data-theme, data-studio-theme, colorScheme, and localStorage on mount & toggle', () => {
    localStorage.setItem('studio.appearance', 'light')
    const { container, unmount } = render(
      <StudioTheme>
        <ThemeHarness />
      </StudioTheme>,
    )

    expect(screen.getByTestId('appearance').textContent).toBe('light')
    expect(document.documentElement.getAttribute('data-theme')).toBe('light')
    expect(document.documentElement.getAttribute('data-studio-theme')).toBe('light')
    expect(document.documentElement.style.colorScheme).toBe('light')
    expect(document.documentElement.style.getPropertyValue('--studio-canvas')).toBe('#EEEEF0')

    const rootEl = container.querySelector('.studio-root')
    expect(rootEl?.getAttribute('data-theme')).toBe('light')
    expect(rootEl?.getAttribute('data-studio-theme')).toBe('light')

    fireEvent.click(screen.getByRole('button', { name: 'toggle' }))
    expect(screen.getByTestId('appearance').textContent).toBe('dark')
    expect(localStorage.getItem('studio.appearance')).toBe('dark')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(document.documentElement.getAttribute('data-studio-theme')).toBe('dark')
    expect(document.documentElement.style.colorScheme).toBe('dark')
    expect(document.documentElement.style.getPropertyValue('--studio-canvas')).toBe('#0E0E0F')

    fireEvent.click(screen.getByRole('button', { name: 'set-light' }))
    expect(screen.getByTestId('appearance').textContent).toBe('light')
    expect(localStorage.getItem('studio.appearance')).toBe('light')

    unmount()
    expect(document.documentElement.getAttribute('data-theme')).toBeNull()
    expect(document.documentElement.getAttribute('data-studio-theme')).toBeNull()
  })

  it('synchronizes Ant Design ConfigProvider locale with I18nProvider without suppressing children', async () => {
    localStorage.setItem('studio.locale.test', 'en')
    render(
      <I18nProvider storageKey="studio.locale.test">
        <StudioTheme appearance="dark">
          <ThemeHarness />
        </StudioTheme>
      </I18nProvider>,
    )

    expect(screen.getByTestId('appearance').textContent).toBe('dark')
    await waitFor(() => {
      expect(screen.getByTestId('antd-locale').textContent).toBe('en')
    })
  })

  it('mounts AuthPage inside App when unauthenticated and switches theme via segmented control', async () => {
    localStorage.setItem('studio.locale.app-test', 'zh-CN')
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          authenticated: false,
          permissions: [],
          data_scope: 0,
          is_super_admin: false,
          csrf_token: 'test-csrf',
          workspaces: [],
          registration_enabled: true,
          allowed_email_domains: [],
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    )
    render(
      <I18nProvider storageKey="studio.locale.app-test">
        <App />
      </I18nProvider>,
    )

    await waitFor(() => {
      expect(screen.getAllByText('映创 Studio v2').length).toBeGreaterThan(0)
    })
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')

    fireEvent.click(screen.getByRole('button', { name: 'D65 日光' }))
    expect(document.documentElement.getAttribute('data-theme')).toBe('light')
    expect(localStorage.getItem('studio.appearance')).toBe('light')
  })

  it('recovers safely to dark default when localStorage contains prototype-chain key like toString', () => {
    localStorage.setItem('studio.appearance', 'toString')
    const { container, unmount } = render(
      <StudioTheme>
        <ThemeHarness />
      </StudioTheme>,
    )

    expect(screen.getByTestId('appearance').textContent).toBe('dark')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(document.documentElement.getAttribute('data-studio-theme')).toBe('dark')
    expect(container.querySelector('.studio-root')?.getAttribute('data-theme')).toBe('dark')
    unmount()
  })

  it('does not mutate localStorage when controlled appearance toggles', () => {
    localStorage.setItem('studio.appearance', 'dark')
    const onAppearanceChange = vi.fn()
    const { unmount } = render(
      <StudioTheme appearance="dark" onAppearanceChange={onAppearanceChange}>
        <ThemeHarness />
      </StudioTheme>,
    )

    fireEvent.click(screen.getByRole('button', { name: 'toggle' }))
    expect(onAppearanceChange).toHaveBeenCalledWith('light')
    expect(localStorage.getItem('studio.appearance')).toBe('dark')
    expect(screen.getByTestId('appearance').textContent).toBe('dark')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    unmount()
  })
})
