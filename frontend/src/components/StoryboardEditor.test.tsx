import { renderToStaticMarkup } from 'react-dom/server'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { setActiveLocale, loadLocale } from '../i18n'
import { StoryboardEditor } from './StoryboardEditor'
import type { StoryboardShot } from '../drama'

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
}))

beforeAll(() => loadLocale('en'))

const sampleShots: StoryboardShot[] = [
  {
    id: 'shot-1',
    scene_index: 1,
    description: '星际飞船缓缓驶入未知星系，舷窗外星云闪烁。',
    shot_size: 'wide',
    camera_movement: 'pan',
    duration_seconds: 5,
    dialogue: '全员准备，进入跃迁状态。',
  },
  {
    id: 'shot-2',
    scene_index: 1,
    description: '舰长面部特写，神情坚毅。',
    shot_size: 'close_up',
    camera_movement: 'static',
    duration_seconds: 3,
    dialogue: '',
  },
]

describe('StoryboardEditor', () => {
  it('渲染分镜卡片、景别/运镜标签、画面描述与对白', () => {
    setActiveLocale('zh-CN')
    const html = renderToStaticMarkup(
      <StoryboardEditor
        shots={sampleShots}
        sceneCount={2}
        editing={false}
        disabled={false}
        dirty={false}
        sourceVersion={1}
        stale={false}
        onChange={() => {}}
        onEdit={() => {}}
        onCancel={() => {}}
        onSave={() => {}}
      />
    )

    expect(html).toContain('当前分镜计划')
    expect(html).toContain('已持久保存')
    expect(html).toContain('SHOT 01')
    expect(html).toContain('SHOT 02')
    expect(html).toContain('星际飞船缓缓驶入未知星系，舷窗外星云闪烁。')
    expect(html).toContain('全员准备，进入跃迁状态。')
    expect(html).toContain('全景')
    expect(html).toContain('摇镜')
    expect(html).toContain('特写')
    expect(html).toContain('全景连读')
    expect(html).toContain('聚焦单镜')
    expect(html).toContain('全部折叠')
    expect(html).toContain('全部展开')
    expect(html).toContain('编辑分镜')
  })

  it('在英文模式下正确展示国际化文案', () => {
    setActiveLocale('en')
    const html = renderToStaticMarkup(
      <StoryboardEditor
        shots={sampleShots}
        sceneCount={2}
        editing={false}
        disabled={false}
        dirty={false}
        sourceVersion={1}
        stale={false}
        onChange={() => {}}
        onEdit={() => {}}
        onCancel={() => {}}
        onSave={() => {}}
      />
    )

    expect(html).toContain('Current storyboard')
    expect(html).toContain('All shots')
    expect(html).toContain('Focus shot')
    expect(html).toContain('Expand all')
    expect(html).toContain('Collapse all')
    expect(html).toContain('Edit storyboard')
    setActiveLocale('zh-CN')
  })

  it('编辑状态下展示分镜属性编辑控件与操作按钮', () => {
    setActiveLocale('zh-CN')
    const html = renderToStaticMarkup(
      <StoryboardEditor
        shots={sampleShots}
        sceneCount={2}
        editing={true}
        disabled={false}
        dirty={true}
        sourceVersion={1}
        stale={false}
        onChange={() => {}}
        onEdit={() => {}}
        onCancel={() => {}}
        onSave={() => {}}
      />
    )

    expect(html).toContain('编辑中 · 尚未保存')
    expect(html).toContain('上移第 1 镜')
    expect(html).toContain('下移第 1 镜')
    expect(html).toContain('在此镜后插入新镜头')
    expect(html).toContain('删除第 1 镜')
    expect(html).toContain('添加镜头')
    expect(html).toContain('取消分镜编辑')
    expect(html).toContain('保存分镜')
  })
})
