import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../StudioTheme'
import { ConfirmDialog } from './ConfirmDialog'

describe('ConfirmDialog', () => {
  it('renders dialog copy, handles confirm/cancel, and enforces busy/error states', () => {
    const onConfirm = vi.fn()
    const onCancel = vi.fn()

    const { rerender } = render(
      <StudioTheme appearance="dark">
        <ConfirmDialog
          title="删除项目"
          message="确认删除该项目吗？"
          confirmLabel="确认删除"
          cancelLabel="返回"
          onConfirm={onConfirm}
          onCancel={onCancel}
        />
      </StudioTheme>,
    )

    expect(screen.getByRole('heading', { name: '删除项目' })).toBeTruthy()
    expect(screen.getByText('确认删除该项目吗？')).toBeTruthy()

    const confirmBtn = screen.getByRole('button', { name: '确认删除' })
    const cancelBtn = screen.getByRole('button', { name: '返回' })

    fireEvent.click(cancelBtn)
    expect(onCancel).toHaveBeenCalledTimes(1)

    fireEvent.click(confirmBtn)
    expect(onConfirm).toHaveBeenCalledTimes(1)

    rerender(
      <StudioTheme appearance="dark">
        <ConfirmDialog
          title="删除项目"
          message="确认删除该项目吗？"
          confirmLabel="确认删除"
          cancelLabel="返回"
          busy
          error="服务器拒绝请求"
          onConfirm={onConfirm}
          onCancel={onCancel}
        />
      </StudioTheme>,
    )

    expect(screen.getByText('服务器拒绝请求')).toBeTruthy()
    expect((screen.getByRole('button', { name: '返回' }) as HTMLButtonElement).disabled).toBe(true)
    expect((screen.getByRole('button', { name: /确认删除/ }) as HTMLButtonElement).disabled).toBe(
      true,
    )
  })
})
