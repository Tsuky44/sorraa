import type { Grab, LibraryCriteria, LibraryItem, LibrarySort, LibraryState, MediaSummary, MetadataChange, SortOrder, Unit } from './api/client'
import { fill } from './decision'
import { language, t } from './i18n'

/** Every query on the content of the library starts with this key. */
export const LIBRARY = ['media'] as const

/** A season of a series with its episodes, in the order the API lists them. */
export interface Season {
  unit: Unit
  episodes: Unit[]
}

/** Groups the units of a series by season. Units of a film give no season. */
export function seasonsOf(units: readonly Unit[]): Season[] {
  const seasons = new Map<number, Season>()
  for (const unit of units) {
    if (unit.kind === 'season' && unit.seasonNumber !== undefined) {
      seasons.set(unit.seasonNumber, { unit, episodes: [] })
    }
  }
  for (const unit of units) {
    if (unit.kind === 'episode' && unit.seasonNumber !== undefined) {
      seasons.get(unit.seasonNumber)?.episodes.push(unit)
    }
  }

  return [...seasons.values()]
}

/**
 * A season as the series is numbered and shelved: by the episode group it
 * follows when it follows one, as the names of its files are (ADR 0038).
 */
export interface ShownSeason {
  number: number
  /**
   * The season of the aired order this one is, when it is exactly that one:
   * it carries the monitoring, the search and the reason of the season.
   * Undefined for a season the group cuts out of the aired ones.
   */
  unit: Unit | undefined
  episodes: Unit[]
}

/** The season an episode is shown under: its season in the episode group, else its aired one. */
export function shownSeasonNumber(unit: Unit): number {
  return unit.groupSeasonNumber ?? unit.seasonNumber ?? 0
}

/** The number an episode is shown with: its number in the episode group, else its aired one. */
export function shownEpisodeNumber(unit: Unit): number {
  return unit.groupEpisodeNumber ?? unit.episodeNumber ?? 0
}

/**
 * Groups the episodes of a series by the season it is shown under, in the
 * order it follows. In the aired order these are the seasons of the series.
 */
export function shownSeasonsOf(units: readonly Unit[]): ShownSeason[] {
  const aired = seasonsOf(units)
  const episodes = units.filter(unit => unit.kind === 'episode')
  if (!episodes.some(unit => unit.groupSeasonNumber !== undefined)) {
    return aired.map(season => ({ number: season.unit.seasonNumber ?? 0, unit: season.unit, episodes: season.episodes }))
  }

  const shown = new Map<number, Unit[]>()
  for (const episode of episodes) {
    const number = shownSeasonNumber(episode)
    shown.set(number, [...(shown.get(number) ?? []), episode])
  }
  const seasons: ShownSeason[] = [...shown].map(([number, list]) => {
    const airedNumbers = new Set(list.map(episode => episode.seasonNumber))
    const whole = aired.find(
      season =>
        airedNumbers.size === 1 &&
        airedNumbers.has(season.unit.seasonNumber) &&
        season.episodes.every(episode => shownSeasonNumber(episode) === number),
    )

    return { number, unit: whole?.unit, episodes: list.sort((a, b) => shownEpisodeNumber(a) - shownEpisodeNumber(b)) }
  })
  // A season with no episode yet keeps its place when no shown season has its number.
  for (const season of aired) {
    const number = season.unit.seasonNumber ?? 0
    if (season.episodes.length === 0 && !shown.has(number)) {
      seasons.push({ number, unit: season.unit, episodes: [] })
    }
  }

  return seasons.sort((a, b) => a.number - b.number)
}

/** How many seasons and episodes a series has, specials (season 0) aside, seasons as they are shown. */
export function countUnits(units: readonly Unit[]): { seasons: number; episodes: number } {
  return {
    seasons: shownSeasonsOf(units).filter(season => season.number !== 0).length,
    episodes: units.filter(unit => unit.kind === 'episode' && unit.seasonNumber !== 0).length,
  }
}

/** What a refresh of the metadata found, counted by kind of change. */
export interface ChangeCounts {
  /** The title, year, overview or poster of the media changed. */
  details: boolean
  added: number
  renamed: number
  dates: number
}

export function countChanges(changes: readonly MetadataChange[]): ChangeCounts {
  const count = (kind: MetadataChange['kind']) => changes.filter(change => change.kind === kind).length

  return {
    details: count('details_updated') > 0,
    added: count('unit_added'),
    renamed: count('unit_renamed'),
    dates: count('release_date_changed'),
  }
}

/** How much of a media is on disk: the film or the aired episodes that have a file, out of those that came out. Specials aside. */
export function availability(units: readonly Unit[]): { held: number; aired: number } {
  const aired = units.filter(
    unit => unit.kind !== 'season' && unit.seasonNumber !== 0 && unit.status !== undefined && unit.status !== 'upcoming',
  )

  return { held: aired.filter(unit => unit.status === 'downloaded' || unit.status === 'upgradable').length, aired: aired.length }
}

/* ───────────── Browsing the library: criteria, sort, display (ADR 0040). ───────────── */

export const LIBRARY_STATES = ['complete', 'incomplete', 'no_file', 'upcoming', 'cutoff_unmet'] as const satisfies readonly LibraryState[]
export const LIBRARY_SORTS = [
  'title',
  'year',
  'added',
  'size',
  'progress',
  'quality',
  'runtime',
  'last_release',
  'next_release',
] as const satisfies readonly LibrarySort[]

/** The criteria a list holds several values of. */
const LIST_KEYS = ['state', 'qualityProfileId', 'quality', 'rootFolderId', 'originalLanguage', 'audioLanguage'] as const
/** The criteria that are a number. */
const NUMBER_KEYS = ['sizeMin', 'sizeMax', 'yearFrom', 'yearTo', 'addedWithinDays', 'runtimeMin', 'runtimeMax'] as const
/** The criteria that are a moment. */
const TIME_KEYS = ['addedFrom', 'addedTo'] as const

/** Every criterion, under the name of its parameter in the API and in the address of the page. */
export const CRITERIA_KEYS = ['kind', 'q', 'monitored', ...LIST_KEYS, ...NUMBER_KEYS, ...TIME_KEYS] as const
export type CriterionKey = (typeof CRITERIA_KEYS)[number]

function isState(value: string): value is LibraryState {
  return (LIBRARY_STATES as readonly string[]).includes(value)
}

/** The criteria the address of the library carries; what does not read is left out. */
export function criteriaFromParams(params: URLSearchParams): LibraryCriteria {
  const criteria: LibraryCriteria = {}
  const kind = params.get('kind')
  if (kind === 'movie' || kind === 'series') criteria.kind = kind
  const q = params.get('q')?.trim()
  if (q) criteria.q = q
  const monitored = params.get('monitored')
  if (monitored === 'true' || monitored === 'false') criteria.monitored = monitored === 'true'

  const states = params.getAll('state').filter(isState)
  if (states.length > 0) criteria.state = states
  for (const key of ['qualityProfileId', 'rootFolderId'] as const) {
    const ids = params
      .getAll(key)
      .map(Number)
      .filter(id => Number.isInteger(id) && id > 0)
    if (ids.length > 0) criteria[key] = ids
  }
  for (const key of ['quality', 'originalLanguage', 'audioLanguage'] as const) {
    const values = params.getAll(key).filter(value => value !== '')
    if (values.length > 0) criteria[key] = values
  }
  for (const key of NUMBER_KEYS) {
    const text = params.get(key)
    const value = text === null || text === '' ? NaN : Number(text)
    if (Number.isFinite(value) && value >= 0) criteria[key] = Math.trunc(value)
  }
  for (const key of TIME_KEYS) {
    const value = params.get(key)
    if (value !== null && !Number.isNaN(new Date(value).getTime())) criteria[key] = value
  }

  return criteria
}

/** Writes criteria in the address of the library, in place of those it had; the other parameters stay. */
export function writeCriteria(params: URLSearchParams, criteria: LibraryCriteria): URLSearchParams {
  const next = new URLSearchParams(params)
  for (const key of CRITERIA_KEYS) next.delete(key)
  for (const key of CRITERIA_KEYS) {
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

/** The criteria without their empty parts, values of lists in order: two criteria that keep the same media read alike. */
export function normalizeCriteria(criteria: LibraryCriteria): LibraryCriteria {
  return criteriaFromParams(writeCriteria(new URLSearchParams(), criteria))
}

export function sameCriteria(a: LibraryCriteria, b: LibraryCriteria): boolean {
  const sorted = (criteria: LibraryCriteria) => {
    const normal = normalizeCriteria(criteria) as Record<string, unknown>
    for (const key of LIST_KEYS) {
      const list = normal[key]
      if (Array.isArray(list)) normal[key] = [...list].map(String).sort()
    }

    return JSON.stringify(Object.keys(normal).sort().map(key => [key, normal[key]]))
  }

  return sorted(a) === sorted(b)
}

/** How many criteria of the filter panel are set; the kind and the search have their own controls. */
export function countCriteria(criteria: LibraryCriteria): number {
  const normal = normalizeCriteria(criteria)
  let count = 0
  for (const key of CRITERIA_KEYS) {
    if (key !== 'kind' && key !== 'q' && normal[key] !== undefined) count++
  }
  // A range counts once.
  for (const [low, high] of [
    ['sizeMin', 'sizeMax'],
    ['yearFrom', 'yearTo'],
    ['runtimeMin', 'runtimeMax'],
    ['addedFrom', 'addedTo'],
  ] as const) {
    if (normal[low] !== undefined && normal[high] !== undefined) count--
  }

  return count
}

/** The criteria with one value of a list taken out, or added when absent. */
export function toggleValue<K extends (typeof LIST_KEYS)[number]>(
  criteria: LibraryCriteria,
  key: K,
  value: NonNullable<LibraryCriteria[K]>[number],
): LibraryCriteria {
  const list = (criteria[key] ?? []) as (typeof value)[]
  const next = list.includes(value) ? list.filter(item => item !== value) : [...list, value]

  return { ...criteria, [key]: next.length > 0 ? next : undefined }
}

/** The criteria without one of them, or without both bounds of a range. */
export function withoutCriterion(criteria: LibraryCriteria, ...keys: CriterionKey[]): LibraryCriteria {
  return Object.fromEntries(Object.entries(criteria).filter(([key]) => !(keys as string[]).includes(key))) as LibraryCriteria
}

/** How the library is ordered; the title, A to Z, unless asked otherwise. */
export interface LibraryOrder {
  sort: LibrarySort
  order: SortOrder
}

export const DEFAULT_ORDER: LibraryOrder = { sort: 'title', order: 'asc' }

export function orderFromParams(params: URLSearchParams, fallback: LibraryOrder): LibraryOrder {
  const sort = params.get('sort')
  const order = params.get('order')

  return {
    sort: (LIBRARY_SORTS as readonly string[]).includes(sort ?? '') ? (sort as LibrarySort) : fallback.sort,
    order: order === 'asc' || order === 'desc' ? order : fallback.order,
  }
}

/* What a view shows, kept on this device. */

export const VIEWS = ['posters', 'table', 'compact'] as const
export type LibraryView = (typeof VIEWS)[number]

/** What can be shown of a media beside its title. */
export const FACTS = [
  'kind',
  'year',
  'content',
  'series',
  'progress',
  'quality',
  'size',
  'profile',
  'rootFolder',
  'runtime',
  'language',
  'added',
  'nextRelease',
] as const
export type Fact = (typeof FACTS)[number]

/** The order a column of the table sorts the library in, for those that sort it. */
export const FACT_SORT: Partial<Record<Fact, LibrarySort>> = {
  year: 'year',
  progress: 'progress',
  quality: 'quality',
  size: 'size',
  runtime: 'runtime',
  added: 'added',
  nextRelease: 'next_release',
}

export const POSTER_SIZES = ['small', 'medium', 'large'] as const
export type PosterSize = (typeof POSTER_SIZES)[number]

export interface Column {
  fact: Fact
  shown: boolean
}

export interface LibraryDisplay {
  view: LibraryView
  order: LibraryOrder
  posterSize: PosterSize
  posterFlag: boolean
  posterBar: boolean
  posterTitle: boolean
  /** The chip that says the state of the title on its poster (ADR 0048). */
  posterState: boolean
  /** An arrow on the state of a title held below the cutoff of its profile, in every view. */
  cutoffMark: boolean
  /** What the signs of the state mean, at the foot of the library. */
  legend: boolean
  /** The facts under a poster, in the order of FACTS. */
  posterFacts: Fact[]
  /** The columns of the table after the title, in their order. */
  columns: Column[]
  compactPoster: boolean
  compactOverview: boolean
  compactFacts: Fact[]
}

const TABLE_COLUMNS: readonly Fact[] = ['kind', 'year', 'quality', 'profile', 'rootFolder', 'size', 'progress', 'runtime', 'language', 'added']

export const DEFAULT_DISPLAY: LibraryDisplay = {
  view: 'posters',
  order: DEFAULT_ORDER,
  posterSize: 'medium',
  posterFlag: true,
  posterBar: true,
  posterTitle: true,
  posterState: true,
  cutoffMark: false,
  legend: true,
  posterFacts: ['kind', 'year', 'progress', 'quality', 'size'],
  columns: [
    ...TABLE_COLUMNS.map(fact => ({ fact, shown: true })),
    ...FACTS.filter(fact => !TABLE_COLUMNS.includes(fact)).map(fact => ({ fact, shown: false })),
  ],
  compactPoster: true,
  compactOverview: true,
  compactFacts: ['kind', 'year', 'quality', 'size', 'profile', 'progress'],
}

const DISPLAY_KEY = 'sorraa.library.display'

function isFact(value: unknown): value is Fact {
  return (FACTS as readonly unknown[]).includes(value)
}

function facts(value: unknown, fallback: Fact[]): Fact[] {
  if (!Array.isArray(value)) return fallback
  const kept = value.filter(isFact)

  return FACTS.filter(fact => kept.includes(fact))
}

/** The columns stored, every fact once: those stored in their order, then the others hidden. */
function columns(value: unknown): Column[] {
  if (!Array.isArray(value)) return DEFAULT_DISPLAY.columns
  const seen = new Set<Fact>()
  const out: Column[] = []
  for (const item of value) {
    const fact: unknown = (item as { fact?: unknown } | null)?.fact
    if (isFact(fact) && !seen.has(fact)) {
      seen.add(fact)
      out.push({ fact, shown: (item as { shown?: unknown }).shown === true })
    }
  }
  for (const fact of FACTS) if (!seen.has(fact)) out.push({ fact, shown: false })

  return out
}

/** Reads what a device stored, keeping the defaults for what it lacks or does not read. */
export function readDisplay(stored: string | null): LibraryDisplay {
  let raw: Record<string, unknown> = {}
  try {
    const parsed: unknown = stored === null ? {} : JSON.parse(stored)
    if (parsed !== null && typeof parsed === 'object') raw = parsed as Record<string, unknown>
  } catch {
    // An unreadable value is as good as none.
  }
  const flag = (key: keyof LibraryDisplay) => (typeof raw[key] === 'boolean' ? (raw[key] as boolean) : (DEFAULT_DISPLAY[key] as boolean))
  const order = (raw.order ?? {}) as Partial<LibraryOrder>

  return {
    view: (VIEWS as readonly unknown[]).includes(raw.view) ? (raw.view as LibraryView) : DEFAULT_DISPLAY.view,
    order: {
      sort: (LIBRARY_SORTS as readonly unknown[]).includes(order.sort) ? (order.sort as LibrarySort) : DEFAULT_ORDER.sort,
      order: order.order === 'desc' ? 'desc' : 'asc',
    },
    posterSize: (POSTER_SIZES as readonly unknown[]).includes(raw.posterSize) ? (raw.posterSize as PosterSize) : DEFAULT_DISPLAY.posterSize,
    posterFlag: flag('posterFlag'),
    posterBar: flag('posterBar'),
    posterTitle: flag('posterTitle'),
    posterState: flag('posterState'),
    cutoffMark: flag('cutoffMark'),
    legend: flag('legend'),
    posterFacts: facts(raw.posterFacts, DEFAULT_DISPLAY.posterFacts),
    columns: columns(raw.columns),
    compactPoster: flag('compactPoster'),
    compactOverview: flag('compactOverview'),
    compactFacts: facts(raw.compactFacts, DEFAULT_DISPLAY.compactFacts),
  }
}

export function loadDisplay(): LibraryDisplay {
  try {
    return readDisplay(localStorage.getItem(DISPLAY_KEY))
  } catch {
    // Storage can be blocked: the defaults then hold.
    return DEFAULT_DISPLAY
  }
}

export function saveDisplay(display: LibraryDisplay): void {
  try {
    localStorage.setItem(DISPLAY_KEY, JSON.stringify(display))
  } catch {
    // Not kept: the choice still holds until the page is closed.
  }
}

/** The columns with the one at index moved by delta places, when it can move. */
export function moveColumn(list: readonly Column[], index: number, delta: -1 | 1): Column[] {
  const target = index + delta
  if (index < 0 || index >= list.length || target < 0 || target >= list.length) return [...list]
  const next = [...list]
  const [moved] = next.splice(index, 1)
  if (moved !== undefined) next.splice(target, 0, moved)

  return next
}

/** The facts with one of them added or taken out, in the order of FACTS. */
export function toggleFact(list: readonly Fact[], fact: Fact): Fact[] {
  const kept = list.includes(fact) ? list.filter(item => item !== fact) : [...list, fact]

  return FACTS.filter(item => kept.includes(item))
}

/* Writing what a summary says. */

const sizeUnits = ['library.size.b', 'library.size.kb', 'library.size.mb', 'library.size.gb', 'library.size.tb'] as const

/** A number of bytes as people read it: 397 Go, 7,0 Go, 512 Mo. */
export function formatSize(bytes: number): string {
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < sizeUnits.length - 1) {
    value /= 1024
    unit++
  }
  const digits = unit > 0 && value < 10 ? 1 : 0
  const number = new Intl.NumberFormat(language, { minimumFractionDigits: digits, maximumFractionDigits: digits }).format(value)

  return `${number} ${t(sizeUnits[unit] ?? 'library.size.tb')}`
}

/** A runtime in minutes as people read it: 47 min, 1 h 44. */
export function formatRuntime(minutes: number): string {
  if (minutes < 60) return fill(t('library.runtime.minutes'), { minutes: String(minutes) })

  return fill(t('library.runtime.hours'), { hours: String(Math.floor(minutes / 60)), minutes: String(minutes % 60).padStart(2, '0') })
}

/** The best quality held, with how many others there are: "WEB-DL 1080p +2". Empty when nothing is held. */
export function qualityText(summary: Pick<MediaSummary, 'qualities'>, nameOf: (id: string) => string): string {
  const [best, ...others] = summary.qualities
  if (best === undefined) return ''

  return others.length > 0 ? `${nameOf(best.quality)} +${others.length}` : nameOf(best.quality)
}

/* The state of a title at a glance (ADR 0048). */

/** Where a title stands: all of what came out on disk, part of it, none of it, or nothing out yet. */
export type TitleState = 'complete' | 'partial' | 'empty' | 'upcoming'

/** The state of a title from its summary, specials aside, by the rule of the progress bar. */
export function titleState(summary: Pick<MediaSummary, 'released' | 'held'>): TitleState {
  if (summary.released === 0) return 'upcoming'
  if (summary.held === 0) return 'empty'

  return summary.held < summary.released ? 'partial' : 'complete'
}

/** How many downloads the queue follows for each media. */
export function downloadsByMedia(queue: readonly Pick<Grab, 'mediaId'>[]): Map<number, number> {
  const counts = new Map<number, number>()
  for (const grab of queue) counts.set(grab.mediaId, (counts.get(grab.mediaId) ?? 0) + 1)

  return counts
}

/** Whether no new episode of a series is expected. */
export function seriesOver(status: LibraryItem['seriesStatus']): status is 'ended' | 'canceled' {
  return status === 'ended' || status === 'canceled'
}
