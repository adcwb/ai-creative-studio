import { readFileSync } from 'node:fs'
import path from 'node:path'
import { renderToStaticMarkup } from 'react-dom/server'
import { expect, test, vi } from 'vitest'
import { StudioShellEmpty } from '../StudioShellEmpty'
import { StudioButton } from './StudioButton'
import { StudioCard } from './StudioCard'
import { StudioDialog } from './StudioDialog'
import { StudioEmpty } from './StudioEmpty'
import { StudioError } from './StudioError'
import { StudioField } from './StudioField'
import { StudioInput, StudioTextArea } from './StudioInput'
import { StudioSegmented } from './StudioSegmented'
import { StudioSelect } from './StudioSelect'
import { StudioSkeleton } from './StudioSkeleton'
import { StudioStatusTag, StudioTag } from './StudioTag'

vi.mock('antd', () => ({
  Button: (props: Record<string, unknown>) => (
    <button
      data-type={String(props.type)}
      data-danger={String(Boolean(props.danger))}
      data-size={String(props.size)}
      aria-pressed={props['aria-pressed'] === 'true' ? 'true' : undefined}
      aria-label={props['aria-label'] ? String(props['aria-label']) : undefined}
      className={String(props.className)}
    >
      {props.children as never}
    </button>
  ),
  Tag: (props: Record<string, unknown>) => (
    <span
      data-color={String(props.color)}
      data-status={String(props['data-status'] ?? '')}
      className={String(props.className)}
    >
      {props.children as never}
    </span>
  ),
  Alert: (props: Record<string, unknown>) => (
    <div className={String(props.className)} data-title={String(props.title)}>
      {props.description as never}
    </div>
  ),
  Skeleton: () => <div className="skeleton-stub" />,
  Segmented: (props: Record<string, unknown>) => (
    <div data-segmented={String(props.value)} className={String(props.className)}>
      {props.children as never}
    </div>
  ),
  Select: (props: Record<string, unknown>) => (
    <div
      data-select={String(props.value)}
      className={String(props.className)}
      aria-label={props['aria-label'] ? String(props['aria-label']) : undefined}
    />
  ),
  Modal: (props: Record<string, unknown>) => (
    <div role="dialog" className={String(props.className)}>
      {props.children as never}
    </div>
  ),
  Input: Object.assign(
    (props: Record<string, unknown>) => (
      <input className={String(props.className)} data-status={String(props.status)} />
    ),
    {
      TextArea: (props: Record<string, unknown>) => (
        <textarea className={String(props.className)} data-status={String(props.status)} />
      ),
    },
  ),
}))

test('button variants map to AntD types and active state', () => {
  expect(renderToStaticMarkup(<StudioButton variant="primary">go</StudioButton>)).toContain(
    'data-type="primary"',
  )
  const danger = renderToStaticMarkup(<StudioButton variant="danger">del</StudioButton>)
  expect(danger).toContain('data-type="primary"')
  expect(danger).toContain('data-danger="true"')
  expect(renderToStaticMarkup(<StudioButton variant="text">t</StudioButton>)).toContain(
    'data-type="text"',
  )
  expect(renderToStaticMarkup(<StudioButton size="small">s</StudioButton>)).toContain(
    'data-size="small"',
  )
  expect(renderToStaticMarkup(<StudioButton>x</StudioButton>)).toContain('studio-button')
  const active = renderToStaticMarkup(<StudioButton active>active</StudioButton>)
  expect(active).toContain('is-active')
  expect(active).toContain('aria-pressed="true"')
})

test('tags and status tags emit expected colors and indicator dots', () => {
  expect(renderToStaticMarkup(<StudioTag tone="success">ok</StudioTag>)).toContain(
    'data-color="success"',
  )
  expect(renderToStaticMarkup(<StudioTag tone="error">bad</StudioTag>)).toContain(
    'data-color="error"',
  )
  expect(renderToStaticMarkup(<StudioTag>x</StudioTag>)).toContain('data-color="default"')

  const queued = renderToStaticMarkup(<StudioStatusTag status="queued" />)
  expect(queued).toContain('studio-status-tag')
  expect(queued).toContain('data-status="queued"')
  expect(queued).toContain('studio-status-dot')

  expect(renderToStaticMarkup(<StudioStatusTag status="running" />)).toContain(
    'data-status="running"',
  )
  const succeeded = renderToStaticMarkup(<StudioStatusTag status="succeeded" />)
  expect(succeeded).toContain('data-status="succeeded"')
  expect(succeeded).toContain('data-color="success"')

  const failed = renderToStaticMarkup(<StudioStatusTag status="failed" />)
  expect(failed).toContain('data-status="failed"')
  expect(failed).toContain('data-color="error"')
})

test('segmented and select controls pass controlled values', () => {
  const seg = renderToStaticMarkup(
    <StudioSegmented value="16:9" options={['16:9', '9:16', '1:1']} />,
  )
  expect(seg).toContain('studio-segmented')
  expect(seg).toContain('data-segmented="16:9"')

  const sel = renderToStaticMarkup(
    <StudioSelect
      value="dark"
      aria-label="Theme"
      options={[
        { value: 'dark', label: 'Obsidian Darkroom' },
        { value: 'light', label: 'D65 Daylight' },
      ]}
      onChange={() => {}}
    />,
  )
  expect(sel).toContain('studio-select')
  expect(sel).toContain('data-select="dark"')
})

test('empty and shell-empty primitives differentiate empty, no-results, and no-access', () => {
  for (const kind of ['empty', 'no-results', 'no-access'] as const) {
    const html = renderToStaticMarkup(
      <StudioEmpty
        kind={kind}
        title="还没有内容"
        description="说明"
        action={<button type="button">新建</button>}
      />,
    )
    expect(html).toContain(`data-kind="${kind}"`)
    expect(html).toContain('studio-empty-action')

    const shellHtml = renderToStaticMarkup(
      <StudioShellEmpty kind={kind} badge="Phase 3" title="Canvas" description="Placeholder" />,
    )
    expect(shellHtml).toContain(`data-kind="${kind}"`)
    expect(shellHtml).toContain('studio-shell-empty')
  }
})

test('field binds label, hint, error, and aria-invalid', () => {
  const html = renderToStaticMarkup(
    <StudioField label="名称" hint="最多 80 字" error="必填" required>
      {(props) => <input {...props} />}
    </StudioField>,
  )
  const id = /for="([^"]+)"/.exec(html)?.[1]
  expect(id).toBeTruthy()
  expect(html).toContain(`id="${id}"`)
  expect(html).toContain(`aria-describedby="${id}-hint ${id}-error"`)
  expect(html).toContain('aria-invalid="true"')
  expect(html).toContain('aria-required="true"')
  expect(html).toContain('role="alert"')

  const clean = renderToStaticMarkup(
    <StudioField label="名称">{(props) => <input {...props} />}</StudioField>,
  )
  expect(clean).not.toContain('aria-invalid')
  expect(clean).not.toContain('aria-describedby')
})

test('card preserves .panel layout contract and hoverable flag', () => {
  const html = renderToStaticMarkup(
    <StudioCard title="标题" extra={<span>已保存</span>} hoverable>
      body
    </StudioCard>,
  )
  expect(html).toContain('class="panel studio-card is-hoverable"')
  expect(html).toContain('data-hoverable="true"')
  expect(html).toContain('studio-card-header')
  expect(html).toContain('studio-card-extra')
  expect(renderToStaticMarkup(<StudioCard>body</StudioCard>)).not.toContain(
    'studio-card-header',
  )
})

test('error surface renders code and action', () => {
  const html = renderToStaticMarkup(
    <StudioError
      message="模型服务返回错误"
      code="provider_error"
      action={<button type="button">重试</button>}
    />,
  )
  expect(html).toContain('studio-error')
  expect(html).toContain('provider_error')
  expect(html).toContain('studio-error-action')
  expect(renderToStaticMarkup(<StudioError message="仅消息" />)).not.toContain(
    'studio-error-detail',
  )
})

test('skeleton and inputs forward shape and error states', () => {
  expect(renderToStaticMarkup(<StudioSkeleton shape="media" />)).toContain(
    'studio-skeleton-media',
  )
  expect(renderToStaticMarkup(<StudioSkeleton shape="card" rows={2} />)).toContain(
    'data-shape="card"',
  )
  expect(renderToStaticMarkup(<StudioInput aria-invalid />)).toContain('data-status="error"')
  expect(renderToStaticMarkup(<StudioTextArea aria-invalid />)).toContain('studio-textarea')
})

test('desktop-only StudioDialog uses Modal and never references MobileSheet', () => {
  const html = renderToStaticMarkup(
    <StudioDialog title="Settings" onClose={() => {}}>
      <p>Desktop modal</p>
    </StudioDialog>,
  )
  expect(html).not.toContain('studio-mobile-sheet')
  const dialogSource = readFileSync(path.resolve(__dirname, './StudioDialog.tsx'), 'utf8')
  expect(dialogSource).toContain('<Modal')
  expect(dialogSource).not.toContain('MobileSheet')
  expect(dialogSource).not.toContain('useMobile')
})
