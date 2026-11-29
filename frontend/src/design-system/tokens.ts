import { theme as antTheme, type ThemeConfig } from 'antd'
import type { CSSProperties } from 'react'

export type StudioThemeMode = 'dark' | 'light'

export interface OpticalPalette {
  canvas: string
  surface1: string
  surface2: string
  surfaceInput: string
  hairline: string
  borderStrong: string
  controlBorder: string
  ink: string
  muted: string
  placeholder: string
  accent: string
  accentHover: string
  accentActive: string
  onAccent: string
  link: string
  linkHover: string
  linkActive: string
  tally: string
  onTally: string
  tallyText: string
  tallyBg: string
  tallyBorder: string
  success: string
  successText: string
  successBg: string
  successBorder: string
  danger: string
  dangerHover: string
  dangerActive: string
  dangerText: string
  dangerBg: string
  dangerBorder: string
  focus: string
  scrim: string
  shadowSubtle: string
  shadowCard: string
  shadowDialog: string
}

export const STUDIO_FONT_SANS =
  '"Inter Variable", "Inter", "HarmonyOS Sans SC", "PingFang SC", "Microsoft YaHei UI", system-ui, sans-serif'

export const STUDIO_FONT_MONO =
  '"JetBrains Mono Variable", "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace'

export const STUDIO_TABULAR_STYLE: CSSProperties = {
  fontFamily: STUDIO_FONT_MONO,
  fontVariantNumeric: 'tabular-nums',
  fontFeatureSettings: '"tnum" 1, "zero" 1',
}

export const STUDIO_NEUTRAL_KEYS = [
  'canvas',
  'surface1',
  'surface2',
  'surfaceInput',
  'hairline',
  'borderStrong',
  'controlBorder',
  'ink',
  'muted',
  'placeholder',
] as const satisfies readonly (keyof OpticalPalette)[]

export const STUDIO_PALETTES: Record<StudioThemeMode, OpticalPalette> = {
  dark: {
    canvas: '#0E0E0F',
    surface1: '#151516',
    surface2: '#1E1F20',
    surfaceInput: '#111112',
    hairline: '#2A2B2D',
    borderStrong: '#434448',
    controlBorder: '#6A6C72',
    ink: '#F3F3F4',
    muted: '#96989E',
    placeholder: '#888A90',
    accent: '#5C68D4',
    accentHover: '#4E5AC4',
    accentActive: '#404BB0',
    onAccent: '#FFFFFF',
    link: '#8F99F5',
    linkHover: '#A6AEF8',
    linkActive: '#BEC4FB',
    tally: '#F59E0B',
    onTally: '#111112',
    tallyText: '#FBBF24',
    tallyBg: '#2B2210',
    tallyBorder: '#BD821C',
    success: '#22C55E',
    successText: '#4ADE80',
    successBg: '#13291B',
    successBorder: '#348B56',
    danger: '#DC2626',
    dangerHover: '#B91C1C',
    dangerActive: '#991B1B',
    dangerText: '#FCA5A5',
    dangerBg: '#331717',
    dangerBorder: '#C24A4F',
    focus: '#7B85EB',
    scrim: 'rgb(0 0 0 / 64%)',
    shadowSubtle: '0 1px 3px rgb(0 0 0 / 35%)',
    shadowCard: '0 6px 18px rgb(0 0 0 / 45%)',
    shadowDialog: '0 20px 64px rgb(0 0 0 / 65%)',
  },
  light: {
    canvas: '#EEEEF0',
    surface1: '#F7F7F8',
    surface2: '#FFFFFF',
    surfaceInput: '#FAFAFA',
    hairline: '#DCDCE0',
    borderStrong: '#B5B7BC',
    controlBorder: '#7C7E85',
    ink: '#121213',
    muted: '#5A5C61',
    placeholder: '#64666B',
    accent: '#4B56CE',
    accentHover: '#3E48BA',
    accentActive: '#323BA1',
    onAccent: '#FFFFFF',
    link: '#3E48BA',
    linkHover: '#323BA1',
    linkActive: '#262E88',
    tally: '#B45309',
    onTally: '#FFFFFF',
    tallyText: '#92400E',
    tallyBg: '#FEF3C7',
    tallyBorder: '#B45309',
    success: '#15803D',
    successText: '#146E35',
    successBg: '#ECFDF5',
    successBorder: '#15803D',
    danger: '#DC2626',
    dangerHover: '#B91C1C',
    dangerActive: '#991B1B',
    dangerText: '#B91C1C',
    dangerBg: '#FEF2F2',
    dangerBorder: '#DC2626',
    focus: '#434EC4',
    scrim: 'rgb(18 18 19 / 40%)',
    shadowSubtle: '0 1px 3px rgb(18 18 19 / 5%)',
    shadowCard: '0 6px 18px rgb(18 18 19 / 8%)',
    shadowDialog: '0 20px 64px rgb(18 18 19 / 18%)',
  },
}

function parseHexRgb(hex: string): [number, number, number] {
  const normalized = hex.trim().replace(/^#/, '')
  if (!/^[0-9a-fA-F]{6}$/.test(normalized)) {
    throw new Error(`Expected 6-digit hex color, received: ${hex}`)
  }
  return [
    parseInt(normalized.slice(0, 2), 16) / 255,
    parseInt(normalized.slice(2, 4), 16) / 255,
    parseInt(normalized.slice(4, 6), 16) / 255,
  ]
}

export function hslSaturation(hex: string): number {
  const [r, g, b] = parseHexRgb(hex)
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const delta = max - min
  if (delta === 0) return 0
  const l = (max + min) / 2
  const denom = 1 - Math.abs(2 * l - 1)
  return denom === 0 ? 0 : (delta / denom) * 100
}

export function hsvSaturation(hex: string): number {
  const [r, g, b] = parseHexRgb(hex)
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  if (max === 0) return 0
  return ((max - min) / max) * 100
}

export function relativeLuminance(hex: string): number {
  const channels = parseHexRgb(hex).map((c) =>
    c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4,
  )
  return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2]
}

export function contrastRatio(foregroundHex: string, backgroundHex: string): number {
  const l1 = relativeLuminance(foregroundHex)
  const l2 = relativeLuminance(backgroundHex)
  const lighter = Math.max(l1, l2)
  const darker = Math.min(l1, l2)
  return (lighter + 0.05) / (darker + 0.05)
}

export function cssVariablesForTheme(mode: StudioThemeMode): Record<string, string> {
  const p = STUDIO_PALETTES[mode]
  return {
    '--studio-canvas': p.canvas,
    '--studio-surface-1': p.surface1,
    '--studio-surface-2': p.surface2,
    '--studio-surface-input': p.surfaceInput,
    '--studio-hairline': p.hairline,
    '--studio-border-strong': p.borderStrong,
    '--studio-control-border': p.controlBorder,
    '--studio-ink': p.ink,
    '--studio-muted': p.muted,
    '--studio-placeholder': p.placeholder,
    '--studio-accent': p.accent,
    '--studio-accent-hover': p.accentHover,
    '--studio-accent-active': p.accentActive,
    '--studio-on-accent': p.onAccent,
    '--studio-link': p.link,
    '--studio-link-hover': p.linkHover,
    '--studio-link-active': p.linkActive,
    '--studio-tally': p.tally,
    '--studio-on-tally': p.onTally,
    '--studio-tally-text': p.tallyText,
    '--studio-tally-bg': p.tallyBg,
    '--studio-tally-border': p.tallyBorder,
    '--studio-success': p.success,
    '--studio-success-text': p.successText,
    '--studio-success-bg': p.successBg,
    '--studio-success-border': p.successBorder,
    '--studio-danger': p.danger,
    '--studio-danger-hover': p.dangerHover,
    '--studio-danger-active': p.dangerActive,
    '--studio-danger-text': p.dangerText,
    '--studio-danger-bg': p.dangerBg,
    '--studio-danger-border': p.dangerBorder,
    '--studio-focus': p.focus,
    '--studio-scrim': p.scrim,
    '--studio-shadow-subtle': p.shadowSubtle,
    '--studio-shadow-card': p.shadowCard,
    '--studio-shadow-dialog': p.shadowDialog,
    '--studio-font-sans': STUDIO_FONT_SANS,
    '--studio-font-mono': STUDIO_FONT_MONO,
  }
}

export function applyStudioTheme(
  mode: StudioThemeMode,
  element: HTMLElement = document.documentElement,
): () => void {
  const vars = cssVariablesForTheme(mode)
  const previousVars = new Map<string, string>()
  for (const [name, value] of Object.entries(vars)) {
    previousVars.set(name, element.style.getPropertyValue(name))
    element.style.setProperty(name, value)
  }

  const prevThemeAttr = element.getAttribute('data-theme')
  const prevStudioThemeAttr = element.getAttribute('data-studio-theme')
  const prevColorScheme = element.style.colorScheme
  element.setAttribute('data-theme', mode)
  element.setAttribute('data-studio-theme', mode)
  element.style.colorScheme = mode

  const meta =
    typeof document !== 'undefined'
      ? document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
      : null
  const prevMetaContent = meta?.getAttribute('content') ?? null
  if (meta) {
    meta.setAttribute('content', STUDIO_PALETTES[mode].canvas)
  }

  return () => {
    for (const [name, prev] of previousVars.entries()) {
      if (prev) element.style.setProperty(name, prev)
      else element.style.removeProperty(name)
    }
    if (prevThemeAttr === null) element.removeAttribute('data-theme')
    else element.setAttribute('data-theme', prevThemeAttr)

    if (prevStudioThemeAttr === null) element.removeAttribute('data-studio-theme')
    else element.setAttribute('data-studio-theme', prevStudioThemeAttr)

    element.style.colorScheme = prevColorScheme

    if (meta) {
      if (prevMetaContent === null) meta.removeAttribute('content')
      else meta.setAttribute('content', prevMetaContent)
    }
  }
}

export const applyStudioPaletteCssVars = applyStudioTheme

type MappingAlgorithm = Exclude<NonNullable<ThemeConfig['algorithm']>, readonly unknown[]>

function semanticAntdMapTokens(mode: StudioThemeMode, p: OpticalPalette) {
  const isDark = mode === 'dark'
  return {
    colorPrimary: p.accent,
    colorPrimaryHover: p.accentHover,
    colorPrimaryActive: p.accentActive,
    colorPrimaryText: p.link,
    colorPrimaryTextHover: p.linkHover,
    colorPrimaryTextActive: p.linkActive,
    colorPrimaryBg: isDark ? '#1B1E36' : '#EEF0FC',
    colorPrimaryBgHover: isDark ? '#212540' : '#E2E6FA',
    colorPrimaryBorder: p.accent,
    colorPrimaryBorderHover: p.focus,
    colorInfo: p.accent,
    colorInfoHover: isDark ? p.focus : p.accentHover,
    colorInfoActive: isDark ? p.link : p.accentActive,
    colorInfoText: p.link,
    colorInfoTextHover: p.linkHover,
    colorInfoTextActive: p.linkActive,
    colorInfoBg: isDark ? '#1B1E36' : '#EEF0FC',
    colorInfoBgHover: isDark ? '#212540' : '#E2E6FA',
    colorInfoBorder: p.accent,
    colorInfoBorderHover: p.focus,
    colorLink: p.link,
    colorLinkHover: p.linkHover,
    colorLinkActive: p.linkActive,
    colorSuccess: p.success,
    colorSuccessHover: isDark ? '#4ADE80' : '#146E35',
    colorSuccessActive: isDark ? '#86EFAC' : '#166534',
    colorSuccessText: p.successText,
    colorSuccessTextHover: isDark ? '#86EFAC' : '#166534',
    colorSuccessTextActive: isDark ? '#22C55E' : '#14532D',
    colorSuccessBg: p.successBg,
    colorSuccessBgHover: isDark ? '#193824' : '#D1FAE5',
    colorSuccessBorder: p.successBorder,
    colorSuccessBorderHover: isDark ? '#4ADE80' : '#146E35',
    colorWarning: p.tally,
    colorWarningHover: isDark ? '#FBBF24' : '#92400E',
    colorWarningActive: isDark ? '#FCD34D' : '#78350F',
    colorWarningText: p.tallyText,
    colorWarningTextHover: isDark ? '#FDE68A' : '#78350F',
    colorWarningTextActive: isDark ? '#F59E0B' : '#6B2E0C',
    colorWarningBg: p.tallyBg,
    colorWarningBgHover: isDark ? '#3A2D14' : '#FDE68A',
    colorWarningBorder: p.tallyBorder,
    colorWarningBorderHover: isDark ? '#F59E0B' : '#92400E',
    colorError: p.danger,
    colorErrorHover: p.dangerHover,
    colorErrorActive: p.dangerActive,
    colorErrorText: p.dangerText,
    colorErrorTextHover: isDark ? '#FECACA' : '#991B1B',
    colorErrorTextActive: isDark ? '#F87171' : '#7F1D1D',
    colorErrorBg: p.dangerBg,
    colorErrorBgHover: isDark ? '#401B1B' : '#FEE2E2',
    colorErrorBgActive: isDark ? '#572424' : '#FECACA',
    colorErrorBorder: p.dangerBorder,
    colorErrorBorderHover: isDark ? '#E06C71' : '#B91C1C',
  }
}

function pinDarkOpticalTokens(p: OpticalPalette): ThemeConfig['algorithm'] {
  const semanticTokens = semanticAntdMapTokens('dark', p)
  const preserveOpticalPalette: MappingAlgorithm = (seedToken, mapToken) => {
    const base = mapToken ?? antTheme.darkAlgorithm(seedToken)
    return {
      ...base,
      ...semanticTokens,
    }
  }
  return [antTheme.darkAlgorithm, preserveOpticalPalette]
}

export function buildAntdThemeConfig(mode: StudioThemeMode): ThemeConfig {
  const p = STUDIO_PALETTES[mode]
  const semanticTokens = semanticAntdMapTokens(mode, p)
  return {
    algorithm: mode === 'dark' ? pinDarkOpticalTokens(p) : antTheme.defaultAlgorithm,
    token: {
      colorBgBase: p.canvas,
      colorBgLayout: p.canvas,
      colorBgContainer: p.surface1,
      colorBgElevated: p.surface2,
      colorBgSpotlight: p.surface2,
      colorBgMask: p.scrim,
      colorBorder: p.controlBorder,
      colorBorderSecondary: p.hairline,
      colorSplit: p.hairline,
      colorFillAlter: p.surface2,
      colorTextBase: p.ink,
      colorText: p.ink,
      colorTextSecondary: p.muted,
      colorTextTertiary: p.muted,
      colorTextQuaternary: p.placeholder,
      colorTextPlaceholder: p.placeholder,
      colorTextLabel: p.ink,
      colorTextLightSolid: p.onAccent,
      ...semanticTokens,
      fontFamily: STUDIO_FONT_SANS,
      fontFamilyCode: STUDIO_FONT_MONO,
      fontSize: 14,
      borderRadius: 6,
      controlHeight: 36,
      controlOutlineWidth: 2,
      controlOutline: p.focus,
      wireframe: false,
    },
    components: {
      Button: {
        primaryColor: p.onAccent,
        defaultBg: p.surface1,
        defaultColor: p.ink,
        defaultBorderColor: p.controlBorder,
        defaultHoverBg: p.surface2,
        defaultActiveBg: p.surface2,
        defaultHoverColor: p.linkHover,
        defaultActiveColor: p.linkActive,
        defaultHoverBorderColor: p.link,
        defaultActiveBorderColor: p.linkActive,
        controlHeightSM: 28,
        contentFontSizeSM: 12,
      },
      Input: {
        colorBgContainer: p.surfaceInput,
        colorBorder: p.controlBorder,
        hoverBorderColor: p.link,
        activeBorderColor: p.accent,
      },
      Select: {
        colorBgContainer: p.surfaceInput,
        colorBorder: p.controlBorder,
        hoverBorderColor: p.link,
        activeBorderColor: p.accent,
        optionSelectedBg: p.surface2,
        optionSelectedColor: p.ink,
      },
      Tabs: {
        itemColor: p.muted,
        itemSelectedColor: p.link,
        itemHoverColor: p.linkHover,
        itemActiveColor: p.linkActive,
        inkBarColor: p.accent,
        horizontalMargin: '0 0 20px 0',
        horizontalItemGutter: 32,
      },
      Checkbox: {
        controlInteractiveSize: 14,
      },
      Tag: {
        colorSuccess: p.successText,
        colorSuccessBg: p.successBg,
        colorSuccessBorder: p.successBorder,
        colorWarning: p.tallyText,
        colorWarningBg: p.tallyBg,
        colorWarningBorder: p.tallyBorder,
        colorError: p.dangerText,
        colorErrorBg: p.dangerBg,
        colorErrorBorder: p.dangerBorder,
        colorInfo: p.link,
        colorInfoBg: p.surface2,
        colorInfoBorder: p.controlBorder,
        defaultBg: p.surface2,
        defaultColor: p.ink,
      },
      Table: {
        headerBg: p.surface1,
        headerColor: p.muted,
        rowHoverBg: p.surface2,
        borderColor: p.hairline,
        colorBgContainer: p.surface1,
        cellPaddingBlock: 12,
        cellPaddingInline: 16,
      },
      Modal: {
        headerBg: p.surface2,
        contentBg: p.surface2,
        titleColor: p.ink,
      },
      Card: {
        colorBgContainer: p.surface1,
        colorBorderSecondary: p.hairline,
      },
      Collapse: {
        headerBg: p.surface1,
        contentBg: p.surface2,
      },
      Alert: {
        colorSuccess: p.successText,
        colorSuccessBg: p.successBg,
        colorSuccessBorder: p.successBorder,
        colorWarning: p.tallyText,
        colorWarningBg: p.tallyBg,
        colorWarningBorder: p.tallyBorder,
        colorError: p.dangerText,
        colorErrorBg: p.dangerBg,
        colorErrorBorder: p.dangerBorder,
        colorInfo: p.link,
        colorInfoBg: p.surface1,
        colorInfoBorder: p.controlBorder,
      },
      Message: {
        colorSuccess: p.successText,
        colorWarning: p.tallyText,
        colorError: p.dangerText,
        colorInfo: p.link,
      },
      Notification: {
        colorSuccess: p.successText,
        colorWarning: p.tallyText,
        colorError: p.dangerText,
        colorInfo: p.link,
      },
      Segmented: {
        trackBg: p.surfaceInput,
        itemColor: p.muted,
        itemHoverColor: p.ink,
        itemSelectedBg: p.surface2,
        itemSelectedColor: p.ink,
      },
      Drawer: {
        colorBgElevated: p.surface2,
      },
      Tooltip: {
        colorBgSpotlight: p.surface2,
        colorTextLightSolid: p.ink,
      },
      Dropdown: {
        colorBgElevated: p.surface2,
      },
      Layout: {
        bodyBg: p.canvas,
        headerBg: p.surface1,
        siderBg: p.surface1,
      },
      Menu: {
        itemBg: p.surface1,
        subMenuItemBg: p.surface1,
        itemSelectedBg: p.surface2,
        itemSelectedColor: p.ink,
        itemHoverBg: p.surface2,
      },
    },
  }
}
