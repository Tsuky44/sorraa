import { describe, expect, it } from 'vitest'

import type { LibraryCriteria, MetadataChange, Unit } from './api/client'
import { fill } from './decision'
import { language, t } from './i18n'
import {
  DEFAULT_DISPLAY,
  DEFAULT_ORDER,
  FACTS,
  availability,
  countChanges,
  countCriteria,
  countUnits,
  criteriaFromParams,
  downloadsByMedia,
  formatRuntime,
  formatSize,
  moveColumn,
  orderFromParams,
  qualityText,
  readDisplay,
  sameCriteria,
  seasonsOf,
  shownSeasonsOf,
  seriesOver,
  titleState,
  toggleFact,
  toggleValue,
  withoutCriterion,
  writeCriteria,
} from './library'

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

describe('shownSeasonsOf', () => {
  // A season TMDb airs whole, which the episode group the series follows splits in two.
  const inGroup = (number: number, groupSeason: number, groupEpisode: number): Unit => ({
    ...episode(1, number),
    groupSeasonNumber: groupSeason,
    groupEpisodeNumber: groupEpisode,
  })
  const split = [season(0), episode(0, 1), season(1), inGroup(1, 1, 1), inGroup(2, 1, 2), inGroup(3, 2, 1), inGroup(4, 2, 2)]

  it('keeps the aired seasons when the series follows the aired order', () => {
    const shown = shownSeasonsOf(series)

    expect(shown.map(s => [s.number, s.unit?.id])).toEqual([
      [0, 0],
      [1, 100],
      [2, 200],
    ])
  })

  it('splits the episodes as the episode group does', () => {
    const shown = shownSeasonsOf(split)

    expect(shown.map(s => s.number)).toEqual([0, 1, 2])
    expect(shown.map(s => s.episodes.map(e => e.groupEpisodeNumber ?? e.episodeNumber))).toEqual([[1], [1, 2], [1, 2]])
  })

  it('gives no aired season to a season the group cuts out of one', () => {
    const shown = shownSeasonsOf(split)

    expect(shown.map(s => s.unit?.id)).toEqual([0, undefined, undefined])
  })

  it('keeps the aired season of a group season that is exactly it', () => {
    const whole = [season(1), inGroup(1, 3, 1), inGroup(2, 3, 2)]

    expect(shownSeasonsOf(whole).map(s => [s.number, s.unit?.id])).toEqual([[3, 100]])
  })

  it('counts the seasons as they are shown', () => {
    expect(countUnits(split)).toEqual({ seasons: 2, episodes: 4 })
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

describe('criteria in the address of the library', () => {
  it('read back what they wrote, lists and bounds included', () => {
    const criteria: LibraryCriteria = {
      kind: 'series',
      q: 'star',
      monitored: false,
      state: ['incomplete', 'cutoff_unmet'],
      qualityProfileId: [5],
      quality: ['webdl-2160p'],
      rootFolderId: [2, 3],
      sizeMin: 50 * 1024 ** 3,
      yearFrom: 2000,
      originalLanguage: ['fr'],
      audioLanguage: ['fr', 'en'],
      addedWithinDays: 7,
      addedFrom: '2026-11-01T00:00:00.000Z',
      runtimeMax: 30,
    }
    const params = writeCriteria(new URLSearchParams('view=table&sort=size'), criteria)

    expect(params.getAll('state')).toEqual(['incomplete', 'cutoff_unmet'])
    expect(params.get('view')).toBe('table')
    expect(criteriaFromParams(params)).toEqual(criteria)
  })

  it('leave out what does not read', () => {
    const params = new URLSearchParams('kind=book&monitored=maybe&state=lost&rootFolderId=0&sizeMin=-3&yearTo=abc&addedFrom=never')

    expect(criteriaFromParams(params)).toEqual({})
  })

  it('compare alike whatever the order of a list', () => {
    expect(sameCriteria({ state: ['complete', 'upcoming'], q: '' }, { state: ['upcoming', 'complete'] })).toBe(true)
    expect(sameCriteria({ state: ['complete'] }, { state: ['complete'], kind: 'movie' })).toBe(false)
  })

  it('count a range once, the kind and the search aside', () => {
    expect(countCriteria({ kind: 'movie', q: 'x', sizeMin: 1, sizeMax: 2, state: ['complete'], yearTo: 2000 })).toBe(3)
  })

  it('take a value of a list out, or add it, and a criterion out', () => {
    expect(toggleValue({ state: ['complete'] }, 'state', 'upcoming')).toEqual({ state: ['complete', 'upcoming'] })
    expect(toggleValue({ state: ['complete'] }, 'state', 'complete')).toEqual({ state: undefined })
    expect(withoutCriterion({ sizeMin: 1, sizeMax: 2, kind: 'movie' }, 'sizeMin', 'sizeMax')).toEqual({ kind: 'movie' })
  })

  it('read the order, falling back on the one kept', () => {
    expect(orderFromParams(new URLSearchParams('sort=size&order=desc'), DEFAULT_ORDER)).toEqual({ sort: 'size', order: 'desc' })
    expect(orderFromParams(new URLSearchParams('sort=rating'), { sort: 'year', order: 'desc' })).toEqual({ sort: 'year', order: 'desc' })
  })
})

describe('what a view shows', () => {
  it('starts from the defaults when nothing or nothing readable is kept', () => {
    expect(readDisplay(null)).toEqual(DEFAULT_DISPLAY)
    expect(readDisplay('not json')).toEqual(DEFAULT_DISPLAY)
  })

  it('keeps what reads and drops the rest', () => {
    const display = readDisplay(
      JSON.stringify({
        view: 'compact',
        order: { sort: 'size', order: 'desc' },
        posterSize: 'huge',
        posterBar: false,
        posterFacts: ['size', 'rating', 'kind'],
        columns: [{ fact: 'size', shown: true }, { fact: 'size', shown: false }, { fact: 'nope' }],
      }),
    )

    expect(display.view).toBe('compact')
    expect(display.order).toEqual({ sort: 'size', order: 'desc' })
    expect(display.posterSize).toBe('medium')
    expect(display.posterBar).toBe(false)
    expect(display.posterFacts).toEqual(['kind', 'size'])
    expect(display.columns[0]).toEqual({ fact: 'size', shown: true })
    expect(display.columns.map(column => column.fact).sort()).toEqual([...FACTS].sort())
    expect(display.columns.filter(column => column.shown)).toHaveLength(1)
  })

  it('moves a column and keeps facts in their order', () => {
    const columns = [
      { fact: 'kind' as const, shown: true },
      { fact: 'year' as const, shown: true },
    ]

    expect(moveColumn(columns, 1, -1).map(column => column.fact)).toEqual(['year', 'kind'])
    expect(moveColumn(columns, 0, -1)).toEqual(columns)
    expect(toggleFact(['size'], 'kind')).toEqual(['kind', 'size'])
    expect(toggleFact(['kind', 'size'], 'kind')).toEqual(['size'])
  })
})

describe('writing a summary', () => {
  const decimal = (n: number, digits: number) =>
    new Intl.NumberFormat(language, { minimumFractionDigits: digits, maximumFractionDigits: digits }).format(n)

  it('writes sizes in binary units, one decimal under ten', () => {
    expect(formatSize(397 * 1024 ** 3)).toBe(`${decimal(397, 0)} ${t('library.size.gb')}`)
    expect(formatSize(7 * 1024 ** 3)).toBe(`${decimal(7, 1)} ${t('library.size.gb')}`)
    expect(formatSize(512)).toBe(`512 ${t('library.size.b')}`)
  })

  it('writes runtimes in minutes, or hours and minutes', () => {
    expect(formatRuntime(47)).toBe(fill(t('library.runtime.minutes'), { minutes: '47' }))
    expect(formatRuntime(104)).toBe(fill(t('library.runtime.hours'), { hours: '1', minutes: '44' }))
  })

  it('names the best quality held and counts the others', () => {
    const name = (id: string) => id.toUpperCase()

    expect(qualityText({ qualities: [{ quality: 'webdl-1080p', units: 8 }, { quality: 'hdtv-720p', units: 2 }] }, name)).toBe('WEBDL-1080P +1')
    expect(qualityText({ qualities: [] }, name)).toBe('')
  })
})

describe('the state of a title at a glance', () => {
  it('reads empty, partial and complete from what came out and what is held', () => {
    expect(titleState({ released: 23, held: 0 })).toBe('empty')
    expect(titleState({ released: 148, held: 142 })).toBe('partial')
    expect(titleState({ released: 8, held: 8 })).toBe('complete')
  })

  it('is upcoming while nothing came out, whatever is held', () => {
    expect(titleState({ released: 0, held: 0 })).toBe('upcoming')
  })

  it('counts the downloads of each media in the queue', () => {
    const counts = downloadsByMedia([{ mediaId: 17 }, { mediaId: 414 }, { mediaId: 414 }])

    expect(counts.get(17)).toBe(1)
    expect(counts.get(414)).toBe(2)
    expect(counts.has(422)).toBe(false)
  })

  it('tells an ended or canceled series from one that goes on', () => {
    expect(seriesOver('ended')).toBe(true)
    expect(seriesOver('canceled')).toBe(true)
    expect(seriesOver('continuing')).toBe(false)
    expect(seriesOver(undefined)).toBe(false)
  })

  it('keeps the state chip on and the cutoff arrow off unless told otherwise', () => {
    expect(DEFAULT_DISPLAY.posterState).toBe(true)
    expect(DEFAULT_DISPLAY.cutoffMark).toBe(false)
    expect(DEFAULT_DISPLAY.legend).toBe(true)
    expect(readDisplay(JSON.stringify({ cutoffMark: true, legend: false }))).toMatchObject({ cutoffMark: true, legend: false, posterState: true })
  })
})
