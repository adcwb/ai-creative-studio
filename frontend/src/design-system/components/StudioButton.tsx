import { Button } from 'antd'
import type { ReactNode } from 'react'

export function StudioButton({
  children,
  variant = 'default',
  size,
  block,
  loading,
  disabled,
  htmlType = 'button',
  icon,
  className,
  onClick,
  ariaLabel,
  title,
  active = false,
  'data-testid': dataTestId,
  'data-dialog-cancel': dataDialogCancel,
}: {
  children?: ReactNode
  variant?: 'primary' | 'default' | 'danger' | 'text'
  size?: 'small' | 'middle' | 'large'
  block?: boolean
  loading?: boolean
  disabled?: boolean
  htmlType?: 'button' | 'submit'
  icon?: ReactNode
  className?: string
  onClick?: () => void
  ariaLabel?: string
  title?: string
  active?: boolean
  'data-testid'?: string
  'data-dialog-cancel'?: boolean
}) {
  return (
    <Button
      className={`studio-button${active ? ' is-active' : ''}${className ? ` ${className}` : ''}`}
      data-testid={dataTestId}
      data-dialog-cancel={dataDialogCancel ? true : undefined}
      type={
        variant === 'danger'
          ? 'primary'
          : variant === 'text'
            ? 'text'
            : variant === 'primary'
              ? 'primary'
              : 'default'
      }
      danger={variant === 'danger'}
      size={size}
      block={block}
      loading={loading}
      disabled={disabled}
      htmlType={htmlType}
      icon={icon}
      onClick={onClick}
      aria-label={ariaLabel}
      title={title}
      aria-pressed={active ? 'true' : undefined}
    >
      {children}
    </Button>
  )
}
