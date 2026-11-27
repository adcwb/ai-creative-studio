import {Tag} from 'antd'
import type {ReactNode} from 'react'
import {useI18n} from '../i18n'
import './atoms.css'

// Status and classification badge. Long labels wrap instead of overflowing the
// panel, which is why every call site goes through here rather than bare Tag.
export function StudioTag({children, tone = 'default', className}: {children: ReactNode; tone?: 'default' | 'success' | 'warning' | 'error'; className?: string}) {
  const color = tone === 'success' ? 'success' : tone === 'warning' ? 'warning' : tone === 'error' ? 'error' : 'default'
  return <Tag className={`studio-tag${className ? ` ${className}` : ''}`} color={color}>{children}</Tag>
}

export type StudioTaskStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'cancelled'

export function StudioStatusTag({status, label, className}: {status: StudioTaskStatus; label?: string; className?: string}) {
  const {t} = useI18n()
  const defaultLabels: Record<StudioTaskStatus, string> = {
    queued: t('等待执行'),
    running: t('正在执行'),
    succeeded: t('已完成'),
    failed: t('执行失败'),
    cancelled: t('已取消'),
  }
  const toneMap: Record<StudioTaskStatus, 'warning' | 'default' | 'success' | 'error'> = {
    queued: 'warning',
    running: 'default',
    succeeded: 'success',
    failed: 'error',
    cancelled: 'default',
  }
  const tone = toneMap[status] ?? 'default'
  const text = label ?? defaultLabels[status] ?? status

  return <Tag className={`studio-tag studio-status-tag${className ? ` ${className}` : ''}`} color={tone} data-status={status}>
    <span className="studio-status-dot" data-status={status} aria-hidden="true" />
    <span>{text}</span>
  </Tag>
}
