import { describe, expect, it } from 'vitest'

import { FIRST_ROWS, rowWindow } from './rowWindow'

describe('rowWindow', () => {
  const layout = { columns: 6, pitch: 300 }

  it('renders the first rows while the layout is not measured', () => {
    expect(rowWindow(100, undefined, { scrollTop: 5000, height: 900, top: 0 })).toEqual({ first: 0, last: FIRST_ROWS, before: 0, after: 0 })
    expect(rowWindow(3, undefined, { scrollTop: 0, height: 900, top: 0 }).last).toBe(3)
  })

  it('renders the rows in view and a few around, the others kept as room', () => {
    // Rows 10 to 13 are in view (3000 to 3900 px), 4 more on each side.
    expect(rowWindow(100, layout, { scrollTop: 3000, height: 900, top: 0 }, 4)).toEqual({
      first: 6,
      last: 17,
      before: 6 * 300,
      after: (100 - 17) * 300,
    })
  })

  it('counts from where the list starts', () => {
    const at = rowWindow(100, layout, { scrollTop: 3200, height: 900, top: 200 }, 0)
    expect([at.first, at.last]).toEqual([10, 13])
  })

  it('stays within the rows', () => {
    expect(rowWindow(5, layout, { scrollTop: 0, height: 900, top: 400 }, 4)).toEqual({ first: 0, last: 5, before: 0, after: 0 })
    const below = rowWindow(5, layout, { scrollTop: 90000, height: 900, top: 0 }, 4)
    expect([below.first, below.last, below.after]).toEqual([5, 5, 0])
    expect(below.before).toBe(1500)
  })
})
