import type { Notification, NotificationDraft, NotificationField, NotificationProvider, WebhookEventKind } from './api/client'
import type { ConnectionTone, TestOutcome } from './connections'
import type { MessageKey } from './i18n'

/** The events a new connection to a person's service is given: the requests, what is done to downloads, and the health. */
export const DEFAULT_EVENTS = [
  'requested',
  'request_changed',
  'grabbed',
  'imported',
  'upgraded',
  'download_failed',
  'download_stuck',
  'import_failed',
  'health_degraded',
  'health_restored',
] as const satisfies readonly WebhookEventKind[]

/** The events of the form, in groups; a service shows those of them it takes. */
export const EVENT_GROUPS: readonly { label: MessageKey; events: readonly WebhookEventKind[] }[] = [
  { label: 'notifications.events.downloads', events: ['grabbed', 'imported', 'upgraded', 'download_failed', 'download_stuck', 'import_failed'] },
  { label: 'notifications.events.library', events: ['renamed', 'deleted'] },
  { label: 'notifications.events.health', events: ['health_degraded', 'health_restored'] },
  { label: 'notifications.events.requests', events: ['requested', 'request_changed'] },
  { label: 'notifications.events.companion', events: ['searched'] },
]

/** What a message is about, which its service shows as a colour or a mark (ADR 0053). */
export type EventTone =
  | 'request'
  | 'grab'
  | 'import'
  | 'available'
  | 'upgrade'
  | 'failure'
  | 'health_problem'
  | 'health_restored'
  | 'rename'
  | 'delete'
  | 'test'
  | 'other'

/** The tone of the messages of each event, for a person: a change of a request is told once it is served. */
export const EVENT_TONES: Readonly<Record<WebhookEventKind, EventTone>> = {
  searched: 'other',
  requested: 'request',
  grabbed: 'grab',
  imported: 'import',
  upgraded: 'upgrade',
  download_failed: 'failure',
  download_stuck: 'failure',
  import_failed: 'failure',
  request_changed: 'available',
  health_degraded: 'health_problem',
  health_restored: 'health_restored',
  renamed: 'rename',
  deleted: 'delete',
}

/** The legend of the colours: each tone and the mark a service without colour puts before the title, along the way of a title. */
export const LEGEND: readonly { tone: Exclude<EventTone, 'other'>; mark: string }[] = [
  { tone: 'request', mark: '🟣' },
  { tone: 'grab', mark: '🟡' },
  { tone: 'import', mark: '🟠' },
  { tone: 'available', mark: '🟢' },
  { tone: 'upgrade', mark: '🔵' },
  { tone: 'failure', mark: '🔴' },
  { tone: 'health_problem', mark: '🚨' },
  { tone: 'health_restored', mark: '✅' },
  { tone: 'rename', mark: '✏️' },
  { tone: 'delete', mark: '🗑️' },
  { tone: 'test', mark: '🔔' },
]

/** How an event is called: for a person, a change of a request is the request served. */
export function eventKey(kind: WebhookEventKind, person: boolean): MessageKey {
  return person && kind === 'request_changed' ? 'notifications.event.request_available' : `event.${kind}`
}

/** Events in the order of the form, the way a list of them is read. */
export function orderedEvents(kinds: readonly WebhookEventKind[]): WebhookEventKind[] {
  const order: readonly WebhookEventKind[] = EVENT_GROUPS.flatMap(group => group.events)

  return [...kinds].sort((a, b) => order.indexOf(a) - order.indexOf(b))
}

/** The services offered first, in their category. */
export const RECOMMENDED = ['discord', 'ntfy'] as const

/** A connection as its form holds it. */
export interface NotificationForm {
  name: string
  /** The fields that are not secret, as typed; their defaults to begin with. */
  settings: Record<string, string>
  /** The secrets typed; a key absent or empty means "not typed". */
  secrets: Record<string, string>
  /** The optional secrets held that are to be cleared. */
  cleared: readonly string[]
  /** The events that are ticked. */
  events: readonly WebhookEventKind[]
  enabled: boolean
}

/**
 * The form of a new connection, or of one to change. No secret is ever there
 * to show. A connection that asks for every event has every box ticked.
 */
export function notificationFormOf(provider: NotificationProvider, notification: Notification | null): NotificationForm {
  const settings: Record<string, string> = {}
  for (const field of provider.fields) {
    if (!field.secret) settings[field.key] = notification?.settings[field.key] ?? field.default ?? ''
  }
  let events: readonly WebhookEventKind[]
  if (notification === null) {
    events = provider.wholeHistory ? provider.events : DEFAULT_EVENTS.filter(kind => provider.events.includes(kind))
  } else {
    events = notification.events.length === 0 ? provider.events : notification.events
  }

  return {
    name: notification?.name ?? provider.name,
    settings,
    secrets: {},
    cleared: [],
    events,
    enabled: notification?.enabled ?? true,
  }
}

/**
 * What a form asks the API. A secret is sent only when typed, or as empty to
 * clear it: one left out stays as it is. Every event ticked is sent as none,
 * which is how a connection asks for all of them, those to come included.
 */
export function notificationDraftOf(provider: NotificationProvider, form: NotificationForm): NotificationDraft {
  const settings: Record<string, string> = {}
  const secrets: Record<string, string> = {}
  for (const field of provider.fields) {
    if (!field.secret) {
      const value = (form.settings[field.key] ?? '').trim()
      if (value !== '') settings[field.key] = value
    } else if (form.cleared.includes(field.key)) {
      secrets[field.key] = ''
    } else if ((form.secrets[field.key] ?? '') !== '') {
      secrets[field.key] = form.secrets[field.key] ?? ''
    }
  }

  return {
    name: form.name.trim(),
    provider: provider.provider,
    settings,
    secrets,
    enabled: form.enabled,
    events: provider.events.every(kind => form.events.includes(kind)) ? [] : provider.events.filter(kind => form.events.includes(kind)),
  }
}

/** The draft that changes only whether a connection is on, leaving its settings and its secrets as they are. */
export function notificationToggled(notification: Notification): NotificationDraft {
  return {
    name: notification.name,
    provider: notification.provider,
    settings: notification.settings,
    events: notification.events,
    enabled: !notification.enabled,
  }
}

/** Whether a field is asked for, given what the form already says: credentials only for the authentication chosen. */
export function fieldShown(provider: NotificationProvider, field: NotificationField, form: NotificationForm): boolean {
  if (provider.provider !== 'webhook') return true
  const auth = form.settings.auth ?? 'none'
  if (field.key === 'username' || field.key === 'password') return auth === 'basic'
  if (field.key === 'token') return auth === 'bearer'

  return true
}

/** Whether a field has a value, typed or kept. */
export function hasValue(field: NotificationField, form: NotificationForm, notification: Notification | null): boolean {
  if (!field.secret) return (form.settings[field.key] ?? '').trim() !== '' || field.default !== undefined
  if ((form.secrets[field.key] ?? '') !== '') return true

  return notification !== null && notification.secrets.includes(field.key) && !form.cleared.includes(field.key)
}

/** The required fields a form still lacks. */
export function missingFields(provider: NotificationProvider, form: NotificationForm, notification: Notification | null): string[] {
  return provider.fields.filter(field => field.required && !hasValue(field, form, notification)).map(field => field.key)
}

/** The services of a category, those offered first ahead, and those a search names. */
export function servicesOf(providers: readonly NotificationProvider[], category: NotificationProvider['category'], query: string): NotificationProvider[] {
  const words = query.toLowerCase().split(/\s+/).filter(word => word !== '')

  return providers
    .filter(provider => provider.category === category)
    .filter(provider => words.every(word => `${provider.name} ${provider.provider}`.toLowerCase().includes(word)))
    .sort((a, b) => Number(isRecommended(b)) - Number(isRecommended(a)))
}

/**
 * How a webhook or a connection stands, as its row says it. A disabled one is
 * only that; the last test made on the page is fresher than the outcome of
 * its last delivery, which is all the server keeps.
 */
export function deliveryTone(facts: { enabled: boolean; lastError?: string | undefined; outcome?: TestOutcome | undefined }): ConnectionTone {
  if (!facts.enabled) return 'disabled'
  if (facts.outcome !== undefined) return facts.outcome.ok ? 'ok' : 'failing'

  return facts.lastError === undefined ? 'ok' : 'failing'
}

/** Whether a service is the one offered first in its category. */
export function isRecommended(provider: NotificationProvider): boolean {
  return (RECOMMENDED as readonly string[]).includes(provider.provider)
}
