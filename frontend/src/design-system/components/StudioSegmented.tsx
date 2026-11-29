import { Segmented, type SegmentedProps } from 'antd'
import type { ReactNode } from 'react'
import './atoms.css'

export interface StudioSegmentedItem<T extends string | number = string> {
  label: ReactNode
  value: T
  disabled?: boolean
  icon?: ReactNode
}

export function StudioSegmented<T extends string | number = string>({
  value,
  onChange,
  options,
  disabled,
  size = 'middle',
  block,
  className,
  'aria-label': ariaLabel,
}: {
  value?: T
  onChange?: (value: T) => void
  options: (StudioSegmentedItem<T> | T)[]
  disabled?: boolean
  size?: 'small' | 'middle' | 'large'
  block?: boolean
  className?: string
  'aria-label'?: string
}) {
  return (
    <Segmented
      className={`studio-segmented${className ? ` ${className}` : ''}`}
      value={value}
      onChange={onChange as SegmentedProps['onChange']}
      options={options as SegmentedProps['options']}
      disabled={disabled}
      size={size}
      block={block}
      aria-label={ariaLabel}
    />
  )
}
