import type { Decision, Rejection, ReleaseInfo } from './api/client'
import type { MessageKey } from './i18n'

/** Replaces each `{name}` of a text by its value; a name without a value stays. */
export function fill(text: string, values: Readonly<Record<string, string>>): string {
  return text.replace(/\{(\w+)\}/g, (place, name: string) => values[name] ?? place)
}

/**
 * A text cut at each `{name}` that has a value, with the value in its place:
 * fill for values that are not text, such as a link. A name without a value
 * stays in the text.
 */
export function fillParts<T>(text: string, values: Readonly<Record<string, T>>): (string | T)[] {
  const parts: (string | T)[] = []
  let last = 0
  for (const place of text.matchAll(/\{(\w+)\}/g)) {
    const name = place[1]
    if (name === undefined || !Object.hasOwn(values, name)) continue
    if (place.index > last) parts.push(text.slice(last, place.index))
    parts.push(values[name] as T)
    last = place.index + place[0].length
  }
  if (last < text.length) parts.push(text.slice(last))

  return parts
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
  | 'streamingService'
  | 'bitDepth'
  | 'frenchVariant'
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
    ['streamingService', release.streamingService],
    ['bitDepth', release.bitDepth],
    ['frenchVariant', release.frenchVariant],
    ['group', release.group],
    ['revision', release.revision > 1 ? release.revision : undefined],
  ]

  return facts.flatMap(([name, value]) =>
    value === undefined || value === '' ? [] : [[name, String(value)] as [FactName, string]],
  )
}

/**
 * Episode numbers written as runs: each run of three numbers or more that
 * follow one another as `range` writes it, from its first to its last, the
 * others as they are, separated by commas. The numbers come in order.
 */
export function episodeRuns(numbers: readonly number[], range: (from: number, to: number) => string): string {
  const runs: string[] = []
  let start = 0
  for (let i = 1; i <= numbers.length; i++) {
    const first = numbers[start]
    const last = numbers[i - 1]
    if (i < numbers.length && numbers[i] === (last ?? 0) + 1) continue
    if (first === undefined || last === undefined) break
    runs.push(first === last ? String(first) : last === first + 1 ? `${first}, ${last}` : range(first, last))
    start = i
  }

  return runs.join(', ')
}

/** A criterion that ranked a release within its quality (ADR 0034): an i18n key and its values. */
export type RankingNote = [key: MessageKey, values: Record<string, string>]

/**
 * What ranked a release within its quality, in the order it counts, without
 * what is not known: a season pack placed after the episodes, the health of
 * a torrent, its size against the ideal of the quality, the priority of its
 * indexer, the protocol the profile prefers.
 */
export function rankingNotes(decision: Decision): RankingNote[] {
  const notes: RankingNote[] = []
  const round = (value: number | undefined) => String(Math.round(value ?? 0))
  if (decision.afterEpisodes === true) {
    notes.push(['ranking.afterEpisodes', {}])
  }
  if (decision.health !== undefined) {
    notes.push([`ranking.health.${decision.health}` as const, {}])
  }
  if (decision.sizeFit !== undefined) {
    notes.push([`ranking.size.${decision.sizeFit}` as const, { actual: round(decision.perMinute), ideal: round(decision.idealPerMinute) }])
  }
  if (decision.indexerPriority !== undefined) {
    notes.push(['ranking.indexer', { priority: String(decision.indexerPriority) }])
  }
  if (decision.protocolPreferred === true) {
    notes.push(['ranking.protocol', {}])
  }

  return notes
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
    format: rejection.format ?? '',
    actual: measure(rejection.actual),
    limit: measure(rejection.limit),
    until: rejection.until === undefined ? '' : date(rejection.until),
    pause: rejection.pause === undefined ? '' : pause(rejection.pause),
  }
}
