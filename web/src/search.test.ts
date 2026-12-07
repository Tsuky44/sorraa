import { describe, expect, it } from 'vitest'

import type { FoundRelease, Unit } from './api/client'
import {
  type ReleaseSort,
  BEST_FIRST,
  ageOf,
  filterReleases,
  formatDuration,
  formatSize,
  nextOrder,
  percent,
  searchChoices,
  sortReleases,
  unitCode,
} from './search'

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
    expect(unitCode({ ...unit(4, 'episode', 1, 30), groupSeasonNumber: 2, groupEpisodeNumber: 5 })).toBe('S02E05')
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

const found = (
  name: string,
  facts: Partial<FoundRelease> & { accepted?: boolean; quality?: string; formatScore?: number } = {},
): FoundRelease => {
  const { accepted = true, quality = 'webdl-1080p', formatScore = 0, ...rest } = facts

  return {
    id: name,
    indexerId: 1,
    indexer: 'Alpha',
    protocol: 'torrent',
    name,
    size: 0,
    release: {} as FoundRelease['release'],
    decision: { accepted, upgrade: false, quality, qualityCount: 3, revision: 1, formats: [], formatScore, rejections: [] },
    ...rest,
  }
}
const names = (releases: readonly FoundRelease[]) => releases.map(release => release.name)

describe('sortReleases', () => {
  const releases = [
    found('b', { size: 3000, seeders: 5, quality: 'webdl-1080p', formatScore: 10, publishedAt: '2026-10-01T00:00:00Z', indexer: 'Beta' }),
    found('C', { size: 0, quality: 'bluray-2160p', formatScore: 50, publishedAt: '2026-10-09T00:00:00Z' }),
    found('a', { size: 9000, seeders: 40, quality: 'nope', formatScore: -5 }),
    found('d', { size: 3000, seeders: 0, quality: 'webdl-1080p', formatScore: 10, publishedAt: '2026-09-01T00:00:00Z' }),
  ]
  const qualities = ['bluray-2160p', 'webdl-1080p', 'hdtv-720p']
  const sorted = (by: ReleaseSort, descending = false) => names(sortReleases(releases, { by, descending }, qualities))

  it('keeps the order of the server, the best first, until a column is chosen', () => {
    expect(sorted('best')).toEqual(['b', 'C', 'a', 'd'])
    expect(sorted('best', true)).toEqual(['d', 'a', 'C', 'b'])
  })

  it('orders by name and indexer without minding the case', () => {
    expect(sorted('name')).toEqual(['a', 'b', 'C', 'd'])
    expect(sorted('indexer', true)).toEqual(['b', 'C', 'a', 'd'])
  })

  it('orders numbers both ways, equal releases staying as the server gave them', () => {
    expect(sorted('size', true)).toEqual(['a', 'b', 'd', 'C'])
    expect(sorted('size')).toEqual(['b', 'd', 'a', 'C'])
    expect(sorted('peers', true)).toEqual(['a', 'b', 'd', 'C'])
    expect(sorted('score', true)).toEqual(['C', 'b', 'd', 'a'])
  })

  it('puts what a release does not say last, whichever way', () => {
    expect(sorted('age')).toEqual(['C', 'b', 'd', 'a'])
    expect(sorted('age', true)).toEqual(['d', 'b', 'C', 'a'])
    expect(sorted('quality')).toEqual(['C', 'b', 'd', 'a'])
    expect(sorted('quality', true)).toEqual(['b', 'd', 'C', 'a'])
  })

  it('leaves the releases it was given as they were', () => {
    sorted('name')
    expect(names(releases)).toEqual(['b', 'C', 'a', 'd'])
  })
})

describe('nextOrder', () => {
  it('starts a column the way it reads best, then turns it round', () => {
    expect(nextOrder(BEST_FIRST, 'size')).toEqual({ by: 'size', descending: true })
    expect(nextOrder({ by: 'size', descending: true }, 'size')).toEqual({ by: 'size', descending: false })
    expect(nextOrder({ by: 'size', descending: true }, 'name')).toEqual({ by: 'name', descending: false })
    expect(nextOrder({ by: 'name', descending: false }, 'age')).toEqual({ by: 'age', descending: false })
  })
})

describe('filterReleases', () => {
  const releases = [
    found('Show.S01E02.1080p.WEB-DL-GRP'),
    found('Show.S01E02.720p.HDTV-OTHER', { accepted: false }),
    found('Show.S01.2160p.BluRay', { indexer: 'Beta' }),
  ]

  it('keeps the releases holding every word, in their name or their indexer', () => {
    expect(names(filterReleases(releases, '  s01e02  web ', false))).toEqual(['Show.S01E02.1080p.WEB-DL-GRP'])
    expect(names(filterReleases(releases, 'beta', false))).toEqual(['Show.S01.2160p.BluRay'])
    expect(filterReleases(releases, '', false)).toHaveLength(3)
  })

  it('hides the rejected ones when asked', () => {
    expect(names(filterReleases(releases, 'show', true))).toEqual(['Show.S01E02.1080p.WEB-DL-GRP', 'Show.S01.2160p.BluRay'])
  })
})

describe('ageOf', () => {
  const now = new Date('2026-10-10T12:00:00Z')

  it('counts in the unit that reads best', () => {
    expect(ageOf('2026-10-10T11:35:00Z', now)).toEqual({ count: 25, unit: 'minutes' })
    expect(ageOf('2026-10-09T06:00:00Z', now)).toEqual({ count: 30, unit: 'hours' })
    expect(ageOf('2026-10-01T12:00:00Z', now)).toEqual({ count: 9, unit: 'days' })
  })

  it('says nothing without a date, and never counts below zero', () => {
    expect(ageOf(undefined, now)).toBeUndefined()
    expect(ageOf('soon', now)).toBeUndefined()
    expect(ageOf('2026-10-10T12:05:00Z', now)).toEqual({ count: 0, unit: 'minutes' })
  })
})
