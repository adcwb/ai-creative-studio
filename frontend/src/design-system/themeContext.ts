import { createContext, useContext } from 'react'
import { defaultTheme } from '../preferences'
import type { StudioThemeMode } from './tokens'

export interface StudioThemeContextValue {
  appearance: StudioThemeMode
  setAppearance: (mode: StudioThemeMode) => void
  toggleAppearance: () => void
}

export const StudioThemeContext = createContext<StudioThemeContextValue>({
  appearance: defaultTheme,
  setAppearance: () => {},
  toggleAppearance: () => {},
})

export function useStudioTheme(): StudioThemeContextValue {
  return useContext(StudioThemeContext)
}
