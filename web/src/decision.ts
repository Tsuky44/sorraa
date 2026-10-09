import type { ReleaseInfo } from './api/client'

/** Replaces each `{name}` of a text by its value; a name without a value stays. */
export function fill(text: string, values: Readonly<Record<string, string>>): string {
  return text.replace(/\{(\w+)\}/g, (place, name: string) => values[name] ?? place)
}

/** The facts read in a release name that are worth a line each. */
export type FactName =
  | 'title'
  | 'year'
  | 'seasons'
  | 'episodes'
  | 'source'
  | 'resolution'
  | 'videoCodec'
  | 'audioCodec'
  | 'audioChannels'
  | 'hdr'
  | 'languages'
  | 'edition'
  | 'group'
  | 'revision'

/** What a release name says, in reading order, without what it is silent about. */
export function releaseFacts(release: ReleaseInfo): [FactName, string][] {
  const facts: [FactName, string | number | undefined][] = [
    ['title', release.title],
    ['year', release.year],
    ['seasons', release.seasons.join(', ')],
    ['episodes', release.episodes.join(', ')],
    ['source', release.remux ? `${release.source ?? ''} remux`.trim() : release.source],
    ['resolution', release.resolution],
    ['videoCodec', release.videoCodec],
    ['audioCodec', release.audioCodec],
    ['audioChannels', release.audioChannels],
    ['hdr', release.hdr.join(', ')],
    ['languages', release.languages.join(', ')],
    ['edition', release.edition],
    ['group', release.group],
    ['revision', release.revision > 1 ? release.revision : undefined],
  ]

  return facts.flatMap(([name, value]) =>
    value === undefined || value === '' ? [] : [[name, String(value)] as [FactName, string]],
  )
}
