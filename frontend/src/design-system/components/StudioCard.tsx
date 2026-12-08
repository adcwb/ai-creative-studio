import type { ReactNode } from 'react'
import './atoms.css'

export function StudioCard({
  children,
  title,
  extra,
  eyebrow,
  className,
  as: Tag = 'section',
  ariaLabel,
  hoverable = false,
}: {
  children: ReactNode
  title?: string
  extra?: ReactNode
  eyebrow?: string
  className?: string
  as?: 'section' | 'article' | 'div'
  ariaLabel?: string
  hoverable?: boolean
}) {
  return (
    <Tag
      className={`panel studio-card${hoverable ? ' is-hoverable' : ''}${className ? ` ${className}` : ''}`}
      aria-label={ariaLabel}
      data-hoverable={hoverable || undefined}
    >
      {(title || extra) && (
        <div className="studio-card-header">
          <div className="studio-card-title-group">
            {title && <h2>{title}</h2>}
            {eyebrow && <span className="studio-card-meta studio-tabular">{eyebrow}</span>}
          </div>
          {extra && <div className="studio-card-extra">{extra}</div>}
        </div>
      )}
      {children}
    </Tag>
  )
}
