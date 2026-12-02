export function BrandMark({ size = 26, className = '' }: { size?: number; className?: string }) {
  return (
    <img
      src="/brand/mark.svg"
      alt=""
      aria-hidden="true"
      width={size}
      height={size}
      className={`studio-brand-logo${className ? ` ${className}` : ''}`}
    />
  )
}
