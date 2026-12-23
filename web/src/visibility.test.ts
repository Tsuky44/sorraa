import { describe as suite, expect, it } from 'vitest'

import type { HealthIssue, SystemHealth, WantedUnit } from './api/client'
import {
  NO_FILTERS,
  describe,
  filtersOf,
  healthTone,
  humanize,
  isFiltered,
  issueTitle,
  paramsOf,
  problemCount,
  queryOf,
  rejectionText,
  wantedLabel,
} from './visibility'

const issue = (severity: HealthIssue['severity'], code: HealthIssue['code'] = 'indexer_failing', subjectName?: string): HealthIssue => ({
  code,
  severity,
  since: '2026-10-09T10:00:00Z',
  ...(subjectName === undefined ? {} : { subjectName }),
})

const health = (...issues: HealthIssue[]): SystemHealth => ({
  status: issues.some(found => found.severity !== 'info') ? 'degraded' : 'healthy',
  issues,
})

suite('humanize', () => {
  it('writes a code out as words', () => {
    expect(humanize('format_score_too_low')).toBe('Format score too low')
    expect(humanize('later-reason')).toBe('Later reason')
  })

  it('keeps a code that is nothing but separators', () => {
    expect(humanize('__')).toBe('__')
  })
})

suite('describe', () => {
  it('translates a value the interface knows, filling in its values', () => {
    expect(describe('reject', 'wrong_title')).not.toBe('Wrong title')
    expect(describe('reject', 'cutoff_met', { quality: 'WEB 720p', cutoff: 'Bluray 1080p' })).toMatch(/WEB 720p/)
  })

  it('falls back to the code written out for a value it does not know', () => {
    expect(describe('reject', 'seeders_too_few')).toBe('Seeders too few')
    expect(describe('health.code', 'tracker_banned')).toBe('Tracker banned')
  })
})

suite('rejectionText', () => {
  const names = (id: string | undefined) => (id === 'bd1080' ? 'Bluray 1080p' : (id ?? ''))

  it('names the qualities and the score of a reason', () => {
    expect(rejectionText({ reason: 'cutoff_met', quality: 'bd1080', cutoff: 'bd1080' }, names)).toContain('Bluray 1080p')
    expect(rejectionText({ reason: 'format_score_too_low', score: -10, minimum: 0 }, names)).toMatch(/-10/)
  })

  it('fills in every value a reason gives', () => {
    const few = rejectionText({ reason: 'seeders_too_low', actual: 1, limit: 3 }, names)

    expect(few).toMatch(/1.*3/)
    expect(few).not.toMatch(/[{}]/)
  })

  it('shows a reason a later version of the engine adds', () => {
    // `Rejection.reason` is an enum for the types, and an open set for the server.
    const reason = { reason: 'delay_not_elapsed' } as unknown as Parameters<typeof rejectionText>[0]

    expect(rejectionText(reason, names)).toBe('Delay not elapsed')
  })
})

suite('health at a glance', () => {
  it('is calm without a verdict, or when healthy', () => {
    expect(healthTone(undefined)).toBe('ok')
    expect(healthTone(health())).toBe('ok')
    expect(problemCount(undefined)).toBe(0)
  })

  it('does not count information as a problem', () => {
    const informed = health(issue('info', 'files_orphaned'))

    expect(healthTone(informed)).toBe('ok')
    expect(problemCount(informed)).toBe(0)
  })

  it('is a warning until a problem is an error', () => {
    expect(healthTone(health(issue('warning'), issue('info')))).toBe('warning')
    expect(healthTone(health(issue('warning'), issue('error')))).toBe('error')
    expect(problemCount(health(issue('warning'), issue('error'), issue('info')))).toBe(2)
  })

  it('titles a problem with what it is about', () => {
    expect(issueTitle(issue('error', 'indexer_failing', 'Tracker'))).toMatch(/ · Tracker$/)
    expect(issueTitle(issue('error', 'indexer_failing'))).not.toContain('·')
  })
})

suite('wantedLabel', () => {
  const unit = (fields: Partial<WantedUnit>): WantedUnit => ({
    mediaId: 1,
    mediaTitle: 'Breaking Bad',
    mediaKind: 'series',
    unitId: 4,
    unitKind: 'episode',
    versionId: 1,
    versionName: 'Default',
    ...fields,
  })

  it('names a film by its title', () => {
    expect(wantedLabel(unit({ unitKind: 'movie', mediaTitle: 'The Matrix', mediaKind: 'movie' }))).toBe('The Matrix')
  })

  it('names an episode by its series, its number and its title', () => {
    expect(wantedLabel(unit({ seasonNumber: 1, episodeNumber: 2, title: 'Pilot' }))).toBe('Breaking Bad · S01E02 · Pilot')
    expect(wantedLabel(unit({ seasonNumber: 12, episodeNumber: 3 }))).toBe('Breaking Bad · S12E03')
  })
})

suite('filters of a wanted list', () => {
  it('are read from an address, ignoring what makes no sense', () => {
    const params = new URLSearchParams('kind=series&profile=3&from=2008-01-20&to=tomorrow&extra=1')

    expect(filtersOf(params)).toEqual({ kind: 'series', profile: '3', from: '2008-01-20', to: '' })
    expect(filtersOf(new URLSearchParams('kind=music&profile=0&from=2008-02-31x'))).toEqual(NO_FILTERS)
  })

  it('make the query of the server without the empty ones', () => {
    expect(queryOf(NO_FILTERS)).toEqual({})
    expect(queryOf({ kind: 'movie', profile: '3', from: '', to: '2010-01-01' })).toEqual({
      kind: 'movie',
      qualityProfileId: 3,
      to: '2010-01-01',
    })
  })

  it('make the parameters of an address without the empty ones', () => {
    expect(paramsOf({ kind: 'movie', profile: '', from: '', to: '' })).toEqual({ kind: 'movie' })
    expect(isFiltered(NO_FILTERS)).toBe(false)
    expect(isFiltered({ ...NO_FILTERS, from: '2008-01-20' })).toBe(true)
  })
})
