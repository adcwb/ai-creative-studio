import { theme as antTheme } from 'antd'
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import {
  STUDIO_FONT_MONO,
  STUDIO_FONT_SANS,
  STUDIO_NEUTRAL_KEYS,
  STUDIO_PALETTES,
  STUDIO_TABULAR_STYLE,
  applyStudioTheme,
  buildAntdThemeConfig,
  contrastRatio,
  cssVariablesForTheme,
  hslSaturation,
  hsvSaturation,
  relativeLuminance,
  type StudioThemeMode,
} from './tokens'

const modes: readonly StudioThemeMode[] = ['dark', 'light']

describe('optical dual-theme token single source', () => {
  it.each(modes)(
    'enforces <= 8% HSL and <= 8% HSV saturation on all neutral tokens in %s mode',
    (mode) => {
      const palette = STUDIO_PALETTES[mode]
      for (const key of STUDIO_NEUTRAL_KEYS) {
        const hex = palette[key]
        expect(
          hslSaturation(hex),
          `${mode}.${key} (${hex}) HSL saturation exceeded 8%`,
        ).toBeLessThanOrEqual(8)
        expect(
          hsvSaturation(hex),
          `${mode}.${key} (${hex}) HSV saturation exceeded 8%`,
        ).toBeLessThanOrEqual(8)
      }
    },
  )

  it.each(modes)(
    'satisfies WCAG AA >= 4.5:1 text contrast and >= 3.0:1 control/tally/focus contrast in %s mode',
    (mode) => {
      const p = STUDIO_PALETTES[mode]

      const textPairs: Array<[string, string, string]> = [
        ['ink/canvas', p.ink, p.canvas],
        ['ink/surface1', p.ink, p.surface1],
        ['ink/surface2', p.ink, p.surface2],
        ['muted/canvas', p.muted, p.canvas],
        ['muted/surface1', p.muted, p.surface1],
        ['muted/surface2', p.muted, p.surface2],
        ['placeholder/surfaceInput', p.placeholder, p.surfaceInput],
        ['onAccent/accent', p.onAccent, p.accent],
        ['onAccent/accentHover', p.onAccent, p.accentHover],
        ['onAccent/accentActive', p.onAccent, p.accentActive],
        ['onAccent/danger', p.onAccent, p.danger],
        ['onAccent/dangerHover', p.onAccent, p.dangerHover],
        ['onAccent/dangerActive', p.onAccent, p.dangerActive],
        ['link/canvas', p.link, p.canvas],
        ['link/surface1', p.link, p.surface1],
        ['link/surface2', p.link, p.surface2],
        ['linkHover/canvas', p.linkHover, p.canvas],
        ['linkHover/surface1', p.linkHover, p.surface1],
        ['linkHover/surface2', p.linkHover, p.surface2],
        ['linkActive/canvas', p.linkActive, p.canvas],
        ['linkActive/surface1', p.linkActive, p.surface1],
        ['linkActive/surface2', p.linkActive, p.surface2],
        ['onTally/tally', p.onTally, p.tally],
        ['tallyText/tallyBg', p.tallyText, p.tallyBg],
        ['successText/canvas', p.successText, p.canvas],
        ['successText/surface1', p.successText, p.surface1],
        ['successText/surface2', p.successText, p.surface2],
        ['successText/successBg', p.successText, p.successBg],
        ['dangerText/dangerBg', p.dangerText, p.dangerBg],
      ]
      for (const [label, fg, bg] of textPairs) {
        expect(
          contrastRatio(fg, bg),
          `${mode} ${label} (${fg} on ${bg}) below 4.5:1`,
        ).toBeGreaterThanOrEqual(4.5)
      }

      const graphicPairs: Array<[string, string, string]> = [
        ['controlBorder/canvas', p.controlBorder, p.canvas],
        ['controlBorder/surface1', p.controlBorder, p.surface1],
        ['controlBorder/surface2', p.controlBorder, p.surface2],
        ['controlBorder/surfaceInput', p.controlBorder, p.surfaceInput],
        ['accent/canvas', p.accent, p.canvas],
        ['accent/surface1', p.accent, p.surface1],
        ['accent/surface2', p.accent, p.surface2],
        ['tally/canvas', p.tally, p.canvas],
        ['tally/surface1', p.tally, p.surface1],
        ['tally/surface2', p.tally, p.surface2],
        ['focus/canvas', p.focus, p.canvas],
        ['focus/surface1', p.focus, p.surface1],
        ['focus/surface2', p.focus, p.surface2],
        ['tallyBorder/tallyBg', p.tallyBorder, p.tallyBg],
        ['tallyBorder/surface1', p.tallyBorder, p.surface1],
        ['tallyBorder/surface2', p.tallyBorder, p.surface2],
        ['success/canvas', p.success, p.canvas],
        ['success/surface1', p.success, p.surface1],
        ['success/surface2', p.success, p.surface2],
        ['successBorder/canvas', p.successBorder, p.canvas],
        ['successBorder/successBg', p.successBorder, p.successBg],
        ['successBorder/surface1', p.successBorder, p.surface1],
        ['successBorder/surface2', p.successBorder, p.surface2],
        ['dangerBorder/dangerBg', p.dangerBorder, p.dangerBg],
        ['dangerBorder/surface1', p.dangerBorder, p.surface1],
        ['dangerBorder/surface2', p.dangerBorder, p.surface2],
        ['danger/surface1', p.danger, p.surface1],
        ['danger/surface2', p.danger, p.surface2],
      ]
      for (const [label, fg, bg] of graphicPairs) {
        expect(
          contrastRatio(fg, bg),
          `${mode} ${label} (${fg} on ${bg}) below 3.0:1`,
        ).toBeGreaterThanOrEqual(3.0)
      }
    },
  )

  it('darkens dark-mode accent on hover to preserve white CTA contrast', () => {
    const dark = STUDIO_PALETTES.dark
    expect(relativeLuminance(dark.accentHover)).toBeLessThan(relativeLuminance(dark.accent))
    expect(relativeLuminance(dark.accentActive)).toBeLessThan(
      relativeLuminance(dark.accentHover),
    )
  })

  it.each(modes)('emits complete --studio-* CSS variables in %s mode', (mode) => {
    const vars = cssVariablesForTheme(mode)
    for (const key of [
      '--studio-canvas',
      '--studio-surface-1',
      '--studio-surface-2',
      '--studio-surface-input',
      '--studio-hairline',
      '--studio-border-strong',
      '--studio-control-border',
      '--studio-ink',
      '--studio-muted',
      '--studio-placeholder',
      '--studio-accent',
      '--studio-link',
      '--studio-link-hover',
      '--studio-link-active',
      '--studio-tally',
      '--studio-danger',
      '--studio-danger-hover',
      '--studio-danger-active',
      '--studio-success',
      '--studio-focus',
      '--studio-font-sans',
      '--studio-font-mono',
    ]) {
      expect(vars[key]).toBeTruthy()
    }
    expect(Object.keys(vars).some((k) => k.startsWith('--adm-'))).toBe(false)
  })

  it('builds synchronized Ant Design 6 ThemeConfig for dark and light modes', () => {
    const darkCfg = buildAntdThemeConfig('dark')
    expect(Array.isArray(darkCfg.algorithm) ? darkCfg.algorithm[0] : darkCfg.algorithm).toBe(
      antTheme.darkAlgorithm,
    )
    expect(darkCfg.token?.colorBgBase).toBe(STUDIO_PALETTES.dark.canvas)
    expect(darkCfg.token?.colorBgContainer).toBe(STUDIO_PALETTES.dark.surface1)
    expect(darkCfg.token?.colorBgElevated).toBe(STUDIO_PALETTES.dark.surface2)
    expect(darkCfg.token?.colorBorder).toBe(STUDIO_PALETTES.dark.controlBorder)
    expect(darkCfg.token?.colorBorderSecondary).toBe(STUDIO_PALETTES.dark.hairline)
    expect(darkCfg.token?.colorPrimary).toBe(STUDIO_PALETTES.dark.accent)
    expect(darkCfg.token?.fontFamily).toBe(STUDIO_FONT_SANS)
    expect(darkCfg.token?.fontFamilyCode).toBe(STUDIO_FONT_MONO)

    const lightCfg = buildAntdThemeConfig('light')
    expect(lightCfg.algorithm).toBe(antTheme.defaultAlgorithm)
    expect(lightCfg.token?.colorBgBase).toBe(STUDIO_PALETTES.light.canvas)
    expect(lightCfg.token?.colorBgContainer).toBe(STUDIO_PALETTES.light.surface1)
    expect(lightCfg.token?.colorBgElevated).toBe(STUDIO_PALETTES.light.surface2)
    expect(lightCfg.token?.colorPrimary).toBe(STUDIO_PALETTES.light.accent)
  })

  it('applies CSS variables, data-theme, data-studio-theme, and restores previous values on cleanup', () => {
    const store = new Map<string, string>([['--studio-canvas', '#999999']])
    const attrs = new Map<string, string>([
      ['data-theme', 'light'],
      ['data-studio-theme', 'light'],
    ])
    const stubElement = {
      style: {
        colorScheme: 'light',
        getPropertyValue: (name: string) => store.get(name) ?? '',
        setProperty: (name: string, val: string) => {
          store.set(name, val)
        },
        removeProperty: (name: string) => {
          store.delete(name)
        },
      },
      getAttribute: (name: string) => attrs.get(name) ?? null,
      setAttribute: (name: string, val: string) => {
        attrs.set(name, val)
      },
      removeAttribute: (name: string) => {
        attrs.delete(name)
      },
    } as unknown as HTMLElement

    const restore = applyStudioTheme('dark', stubElement)
    expect(store.get('--studio-canvas')).toBe('#0E0E0F')
    expect(attrs.get('data-theme')).toBe('dark')
    expect(attrs.get('data-studio-theme')).toBe('dark')
    expect(stubElement.style.colorScheme).toBe('dark')

    restore()
    expect(store.get('--studio-canvas')).toBe('#999999')
    expect(attrs.get('data-theme')).toBe('light')
    expect(attrs.get('data-studio-theme')).toBe('light')
    expect(stubElement.style.colorScheme).toBe('light')
  })

  it('enforces tabular-nums monospace contract, darkroom fallback vars, and zero Google Fonts CDN references', () => {
    expect(STUDIO_TABULAR_STYLE.fontVariantNumeric).toBe('tabular-nums')
    expect(STUDIO_TABULAR_STYLE.fontFamily).toBe(STUDIO_FONT_MONO)

    const styleCss = readFileSync(path.resolve(__dirname, '../style.css'), 'utf8')
    const indexHtml = readFileSync(path.resolve(__dirname, '../../index.html'), 'utf8')

    expect(styleCss).toContain('--studio-canvas: #0E0E0F;')
    expect(styleCss).toContain('.studio-tabular')
    expect(styleCss).toContain('font-variant-numeric: tabular-nums')
    expect(styleCss).not.toContain('fonts.googleapis.com')
    expect(styleCss).not.toContain('adm-')
    expect(styleCss).not.toMatch(/max-width:\s*760px/)
    expect(indexHtml).not.toContain('fonts.googleapis.com')
    expect(indexHtml).toContain('#0E0E0F')
  })

  it.each(modes)(
    'satisfies WCAG AA contrast on real AntD 6 theme.getDesignToken() resolved tokens in %s mode',
    (mode) => {
      const p = STUDIO_PALETTES[mode]
      const cfg = buildAntdThemeConfig(mode)
      const resolved = antTheme.getDesignToken(cfg)

      expect(resolved.colorPrimary.toLowerCase()).toBe(p.accent.toLowerCase())
      expect(resolved.colorLink.toLowerCase()).toBe(p.link.toLowerCase())
      expect(resolved.colorError.toLowerCase()).toBe(p.danger.toLowerCase())
      expect(resolved.colorSuccess.toLowerCase()).toBe(p.success.toLowerCase())
      expect(resolved.colorWarning.toLowerCase()).toBe(p.tally.toLowerCase())

      for (const [bgName, bgHex] of [
        ['canvas', p.canvas],
        ['surface1', p.surface1],
        ['surface2', p.surface2],
      ] as const) {
        expect(
          contrastRatio(resolved.colorPrimary, bgHex),
          `${mode} resolved.colorPrimary (${resolved.colorPrimary}) on ${bgName} (${bgHex}) below 3.0:1`,
        ).toBeGreaterThanOrEqual(3.0)
      }

      const semanticFamilies = [
        {
          name: 'Primary',
          base: resolved.colorPrimary,
          text: resolved.colorPrimaryText,
          textHover: resolved.colorPrimaryTextHover,
          textActive: resolved.colorPrimaryTextActive,
          bg: resolved.colorPrimaryBg,
          bgHover: resolved.colorPrimaryBgHover,
          border: resolved.colorPrimaryBorder,
          borderHover: resolved.colorPrimaryBorderHover,
        },
        {
          name: 'Info',
          base: resolved.colorInfo,
          hover: resolved.colorInfoHover,
          active: resolved.colorInfoActive,
          text: resolved.colorInfoText,
          textHover: resolved.colorInfoTextHover,
          textActive: resolved.colorInfoTextActive,
          bg: resolved.colorInfoBg,
          bgHover: resolved.colorInfoBgHover,
          border: resolved.colorInfoBorder,
          borderHover: resolved.colorInfoBorderHover,
        },
        {
          name: 'Success',
          base: resolved.colorSuccess,
          hover: resolved.colorSuccessHover,
          active: resolved.colorSuccessActive,
          text: resolved.colorSuccessText,
          textHover: resolved.colorSuccessTextHover,
          textActive: resolved.colorSuccessTextActive,
          bg: resolved.colorSuccessBg,
          bgHover: resolved.colorSuccessBgHover,
          border: resolved.colorSuccessBorder,
          borderHover: resolved.colorSuccessBorderHover,
        },
        {
          name: 'Warning',
          base: resolved.colorWarning,
          hover: resolved.colorWarningHover,
          active: resolved.colorWarningActive,
          text: resolved.colorWarningText,
          textHover: resolved.colorWarningTextHover,
          textActive: resolved.colorWarningTextActive,
          bg: resolved.colorWarningBg,
          bgHover: resolved.colorWarningBgHover,
          border: resolved.colorWarningBorder,
          borderHover: resolved.colorWarningBorderHover,
        },
        {
          name: 'Error',
          base: resolved.colorError,
          text: resolved.colorErrorText,
          textHover: resolved.colorErrorTextHover,
          textActive: resolved.colorErrorTextActive,
          bg: resolved.colorErrorBg,
          bgHover: resolved.colorErrorBgHover,
          border: resolved.colorErrorBorder,
          borderHover: resolved.colorErrorBorderHover,
        },
      ] as const

      for (const family of semanticFamilies) {
        const backgrounds: Array<[string, string]> = [
          ['canvas', p.canvas],
          ['surface1', p.surface1],
          ['surface2', p.surface2],
          [`color${family.name}Bg`, family.bg],
          [`color${family.name}BgHover`, family.bgHover],
        ]
        for (const [textKey, textHex] of [
          [`color${family.name}Text`, family.text],
          [`color${family.name}TextHover`, family.textHover],
          [`color${family.name}TextActive`, family.textActive],
        ] as const) {
          for (const [bgName, bgHex] of backgrounds) {
            expect(
              contrastRatio(textHex, bgHex),
              `${mode} ${textKey} (${textHex}) on ${bgName} (${bgHex}) below 4.5:1`,
            ).toBeGreaterThanOrEqual(4.5)
          }
        }

        for (const [graphicKey, graphicHex] of [
          [`color${family.name}`, family.base],
          [`color${family.name}Border`, family.border],
          [`color${family.name}BorderHover`, family.borderHover],
        ] as const) {
          for (const [bgName, bgHex] of backgrounds) {
            expect(
              contrastRatio(graphicHex, bgHex),
              `${mode} ${graphicKey} (${graphicHex}) on ${bgName} (${bgHex}) below 3.0:1`,
            ).toBeGreaterThanOrEqual(3.0)
          }
        }

        if ('hover' in family) {
          for (const [stateKey, stateHex] of [
            [`color${family.name}Hover`, family.hover],
            [`color${family.name}Active`, family.active],
          ] as const) {
            for (const [bgName, bgHex] of [
              ['canvas', p.canvas],
              ['surface1', p.surface1],
              ['surface2', p.surface2],
            ] as const) {
              expect(
                contrastRatio(stateHex, bgHex),
                `${mode} ${stateKey} (${stateHex}) on ${bgName} (${bgHex}) below 3.0:1`,
              ).toBeGreaterThanOrEqual(3.0)
            }
          }
        }

        for (const [bgName, bgHex] of [
          [`color${family.name}Bg`, family.bg],
          [`color${family.name}BgHover`, family.bgHover],
        ] as const) {
          expect(
            contrastRatio(resolved.colorText, bgHex),
            `${mode} resolved.colorText (${resolved.colorText}) on ${bgName} (${bgHex}) below 4.5:1`,
          ).toBeGreaterThanOrEqual(4.5)
        }
      }

      const tagToken = { ...resolved, ...(cfg.components?.Tag ?? {}) }
      for (const [label, fg, bg] of [
        ['Tag.colorError/colorErrorBg', tagToken.colorError, tagToken.colorErrorBg],
        ['Tag.colorWarning/colorWarningBg', tagToken.colorWarning, tagToken.colorWarningBg],
        ['Tag.colorSuccess/colorSuccessBg', tagToken.colorSuccess, tagToken.colorSuccessBg],
        ['Tag.colorInfo/colorInfoBg', tagToken.colorInfo, tagToken.colorInfoBg],
        ['Tag.defaultColor/defaultBg', tagToken.defaultColor, tagToken.defaultBg],
      ] as Array<[string, string, string]>) {
        expect(
          contrastRatio(fg, bg),
          `${mode} ${label} (${fg} on ${bg}) below 4.5:1`,
        ).toBeGreaterThanOrEqual(4.5)
      }

      const alertToken = { ...resolved, ...(cfg.components?.Alert ?? {}) }
      const messageToken = { ...resolved, ...(cfg.components?.Message ?? {}) }
      const notificationToken = { ...resolved, ...(cfg.components?.Notification ?? {}) }
      for (const [label, fg, bg] of [
        ['Alert.text/successBg', alertToken.colorText, alertToken.colorSuccessBg],
        ['Alert.text/warningBg', alertToken.colorText, alertToken.colorWarningBg],
        ['Alert.text/errorBg', alertToken.colorText, alertToken.colorErrorBg],
        ['Alert.text/infoBg', alertToken.colorText, alertToken.colorInfoBg],
        ['Alert.iconError/errorBg', alertToken.colorError, alertToken.colorErrorBg],
        ['Alert.iconWarning/warningBg', alertToken.colorWarning, alertToken.colorWarningBg],
        ['Alert.iconSuccess/successBg', alertToken.colorSuccess, alertToken.colorSuccessBg],
        ['Alert.iconInfo/infoBg', alertToken.colorInfo, alertToken.colorInfoBg],
        ['Badge.textLightSolid/colorError', resolved.colorTextLightSolid, resolved.colorError],
        ['Badge.statusText/colorBgContainer', resolved.colorText, resolved.colorBgContainer],
        ['Message.text/colorBgElevated', messageToken.colorText, messageToken.colorBgElevated],
        ['Message.info/colorBgElevated', messageToken.colorInfo, messageToken.colorBgElevated],
        [
          'Notification.text/colorBgElevated',
          notificationToken.colorText,
          notificationToken.colorBgElevated,
        ],
        [
          'Notification.info/colorBgElevated',
          notificationToken.colorInfo,
          notificationToken.colorBgElevated,
        ],
      ] as Array<[string, string, string]>) {
        expect(
          contrastRatio(fg, bg),
          `${mode} ${label} (${fg} on ${bg}) below 4.5:1`,
        ).toBeGreaterThanOrEqual(4.5)
      }

      for (const [bgName, bgHex] of [
        ['canvas', p.canvas],
        ['surface1', p.surface1],
        ['surface2', p.surface2],
      ] as const) {
        for (const [tokName, tokHex] of [
          ['colorLink', resolved.colorLink],
          ['colorLinkHover', resolved.colorLinkHover],
          ['colorLinkActive', resolved.colorLinkActive],
        ] as const) {
          expect(
            contrastRatio(tokHex, bgHex),
            `${mode} ${tokName} (${tokHex}) on ${bgName} (${bgHex}) below 4.5:1`,
          ).toBeGreaterThanOrEqual(4.5)
        }
      }

      for (const [bgName, bgHex] of [
        ['colorPrimary', resolved.colorPrimary],
        ['colorPrimaryHover', resolved.colorPrimaryHover],
        ['colorPrimaryActive', resolved.colorPrimaryActive],
        ['colorError', resolved.colorError],
        ['colorErrorHover', resolved.colorErrorHover],
        ['colorErrorActive', resolved.colorErrorActive],
      ] as const) {
        expect(
          contrastRatio(p.onAccent, bgHex),
          `${mode} onAccent (${p.onAccent}) on ${bgName} (${bgHex}) below 4.5:1`,
        ).toBeGreaterThanOrEqual(4.5)
      }

      const buttonToken = { ...resolved, ...(cfg.components?.Button ?? {}) }
      expect(buttonToken.defaultHoverBg).toBe(p.surface2)
      expect(buttonToken.defaultActiveBg).toBe(p.surface2)
      for (const [label, fg, bg] of [
        [
          'Button.defaultHoverColor/defaultHoverBg',
          buttonToken.defaultHoverColor,
          buttonToken.defaultHoverBg,
        ],
        [
          'Button.defaultActiveColor/defaultActiveBg',
          buttonToken.defaultActiveColor,
          buttonToken.defaultActiveBg,
        ],
        ['Button.defaultHoverColor/surface1', buttonToken.defaultHoverColor, p.surface1],
        ['Button.defaultActiveColor/surface1', buttonToken.defaultActiveColor, p.surface1],
      ] as Array<[string, string, string]>) {
        expect(
          contrastRatio(fg, bg),
          `${mode} ${label} (${fg} on ${bg}) below 4.5:1`,
        ).toBeGreaterThanOrEqual(4.5)
      }
      for (const [label, fg, bg] of [
        [
          'Button.defaultHoverBorderColor/defaultHoverBg',
          buttonToken.defaultHoverBorderColor,
          buttonToken.defaultHoverBg,
        ],
        [
          'Button.defaultActiveBorderColor/defaultActiveBg',
          buttonToken.defaultActiveBorderColor,
          buttonToken.defaultActiveBg,
        ],
      ] as Array<[string, string, string]>) {
        expect(
          contrastRatio(fg, bg),
          `${mode} ${label} (${fg} on ${bg}) below 3.0:1`,
        ).toBeGreaterThanOrEqual(3.0)
      }

      const inputToken = { ...resolved, ...(cfg.components?.Input ?? {}) }
      const selectToken = { ...resolved, ...(cfg.components?.Select ?? {}) }
      for (const [label, fg, bg] of [
        ['Input.hoverBorderColor/surfaceInput', inputToken.hoverBorderColor, inputToken.colorBgContainer],
        ['Input.hoverBorderColor/surface1', inputToken.hoverBorderColor, p.surface1],
        ['Input.activeBorderColor/surfaceInput', inputToken.activeBorderColor, inputToken.colorBgContainer],
        ['Select.hoverBorderColor/surfaceInput', selectToken.hoverBorderColor, selectToken.colorBgContainer],
        ['Select.hoverBorderColor/surface1', selectToken.hoverBorderColor, p.surface1],
        ['Select.activeBorderColor/surfaceInput', selectToken.activeBorderColor, selectToken.colorBgContainer],
        ['token.colorErrorBorderHover/surfaceInput', resolved.colorErrorBorderHover, p.surfaceInput],
        ['token.colorErrorBorderHover/surface1', resolved.colorErrorBorderHover, p.surface1],
      ] as Array<[string, string, string]>) {
        expect(
          contrastRatio(fg, bg),
          `${mode} ${label} (${fg} on ${bg}) below 3.0:1`,
        ).toBeGreaterThanOrEqual(3.0)
      }

      const tabsToken = { ...resolved, ...(cfg.components?.Tabs ?? {}) }
      for (const [bgName, bgHex] of [
        ['canvas', p.canvas],
        ['surface1', p.surface1],
        ['surface2', p.surface2],
      ] as const) {
        const tabColorPairs: Array<[string, string | undefined]> = [
          ['Tabs.itemColor', tabsToken.itemColor],
          ['Tabs.itemSelectedColor', tabsToken.itemSelectedColor],
          ['Tabs.itemHoverColor', tabsToken.itemHoverColor],
          ['Tabs.itemActiveColor', tabsToken.itemActiveColor],
        ]
        for (const [tokName, tokHex] of tabColorPairs) {
          expect(tokHex, `${mode} ${tokName} must be defined`).toBeTruthy()
          expect(
            contrastRatio(tokHex!, bgHex),
            `${mode} ${tokName} (${tokHex}) on ${bgName} (${bgHex}) below 4.5:1`,
          ).toBeGreaterThanOrEqual(4.5)
        }
      }

      expect(hslSaturation(resolved.colorTextQuaternary)).toBeLessThanOrEqual(8)
      expect(hsvSaturation(resolved.colorTextQuaternary)).toBeLessThanOrEqual(8)
      expect(
        contrastRatio(resolved.colorTextQuaternary, p.surfaceInput),
        `${mode} colorTextQuaternary (${resolved.colorTextQuaternary}) on surfaceInput (${p.surfaceInput}) below 3.0:1`,
      ).toBeGreaterThanOrEqual(3.0)
      expect(
        contrastRatio(resolved.colorTextDisabled, p.surface1),
        `${mode} colorTextDisabled (${resolved.colorTextDisabled}) on surface1 (${p.surface1}) below 4.5:1`,
      ).toBeGreaterThanOrEqual(4.5)
    },
  )

  it('StudioButton.is-active and non-solid danger rules in atoms.css use accessible optical tokens', () => {
    const atomsCss = readFileSync(
      path.resolve(__dirname, './components/atoms.css'),
      'utf8',
    )
    const cssWithoutComments = atomsCss.replace(/\/\*[\s\S]*?\*\//g, '')
    expect(cssWithoutComments).not.toMatch(/!\s*important/i)

    const match = /\.studio-root\s+\.studio-button\.is-active\s*\{([^}]*)\}/.exec(atomsCss)
    expect(match).not.toBeNull()
    expect(match?.[1]).toMatch(/^\s*color:\s*var\(--studio-link\)\s*;/m)
    expect(match?.[1]).toMatch(/^\s*border-color:\s*var\(--studio-accent\)\s*;/m)
    expect(match?.[1]).not.toMatch(/^\s*color:\s*var\(--studio-accent\)\s*;/m)

    const dangerTextMatch =
      /\.studio-root\s+\.ant-btn-color-dangerous:not\(\.ant-btn-variant-solid\)[^{]*\{([^}]*)\}/.exec(
        atomsCss,
      )
    expect(dangerTextMatch).not.toBeNull()
    expect(dangerTextMatch?.[1]).toMatch(/^\s*color:\s*var\(--studio-danger-text\)\s*;/m)

    const dangerBorderMatch =
      /\.studio-root\s+\.ant-btn-color-dangerous:not\(\.ant-btn-variant-solid\)\.ant-btn-variant-outlined[^{]*\{([^}]*)\}/.exec(
        atomsCss,
      )
    expect(dangerBorderMatch).not.toBeNull()
    expect(dangerBorderMatch?.[1]).toMatch(
      /^\s*border-color:\s*var\(--studio-danger-border\)\s*;/m,
    )

    const dangerBgMatch =
      /\.studio-root\s+\.ant-btn-color-dangerous:not\(\.ant-btn-variant-solid\)\.ant-btn-variant-text[^{]*\{([^}]*)\}/.exec(
        atomsCss,
      )
    expect(dangerBgMatch).not.toBeNull()
    expect(dangerBgMatch?.[1]).toMatch(
      /^\s*background-color:\s*var\(--studio-danger-bg\)\s*;/m,
    )
  })
})
