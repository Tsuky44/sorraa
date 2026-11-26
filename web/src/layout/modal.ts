import { type RefObject, useEffect, useRef } from 'react'

/** The box a window takes on the screen. */
export interface Box {
  left: number
  top: number
  right: number
  bottom: number
}

/** A press of the pointer, as far as closing a window goes. */
export interface Press {
  target: unknown
  clientX: number
  clientY: number
  button: number
}

/** A key pressed in a window. */
export interface KeyPress {
  key: string
  defaultPrevented: boolean
  preventDefault: () => void
}

/** A request of the platform to close a window: Escape, or the back gesture of a phone. */
export interface CloseRequest {
  cancelable: boolean
  preventDefault: () => void
}

/** The window, as far as closing it goes. */
export interface Closable {
  getBoundingClientRect: () => Box
  close: () => void
}

/** Whether a press lands beside the box, on the backdrop the window spreads over the page. */
export function outside(box: Box, press: { clientX: number; clientY: number }): boolean {
  return press.clientX < box.left || press.clientX > box.right || press.clientY < box.top || press.clientY > box.bottom
}

/**
 * How a modal window closes besides its own buttons: a click on the backdrop,
 * pressed and released there, and Escape, which the platform handles. While
 * `keep` says the window holds something typed and not saved, both leave it
 * open and `refuse` shows it.
 */
export function dismissal(dialog: Closable, keep: () => boolean, refuse: () => void) {
  // A selection or a drag that starts in the window and ends beside it is no click beside it.
  let fromBackdrop = false
  // A press on the backdrop lands on the dialog itself, beyond its box; its padding is inside.
  const onBackdrop = (press: Press) => press.target === dialog && outside(dialog.getBoundingClientRect(), press)

  return {
    pointerdown(press: Press) {
      fromBackdrop = press.button === 0 && onBackdrop(press)
    },
    click(press: Press) {
      const began = fromBackdrop
      fromBackdrop = false
      if (!began || !onBackdrop(press)) return
      if (keep()) refuse()
      else dialog.close()
    },
    keydown(key: KeyPress) {
      if (key.key !== 'Escape' || key.defaultPrevented || !keep()) return
      key.preventDefault()
      refuse()
    },
    cancel(request: CloseRequest) {
      if (!request.cancelable || !keep()) return
      request.preventDefault()
      refuse()
    },
  }
}

/** Shaken from side to side: the window will not close. */
const SHAKE: Keyframe[] = [0, -8, 8, -6, 6, -3, 0].map(offset => ({ transform: `translateX(${offset}px)` }))

/** The same said without motion. */
const BLINK: Keyframe[] = [{ opacity: 1 }, { opacity: 0.5 }, { opacity: 1 }]

function shake(element: HTMLElement) {
  const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  element.animate(still ? BLINK : SHAKE, { duration: 360, easing: 'ease-in-out' })
}

/**
 * Opens a `<dialog>` as a window over the page when it mounts, and closes it
 * the ways such a window is expected to: Escape, and a click beside it. The
 * platform gives the focus back to what had it, and the dialog's `close`
 * event follows. With `keep`, a window that holds something typed and not
 * saved shakes instead of closing; its own Cancel still closes it.
 */
export function useModal(dialog: RefObject<HTMLDialogElement | null>, keep?: () => boolean) {
  const latest = useRef(keep)

  useEffect(() => {
    latest.current = keep
  })

  useEffect(() => {
    const element = dialog.current
    if (element === null) return
    if (!element.open) element.showModal()
    const on = dismissal(
      element,
      () => latest.current?.() === true,
      () => shake(element),
    )
    element.addEventListener('pointerdown', on.pointerdown)
    element.addEventListener('click', on.click)
    element.addEventListener('keydown', on.keydown)
    element.addEventListener('cancel', on.cancel)

    return () => {
      element.removeEventListener('pointerdown', on.pointerdown)
      element.removeEventListener('click', on.click)
      element.removeEventListener('keydown', on.keydown)
      element.removeEventListener('cancel', on.cancel)
    }
  }, [dialog])
}
