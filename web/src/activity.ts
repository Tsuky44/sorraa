import type { ActivityCriteria, ActivityTab, Event, EventKind, GrabStatus } from './api/client'

/** Where criteria of the activity apply: a tab of the activity, or the history of one media (ADR 0045). */
export type ActivityScope = ActivityTab | 'media'

/** The kinds of event the history lists, in the order a person reads them. */
export const EVENT_KINDS = [
  'grabbed',
  'imported',
  'upgraded',
  'download_failed',
  'download_stuck',
  'import_failed',
  'searched',
  'renamed',
  'deleted',
] as const satisfies readonly EventKind[]

/**
 * The statuses of the grabs of the queue: what is not in the library yet and not given up, downloaded ones whose
 * import waits or failed included (ADR 0054); and of the ended grabs, the rest.
 */
export const QUEUE_STATUSES = ['sent', 'queued', 'downloading', 'paused', 'stalled', 'completed', 'import_failed'] as const satisfies readonly GrabStatus[]
export const ENDED_STATUSES = ['imported', 'unneeded', 'failed', 'missing'] as const satisfies readonly GrabStatus[]

/** The grabs that can be followed again: those that failed or went missing, whose download may still be in its client. */
export function followable<G extends { id: number; status: GrabStatus }>(grabs: readonly G[]): number[] {
  return grabs.filter(grab => grab.status === 'failed' || grab.status === 'missing').map(grab => grab.id)
}

/** How long a grab stays stalled, without a break, before it is stuck (ADR 0066). */
export const STUCK_AFTER_MS = 24 * 3600 * 1000

/** The grabs whose search can be relaunched: those stalled for STUCK_AFTER_MS at now. */
export function relaunchable<G extends { id: number; status: GrabStatus; statusSince?: string }>(grabs: readonly G[], now: number): number[] {
  return grabs
    .filter(grab => grab.status === 'stalled' && grab.statusSince !== undefined && now - Date.parse(grab.statusSince) >= STUCK_AFTER_MS)
    .map(grab => grab.id)
}

const LIST_KEYS = ['kind', 'status', 'indexer', 'downloadClient'] as const
type ListKey = (typeof LIST_KEYS)[number]

/** The criteria in the order the address writes them. */
export const ACTIVITY_KEYS = ['q', 'kind', 'status', 'mediaKind', 'indexer', 'downloadClient', 'since', 'until', 'withinDays'] as const
export type ActivityKey = (typeof ACTIVITY_KEYS)[number]

/** What the criteria of a scope may hold: the queue has no kind of event, the history no status, and so on. */
const SCOPE_KEYS: Record<ActivityScope, readonly ActivityKey[]> = {
  history: ['q', 'kind', 'mediaKind', 'indexer', 'downloadClient', 'since', 'until', 'withinDays'],
  media: ['q', 'kind', 'indexer', 'downloadClient', 'since', 'until', 'withinDays'],
  queue: ['q', 'status', 'mediaKind', 'indexer', 'downloadClient', 'since', 'until', 'withinDays'],
  ended: ['q', 'status', 'mediaKind', 'indexer', 'downloadClient', 'since', 'until', 'withinDays'],
  blocklist: ['q', 'mediaKind', 'indexer', 'since', 'until', 'withinDays'],
}

/** Whether a scope knows a criterion. */
export function hasCriterion(scope: ActivityScope, key: ActivityKey): boolean {
  return SCOPE_KEYS[scope].includes(key)
}

const isKind = (value: string): value is EventKind => (EVENT_KINDS as readonly string[]).includes(value)
const isStatus = (value: string): value is GrabStatus => ([...QUEUE_STATUSES, ...ENDED_STATUSES] as readonly string[]).includes(value)

/** The criteria the address holds for a scope, or every one it holds for none; what makes no sense is left out. */
export function activityFromParams(params: URLSearchParams, scope?: ActivityScope): ActivityCriteria {
  const criteria: ActivityCriteria = {}
  const q = params.get('q')?.trim()
  if (q) criteria.q = q
  const kinds = params.getAll('kind').filter(isKind)
  if (kinds.length > 0) criteria.kind = kinds
  const statuses = params.getAll('status').filter(isStatus)
  if (statuses.length > 0) criteria.status = statuses
  const mediaKind = params.get('mediaKind')
  if (mediaKind === 'movie' || mediaKind === 'series') criteria.mediaKind = mediaKind
  for (const key of ['indexer', 'downloadClient'] as const) {
    const names = params.getAll(key).filter(name => name !== '')
    if (names.length > 0) criteria[key] = names
  }
  for (const key of ['since', 'until'] as const) {
    const value = params.get(key)
    if (value !== null && value !== '' && !Number.isNaN(new Date(value).getTime())) criteria[key] = value
  }
  const days = Number(params.get('withinDays') ?? '')
  if (Number.isInteger(days) && days >= 1 && days <= 36500) criteria.withinDays = days
  if (scope === undefined) return criteria

  return Object.fromEntries(Object.entries(criteria).filter(([key]) => hasCriterion(scope, key as ActivityKey))) as ActivityCriteria
}

/** Writes criteria in the address in place of those it had; the other parameters (the tab) stay. */
export function writeActivity(params: URLSearchParams, criteria: ActivityCriteria): URLSearchParams {
  const next = new URLSearchParams(params)
  for (const key of ACTIVITY_KEYS) next.delete(key)
  for (const key of ACTIVITY_KEYS) {
    const value = criteria[key]
    if (value === undefined || value === '') continue
    if (Array.isArray(value)) {
      for (const item of value) next.append(key, String(item))
    } else {
      next.set(key, String(value))
    }
  }

  return next
}

/** The criteria without their empty parts: two criteria that keep the same rows read alike. */
export function normalizeActivity(criteria: ActivityCriteria): ActivityCriteria {
  return activityFromParams(writeActivity(new URLSearchParams(), criteria))
}

export function sameActivity(a: ActivityCriteria, b: ActivityCriteria): boolean {
  const sorted = (criteria: ActivityCriteria) => {
    const normal = normalizeActivity(criteria) as Record<string, unknown>
    for (const key of LIST_KEYS) {
      const list = normal[key]
      if (Array.isArray(list)) normal[key] = [...list].map(String).sort()
    }

    return JSON.stringify(Object.keys(normal).sort().map(key => [key, normal[key]]))
  }

  return sorted(a) === sorted(b)
}

/** The criteria with one value of a list taken out, or added when absent. */
export function toggleActivityValue(criteria: ActivityCriteria, key: ListKey, value: string): ActivityCriteria {
  const list = (criteria[key] ?? []) as string[]
  const next = list.includes(value) ? list.filter(item => item !== value) : [...list, value]

  return { ...criteria, [key]: next.length > 0 ? next : undefined }
}

/** The criteria without some of them. */
export function withoutActivity(criteria: ActivityCriteria, ...keys: ActivityKey[]): ActivityCriteria {
  return Object.fromEntries(Object.entries(criteria).filter(([key]) => !(keys as string[]).includes(key))) as ActivityCriteria
}

/** A shortcut of a tab: the values of its list criterion it stands for, none for all. */
export interface Segment {
  id: string
  values: readonly string[]
}

export const HISTORY_SEGMENTS: readonly Segment[] = [
  { id: 'all', values: [] },
  { id: 'grabs', values: ['grabbed'] },
  { id: 'imports', values: ['imported', 'upgraded'] },
  { id: 'failures', values: ['download_failed', 'import_failed'] },
  { id: 'renames', values: ['renamed'] },
  { id: 'removals', values: ['deleted'] },
]

/** The stages of the queue, the closest to the library first, as its list groups them (ADR 0054). */
export const QUEUE_SEGMENTS: readonly Segment[] = [
  { id: 'all', values: [] },
  { id: 'import', values: ['completed'] },
  { id: 'import_failed', values: ['import_failed'] },
  { id: 'downloading', values: ['downloading'] },
  { id: 'waiting', values: ['sent', 'queued'] },
  { id: 'stalled', values: ['stalled', 'paused'] },
]

export const ENDED_SEGMENTS: readonly Segment[] = [
  { id: 'all', values: [] },
  { id: 'imported', values: ['imported'] },
  { id: 'unneeded', values: ['unneeded'] },
  { id: 'failed', values: ['failed'] },
  { id: 'missing', values: ['missing'] },
]

/** The segment the values of a list criterion are, whatever their order; none when no segment names them. */
export function segmentOf(segments: readonly Segment[], values: readonly string[] | undefined): string | undefined {
  const asked = [...(values ?? [])].sort().join(' ')

  return segments.find(segment => [...segment.values].sort().join(' ') === asked)?.id
}

/** How many rows a segment keeps, from the counts of the first page; "all" adds up every value. */
export function segmentCount(segments: readonly Segment[], id: string, counts: Readonly<Record<string, number>>): number {
  const segment = segments.find(item => item.id === id)
  if (segment === undefined) return 0
  const values = segment.values.length === 0 ? Object.keys(counts) : segment.values

  return values.reduce((sum, value) => sum + (counts[value] ?? 0), 0)
}

/** How many criteria of the panel are set: the search has its own field, and the list a segment names its own control. */
export function countActivity(criteria: ActivityCriteria, segments: readonly Segment[], segmentKey: 'kind' | 'status' | undefined): number {
  const normal = normalizeActivity(criteria)
  let count = 0
  for (const key of ['kind', 'status', 'mediaKind', 'indexer', 'downloadClient'] as const) {
    if (normal[key] === undefined) continue
    if (key === segmentKey && segmentOf(segments, normal[key] as string[]) !== undefined) continue
    count++
  }
  // The period counts once, whatever bounds it has.
  if (normal.since !== undefined || normal.until !== undefined || normal.withinDays !== undefined) count++

  return count
}

/** The periods of the panel: the last day, week or month, or two dates. */
export const PERIODS = ['any', 'day', 'week', 'month', 'range'] as const
export type Period = (typeof PERIODS)[number]

const PERIOD_DAYS: Partial<Record<Period, number>> = { day: 1, week: 7, month: 30 }

export function periodOf(criteria: ActivityCriteria): Period {
  const named = PERIODS.find(period => PERIOD_DAYS[period] !== undefined && PERIOD_DAYS[period] === criteria.withinDays)
  if (named !== undefined) return named
  if (criteria.since !== undefined || criteria.until !== undefined || criteria.withinDays !== undefined) return 'range'

  return 'any'
}

/** The criteria with another period: the last days in place of the dates, or the dates without the last days. */
export function withPeriod(criteria: ActivityCriteria, period: Period): ActivityCriteria {
  if (period === 'range') return withoutActivity(criteria, 'withinDays')
  const rest = withoutActivity(criteria, 'since', 'until', 'withinDays')
  const days = PERIOD_DAYS[period]

  return days === undefined ? rest : { ...rest, withinDays: days }
}

/** A row of the history: one event, or a burst of events folded in one. */
export type HistoryRow = { event: Event } | { burst: Event[] }

/** How many events of a kind in the same minute make a burst. */
export const BURST_SIZE = 5

/**
 * The events as rows: events that follow one another with the same kind in
 * the same minute fold into one row when they are BURST_SIZE or more
 * (ADR 0045), such as the downloads given up on at once.
 */
export function foldBursts(events: readonly Event[], size = BURST_SIZE): HistoryRow[] {
  const rows: HistoryRow[] = []
  const minute = (event: Event) => Math.floor(new Date(event.at).getTime() / 60000)
  let run: Event[] = []
  const flush = () => {
    if (run.length >= size) rows.push({ burst: run })
    else rows.push(...run.map(event => ({ event })))
    run = []
  }
  for (const event of events) {
    const first = run[0]
    if (first !== undefined && (first.kind !== event.kind || minute(first) !== minute(event))) flush()
    run.push(event)
  }
  flush()

  return rows
}

/** A text cut where the search is found, whatever the case, to show where. */
export function highlightParts(text: string, search: string): { text: string; found: boolean }[] {
  const needle = search.trim().toLowerCase()
  const haystack = text.toLowerCase()
  // A letter whose lower case is longer would shift the cuts: shown whole.
  if (needle === '' || haystack.length !== text.length) return [{ text, found: false }]
  const parts: { text: string; found: boolean }[] = []
  let from = 0
  for (let at = haystack.indexOf(needle); at >= 0; at = haystack.indexOf(needle, from)) {
    if (at > from) parts.push({ text: text.slice(from, at), found: false })
    parts.push({ text: text.slice(at, at + needle.length), found: true })
    from = at + needle.length
  }
  if (from < text.length) parts.push({ text: text.slice(from), found: false })

  return parts
}
