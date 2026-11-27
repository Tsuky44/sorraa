import type { DownloadClient, DownloadClientDraft, DownloadClientTest } from './api/client'
import { fill } from './decision'
import { t } from './i18n'

/** What a test of a download client found, as a clause that follows its name. */
export function clientTestText(test: DownloadClientTest): string {
  if (test.ok) return fill(t('settings.clients.test.ok'), { version: test.version ?? '' })
  const reason = t(`client.failure.${test.failure ?? 'unreachable'}`)

  return `${reason}${test.detail === undefined ? '' : ` (${test.detail})`}`
}

/** The settings of a download client as its form holds them. */
export interface DownloadClientForm {
  name: string
  kind: DownloadClientDraft['kind']
  url: string
  username: string
  /** The password as typed; empty means "not typed". */
  password: string
  /** Asks for the password the client has to be removed. */
  removePassword: boolean
  enabled: boolean
  priority: string
  movieCategory: string
  seriesCategory: string
  /** The downloads under way past which sorraa takes nothing by itself; 0 for no limit (ADR 0055). */
  maxActiveDownloads: string
}

/** The limit of downloads under way of a client that states none, as the server has it. */
export const DEFAULT_MAX_ACTIVE_DOWNLOADS = 50

/** The form of a new download client, or of one to change. Its password is never there to show. */
export function clientFormOf(client: DownloadClient | null): DownloadClientForm {
  return {
    name: client?.name ?? '',
    kind: client?.kind ?? 'qbittorrent',
    url: client?.url ?? '',
    username: client?.username ?? '',
    password: '',
    removePassword: false,
    enabled: client?.enabled ?? true,
    priority: String(client?.priority ?? 1),
    movieCategory: client?.movieCategory ?? '',
    seriesCategory: client?.seriesCategory ?? '',
    maxActiveDownloads: String(client?.maxActiveDownloads ?? DEFAULT_MAX_ACTIVE_DOWNLOADS),
  }
}

/**
 * What a form asks the API. A password is sent only when one was typed, or
 * empty when the one there is has to go: without it the client keeps its own.
 */
export function clientDraftOf(form: DownloadClientForm): DownloadClientDraft {
  const priority = Number.parseInt(form.priority, 10)
  const limit = Number.parseInt(form.maxActiveDownloads, 10)
  const draft: DownloadClientDraft = {
    name: form.name.trim(),
    kind: form.kind,
    url: form.url.trim(),
    username: form.username.trim(),
    enabled: form.enabled,
    priority: Number.isNaN(priority) ? 1 : priority,
    movieCategory: form.movieCategory.trim(),
    seriesCategory: form.seriesCategory.trim(),
    maxActiveDownloads: Number.isNaN(limit) ? DEFAULT_MAX_ACTIVE_DOWNLOADS : limit,
  }
  if (form.password !== '') draft.password = form.password
  else if (form.removePassword) draft.password = ''

  return draft
}
