import type { DownloadProtocol, PackForEpisode, QualityProfile, QualityProfileDraft } from './api/client'
import { type ScoringEdit, editOf, formatScoresOf, thresholdsOf } from './scoring'

/** The query key of the quality profiles, shared by every screen that lists them. */
export const QUALITY_PROFILES = ['quality-profiles'] as const
/** The query key of the custom formats, shared by every screen that lists them. */
export const CUSTOM_FORMATS = ['custom-formats'] as const

/**
 * The accepted qualities of a profile being edited: their identifiers, the
 * most wanted first.
 */
type Accepted = readonly string[]

/** Moves a quality one place towards the most wanted (-1) or the least (1). */
export function moveQuality(accepted: Accepted, id: string, delta: -1 | 1): string[] {
  const from = accepted.indexOf(id)
  const to = from + delta
  if (from < 0 || to < 0 || to >= accepted.length) return [...accepted]

  const moved = [...accepted]
  ;[moved[from], moved[to]] = [moved[to] as string, moved[from] as string]

  return moved
}

/** Accepts a quality, as the least wanted, or stops accepting it. */
export function toggleQuality(accepted: Accepted, id: string, on: boolean): string[] {
  if (!on) return accepted.filter(other => other !== id)

  return accepted.includes(id) ? [...accepted] : [...accepted, id]
}

/** One line of the quality list of the profile editor. */
export interface EditorRow {
  id: string
  accepted: boolean
}

/** The accepted qualities in their order, then the others in the reference order. */
export function editorRows(accepted: Accepted, reference: readonly string[]): EditorRow[] {
  return [
    ...accepted.map(id => ({ id, accepted: true })),
    ...reference.filter(id => !accepted.includes(id)).map(id => ({ id, accepted: false })),
  ]
}

/** The cutoff when it is still accepted, else the most wanted quality. */
export function cutoffOf(accepted: Accepted, cutoff: string): string {
  return accepted.includes(cutoff) ? cutoff : (accepted[0] ?? '')
}

/** What a profile does with a season pack when one episode is looked for, the default first. */
export const PACK_FOR_EPISODE = ['after_episodes', 'accept', 'reject'] as const

/** A size limit of a quality, per minute of content, in megabytes. 0 is no limit. */
export interface SizeLimitValue {
  quality: string
  minPerMinute: number
  maxPerMinute: number
  /** The size to prefer within the quality; absent keeps the usual one. */
  preferredPerMinute?: number
}

/** A size limit as typed in the editor: empty means no limit. */
export interface LimitRow {
  min: string
  max: string
  preferred?: string
}

/** The limits of a profile as typed rows, by quality. */
export function limitRows(limits: readonly SizeLimitValue[]): Record<string, LimitRow> {
  const text = (value: number) => (value > 0 ? String(value) : '')

  return Object.fromEntries(
    limits.map(limit => [
      limit.quality,
      { min: text(limit.minPerMinute), max: text(limit.maxPerMinute), preferred: text(limit.preferredPerMinute ?? 0) },
    ]),
  )
}

/** A typed non-negative number, or 0 for what is empty or not one. */
function positive(text: string | undefined): number {
  const value = Number((text ?? '').replace(',', '.'))

  return Number.isFinite(value) && value > 0 ? value : 0
}

/** The limits to save: those of accepted qualities that set a bound or an ideal, in the order of the qualities. */
export function limitsFromRows(rows: Readonly<Record<string, LimitRow>>, accepted: Accepted): SizeLimitValue[] {
  return accepted.flatMap(quality => {
    const minPerMinute = positive(rows[quality]?.min)
    const maxPerMinute = positive(rows[quality]?.max)
    const preferredPerMinute = positive(rows[quality]?.preferred)
    if (minPerMinute === 0 && maxPerMinute === 0 && preferredPerMinute === 0) {
      return []
    }

    return [preferredPerMinute === 0 ? { quality, minPerMinute, maxPerMinute } : { quality, minPerMinute, maxPerMinute, preferredPerMinute }]
  })
}

/** A typed whole number clamped to [min, max]; the fallback for what is not one. */
export function wholeNumber(text: string, min: number, max: number, fallback: number): number {
  const value = Number(text)

  return text.trim() !== '' && Number.isInteger(value) ? Math.min(Math.max(value, min), max) : fallback
}

/** Everything the profile screen edits, as typed (ADR 0038): one editor, one draft. */
export interface ProfileEdit extends ScoringEdit {
  name: string
  /** The accepted qualities, the most wanted first. */
  qualities: string[]
  cutoff: string
  upgradesAllowed: boolean
  languages: string[]
  languageRequired: boolean
  limits: Record<string, LimitRow>
  minSeeders: string
  rejectUndersized: boolean
  packEpisodes: string
  pauseHours: string
  packForEpisode: PackForEpisode
  protocol: DownloadProtocol | ''
  delayHours: string
}

/** What a stored profile says, as the profile screen edits it; a new profile when there is none. */
export function profileEditOf(profile: QualityProfile | null): ProfileEdit {
  const scoring: ScoringEdit = profile === null ? { effects: {}, thresholds: { minimum: '0', cutoff: '', gain: '1' }, defaultFor: [] } : editOf(profile)
  const rules = profile?.rules

  return {
    ...scoring,
    name: profile?.name ?? '',
    qualities: [...(profile?.qualities ?? [])],
    cutoff: profile?.cutoff ?? '',
    upgradesAllowed: profile?.upgradesAllowed ?? true,
    languages: [...(profile?.languages ?? [])],
    languageRequired: profile?.languageRequired ?? false,
    limits: limitRows(rules?.sizeLimits ?? []),
    minSeeders: String(rules?.minSeeders ?? 2),
    rejectUndersized: rules?.rejectUndersized ?? false,
    packEpisodes: String(rules?.packUpgradeMinEpisodes ?? 2),
    pauseHours: String(rules?.upgradePauseHours ?? 24),
    packForEpisode: rules?.packForEpisode ?? 'after_episodes',
    protocol: rules?.preferredProtocol ?? '',
    delayHours: String(profile?.delayHours ?? 0),
  }
}

/** The draft that saves an edit; what the screen does not show (the subtitle languages) stays as the profile has it. */
export function profileDraftOf(edit: ProfileEdit, profile: QualityProfile | null): QualityProfileDraft {
  return {
    name: edit.name.trim(),
    qualities: edit.qualities,
    cutoff: cutoffOf(edit.qualities, edit.cutoff),
    upgradesAllowed: edit.upgradesAllowed,
    languages: edit.languages,
    subtitleLanguages: profile?.subtitleLanguages ?? [],
    // Without a wanted language there is nothing to wait for.
    languageRequired: edit.languageRequired && edit.languages.length > 0,
    delayHours: wholeNumber(edit.delayHours, 0, 720, 0),
    rules: {
      sizeLimits: limitsFromRows(edit.limits, edit.qualities),
      minSeeders: wholeNumber(edit.minSeeders, 0, 100000, 0),
      rejectUndersized: edit.rejectUndersized,
      packUpgradeMinEpisodes: wholeNumber(edit.packEpisodes, 1, 500, 2),
      upgradePauseHours: wholeNumber(edit.pauseHours, 0, 2160, 24),
      packForEpisode: edit.packForEpisode,
      ...(edit.protocol === '' ? {} : { preferredProtocol: edit.protocol }),
    },
    formatScores: formatScoresOf(edit.effects),
    ...thresholdsOf(edit.thresholds),
    defaultFor: [...edit.defaultFor],
  }
}

/** Whether two drafts save the same profile: the order of the languages and of the kinds does not count. */
export function sameDraft(a: QualityProfileDraft, b: QualityProfileDraft): boolean {
  const normal = (draft: QualityProfileDraft) =>
    JSON.stringify({ ...draft, languages: [...(draft.languages ?? [])].sort(), defaultFor: [...(draft.defaultFor ?? [])].sort() })

  return normal(a) === normal(b)
}
