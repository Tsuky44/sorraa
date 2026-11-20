import { describe, expect, it } from 'vitest'

import type { Indexer } from './api/client'
import { callsText, draftOf, formOf } from './indexers'

const indexer: Indexer = {
  id: 3,
  name: 'Usenet',
  protocol: 'newznab',
  url: 'https://nzb.example',
  hasApiKey: true,
  enabled: false,
  priority: 10,
  dailyLimit: 100,
  minIntervalSeconds: 2,
  multiLanguages: ['fr'],
  calls: 7,
}

describe('formOf', () => {
  it('starts a new indexer enabled, at the default priority, without limits', () => {
    expect(formOf(null)).toEqual({
      name: '',
      protocol: 'newznab',
      url: '',
      apiKey: '',
      removeKey: false,
      enabled: true,
      priority: '25',
      dailyLimit: '0',
      minIntervalSeconds: '0',
      multiLanguages: [],
    })
  })

  it('opens an indexer on its settings, without a key to show', () => {
    expect(formOf(indexer)).toMatchObject({ name: 'Usenet', apiKey: '', enabled: false, priority: '10', dailyLimit: '100' })
  })
})

describe('draftOf', () => {
  it('sends no key when none was typed, so that the indexer keeps its own', () => {
    const draft = draftOf({ ...formOf(indexer), name: '  NZB ' })

    expect(draft).toEqual({
      name: 'NZB',
      protocol: 'newznab',
      url: 'https://nzb.example',
      enabled: false,
      priority: 10,
      dailyLimit: 100,
      minIntervalSeconds: 2,
      multiLanguages: ['fr'],
    })
    expect('apiKey' in draft).toBe(false)
  })

  it('sends the key that was typed', () => {
    expect(draftOf({ ...formOf(indexer), apiKey: ' new-key ' }).apiKey).toBe('new-key')
    expect(draftOf({ ...formOf(indexer), apiKey: 'new-key', removeKey: true }).apiKey).toBe('new-key')
  })

  it('sends an empty key to remove the one there is', () => {
    expect(draftOf({ ...formOf(indexer), removeKey: true }).apiKey).toBe('')
  })

  it('falls back on the defaults for numbers left empty', () => {
    expect(draftOf({ ...formOf(null), priority: '', dailyLimit: '', minIntervalSeconds: 'x' })).toMatchObject({
      priority: 25,
      dailyLimit: 0,
      minIntervalSeconds: 0,
    })
  })
})

describe('callsText', () => {
  it('shows the calls against the daily limit when there is one', () => {
    expect(callsText(indexer)).toBe('7 / 100')
    expect(callsText({ ...indexer, dailyLimit: 0 })).toBe('7')
  })
})
