import { StudioShellEmpty } from '../design-system/StudioShellEmpty'
import { useI18n } from '../i18n'

export function AdminPlaceholderPage({ title }: { title: string }) {
  const { t } = useI18n()
  return (
    <StudioShellEmpty
      badge="Phase 2"
      icon="settings"
      title={t(title)}
      description={t('Phase 2 起开放配置')}
    />
  )
}
