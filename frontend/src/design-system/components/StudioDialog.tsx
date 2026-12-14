import { Button, Modal } from 'antd'
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
  type ReactNode,
} from 'react'
import { useI18n } from '../../i18n'
import { Icon } from './Icon'

const Layer = createContext(1000)

export function StudioDialog({
  title,
  children,
  onClose,
  busy = false,
  className = '',
  width = 760,
  closeLabel,
  initialFocus = 'input',
  returnFocusTo,
}: {
  title: string
  children: ReactNode
  onClose: () => void
  busy?: boolean
  className?: string
  width?: number
  closeLabel?: string
  initialFocus?: 'input' | 'cancel'
  returnFocusTo?: HTMLElement | null
}) {
  const { t } = useI18n()
  const layer = useContext(Layer) + 100
  const titleID = useId()
  const [anchor, setAnchor] = useState<HTMLSpanElement | null>(null)
  const body = useRef<HTMLDivElement>(null)
  const interacted = useRef(false)
  const previousFocus = useRef(
    returnFocusTo ??
      (typeof document !== 'undefined' ? (document.activeElement as HTMLElement | null) : null),
  )

  useEffect(() => {
    const previous = previousFocus.current
    const { scrollX, scrollY } = window
    return () => {
      previous?.focus({ preventScroll: true })
      window.scrollTo({ left: scrollX, top: scrollY, behavior: 'instant' })
    }
  }, [])

  const focusContent = useCallback(() => {
    if (interacted.current) return
    const selector =
      initialFocus === 'cancel'
        ? '[data-dialog-cancel]'
        : 'input:not(:disabled), textarea:not(:disabled), [role="combobox"]:not([disabled]):not([aria-disabled="true"])'
    const control =
      body.current?.querySelector<HTMLElement>(selector) ??
      body.current?.querySelector<HTMLElement>('button:not(:disabled)')
    control?.focus({ preventScroll: true })
  }, [initialFocus])

  const content = (
    <Layer.Provider value={layer}>
      <div
        ref={body}
        className={`studio-dialog-content ${className}`}
        aria-busy={busy}
        onPointerDownCapture={() => {
          interacted.current = true
        }}
        onKeyDownCapture={() => {
          interacted.current = true
        }}
        onKeyDown={(event) => {
          if (event.key === 'Escape' && !busy) {
            event.stopPropagation()
            onClose()
            return
          }
          if (event.key !== 'Tab') return
          const controls = [
            ...event.currentTarget.querySelectorAll<HTMLElement>(
              'button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), a[href], [tabindex="0"]',
            ),
          ].filter(
            (element) =>
              element.getClientRects().length && !element.closest('[aria-hidden="true"]'),
          )
          const first = controls[0]
          const last = controls.at(-1)
          if (event.shiftKey && document.activeElement === first) {
            event.preventDefault()
            last?.focus()
          } else if (!event.shiftKey && document.activeElement === last) {
            event.preventDefault()
            first?.focus()
          }
        }}
      >
        <header className="studio-dialog-header">
          <h2 id={titleID}>{title}</h2>
          <Button
            type="text"
            aria-label={closeLabel ?? t('关闭')}
            className="studio-dialog-close"
            disabled={busy}
            onClick={onClose}
            icon={<Icon name="close" />}
          />
        </header>
        {children}
      </div>
    </Layer.Provider>
  )

  const container =
    anchor?.closest<HTMLElement>('dialog, .studio-root') ??
    (typeof document !== 'undefined' ? document.body : null)

  return (
    <>
      <span ref={setAnchor} hidden />
      {anchor && container && (
        <Modal
          open
          title={title}
          getContainer={container}
          width={width}
          footer={null}
          closable={false}
          keyboard={!busy}
          transitionName=""
          maskTransitionName=""
          mask={{ closable: false }}
          onCancel={() => {
            if (!busy) onClose()
          }}
          zIndex={layer}
          className="studio-modal"
          classNames={{ container: 'studio-modal-container' }}
          styles={{ header: { display: 'none' }, body: { padding: 0 } }}
          afterOpenChange={(open) => {
            if (open) focusContent()
          }}
        >
          {content}
        </Modal>
      )}
    </>
  )
}
