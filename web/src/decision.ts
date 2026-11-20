import type { Rejection, ReleaseInfo } from './api/client'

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
    ['source', [release.source, release.remux && 'remux', release.light && 'light'].filter(Boolean).join(' ')],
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

/**
 * The values a rejection message is filled with. Sizes and counts are shown
 * as they are measured; the date of a pause is written by the caller's
 * `date`, the reason of the pause by its `pause`.
 */
export function rejectionValues(
  rejection: Rejection,
  nameOf: (qualityId: string | undefined) => string,
  date: (value: string) => string,
  pause: (reason: string) => string,
): Record<string, string> {
  const measure = (value: number | undefined) => (value === undefined ? '' : String(Math.round(value * 10) / 10))

  return {
    quality: nameOf(rejection.quality),
    cutoff: nameOf(rejection.cutoff),
    score: String(rejection.score ?? ''),
    minimum: String(rejection.minimum ?? ''),
    actual: measure(rejection.actual),
    limit: measure(rejection.limit),
    until: rejection.until === undefined ? '' : date(rejection.until),
    pause: rejection.pause === undefined ? '' : pause(rejection.pause),
  }
}
