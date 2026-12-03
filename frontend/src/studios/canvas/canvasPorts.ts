import { createContext } from 'react'

export const CanvasPortContext = createContext<{
  source?: string
  activate: (node: string, kind: 'source' | 'target') => void
  cancel: () => void
} | null>(null)
