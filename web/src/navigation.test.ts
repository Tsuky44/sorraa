import { describe, expect, it } from 'vitest'

import { matches, settingsSection } from './navigation'

describe('settingsSection', () => {
  it('keeps a known slug', () => {
    expect(settingsSection('indexers')).toBe('indexers')
  })

  it('leads the address of the webhooks to the notifications', () => {
    expect(settingsSection('webhooks')).toBe('notifications')
  })

  it('falls back to the first section', () => {
    expect(settingsSection(undefined)).toBe('folders')
    expect(settingsSection('nothing')).toBe('folders')
  })
})

describe('matches', () => {
  it('ignores case and accents', () => {
    expect(matches('Réglages', 'regl')).toBe(true)
    expect(matches('Clés d’API', 'CLES')).toBe(true)
  })

  it('wants every word, in any order', () => {
    expect(matches('Clients de téléchargement', 'telech client')).toBe(true)
    expect(matches('Clients de téléchargement', 'client indexeur')).toBe(false)
  })

  it('matches everything with an empty query', () => {
    expect(matches('Calendrier', '  ')).toBe(true)
  })
})
