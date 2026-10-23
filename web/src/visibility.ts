import type { HealthIssue, MediaKind, Rejection, SystemHealth, WantedQuery, WantedUnit } from './api/client'
import { fill } from './decision'
import { lookup } from './i18n'

/** The query of the health of the installation, shared by the badge and the page. */
export const SYSTEM_HEALTH = ['system-health'] as const

/** How often the health is read again, in milliseconds. */
export const HEALTH_REFRESH = 60000

/** `format_score_too_low` as a person would write it: "Format score too low". */
export function humanize(code: string): string {
  const words = code.replace(/[_-]+/g, ' ').trim()

  return words === '' ? code : words.charAt(0).toUpperCase() + words.slice(1)
}

/**
 * The text of a value the server names with a stable code: the translation
 * under `${prefix}.${code}` when there is one, the code written out otherwise.
 * The engine gains reasons and states without the interface being rebuilt, and
 * none of them may show up as a missing key.
 */
export function describe(prefix: string, code: string, values: Readonly<Record<string, string>> = {}): string {
  const text = lookup(`${prefix}.${code}`)

  return text === undefined ? humanize(code) : fill(text, values)
}

/** Why a release is refused, in words; `nameOf` turns a quality id into its name. */
export function rejectionText(rejection: Rejection, nameOf: (qualityId: string | undefined) => string): string {
  return describe('reject', rejection.reason, {
    quality: nameOf(rejection.quality),
    cutoff: nameOf(rejection.cutoff),
    score: String(rejection.score ?? ''),
    minimum: String(rejection.minimum ?? ''),
  })
}

/** What is wrong, in a line: the problem and what it is about. */
export function issueTitle(issue: HealthIssue): string {
  const what = describe('health.code', issue.code)

  return issue.subjectName === undefined || issue.subjectName === '' ? what : `${what} · ${issue.subjectName}`
}

/** How the installation looks at a glance: nothing to see, to look at, or to fix. */
export type Tone = 'ok' | 'warning' | 'error'

export function healthTone(health: SystemHealth | undefined): Tone {
  if (health === undefined || health.status === 'healthy') return 'ok'

  return health.issues.some(issue => issue.severity === 'error') ? 'error' : 'warning'
}

/** The problems that make the installation degraded: information does not count. */
export function problemCount(health: SystemHealth | undefined): number {
  return health?.issues.filter(issue => issue.severity !== 'info').length ?? 0
}

/** S01E02 for an episode; nothing for a film. */
export function wantedCode(unit: WantedUnit): string {
  if (unit.unitKind !== 'episode') return ''
  const two = (n: number | undefined) => String(n ?? 0).padStart(2, '0')

  return `S${two(unit.seasonNumber)}E${two(unit.episodeNumber)}`
}

/** What a wanted unit is called: the film, or the series with the episode. */
export function wantedLabel(unit: WantedUnit): string {
  const code = wantedCode(unit)
  if (code === '') return unit.mediaTitle

  return unit.title === undefined ? `${unit.mediaTitle} · ${code}` : `${unit.mediaTitle} · ${code} · ${unit.title}`
}

/** The filters of a wanted list as the page keeps them in its address. */
export interface WantedFilters {
  kind: MediaKind | ''
  profile: string
  from: string
  to: string
}

export const NO_FILTERS: WantedFilters = { kind: '', profile: '', from: '', to: '' }

/** The filters an address holds; anything else in it is ignored. */
export function filtersOf(params: URLSearchParams): WantedFilters {
  const kind = params.get('kind')
  const profile = params.get('profile') ?? ''

  return {
    kind: kind === 'movie' || kind === 'series' ? kind : '',
    profile: /^[1-9]\d*$/.test(profile) ? profile : '',
    from: validDay(params.get('from')),
    to: validDay(params.get('to')),
  }
}

function validDay(value: string | null): string {
  return value !== null && /^\d{4}-\d{2}-\d{2}$/.test(value) && !Number.isNaN(Date.parse(value)) ? value : ''
}

/** The query the server is asked, without what is not filtered. */
export function queryOf(filters: WantedFilters): WantedQuery {
  return {
    ...(filters.kind === '' ? {} : { kind: filters.kind }),
    ...(filters.profile === '' ? {} : { qualityProfileId: Number(filters.profile) }),
    ...(filters.from === '' ? {} : { from: filters.from }),
    ...(filters.to === '' ? {} : { to: filters.to }),
  }
}

/** The address parameters of the filters, without the empty ones. */
export function paramsOf(filters: WantedFilters): Record<string, string> {
  return Object.fromEntries(Object.entries(filters).filter(([, value]) => value !== ''))
}

/** Whether any filter narrows the list. */
export function isFiltered(filters: WantedFilters): boolean {
  return Object.values(filters).some(value => value !== '')
}
