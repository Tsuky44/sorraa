import { describe, expect, it } from 'vitest'

import type { MetadataChange, Unit } from './api/client'
import { availability, countChanges, countUnits, seasonsOf } from './library'

const season = (seasonNumber: number): Unit => ({
  id: seasonNumber * 100,
  kind: 'season',
  seasonNumber,
  title: `Season ${seasonNumber}`,
  monitored: true,
})

const episode = (seasonNumber: number, episodeNumber: number): Unit => ({
  id: seasonNumber * 100 + episodeNumber,
  kind: 'episode',
  seasonNumber,
  episodeNumber,
  title: `Episode ${episodeNumber}`,
  monitored: true,
})

const series = [season(0), episode(0, 1), season(1), episode(1, 1), episode(1, 2), season(2)]

describe('seasonsOf', () => {
  it('puts every episode under its season, in order', () => {
    const seasons = seasonsOf(series)

    expect(seasons.map(s => s.unit.seasonNumber)).toEqual([0, 1, 2])
    expect(seasons.map(s => s.episodes.map(e => e.episodeNumber))).toEqual([[1], [1, 2], []])
  })

  it('finds no season in a film', () => {
    expect(seasonsOf([{ id: 1, kind: 'movie', title: 'The Matrix', monitored: true }])).toEqual([])
  })
})

describe('countUnits', () => {
  it('leaves the specials out', () => {
    expect(countUnits(series)).toEqual({ seasons: 2, episodes: 2 })
  })
})

describe('countChanges', () => {
  it('counts what a refresh found, by kind', () => {
    const changes: MetadataChange[] = [
      { kind: 'details_updated' },
      { kind: 'unit_added', unitKind: 'season', seasonNumber: 2, title: 'Season 2' },
      { kind: 'unit_added', unitKind: 'episode', seasonNumber: 2, episodeNumber: 1, title: 'Pilot' },
      { kind: 'unit_renamed', unitKind: 'episode', seasonNumber: 1, episodeNumber: 2, title: 'Half Loop' },
      { kind: 'release_date_changed', unitKind: 'episode', seasonNumber: 1, episodeNumber: 2, title: 'Half Loop' },
    ]

    expect(countChanges(changes)).toEqual({ details: true, added: 2, renamed: 1, dates: 1 })
  })

  it('finds nothing in a refresh without news', () => {
    expect(countChanges([])).toEqual({ details: false, added: 0, renamed: 0, dates: 0 })
  })
})

describe('availability', () => {
  const held = (unit: Unit, status: Unit['status']): Unit => ({ ...unit, status })

  it('counts the aired episodes that have a file, specials and upcoming ones aside', () => {
    const units = [
      season(0),
      held(episode(0, 1), 'downloaded'),
      season(1),
      held(episode(1, 1), 'downloaded'),
      held(episode(1, 2), 'upgradable'),
      held(episode(1, 3), 'missing'),
      held(episode(1, 4), 'upcoming'),
    ]

    expect(availability(units)).toEqual({ held: 2, aired: 3 })
  })

  it('counts a film once, and nothing that has no state yet', () => {
    const film: Unit = { id: 1, kind: 'movie', title: 'Film', monitored: true }

    expect(availability([held(film, 'missing')])).toEqual({ held: 0, aired: 1 })
    expect(availability([film])).toEqual({ held: 0, aired: 0 })
  })
})
