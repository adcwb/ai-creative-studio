import { Select } from 'antd'
import { Children, isValidElement, useState, type ReactNode } from 'react'
import { Icon } from './Icon'

export interface StudioOption {
  value: string
  label: string
  disabled?: boolean
}

export function StudioSelect({
  id,
  value,
  options,
  children,
  onChange,
  disabled,
  label,
  required,
  size,
  placeholder,
  loading,
  popupMatchSelectWidth = false,
  'aria-label': ariaLabel,
  'aria-describedby': describedBy,
  'aria-invalid': invalid,
}: {
  id?: string
  value?: string | number
  options?: StudioOption[]
  children?: ReactNode
  onChange: (value: string) => void
  disabled?: boolean
  label?: string
  required?: boolean
  size?: 'small' | 'middle' | 'large'
  placeholder?: string
  loading?: boolean
  popupMatchSelectWidth?: boolean | number
  'aria-label'?: string
  'aria-describedby'?: string
  'aria-invalid'?: boolean | 'true' | 'false'
}) {
  const [open, setOpen] = useState(false)

  const choices =
    options ??
    Children.toArray(children)
      .filter(
        isValidElement<{ value?: string | number; children?: ReactNode; disabled?: boolean }>,
      )
      .map((child) => ({
        value: String(child.props.value ?? child.props.children ?? ''),
        label: Children.toArray(child.props.children).join(''),
        disabled: child.props.disabled,
      }))

  const normalizedValue =
    placeholder && (value === undefined || value === '') ? undefined : String(value ?? '')

  return (
    <Select
      id={id}
      open={open}
      onOpenChange={setOpen}
      value={normalizedValue}
      data-selected-value={String(value ?? '')}
      options={choices}
      optionRender={(option) => <span data-select-value={option.value}>{option.label}</span>}
      virtual={false}
      suffix={<Icon name="chevron" />}
      onSelect={() => setOpen(false)}
      onChange={(nextValue) => {
        setOpen(false)
        onChange(nextValue)
      }}
      onBlur={() => setOpen(false)}
      size={size}
      placeholder={placeholder}
      loading={loading}
      disabled={disabled}
      aria-label={ariaLabel ?? label}
      aria-describedby={describedBy}
      aria-invalid={invalid}
      aria-required={required}
      status={invalid ? 'error' : undefined}
      className="studio-select"
      classNames={{ input: 'studio-select-input' }}
      popupMatchSelectWidth={popupMatchSelectWidth}
      styles={{ popup: { root: { minWidth: 220 } } }}
      showSearch={{ optionFilterProp: 'label' }}
    />
  )
}
