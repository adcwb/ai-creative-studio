import { Skeleton } from 'antd'
import './atoms.css'

export function StudioSkeleton({
  shape = 'text',
  rows = 3,
  className,
}: {
  shape?: 'text' | 'card' | 'media'
  rows?: number
  className?: string
}) {
  if (shape === 'media') {
    return (
      <div
        className={`studio-skeleton studio-skeleton-media${className ? ` ${className}` : ''}`}
        aria-hidden="true"
      />
    )
  }
  return (
    <div
      className={`studio-skeleton${className ? ` ${className}` : ''}`}
      data-shape={shape}
    >
      <Skeleton active title={shape === 'card'} paragraph={{ rows }} />
    </div>
  )
}
