import { useI18n } from '../../i18n'
import { StudioButton } from './StudioButton'
import { StudioDialog } from './StudioDialog'
import { StudioError } from './StudioError'

export function ConfirmDialog({
  title,
  message,
  confirmLabel,
  onConfirm,
  onCancel,
  cancelLabel,
  busy = false,
  error,
}: {
  title: string
  message: string
  confirmLabel: string
  onConfirm: () => void
  onCancel: () => void
  cancelLabel?: string
  busy?: boolean
  error?: string
}) {
  const { t } = useI18n()
  return (
    <StudioDialog
      title={title}
      onClose={onCancel}
      busy={busy}
      width={480}
      className="studio-confirm"
      initialFocus="cancel"
    >
      <div className="studio-dialog-body">
        <p>{message}</p>
        {error && <StudioError className="studio-alert" message={error} />}
      </div>
      <div className="studio-dialog-actions">
        <StudioButton data-dialog-cancel disabled={busy} onClick={onCancel}>
          {cancelLabel ?? t('继续编辑')}
        </StudioButton>
        <StudioButton variant="primary" loading={busy} disabled={busy} onClick={onConfirm}>
          {confirmLabel}
        </StudioButton>
      </div>
    </StudioDialog>
  )
}
