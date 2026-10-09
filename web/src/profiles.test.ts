import { describe, expect, it } from 'vitest'

import { cutoffOf, editorRows, moveQuality, toggleQuality } from './profiles'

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
