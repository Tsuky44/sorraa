import { describe, expect, it } from 'vitest'

import {
  HISTORY_SEGMENTS,
  ENDED_SEGMENTS,
  activityFromParams,
  countActivity,
  foldBursts,
  followable,
  relaunchable,
  highlightParts,
  periodOf,
  sameActivity,
  segmentCount,
  segmentOf,
  toggleActivityValue,
  withPeriod,
  writeActivity,
} from './activity'
import type { Event } from './api/client'

const event = (id: number, kind: Event['kind'], at: string, mediaTitle = 'Twisters'): Event => ({ id, mediaId: id, mediaTitle, kind, at })

describe('criteria of the activity in the address', () => {
  it('reads what the tab knows and leaves the rest', () => {
    const params = new URLSearchParams(
      'tab=history&q=+S03E236+&kind=download_failed&kind=import_failed&kind=lost&status=stalled&mediaKind=series&indexer=ALPHA&downloadClient=Qbittorrent&withinDays=7&since=nonsense',
    )
    expect(activityFromParams(params, 'history')).toEqual({
      q: 'S03E236',
      kind: ['download_failed', 'import_failed'],
      mediaKind: 'series',
      indexer: ['ALPHA'],
      downloadClient: ['Qbittorrent'],
      withinDays: 7,
    })
    // The queue has statuses, not kinds of event; the blocklist no client.
    expect(activityFromParams(params, 'queue')).toEqual({ q: 'S03E236', status: ['stalled'], mediaKind: 'series', indexer: ['ALPHA'], downloadClient: ['Qbittorrent'], withinDays: 7 })
    expect(activityFromParams(params, 'blocklist')).toEqual({ q: 'S03E236', mediaKind: 'series', indexer: ['ALPHA'], withinDays: 7 })
    // The history of one media has no kind of media.
    expect(activityFromParams(params, 'media').mediaKind).toBeUndefined()
  })

  it('writes the criteria in place of the old ones and keeps the tab', () => {
    const params = new URLSearchParams('tab=history&kind=grabbed&q=old')
    const written = writeActivity(params, { kind: ['download_failed', 'import_failed'], indexer: ['ALPHA'], since: '2026-11-26T00:00:00.000Z' })
    expect(written.toString()).toBe('tab=history&kind=download_failed&kind=import_failed&indexer=ALPHA&since=2026-11-26T00%3A00%3A00.000Z')
    expect(activityFromParams(written, 'history')).toEqual({ kind: ['download_failed', 'import_failed'], indexer: ['ALPHA'], since: '2026-11-26T00:00:00.000Z' })
  })

  it('compares criteria whatever the order of a list', () => {
    expect(sameActivity({ kind: ['import_failed', 'download_failed'], q: '' }, { kind: ['download_failed', 'import_failed'] })).toBe(true)
    expect(sameActivity({ indexer: ['ALPHA'] }, { indexer: ['BRAVO'] })).toBe(false)
  })

  it('counts what the panel holds, the segment and the search aside', () => {
    expect(countActivity({ q: 'x', kind: ['download_failed', 'import_failed'], indexer: ['ALPHA'] }, HISTORY_SEGMENTS, 'kind')).toBe(1)
    // A set of kinds no segment names counts as a criterion of the panel.
    expect(countActivity({ kind: ['searched'], indexer: ['ALPHA'] }, HISTORY_SEGMENTS, 'kind')).toBe(2)
    expect(countActivity({ since: '2026-11-01T00:00:00Z', until: '2026-11-26T00:00:00Z' }, HISTORY_SEGMENTS, 'kind')).toBe(1)
  })

  it('toggles one value of a list', () => {
    expect(toggleActivityValue({ indexer: ['ALPHA'] }, 'indexer', 'BRAVO')).toEqual({ indexer: ['ALPHA', 'BRAVO'] })
    expect(toggleActivityValue({ indexer: ['ALPHA'] }, 'indexer', 'ALPHA')).toEqual({ indexer: undefined })
  })
})

describe('segments', () => {
  it('name the kinds they stand for', () => {
    expect(segmentOf(HISTORY_SEGMENTS, undefined)).toBe('all')
    expect(segmentOf(HISTORY_SEGMENTS, ['import_failed', 'download_failed'])).toBe('failures')
    expect(segmentOf(HISTORY_SEGMENTS, ['searched'])).toBeUndefined()
    expect(segmentOf(ENDED_SEGMENTS, ['failed'])).toBe('failed')
  })

  it('add up the counts of their values', () => {
    const counts = { imported: 9007, upgraded: 3, download_failed: 136, import_failed: 6 }
    expect(segmentCount(HISTORY_SEGMENTS, 'imports', counts)).toBe(9010)
    expect(segmentCount(HISTORY_SEGMENTS, 'failures', counts)).toBe(142)
    expect(segmentCount(HISTORY_SEGMENTS, 'all', counts)).toBe(9152)
    expect(segmentCount(HISTORY_SEGMENTS, 'renames', counts)).toBe(0)
  })
})

describe('the period', () => {
  it('is the last days or a range', () => {
    expect(periodOf({})).toBe('any')
    expect(periodOf({ withinDays: 1 })).toBe('day')
    expect(periodOf({ withinDays: 30 })).toBe('month')
    expect(periodOf({ until: '2026-11-26T00:00:00Z' })).toBe('range')
    expect(withPeriod({ withinDays: 7, indexer: ['ALPHA'] }, 'any')).toEqual({ indexer: ['ALPHA'] })
    expect(withPeriod({ since: '2026-11-01T00:00:00Z' }, 'week')).toEqual({ withinDays: 7 })
  })
})

describe('bursts', () => {
  it('fold five events or more of a kind in the same minute', () => {
    const failures = Array.from({ length: 6 }, (_, i) => event(100 - i, 'download_failed', `2026-11-26T17:52:${String(39 - i).padStart(2, '0')}Z`))
    const rows = foldBursts([
      event(200, 'grabbed', '2026-11-26T18:06:30Z'),
      ...failures,
      event(50, 'download_failed', '2026-11-26T17:51:59Z'),
      event(40, 'import_failed', '2026-11-26T15:31:47Z'),
    ])
    expect(rows.map(row => ('burst' in row ? `burst ${row.burst.length}` : row.event.id))).toEqual([200, 'burst 6', 50, 40])
  })

  it('leave a short run as it is', () => {
    const rows = foldBursts([event(3, 'imported', '2026-11-26T14:40:31Z'), event(2, 'imported', '2026-11-26T14:40:32Z')])
    expect(rows.map(row => ('event' in row ? row.event.id : 0))).toEqual([3, 2])
  })
})

describe('the search in a text', () => {
  it('is found whatever the case, every time', () => {
    expect(highlightParts('Plus.belle.la.vie.S03E236.VOF.s03e236', 's03e236')).toEqual([
      { text: 'Plus.belle.la.vie.', found: false },
      { text: 'S03E236', found: true },
      { text: '.VOF.', found: false },
      { text: 's03e236', found: true },
    ])
    expect(highlightParts('Twisters', '')).toEqual([{ text: 'Twisters', found: false }])
    expect(highlightParts('a+b (c)', '+b (')).toEqual([
      { text: 'a', found: false },
      { text: '+b (', found: true },
      { text: 'c)', found: false },
    ])
  })
})

describe('followable', () => {
  it('keeps the grabs that failed or went missing', () => {
    const grabs = [
      { id: 1, status: 'failed' as const },
      { id: 2, status: 'imported' as const },
      { id: 3, status: 'missing' as const },
      { id: 4, status: 'downloading' as const },
    ]
    expect(followable(grabs)).toEqual([1, 3])
  })
})

describe('relaunchable', () => {
  it('keeps the grabs stalled for a day', () => {
    const now = Date.parse('2026-12-05T12:00:00Z')
    const grabs = [
      { id: 1, status: 'stalled' as const, statusSince: '2026-12-04T11:00:00Z' },
      { id: 2, status: 'stalled' as const, statusSince: '2026-12-05T00:00:00Z' },
      { id: 3, status: 'downloading' as const, statusSince: '2026-12-01T00:00:00Z' },
      { id: 4, status: 'stalled' as const },
    ]
    expect(relaunchable(grabs, now)).toEqual([1])
  })
})
