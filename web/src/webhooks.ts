import type { Webhook, WebhookDraft, WebhookEventKind } from './api/client'

/** The events a webhook can be given, in the order the form lists them. */
export const WEBHOOK_EVENTS = [
  'searched',
  'grabbed',
  'imported',
  'upgraded',
  'download_failed',
  'download_stuck',
  'import_failed',
  'request_changed',
  'health_degraded',
  'health_restored',
  'renamed',
  'deleted',
] as const satisfies readonly WebhookEventKind[]

/** The name a webhook made for MediaHub is proposed under. */
export const MEDIAHUB_NAME = 'MediaHub'

/** The settings of a webhook as its form holds them. */
export interface WebhookForm {
  name: string
  url: string
  /** The secret as typed; empty means "not typed". */
  secret: string
  enabled: boolean
  /** The events that are ticked. */
  events: readonly WebhookEventKind[]
}

/**
 * The form of a new webhook, or of one to change. Its secret is never there to
 * show, and a webhook with no event chosen delivers them all, so every box is
 * ticked for it.
 */
export function webhookFormOf(webhook: Webhook | null): WebhookForm {
  return {
    name: webhook?.name ?? MEDIAHUB_NAME,
    url: webhook?.url ?? '',
    secret: '',
    enabled: webhook?.enabled ?? true,
    events: webhook === null || webhook.events.length === 0 ? WEBHOOK_EVENTS : webhook.events,
  }
}

/**
 * What a form asks the API. The secret is sent only when one was typed: without
 * it the webhook keeps its own. Every event ticked is sent as none, which is
 * how a webhook asks for all of them, those that will come included.
 */
export function webhookDraftOf(form: WebhookForm): WebhookDraft {
  const draft: WebhookDraft = {
    name: form.name.trim(),
    url: form.url.trim(),
    enabled: form.enabled,
    events: WEBHOOK_EVENTS.every(kind => form.events.includes(kind)) ? [] : WEBHOOK_EVENTS.filter(kind => form.events.includes(kind)),
  }
  if (form.secret !== '') draft.secret = form.secret

  return draft
}

/**
 * Whether a form can be tested and saved: a name, an address, a secret to
 * sign with (typed, or the one the webhook holds) and at least one event, as
 * none sent would ask for all of them.
 */
export function webhookComplete(form: WebhookForm, webhook: Webhook | null): boolean {
  return form.name.trim() !== '' && form.url.trim() !== '' && (form.secret !== '' || webhook?.hasSecret === true) && form.events.length > 0
}

/** The draft that changes only whether a webhook is on, leaving its other settings and its secret as they are. */
export function webhookToggled(webhook: Webhook): WebhookDraft {
  return { name: webhook.name, url: webhook.url, events: webhook.events, enabled: !webhook.enabled }
}
