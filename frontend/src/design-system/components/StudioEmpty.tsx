import type { ReactNode } from 'react'
import { Icon, type IconName } from './Icon'
import './atoms.css'

export function StudioEmpty({
  title,
  description,
  action,
  icon = 'spark',
  kind = 'empty',
}: {
  title: string
  description?: string
  action?: ReactNode
  icon?: IconName
  kind?: 'empty' | 'no-results' | 'no-access'
}) {
  return (
    <div className="studio-empty" data-kind={kind}>
      <Icon name={icon} />
      <h3>{title}</h3>
      {description && <p>{description}</p>}
      {action && <div className="studio-empty-action">{action}</div>}
    </div>
  )
}
