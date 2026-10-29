import { describe, expect, it } from 'vitest'

import type { Webhook } from './api/client'
import { WEBHOOK_EVENTS, webhookDraftOf, webhookFormOf, webhookToggled } from './webhooks'

const webhook: Webhook = {
  id: 1,
  name: 'MediaHub',
  url: 'http://mediahub:3000/api/webhooks/sorraa',
  hasSecret: true,
  events: ['imported', 'upgraded'],
  enabled: true,
}

describe('webhookFormOf', () => {
  it('starts a new webhook for MediaHub, enabled, with every event ticked', () => {
    expect(webhookFormOf(null)).toEqual({ name: 'MediaHub', url: '', secret: '', enabled: true, events: WEBHOOK_EVENTS })
  })

  it('opens a webhook on its settings, without a secret to show', () => {
    expect(webhookFormOf(webhook)).toEqual({ name: 'MediaHub', url: webhook.url, secret: '', enabled: true, events: ['imported', 'upgraded'] })
  })

  it('ticks every event for a webhook that asks for all of them', () => {
    expect(webhookFormOf({ ...webhook, events: [] }).events).toEqual(WEBHOOK_EVENTS)
  })
})

describe('webhookDraftOf', () => {
  it('sends no secret when none was typed, so that the webhook keeps its own', () => {
    const draft = webhookDraftOf({ ...webhookFormOf(webhook), name: ' Hub ' })

    expect(draft).toEqual({ name: 'Hub', url: webhook.url, enabled: true, events: ['imported', 'upgraded'] })
  })

  it('sends the secret as typed, spaces included', () => {
    expect(webhookDraftOf({ ...webhookFormOf(webhook), secret: ' s e ' }).secret).toBe(' s e ')
  })

  it('sends none for every event ticked, which is how all of them are asked for', () => {
    expect(webhookDraftOf(webhookFormOf(null)).events).toEqual([])
  })

  it('sends the events in the order of the list, whatever the order they were ticked in', () => {
    expect(webhookDraftOf({ ...webhookFormOf(null), events: ['upgraded', 'grabbed'] }).events).toEqual(['grabbed', 'upgraded'])
  })
})

describe('webhookToggled', () => {
  it('turns a webhook off without a secret, and keeps its other settings', () => {
    expect(webhookToggled(webhook)).toEqual({ name: 'MediaHub', url: webhook.url, events: ['imported', 'upgraded'], enabled: false })
  })

  it('turns a disabled webhook on', () => {
    expect(webhookToggled({ ...webhook, enabled: false }).enabled).toBe(true)
  })
})
