import { describe, expect, it } from 'vitest'

import { accessSwitchable, revokeLiftsRule } from './apiKeys'

describe('accessSwitchable', () => {
  it('cannot require a key while there is none to present', () => {
    expect(accessSwitchable(0, false)).toBe(false)
  })

  it('can require a key once one exists', () => {
    expect(accessSwitchable(1, false)).toBe(true)
  })

  it('can always stop requiring a key', () => {
    expect(accessSwitchable(0, true)).toBe(true)
    expect(accessSwitchable(3, true)).toBe(true)
  })
})

describe('revokeLiftsRule', () => {
  it('lifts the rule when the last key goes while a key is required', () => {
    expect(revokeLiftsRule(1, true)).toBe(true)
  })

  it('keeps the rule while other keys remain', () => {
    expect(revokeLiftsRule(2, true)).toBe(false)
  })

  it('has no rule to lift when no key is required', () => {
    expect(revokeLiftsRule(1, false)).toBe(false)
  })
})
