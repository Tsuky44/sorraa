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
