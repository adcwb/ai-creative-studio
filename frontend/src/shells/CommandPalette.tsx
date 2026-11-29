import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { StudioDialog } from '../design-system/components/StudioDialog'
import { StudioInput } from '../design-system/components/StudioInput'
import { StudioTag } from '../design-system/components/StudioTag'
import { useStudioTheme } from '../design-system/themeContext'
import { useI18n } from '../i18n'
import { canOpenAdminConsole } from '../permissions'
import { listVisibleSkills, type SkillItem } from '../services/agent'
import type { SessionPayload } from '../services/iam'
import { useShellStore } from '../stores/shell'
import { visibleStudioDomains } from './navigation'

interface PaletteCommand {
  id: string
  label: string
  category: string
  keywords: string
  run: () => void
}

export function CommandPalette({
  session,
  onClose,
}: {
  session: SessionPayload
  onClose: () => void
}) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const { appearance, toggleAppearance } = useStudioTheme()
  const toggleAssetDrawer = useShellStore((state) => state.toggleAssetDrawer)
  const openCopilotWithSkill = useShellStore((state) => state.openCopilotWithSkill)
  const [query, setQuery] = useState('')
  const [skills, setSkills] = useState<SkillItem[]>([])

  useEffect(() => {
    let active = true
    void listVisibleSkills()
      .then((list) => {
        if (active) setSkills(list ?? [])
      })
      .catch(() => {
        /* Ignore when offline or unmocked */
      })
    return () => {
      active = false
    }
  }, [])

  const commands = useMemo<PaletteCommand[]>(() => {
    const items: PaletteCommand[] = visibleStudioDomains(session).map((domain) => ({
      id: `nav-${domain.id}`,
      label: t(domain.label),
      category: domain.phase,
      keywords: `${domain.id} ${domain.label} ${t(domain.label)}`,
      run: () => {
        void navigate(domain.path)
        onClose()
      },
    }))

    for (const sk of skills) {
      items.push({
        id: `skill-${sk.slug}`,
        label: `@${sk.slug} · ${sk.name}`,
        category: '@Skill',
        keywords: `@skill ${sk.slug} ${sk.name} ${sk.description}`,
        run: () => {
          openCopilotWithSkill(sk.slug)
          onClose()
        },
      })
    }

    items.push({
      id: 'action-drawer',
      label: t('企业资产抽屉'),
      category: t('工作区面板'),
      keywords: 'assets drawer 资产',
      run: () => {
        toggleAssetDrawer()
        onClose()
      },
    })

    items.push({
      id: 'action-theme',
      label: `${t('切换主题')} (${appearance === 'dark' ? t('D65 日光') : t('黑曜石暗房')})`,
      category: t('外观与语言'),
      keywords: 'theme dark light obsidian daylight 主题',
      run: () => {
        toggleAppearance()
        onClose()
      },
    })

    if (canOpenAdminConsole(session)) {
      items.push({
        id: 'nav-admin',
        label: t('管理后台'),
        category: 'Admin',
        keywords: 'admin iam departments groups roles 管理后台',
        run: () => {
          void navigate('/admin/iam/departments')
          onClose()
        },
      })
    }

    return items
  }, [
    appearance,
    navigate,
    onClose,
    openCopilotWithSkill,
    session,
    skills,
    t,
    toggleAppearance,
    toggleAssetDrawer,
  ])

  const filtered = useMemo(() => {
    const needle = query.trim().toLowerCase()
    if (!needle) return commands
    return commands.filter(
      (item) =>
        item.label.toLowerCase().includes(needle) ||
        item.keywords.toLowerCase().includes(needle) ||
        item.category.toLowerCase().includes(needle),
    )
  }, [commands, query])

  return (
    <StudioDialog title={t('全局指令与技能面板')} onClose={onClose} width={560}>
      <div className="studio-dialog-body">
        <StudioInput
          value={query}
          onChange={setQuery}
          placeholder={t('搜索页面、操作或 @Skill…')}
          aria-label={t('搜索页面、操作或 @Skill…')}
        />
        <div className="cmdk-list" role="listbox" aria-label={t('全局指令与技能面板')}>
          {filtered.length === 0 ? (
            <p style={{ color: 'var(--studio-muted)', textAlign: 'center', padding: '20px 0' }}>
              {t('无匹配指令')}
            </p>
          ) : (
            filtered.map((item) => (
              <button
                key={item.id}
                type="button"
                className="cmdk-item"
                onClick={item.run}
              >
                <span>{item.label}</span>
                <StudioTag>{item.category}</StudioTag>
              </button>
            ))
          )}
        </div>
      </div>
    </StudioDialog>
  )
}
