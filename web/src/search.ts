import type { Unit } from './api/client'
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

/** S01E02, or S01 for a season. */
export function unitCode(unit: Unit): string {
  const two = (n: number | undefined) => String(n ?? 0).padStart(2, '0')

  return unit.kind === 'episode' ? `S${two(unit.seasonNumber)}E${two(unit.episodeNumber)}` : `S${two(unit.seasonNumber)}`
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
