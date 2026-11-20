import { describe, expect, it } from 'vitest'

import { cutoffOf, editorRows, limitRows, limitsFromRows, moveQuality, toggleQuality, wholeNumber } from './profiles'

describe('moveQuality', () => {
  it('moves a quality one place up or down', () => {
    expect(moveQuality(['a', 'b', 'c'], 'b', -1)).toEqual(['b', 'a', 'c'])
    expect(moveQuality(['a', 'b', 'c'], 'b', 1)).toEqual(['a', 'c', 'b'])
  })

  it('leaves the list alone at its ends and for a quality it does not hold', () => {
    expect(moveQuality(['a', 'b'], 'a', -1)).toEqual(['a', 'b'])
    expect(moveQuality(['a', 'b'], 'b', 1)).toEqual(['a', 'b'])
    expect(moveQuality(['a', 'b'], 'z', 1)).toEqual(['a', 'b'])
  })
})

describe('toggleQuality', () => {
  it('accepts a quality as the least wanted, once', () => {
    expect(toggleQuality(['a', 'c'], 'b', true)).toEqual(['a', 'c', 'b'])
    expect(toggleQuality(['a', 'c'], 'c', true)).toEqual(['a', 'c'])
  })

  it('stops accepting a quality', () => {
    expect(toggleQuality(['a', 'b', 'c'], 'b', false)).toEqual(['a', 'c'])
  })
})

describe('editorRows', () => {
  it('lists the accepted qualities in their order, then the others in the reference order', () => {
    expect(editorRows(['c', 'a'], ['a', 'b', 'c', 'd'])).toEqual([
      { id: 'c', accepted: true },
      { id: 'a', accepted: true },
      { id: 'b', accepted: false },
      { id: 'd', accepted: false },
    ])
  })
})

describe('cutoffOf', () => {
  it('keeps a cutoff that is still accepted', () => {
    expect(cutoffOf(['a', 'b'], 'b')).toBe('b')
  })

  it('falls back to the most wanted quality', () => {
    expect(cutoffOf(['a', 'b'], 'z')).toBe('a')
    expect(cutoffOf([], 'z')).toBe('')
  })
})

describe('size limits', () => {
  it('reads limits into rows, leaving unset bounds empty', () => {
    expect(limitRows([{ quality: 'a', minPerMinute: 4.5, maxPerMinute: 0 }])).toEqual({ a: { min: '4.5', max: '', preferred: '' } })
    expect(limitRows([{ quality: 'a', minPerMinute: 0, maxPerMinute: 0, preferredPerMinute: 30 }])).toEqual({
      a: { min: '', max: '', preferred: '30' },
    })
  })

  it('keeps the limits of accepted qualities that set a bound', () => {
    const rows = {
      a: { min: '4,5', max: '' },
      b: { min: '', max: '' },
      c: { min: 'x', max: '30' },
      d: { min: '', max: '', preferred: '60' },
      z: { min: '1', max: '' },
    }
    expect(limitsFromRows(rows, ['c', 'b', 'a', 'd'])).toEqual([
      { quality: 'c', minPerMinute: 0, maxPerMinute: 30 },
      { quality: 'a', minPerMinute: 4.5, maxPerMinute: 0 },
      { quality: 'd', minPerMinute: 0, maxPerMinute: 0, preferredPerMinute: 60 },
    ])
  })

  it('reads whole numbers within bounds', () => {
    expect(wholeNumber('7', 1, 5, 2)).toBe(5)
    expect(wholeNumber('0', 1, 5, 2)).toBe(1)
    expect(wholeNumber('', 1, 5, 2)).toBe(2)
    expect(wholeNumber('1.5', 1, 5, 2)).toBe(2)
  })
})
