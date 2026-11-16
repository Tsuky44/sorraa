import { describe, expect, it } from 'vitest'

import type { CleanupRule } from './api/client'
import { cleanupDraftOf, cleanupFormOf, cleanupFormValid, cleanupToggled, everyText, hoursText, listOf } from './cleanup'

const rule: CleanupRule = {
  id: 1,
  name: 'Seedbox',
  downloadClientId: 2,
  enabled: true,
  dryRun: false,
  intervalMinutes: 90,
  freeBelowGB: 500,
  freeTargetGB: 800,
  minAgeHours: 168,
  minInactiveHours: 72,
  crossSeedTag: 'cross-seed',
  categories: ['films', 'series'],
  keepTags: ['keep'],
}

describe('cleanupFormOf', () => {
  it('starts a new rule as a rehearsal on the first client, with a week and three days', () => {
    const form = cleanupFormOf(null, 4)

    expect(form).toMatchObject({
      downloadClientId: '4',
      dryRun: true,
      enabled: true,
      minAgeDays: '7',
      minInactiveDays: '3',
      crossSeedTag: 'cross-seed',
    })
  })

  it('opens a rule in the units people think in: hours, days, one line of tags', () => {
    expect(cleanupFormOf(rule, undefined)).toEqual({
      name: 'Seedbox',
      downloadClientId: '2',
      enabled: true,
      dryRun: false,
      everyHours: '1.5',
      freeBelowGB: '500',
      freeTargetGB: '800',
      minAgeDays: '7',
      minInactiveDays: '3',
      crossSeedTag: 'cross-seed',
      categories: 'films, series',
      keepTags: 'keep',
    })
  })
})

describe('cleanupDraftOf', () => {
  it('gives back the rule the form was made from', () => {
    expect(cleanupDraftOf(cleanupFormOf(rule, undefined))).toEqual({
      name: 'Seedbox',
      downloadClientId: 2,
      enabled: true,
      dryRun: false,
      intervalMinutes: 90,
      freeBelowGB: 500,
      freeTargetGB: 800,
      minAgeHours: 168,
      minInactiveHours: 72,
      crossSeedTag: 'cross-seed',
      categories: ['films', 'series'],
      keepTags: ['keep'],
    })
  })

  it('reads lists with stray spaces and commas', () => {
    expect(listOf(' films ,, series,')).toEqual(['films', 'series'])
    expect(listOf('')).toEqual([])
  })
})

describe('cleanupFormValid', () => {
  const form = cleanupFormOf(rule, undefined)

  it('accepts a complete rule', () => {
    expect(cleanupFormValid(form)).toBe(true)
  })

  it('refuses what the API refuses', () => {
    expect(cleanupFormValid({ ...form, name: ' ' })).toBe(false)
    expect(cleanupFormValid({ ...form, downloadClientId: '' })).toBe(false)
    expect(cleanupFormValid({ ...form, everyHours: '0.01' })).toBe(false)
    expect(cleanupFormValid({ ...form, freeTargetGB: '100' })).toBe(false)
    expect(cleanupFormValid({ ...form, freeBelowGB: '' })).toBe(false)
    expect(cleanupFormValid({ ...form, minAgeDays: 'abc' })).toBe(false)
  })
})

describe('cleanupToggled', () => {
  it('flips whether the rule runs by itself and changes nothing else', () => {
    expect(cleanupToggled(rule)).toEqual({
      ...cleanupDraftOf(cleanupFormOf(rule, undefined)),
      enabled: false,
    })
  })
})

describe('durations', () => {
  it('writes minutes as the largest unit that fits', () => {
    expect(everyText(30)).toBe('30 min')
    expect(everyText(90)).toBe('1.5 h')
    expect(everyText(2880)).toBe('2 d')
    expect(hoursText(72)).toBe('3 d')
    expect(hoursText(36)).toBe('36 h')
  })
})
