import { ConfigProvider } from 'antd'
import enUS from 'antd/locale/en_US'
import zhCN from 'antd/locale/zh_CN'
import { useCallback, useLayoutEffect, useMemo, useState, type ReactNode } from 'react'
import { useI18n } from '../i18n'
import { readAppearanceHint, rememberAppearance } from '../preferences'
import { StudioThemeContext } from './themeContext'
import { applyStudioTheme, buildAntdThemeConfig, type StudioThemeMode } from './tokens'
import './components/studio-ui.css'

export function StudioTheme({
  children,
  appearance: controlledAppearance,
  defaultAppearance,
  onAppearanceChange,
}: {
  children: ReactNode
  appearance?: StudioThemeMode
  defaultAppearance?: StudioThemeMode
  onAppearanceChange?: (mode: StudioThemeMode) => void
}) {
  const { locale } = useI18n()
  const [uncontrolledAppearance, setUncontrolledAppearance] = useState<StudioThemeMode>(
    () => defaultAppearance ?? readAppearanceHint(),
  )
  const appearance = controlledAppearance ?? uncontrolledAppearance

  const setAppearance = useCallback(
    (next: StudioThemeMode) => {
      if (controlledAppearance === undefined) {
        setUncontrolledAppearance(next)
        rememberAppearance(next)
      }
      onAppearanceChange?.(next)
    },
    [controlledAppearance, onAppearanceChange],
  )

  const toggleAppearance = useCallback(() => {
    setAppearance(appearance === 'dark' ? 'light' : 'dark')
  }, [appearance, setAppearance])

  useLayoutEffect(() => {
    return applyStudioTheme(appearance, document.documentElement)
  }, [appearance])

  const config = useMemo(() => buildAntdThemeConfig(appearance), [appearance])
  const contextValue = useMemo(
    () => ({ appearance, setAppearance, toggleAppearance }),
    [appearance, setAppearance, toggleAppearance],
  )

  return (
    <StudioThemeContext.Provider value={contextValue}>
      <ConfigProvider
        locale={locale === 'en' ? enUS : zhCN}
        theme={config}
        button={{ autoInsertSpace: false }}
        getPopupContainer={(trigger) =>
          trigger?.closest<HTMLElement>('.studio-dialog-content, dialog, .studio-root') ??
          document.body
        }
      >
        <div
          className="studio-root"
          data-theme={appearance}
          data-studio-theme={appearance}
        >
          {children}
        </div>
      </ConfigProvider>
    </StudioThemeContext.Provider>
  )
}
