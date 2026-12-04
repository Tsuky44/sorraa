import { describe, expect, it } from 'vitest'

import type { Notification, NotificationProvider } from './api/client'
import { t } from './i18n'
import {
  DEFAULT_EVENTS,
  EVENT_GROUPS,
  EVENT_TONES,
  LEGEND,
  deliveryTone,
  eventKey,
  fieldShown,
  missingFields,
  notificationDraftOf,
  notificationFormOf,
  notificationToggled,
  orderedEvents,
  servicesOf,
} from './notifications'

const personEvents = [
  'requested',
  'grabbed',
  'imported',
  'upgraded',
  'download_failed',
  'download_stuck',
  'import_failed',
  'request_changed',
  'renamed',
  'deleted',
  'health_degraded',
  'health_restored',
] as const

const discord: NotificationProvider = {
  provider: 'discord',
  name: 'Discord',
  category: 'chat',
  wholeHistory: false,
  events: [...personEvents],
  fields: [
    { key: 'webhookUrl', kind: 'url', secret: true, required: true, multiline: false },
    { key: 'username', kind: 'text', secret: false, required: false, multiline: false, maxLength: 80 },
    { key: 'language', kind: 'choice', secret: false, required: false, multiline: false, choices: ['fr', 'en'], default: 'fr' },
    { key: 'poster', kind: 'boolean', secret: false, required: false, multiline: false, default: 'false' },
  ],
}

const webhook: NotificationProvider = {
  provider: 'webhook',
  name: 'Webhook',
  category: 'machine',
  wholeHistory: true,
  events: ['searched', ...personEvents],
  fields: [
    { key: 'url', kind: 'url', secret: false, required: true, multiline: false },
    { key: 'auth', kind: 'choice', secret: false, required: false, multiline: false, choices: ['none', 'basic', 'bearer'], default: 'none' },
    { key: 'username', kind: 'text', secret: false, required: false, multiline: false },
    { key: 'password', kind: 'text', secret: true, required: false, multiline: false },
    { key: 'token', kind: 'text', secret: true, required: false, multiline: false },
  ],
}

const salon: Notification = {
  id: 3,
  name: 'Salon #films',
  provider: 'discord',
  settings: { username: 'sorraa', language: 'en' },
  secrets: ['webhookUrl'],
  events: ['imported'],
  enabled: true,
}

describe('notificationFormOf', () => {
  it('starts a person’s service on the downloads and the health, its defaults filled in', () => {
    expect(notificationFormOf(discord, null)).toEqual({
      name: 'Discord',
      settings: { username: '', language: 'fr', poster: 'false' },
      secrets: {},
      cleared: [],
      events: DEFAULT_EVENTS,
      enabled: true,
    })
  })

  it('starts a machine on every event', () => {
    expect(notificationFormOf(webhook, null).events).toEqual(webhook.events)
  })

  it('opens a connection on its settings, without a secret to show', () => {
    const form = notificationFormOf(discord, salon)
    expect(form.settings).toEqual({ username: 'sorraa', language: 'en', poster: 'false' })
    expect(form.secrets).toEqual({})
    expect(form.events).toEqual(['imported'])
  })

  it('ticks every event for a connection that asks for all of them', () => {
    expect(notificationFormOf(discord, { ...salon, events: [] }).events).toEqual(discord.events)
  })
})

describe('notificationDraftOf', () => {
  it('sends no secret left untyped, so that the connection keeps its own', () => {
    const draft = notificationDraftOf(discord, notificationFormOf(discord, salon))
    expect(draft).toEqual({
      name: 'Salon #films',
      provider: 'discord',
      settings: { username: 'sorraa', language: 'en', poster: 'false' },
      secrets: {},
      enabled: true,
      events: ['imported'],
    })
  })

  it('sends a typed secret, and an empty one to clear it', () => {
    const form = { ...notificationFormOf(webhook, null), secrets: { token: 't0ken', password: 'pw' }, cleared: ['password'] }
    expect(notificationDraftOf(webhook, form).secrets).toEqual({ token: 't0ken', password: '' })
  })

  it('sends every event ticked as none, and leaves out empty settings', () => {
    const draft = notificationDraftOf(discord, { ...notificationFormOf(discord, null), events: discord.events })
    expect(draft.events).toEqual([])
    expect(draft.settings).toEqual({ language: 'fr', poster: 'false' })
  })
})

describe('notificationToggled', () => {
  it('changes only whether it is on, keeping its secrets', () => {
    expect(notificationToggled(salon)).toEqual({
      name: 'Salon #films',
      provider: 'discord',
      settings: salon.settings,
      events: ['imported'],
      enabled: false,
    })
  })
})

describe('missingFields', () => {
  it('asks for a required secret on a new connection only', () => {
    expect(missingFields(discord, notificationFormOf(discord, null), null)).toEqual(['webhookUrl'])
    expect(missingFields(discord, notificationFormOf(discord, salon), salon)).toEqual([])
    expect(missingFields(discord, { ...notificationFormOf(discord, null), secrets: { webhookUrl: 'https://d.example/h' } }, null)).toEqual([])
  })
})

describe('fieldShown', () => {
  it('asks for the credentials of the authentication chosen only', () => {
    const form = notificationFormOf(webhook, null)
    const field = (key: string) => {
      const found = webhook.fields.find(candidate => candidate.key === key)
      if (found === undefined) throw new Error(key)

      return found
    }
    expect(fieldShown(webhook, field('username'), form)).toBe(false)
    expect(fieldShown(webhook, field('token'), { ...form, settings: { ...form.settings, auth: 'bearer' } })).toBe(true)
    expect(fieldShown(webhook, field('password'), { ...form, settings: { ...form.settings, auth: 'basic' } })).toBe(true)
    const [, username] = discord.fields
    expect(username !== undefined && fieldShown(discord, username, notificationFormOf(discord, null))).toBe(true)
  })
})

describe('servicesOf', () => {
  const ntfy: NotificationProvider = { ...discord, provider: 'ntfy', name: 'ntfy', category: 'push' }
  const gotify: NotificationProvider = { ...discord, provider: 'gotify', name: 'Gotify', category: 'push' }

  it('puts the recommended service first in its family', () => {
    expect(servicesOf([gotify, ntfy, discord], 'push', '').map(provider => provider.provider)).toEqual(['ntfy', 'gotify'])
  })

  it('keeps the services a search names', () => {
    expect(servicesOf([gotify, ntfy], 'push', 'GOT').map(provider => provider.provider)).toEqual(['gotify'])
  })
})

describe('orderedEvents', () => {
  it('lists events in the order of the form, not of their names', () => {
    expect(orderedEvents(['download_failed', 'grabbed', 'health_degraded', 'imported', 'deleted'])).toEqual([
      'grabbed',
      'imported',
      'download_failed',
      'deleted',
      'health_degraded',
    ])
  })
})

describe('the colours of the events', () => {
  it('gives every event of the form a tone, and the legend every tone a person reads', () => {
    for (const kind of EVENT_GROUPS.flatMap(group => group.events)) expect(EVENT_TONES[kind]).toBeDefined()
    const read = new Set(personEvents.map(kind => EVENT_TONES[kind]))
    expect([...read].filter(tone => !LEGEND.some(entry => entry.tone === tone))).toEqual([])
    expect(new Set(LEGEND.map(entry => entry.mark)).size).toBe(LEGEND.length)
  })

  it('calls a change of a request served for a person, and as it is for a webhook', () => {
    expect(t(eventKey('request_changed', true))).toBe(t('notifications.event.request_available'))
    expect(eventKey('request_changed', false)).toBe('event.request_changed')
    expect(eventKey('requested', true)).toBe('event.requested')
  })
})

describe('deliveryTone', () => {
  it('says a disabled connection is only that, whatever its last delivery', () => {
    expect(deliveryTone({ enabled: false, lastError: 'HTTP 500' })).toBe('disabled')
  })

  it('takes the outcome of its last delivery', () => {
    expect(deliveryTone({ enabled: true })).toBe('ok')
    expect(deliveryTone({ enabled: true, lastError: 'HTTP 500' })).toBe('failing')
  })

  it('prefers the test made on the page, which is fresher', () => {
    expect(deliveryTone({ enabled: true, lastError: 'HTTP 500', outcome: { ok: true, text: 'ok' } })).toBe('ok')
    expect(deliveryTone({ enabled: true, outcome: { ok: false, text: 'refused' } })).toBe('failing')
  })
})
