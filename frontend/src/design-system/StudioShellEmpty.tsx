import type { ReactNode } from 'react'
import { Icon, type IconName } from './components/Icon'
import { StudioTag } from './components/StudioTag'
import './components/atoms.css'

export function StudioShellEmpty({
  badge,
  title,
  description,
  icon = 'spark',
  kind = 'empty',
  action,
  className,
}: {
  badge?: string
  title: string
  description: string
  icon?: IconName
  kind?: 'empty' | 'no-results' | 'no-access'
  action?: ReactNode
  className?: string
}) {
  return (
    <section
      className={`studio-shell-empty${className ? ` ${className}` : ''}`}
      data-kind={kind}
    >
      <div className="studio-shell-empty-icon">
        <Icon name={icon} />
      </div>
      {badge && (
        <StudioTag tone={kind === 'no-access' ? 'error' : 'default'}>
          {badge}
        </StudioTag>
      )}
      <h2>{title}</h2>
      <p>{description}</p>
      {action && <div className="studio-shell-empty-action">{action}</div>}
    </section>
  )
}
