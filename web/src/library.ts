import type { MetadataChange, Unit } from './api/client'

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

/** How many seasons and episodes a series has, specials (season 0) aside. */
export function countUnits(units: readonly Unit[]): { seasons: number; episodes: number } {
  const regular = units.filter(unit => unit.seasonNumber !== 0)

  return {
    seasons: regular.filter(unit => unit.kind === 'season').length,
    episodes: regular.filter(unit => unit.kind === 'episode').length,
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
