import { renderToStaticMarkup } from 'react-dom/server'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { setActiveLocale, loadLocale } from '../i18n'
import { DramaScriptEditor } from './DramaScriptEditor'
import type { DramaScript } from '../drama'

vi.mock('antd', () => ({
  Button: (props: Record<string, unknown>) => (
    <button
      data-type={String(props.type)}
      data-danger={String(Boolean(props.danger))}
      data-size={String(props.size)}
      aria-pressed={props['aria-pressed'] === 'true' ? 'true' : undefined}
      className={String(props.className ?? '')}
    >
      {props.children as never}
    </button>
  ),
  Tag: (props: Record<string, unknown>) => (
    <span
      data-color={String(props.color)}
      data-status={String(props['data-status'] ?? '')}
      className={String(props.className ?? '')}
    >
      {props.children as never}
    </span>
  ),
  Segmented: (props: Record<string, unknown>) => (
    <div data-segmented={String(props.value)} className={String(props.className ?? '')}>
      {Array.isArray(props.options)
        ? props.options
            .map((opt: unknown) =>
              typeof opt === 'object' && opt !== null && 'label' in opt
                ? String((opt as { label: unknown }).label)
                : String(opt)
            )
            .join(' ')
        : null}
      {props.children as never}
    </div>
  ),
  Input: Object.assign(
    (props: Record<string, unknown>) => (
      <input
        id={String(props.id ?? '')}
        value={String(props.value ?? '')}
        className={String(props.className ?? '')}
        data-status={String(props.status ?? '')}
      />
    ),
    {
      TextArea: (props: Record<string, unknown>) => (
        <textarea
          id={String(props.id ?? '')}
          value={String(props.value ?? '')}
          className={String(props.className ?? '')}
          data-status={String(props.status ?? '')}
        />
      ),
    }
  ),
  Select: (props: Record<string, unknown>) => (
    <div data-select={String(props.value)} className={String(props.className ?? '')}>
      {props.children as never}
    </div>
  ),
  Drawer: (props: Record<string, unknown>) => (
    <div data-drawer-open={String(Boolean(props.open))} className="drawer-stub">
      {props.children as never}
    </div>
  ),
}))

beforeAll(() => loadLocale('en'))

const sampleScript: DramaScript = {
  structure_version: 2,
  title: '云端序曲',
  logline: '关于未来AI创作工作台的序幕故事。',
  characters: [
    { id: 'c1', name: '李明', description: '资深界面设计师' },
    { id: 'c2', name: '王强', description: '系统架构师' },
  ],
  scenes: [
    {
      id: 's1',
      episode_number: 1,
      heading: '工作室内 · 晨',
      action: '晨光穿透落地窗，工作台屏幕亮起。',
      dialogue: [
        { character_id: 'c1', character: '李明', text: '新工作台的流式响应如何？' },
        { character_id: 'c2', character: '王强', text: '毫秒级推送，阅读体验极佳。' },
      ],
    },
    {
      id: 's2',
      episode_number: 1,
      heading: '服务器机房 · 夜',
      action: '指示灯有序闪烁，推理任务高速运转。',
      dialogue: [{ character_id: 'c2', character: '王强', text: '全部队列已稳定就绪。' }],
    },
  ],
}

describe('DramaScriptEditor', () => {
  it('渲染剧本标题、故事梗概、场次卡片及紧凑角色栏', () => {
    setActiveLocale('zh-CN')
    const html = renderToStaticMarkup(
      <DramaScriptEditor
        script={sampleScript}
        editing={false}
        disabled={false}
        dirty={false}
        onChange={() => {}}
        onEdit={() => {}}
        onCancel={() => {}}
        onSave={() => {}}
      />
    )

    // Header & metadata
    expect(html).toContain('云端序曲')
    expect(html).toContain('关于未来AI创作工作台的序幕故事。')
    expect(html).toContain('当前剧本')
    expect(html).toContain('已持久保存')

    // Cast strip
    expect(html).toContain('登场人物 (2)')
    expect(html).toContain('李明')
    expect(html).toContain('王强')
    expect(html).toContain('角色设定与管理')

    // Scene cards
    expect(html).toContain('SCENE 01')
    expect(html).toContain('工作室内 · 晨')
    expect(html).toContain('晨光穿透落地窗，工作台屏幕亮起。')
    expect(html).toContain('SCENE 02')
    expect(html).toContain('服务器机房 · 夜')

    // Dialogue content
    expect(html).toContain('新工作台的流式响应如何？')
    expect(html).toContain('毫秒级推送，阅读体验极佳。')

    // Toolbar buttons
    expect(html).toContain('全部折叠')
    expect(html).toContain('全部展开')
    expect(html).toContain('编辑剧本')
  })

  it('在英文模式下正确展示国际化文案', () => {
    setActiveLocale('en')
    const html = renderToStaticMarkup(
      <DramaScriptEditor
        script={sampleScript}
        editing={false}
        disabled={false}
        dirty={false}
        onChange={() => {}}
        onEdit={() => {}}
        onCancel={() => {}}
        onSave={() => {}}
      />
    )

    expect(html).toContain('Current script')
    expect(html).toContain('Characters (2)')
    expect(html).toContain('Character settings &amp; management')
    expect(html).toContain('Continuous reading')
    expect(html).toContain('Focus scene')
    expect(html).toContain('Expand all')
    expect(html).toContain('Collapse all')
    expect(html).toContain('Edit script')
    setActiveLocale('zh-CN')
  })

  it('编辑状态下提供标题、动作、对白输入框以及场次结构操作', () => {
    setActiveLocale('zh-CN')
    const html = renderToStaticMarkup(
      <DramaScriptEditor
        script={sampleScript}
        editing={true}
        disabled={false}
        dirty={true}
        onChange={() => {}}
        onEdit={() => {}}
        onCancel={() => {}}
        onSave={() => {}}
      />
    )

    expect(html).toContain('编辑中 · 尚未保存')
    expect(html).toContain('上移场次')
    expect(html).toContain('下移场次')
    expect(html).toContain('在此场后插入新场次')
    expect(html).toContain('删除场次')
    expect(html).toContain('添加对白')
    expect(html).toContain('添加场次')
    expect(html).toContain('取消剧本编辑')
    expect(html).toContain('保存剧本')
  })
})
