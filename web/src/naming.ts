import type { NamingToken } from './api/client'

/** Where a template stands after a token was put in it. */
export interface Insertion {
  text: string
  /** Where the caret goes: right after the token. */
  caret: number
}

/**
 * Puts `{token}` in a template in place of what is selected, or at the caret.
 * A template that would grow past its limit is left as it is.
 */
export function insertToken(text: string, token: NamingToken, start: number, end: number, limit: number): Insertion {
  const from = Math.min(Math.max(Math.min(start, end), 0), text.length)
  const to = Math.min(Math.max(start, end, 0), text.length)
  const placed = `{${token}}`
  if (text.length - (to - from) + placed.length > limit) return { text, caret: to }

  return { text: text.slice(0, from) + placed + text.slice(to), caret: from + placed.length }
}
