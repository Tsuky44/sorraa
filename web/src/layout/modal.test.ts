import { describe, expect, it, vi } from 'vitest'

import { type Box, type Closable, type Press, dismissal, outside } from './modal'

const BOX: Box = { left: 100, top: 50, right: 500, bottom: 350 }

/** A window over the page, with what it holds and whether something typed is to be kept. */
function opened(kept = false) {
  const dialog: Closable = { getBoundingClientRect: () => BOX, close: vi.fn() }
  const child = { inside: dialog }
  const refuse = vi.fn()
  const on = dismissal(dialog, () => kept, refuse)

  return { dialog, child, refuse, on }
}

const beside = (target: unknown, button = 0): Press => ({ target, clientX: 40, clientY: 200, button })
const within = (target: unknown): Press => ({ target, clientX: 300, clientY: 200, button: 0 })

/** A key as the window receives it. */
function key(name: string, defaultPrevented = false) {
  return { key: name, defaultPrevented, preventDefault: vi.fn() }
}

describe('outside', () => {
  it('places a press within the box, its edge included, inside', () => {
    expect(outside(BOX, { clientX: 300, clientY: 200 })).toBe(false)
    expect(outside(BOX, { clientX: 100, clientY: 50 })).toBe(false)
    expect(outside(BOX, { clientX: 500, clientY: 350 })).toBe(false)
  })

  it('places a press beyond any side outside', () => {
    expect(outside(BOX, { clientX: 99, clientY: 200 })).toBe(true)
    expect(outside(BOX, { clientX: 501, clientY: 200 })).toBe(true)
    expect(outside(BOX, { clientX: 300, clientY: 49 })).toBe(true)
    expect(outside(BOX, { clientX: 300, clientY: 351 })).toBe(true)
  })
})

describe('a click beside the window', () => {
  it('closes it when pressed and released on the backdrop', () => {
    const { dialog, on } = opened()

    on.pointerdown(beside(dialog))
    on.click(beside(dialog))

    expect(dialog.close).toHaveBeenCalledOnce()
  })

  it('leaves it open when the click is in it', () => {
    const { dialog, child, on } = opened()

    on.pointerdown(within(child))
    on.click(within(child))

    expect(dialog.close).not.toHaveBeenCalled()
  })

  it('leaves it open when the click lands on its own padding', () => {
    const { dialog, on } = opened()

    on.pointerdown(within(dialog))
    on.click(within(dialog))

    expect(dialog.close).not.toHaveBeenCalled()
  })

  it('leaves it open after a selection or a drag started in it and released beside it', () => {
    const { dialog, child, on } = opened()

    on.pointerdown(within(child))
    on.click(beside(dialog))

    expect(dialog.close).not.toHaveBeenCalled()
  })

  it('leaves it open when pressed beside it and released in it', () => {
    const { dialog, on } = opened()

    on.pointerdown(beside(dialog))
    on.click(within(dialog))

    expect(dialog.close).not.toHaveBeenCalled()
  })

  it('needs the main button', () => {
    const { dialog, on } = opened()

    on.pointerdown(beside(dialog, 2))
    on.click(beside(dialog))

    expect(dialog.close).not.toHaveBeenCalled()
  })

  it('needs a press of its own: one press closes once', () => {
    const { dialog, on } = opened()

    on.click(beside(dialog))
    expect(dialog.close).not.toHaveBeenCalled()

    on.pointerdown(beside(dialog))
    on.click(beside(dialog))
    on.click(beside(dialog))
    expect(dialog.close).toHaveBeenCalledOnce()
  })

  it('shakes the window instead while something typed is to be kept', () => {
    const { dialog, refuse, on } = opened(true)

    on.pointerdown(beside(dialog))
    on.click(beside(dialog))

    expect(dialog.close).not.toHaveBeenCalled()
    expect(refuse).toHaveBeenCalledOnce()
  })
})

describe('Escape', () => {
  it('is left to the platform, which closes the window', () => {
    const { refuse, on } = opened()
    const escape = key('Escape')
    const request = { cancelable: true, preventDefault: vi.fn() }

    on.keydown(escape)
    on.cancel(request)

    expect(escape.preventDefault).not.toHaveBeenCalled()
    expect(request.preventDefault).not.toHaveBeenCalled()
    expect(refuse).not.toHaveBeenCalled()
  })

  it('shakes the window instead while something typed is to be kept', () => {
    const { refuse, on } = opened(true)
    const escape = key('Escape')

    on.keydown(escape)

    expect(escape.preventDefault).toHaveBeenCalledOnce()
    expect(refuse).toHaveBeenCalledOnce()
  })

  it('leaves a key that a field already used, and every other key, alone', () => {
    const { refuse, on } = opened(true)
    const used = key('Escape', true)
    const other = key('Enter')

    on.keydown(used)
    on.keydown(other)

    expect(used.preventDefault).not.toHaveBeenCalled()
    expect(other.preventDefault).not.toHaveBeenCalled()
    expect(refuse).not.toHaveBeenCalled()
  })
})

describe('a close request of the platform', () => {
  it('is refused while something typed is to be kept', () => {
    const { refuse, on } = opened(true)
    const request = { cancelable: true, preventDefault: vi.fn() }

    on.cancel(request)

    expect(request.preventDefault).toHaveBeenCalledOnce()
    expect(refuse).toHaveBeenCalledOnce()
  })

  it('goes through when the platform does not let it be refused', () => {
    const { refuse, on } = opened(true)
    const request = { cancelable: false, preventDefault: vi.fn() }

    on.cancel(request)

    expect(request.preventDefault).not.toHaveBeenCalled()
    expect(refuse).not.toHaveBeenCalled()
  })
})
