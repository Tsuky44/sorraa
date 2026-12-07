import type { FoundRelease, Unit } from './api/client'
import type { Season } from './library'

const UNITS = ['B', 'KB', 'MB', 'GB', 'TB'] as const

/** A size in bytes as people read it: 1.5 GB. Nothing for a size the indexer did not give. */
export function formatSize(bytes: number): string {
  if (bytes <= 0) return ''

  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < UNITS.length - 1) {
    value /= 1024
    unit += 1
  }

  return `${value >= 100 || unit === 0 ? Math.round(value) : value.toFixed(1)} ${UNITS[unit]}`
}

/** S01E02, or S01 for a season; an episode is numbered in the episode group its series follows. */
export function unitCode(unit: Unit): string {
  const two = (n: number | undefined) => String(n ?? 0).padStart(2, '0')

  return unit.kind === 'episode'
    ? `S${two(unit.groupSeasonNumber ?? unit.seasonNumber)}E${two(unit.groupEpisodeNumber ?? unit.episodeNumber)}`
    : `S${two(unit.seasonNumber)}`
}

/** One thing a search can be for: a unit of the media, or all of it. */
export interface SearchChoice {
  /** The id of the unit; undefined for the whole media. */
  unitId: number | undefined
  /** The season and, for an episode, its number and title. */
  label: string
}

/** What can be searched in a series: each season, then each of its episodes. */
export function searchChoices(seasons: readonly Season[]): SearchChoice[] {
  return seasons.flatMap(season => [
    { unitId: season.unit.id, label: `${unitCode(season.unit)} · ${season.unit.title}` },
    ...season.episodes.map(episode => ({ unitId: episode.id, label: `${unitCode(episode)} · ${episode.title}` })),
  ])
}

/** A share between 0 and 1 as a whole percentage. */
export function percent(share: number): string {
  return `${Math.floor(Math.min(Math.max(share, 0), 1) * 100)} %`
}

/** A number of seconds as people read it: 45 s, 12 min, 3 h 05. */
export function formatDuration(seconds: number): string {
  if (seconds < 60) return `${Math.max(Math.round(seconds), 0)} s`
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${minutes} min`

  return `${Math.floor(minutes / 60)} h ${String(minutes % 60).padStart(2, '0')}`
}

/** What the releases of a search can be ordered by; `best` is the order the server prefers them in. */
export type ReleaseSort = 'best' | 'name' | 'quality' | 'score' | 'size' | 'peers' | 'age' | 'indexer'

export interface ReleaseOrder {
  by: ReleaseSort
  descending: boolean
}

/** The order of a search that was just made: the release to prefer first. */
export const BEST_FIRST: ReleaseOrder = { by: 'best', descending: false }

/** The columns that read best with the largest value on top. */
const LARGEST_FIRST: ReadonlySet<ReleaseSort> = new Set(['score', 'size', 'peers'])

/** The order after a column was chosen: the other way round the second time. */
export function nextOrder(current: ReleaseOrder, by: ReleaseSort): ReleaseOrder {
  return current.by === by ? { by, descending: !current.descending } : { by, descending: LARGEST_FIRST.has(by) }
}

/**
 * What a release is compared on in a column; undefined for what it does not say.
 * `qualities` lists the identifiers of the qualities, the best first.
 */
function sortValue(found: FoundRelease, by: ReleaseSort, qualities: readonly string[]): number | string | undefined {
  switch (by) {
    case 'name':
      return found.name.toLowerCase()
    case 'indexer':
      return found.indexer.toLowerCase()
    case 'quality': {
      const place = qualities.indexOf(found.decision.quality)

      return place < 0 ? undefined : place
    }
    case 'score':
      return found.decision.formatScore
    case 'size':
      return found.size > 0 ? found.size : undefined
    case 'peers':
      return found.seeders
    case 'age': {
      const published = found.publishedAt === undefined ? Number.NaN : Date.parse(found.publishedAt)

      // The youngest first: the latest date is the smallest age.
      return Number.isNaN(published) ? undefined : -published
    }
    case 'best':
      return undefined
  }
}

/**
 * The releases in the order asked. Those that do not say what they are ordered
 * by come last either way, and equal ones stay in the order of the server.
 */
export function sortReleases(releases: readonly FoundRelease[], order: ReleaseOrder, qualities: readonly string[]): FoundRelease[] {
  if (order.by === 'best') return order.descending ? [...releases].reverse() : [...releases]

  const way = order.descending ? -1 : 1

  return releases
    .map((found, place) => ({ found, place, value: sortValue(found, order.by, qualities) }))
    .sort((a, b) => {
      if (a.value === undefined || b.value === undefined) {
        return a.value === b.value ? a.place - b.place : a.value === undefined ? 1 : -1
      }
      if (a.value === b.value) return a.place - b.place

      return (a.value < b.value ? -1 : 1) * way
    })
    .map(entry => entry.found)
}

/** The releases whose name or indexer holds every word of text, and, when asked, only the accepted ones. */
export function filterReleases(releases: readonly FoundRelease[], text: string, acceptedOnly: boolean): FoundRelease[] {
  const words = text
    .toLowerCase()
    .split(/\s+/)
    .filter(word => word !== '')

  return releases.filter(found => {
    if (acceptedOnly && !found.decision.accepted) return false
    const where = `${found.name} ${found.indexer}`.toLowerCase()

    return words.every(word => where.includes(word))
  })
}

/** How long ago something was published, in the unit that reads best; undefined without a date. */
export function ageOf(publishedAt: string | undefined, now: Date): { count: number; unit: 'minutes' | 'hours' | 'days' } | undefined {
  const published = publishedAt === undefined ? Number.NaN : Date.parse(publishedAt)
  if (Number.isNaN(published)) return undefined

  const minutes = Math.max(Math.floor((now.getTime() - published) / 60000), 0)
  if (minutes < 60) return { count: minutes, unit: 'minutes' }
  if (minutes < 60 * 48) return { count: Math.floor(minutes / 60), unit: 'hours' }

  return { count: Math.floor(minutes / (60 * 24)), unit: 'days' }
}
