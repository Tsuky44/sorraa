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
