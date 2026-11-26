import type { HealthIssue } from './api/client'

/**
 * Where an indexer, a download client or a remote share stands, as its row
 * says it: working, paused by a limit, failing, turned off, or not known yet.
 */
export type ConnectionTone = 'ok' | 'limited' | 'failing' | 'disabled' | 'unchecked'

/** The outcome of the last test made on the page, as a sentence. */
export interface TestOutcome {
  ok: boolean
  text: string
}

/** What is known of a connection to say how it stands. */
export interface ConnectionFacts {
  /** Whether the health check looks at it: indexers and clients, not shares. */
  watched: boolean
  enabled: boolean
  limitedUntil?: string | undefined
  /** What the health check says of it. */
  issue?: HealthIssue | undefined
  outcome?: TestOutcome | undefined
}

/** What the health check says of one indexer or download client. */
export function issueOf(
  issues: readonly HealthIssue[] | undefined,
  kind: 'indexer' | 'download_client',
  id: number,
): HealthIssue | undefined {
  return issues?.find(issue => issue.subjectKind === kind && issue.subjectId === id)
}

/**
 * The tone of a connection. A disabled one is only that, and a limit is a
 * pause rather than a failure. The last test made on the page is fresher than
 * the health check, which runs every few minutes; what it does not watch is
 * not claimed to work until it is tested.
 */
export function connectionTone(facts: ConnectionFacts): ConnectionTone {
  if (!facts.enabled) return 'disabled'
  if (facts.limitedUntil !== undefined) return 'limited'
  if (facts.outcome !== undefined) return facts.outcome.ok ? 'ok' : 'failing'
  if (!facts.watched) return 'unchecked'
  if (facts.issue === undefined) return 'ok'

  return facts.issue.severity === 'info' ? 'limited' : 'failing'
}

/** A sentence that starts with a capital: test outcomes are written to follow a name. */
export function sentence(text: string): string {
  return text.charAt(0).toLocaleUpperCase() + text.slice(1)
}
