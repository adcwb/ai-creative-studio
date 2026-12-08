export type IconName =
  | 'download'
  | 'clapper'
  | 'person'
  | 'videoPerson'
  | 'conversation'
  | 'cube'
  | 'folder'
  | 'layers'
  | 'publish'
  | 'spark'
  | 'grid'
  | 'image'
  | 'arrow'
  | 'close'
  | 'search'
  | 'check'
  | 'refresh'
  | 'poster'
  | 'portrait'
  | 'general'
  | 'script'
  | 'chevron'
  | 'more'
  | 'eye'
  | 'eyeOff'
  | 'users'
  | 'settings'
  | 'wallet'
  | 'menu'
  | 'shield'
  | 'command'
  | 'wave'
  | 'timeline'
  | 'logout'
  | 'sidebar'
  | 'moon'
  | 'sun'
  | 'plug'

const paths: Record<IconName, string> = {
  download: 'M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5',
  clapper: 'M3 9h18v12H3zM3 9 2 4l18-3 1 5-18 3ZM7 3l3 4M14 2l3 4',
  person: 'M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM4 21v-2a8 8 0 0 1 16 0v2',
  videoPerson: 'M3 4h18v16H3zM10 14l5-3-5-3z',
  conversation: 'M3 4h18v13H9l-6 4V4ZM7 8h10M7 12h6',
  cube: 'm12 2 9 5v10l-9 5-9-5V7l9-5Zm0 10 9-5M12 12 3 7M12 12v10',
  folder: 'M3 6V3h6l3 3h9v15H3V6Z',
  layers: 'm12 3 10 5-10 5L2 8l10-5ZM2 12l10 5 10-5M2 16l10 5 10-5',
  publish: 'M12 16V3m-5 5 5-5 5 5M4 13v8h16v-8',
  menu: 'M4 6h16M4 12h16M4 18h16',
  users: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M16 3a4 4 0 0 1 0 8M22 21v-2a4 4 0 0 0-3-3.87M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  settings: 'M4 7h16M4 17h16M8 4v6M16 14v6',
  wallet: 'M20 8H4V5h14v3M4 8v12h16V8M16 13h4v4h-4z',
  spark: 'm12 3 2.4 6.6L21 12l-6.6 2.4L12 21l-2.4-6.6L3 12l6.6-2.4L12 3Z',
  grid: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z',
  image: 'M4 4h16v16H4zM4 16l5-5 5 5 3-3 3 3M14 8h.01',
  arrow: 'M5 12h14M13 6l6 6-6 6',
  close: 'm6 6 12 12M6 18 18 6',
  search: 'M15.5 15.5 21 21M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0Z',
  check: 'm5 12 4 4L19 6',
  refresh: 'M20 8a8 8 0 1 0 0 8M20 3v5h-5',
  poster: 'M5 3h14v18H5zM8 16l4-5 4 5M8 7h8M8 19h5',
  portrait: 'M4 4h16v16H4zM15 9a3 3 0 1 1-6 0 3 3 0 0 1 6 0ZM7 20v-2a5 5 0 0 1 10 0v2',
  general: 'M4 4h16v16H4zM4 15l5-5 5 5 3-3 3 3M14 8h.01',
  script: 'M6 3h12v18H6zM9 7h6M9 11h6M9 15h4',
  chevron: 'm6 9 6 6 6-6',
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  eye: 'M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12ZM15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z',
  eyeOff: 'M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12ZM15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0ZM3 3l18 18',
  shield: 'M12 2 4 5v6c0 5.5 3.4 10.6 8 12 4.6-1.4 8-6.5 8-12V5l-8-3Z',
  command: 'M18 3a3 3 0 0 0-3 3v12a3 3 0 0 0 3 3 3 3 0 0 0 3-3 3 3 0 0 0-3-3H6a3 3 0 0 0-3 3 3 3 0 0 0 3 3 3 3 0 0 0 3-3V6a3 3 0 0 0-3-3 3 3 0 0 0-3 3 3 3 0 0 0 3 3h12a3 3 0 0 0 3-3 3 3 0 0 0-3-3Z',
  wave: 'M3 12h.01M7 8v8M12 4v16M17 8v8M21 12h.01',
  timeline: 'M3 6h18M3 12h18M3 18h18M8 3v6M15 9v6M11 15v6',
  logout: 'M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9',
  sidebar: 'M3 4h18v16H3zM15 4v16',
  moon: 'M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79Z',
  sun: 'M12 3v2M12 19v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M3 12h2M19 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8Z',
  plug: 'M12 22v-5M9 8V2M15 8V2M18 8v5a6 6 0 0 1-12 0V8Z',
}

export function Icon({ name, className = '' }: { name: IconName; className?: string }) {
  return (
    <svg
      className={`icon ${className}`}
      aria-hidden="true"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={paths[name]} />
    </svg>
  )
}
