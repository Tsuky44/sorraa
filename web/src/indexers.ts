import type { Indexer, IndexerDraft } from './api/client'

/** The settings of an indexer as its form holds them: texts and ticks. */
export interface IndexerForm {
  name: string
  protocol: IndexerDraft['protocol']
  url: string
  /** The key as typed; empty means "not typed". */
  apiKey: string
  /** Asks for the key the indexer has to be removed. */
  removeKey: boolean
  enabled: boolean
  priority: string
  dailyLimit: string
  minIntervalSeconds: string
  /** What MULTi holds on the indexer, as ISO 639-1 codes. */
  multiLanguages: string[]
}

export const DEFAULT_PRIORITY = 25

/** The form of a new indexer, or of one to change. Its key is never there to show. */
export function formOf(indexer: Indexer | null): IndexerForm {
  return {
    name: indexer?.name ?? '',
    protocol: indexer?.protocol ?? 'newznab',
    url: indexer?.url ?? '',
    apiKey: '',
    removeKey: false,
    enabled: indexer?.enabled ?? true,
    priority: String(indexer?.priority ?? DEFAULT_PRIORITY),
    dailyLimit: String(indexer?.dailyLimit ?? 0),
    minIntervalSeconds: String(indexer?.minIntervalSeconds ?? 0),
    multiLanguages: indexer?.multiLanguages ?? [],
  }
}

function count(text: string, fallback: number): number {
  const n = Number.parseInt(text, 10)

  return Number.isNaN(n) ? fallback : n
}

/**
 * What a form asks the API. A key is sent only when one was typed, or empty
 * when the one there is has to go: without it the indexer keeps its key.
 */
export function draftOf(form: IndexerForm): IndexerDraft {
  const draft: IndexerDraft = {
    name: form.name.trim(),
    protocol: form.protocol,
    url: form.url.trim(),
    enabled: form.enabled,
    priority: count(form.priority, DEFAULT_PRIORITY),
    dailyLimit: count(form.dailyLimit, 0),
    minIntervalSeconds: count(form.minIntervalSeconds, 0),
    multiLanguages: form.multiLanguages,
  }
  const key = form.apiKey.trim()
  if (key !== '') draft.apiKey = key
  else if (form.removeKey) draft.apiKey = ''

  return draft
}

/** The calls counted today, against the daily limit when there is one. */
export function callsText(indexer: Indexer): string {
  return indexer.dailyLimit > 0 ? `${indexer.calls} / ${indexer.dailyLimit}` : String(indexer.calls)
}
