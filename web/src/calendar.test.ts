import { describe, expect, it } from 'vitest'

import type { CalendarEntry } from './api/client'
import { addDays, byDay, entryLabel, weekStart } from './calendar'

const entry = (date: string, mediaTitle: string, extra: Partial<CalendarEntry> = {}): CalendarEntry => ({
  mediaId: 1,
  mediaTitle,
  mediaKind: 'movie',
  unitId: 1,
  unitKind: 'movie',
  date,
  monitored: true,
  status: 'upcoming',
  ...extra,
})

describe('addDays', () => {
  it('crosses months and years', () => {
    expect(addDays('2026-10-31', 1)).toBe('2026-11-01')
    expect(addDays('2027-01-01', -1)).toBe('2026-12-31')
    expect(addDays('2026-10-09', 28)).toBe('2026-11-06')
  })
})

describe('weekStart', () => {
  it('goes back to the Monday of the week', () => {
    expect(weekStart('2026-10-09')).toBe('2026-10-05')
    expect(weekStart('2026-10-05')).toBe('2026-10-05')
    expect(weekStart('2026-10-11')).toBe('2026-10-05')
  })
})

describe('byDay', () => {
  it('groups what comes out the same day, in the order given', () => {
    const days = byDay([entry('2026-10-09', 'A'), entry('2026-10-09', 'B'), entry('2026-10-12', 'C')])

    expect(days.map(day => [day.date, day.entries.map(e => e.mediaTitle)])).toEqual([
      ['2026-10-09', ['A', 'B']],
      ['2026-10-12', ['C']],
    ])
  })

  it('gives nothing for an empty calendar', () => {
    expect(byDay([])).toEqual([])
  })
})

describe('entryLabel', () => {
  it('names a film by its title, an episode by its series, number and title', () => {
    expect(entryLabel(entry('2026-10-09', 'The Matrix'))).toBe('The Matrix')
    const episode = { unitKind: 'episode', seasonNumber: 1, episodeNumber: 2 } as const
    expect(entryLabel(entry('2026-10-09', 'Breaking Bad', { ...episode, title: 'Second' }))).toBe('Breaking Bad · S01E02 · Second')
    expect(entryLabel(entry('2026-10-09', 'Breaking Bad', episode))).toBe('Breaking Bad · S01E02')
  })
})
