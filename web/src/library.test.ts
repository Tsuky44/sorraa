import { describe, expect, it } from 'vitest'

import type { Unit } from './api/client'
import { countUnits, seasonsOf } from './library'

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
