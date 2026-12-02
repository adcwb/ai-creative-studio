import { useStudioTheme } from '../themeContext'
import { useI18n } from '../../i18n'
import { Icon } from './Icon'
import './atoms.css'

export function ThemeToggle({ className = '' }: { className?: string }) {
  const { t } = useI18n()
  const { appearance, setAppearance } = useStudioTheme()

  return (
    <div
      className={`studio-theme-toggle${className ? ` ${className}` : ''}`}
      role="group"
      aria-label={t('主题模式')}
    >
      <button
        type="button"
        className={`studio-theme-toggle-btn${appearance === 'dark' ? ' is-active' : ''}`}
        aria-label={t('黑曜石暗房')}
        title={t('黑曜石暗房')}
        aria-pressed={appearance === 'dark'}
        data-theme-option="dark"
        onClick={() => setAppearance('dark')}
      >
        <Icon name="moon" />
      </button>
      <button
        type="button"
        className={`studio-theme-toggle-btn${appearance === 'light' ? ' is-active' : ''}`}
        aria-label={t('D65 日光')}
        title={t('D65 日光')}
        aria-pressed={appearance === 'light'}
        data-theme-option="light"
        onClick={() => setAppearance('light')}
      >
        <Icon name="sun" />
      </button>
    </div>
  )
}
