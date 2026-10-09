import { describe, expect, it } from 'vitest'

import type { Unit } from './api/client'
import { formatDuration, formatSize, percent, searchChoices, unitCode } from './search'

const unit = (id: number, kind: Unit['kind'], seasonNumber: number, episodeNumber?: number): Unit => ({
  id,
  kind,
  title: kind === 'season' ? `Season ${seasonNumber}` : `Episode ${episodeNumber}`,
  monitored: true,
  seasonNumber,
  ...(episodeNumber === undefined ? {} : { episodeNumber }),
})

describe('formatSize', () => {
  it('writes a size in the unit that reads best', () => {
    expect(formatSize(512)).toBe('512 B')
    expect(formatSize(1536)).toBe('1.5 KB')
    expect(formatSize(8589934592)).toBe('8.0 GB')
    expect(formatSize(64424509440)).toBe('60.0 GB')
    expect(formatSize(157286400)).toBe('150 MB')
  })

  it('says nothing of a size the indexer did not give', () => {
    expect(formatSize(0)).toBe('')
  })
})

describe('unitCode', () => {
  it('numbers seasons and episodes the way release names do', () => {
    expect(unitCode(unit(1, 'season', 2))).toBe('S02')
    expect(unitCode(unit(2, 'episode', 2, 5))).toBe('S02E05')
    expect(unitCode(unit(3, 'episode', 0, 12))).toBe('S00E12')
  })
})

describe('searchChoices', () => {
  it('lists each season, followed by its episodes', () => {
    const seasons = [
      { unit: unit(1, 'season', 1), episodes: [unit(2, 'episode', 1, 1), unit(3, 'episode', 1, 2)] },
      { unit: unit(4, 'season', 2), episodes: [] },
    ]

    expect(searchChoices(seasons)).toEqual([
      { unitId: 1, label: 'S01 · Season 1' },
      { unitId: 2, label: 'S01E01 · Episode 1' },
      { unitId: 3, label: 'S01E02 · Episode 2' },
      { unitId: 4, label: 'S02 · Season 2' },
    ])
  })
})

describe('percent', () => {
  it('rounds down, so that 100 % means done', () => {
    expect(percent(0)).toBe('0 %')
    expect(percent(0.256)).toBe('25 %')
    expect(percent(0.999)).toBe('99 %')
    expect(percent(1)).toBe('100 %')
    expect(percent(1.4)).toBe('100 %')
  })
})

describe('formatDuration', () => {
  it('writes a time left in the unit that reads best', () => {
    expect(formatDuration(45)).toBe('45 s')
    expect(formatDuration(720)).toBe('12 min')
    expect(formatDuration(11100)).toBe('3 h 05')
  })
})
