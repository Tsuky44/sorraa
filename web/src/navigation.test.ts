import { describe, expect, it } from 'vitest'

import { matches, movedSection, settingsSection } from './navigation'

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

describe('movedSection', () => {
  it('sends the scores and the release tester to the quality profiles', () => {
    expect(movedSection('scores')).toBe('profiles')
    expect(movedSection('tester')).toBe('profiles')
  })

  it('sends the language of titles to the naming, which sets it', () => {
    expect(movedSection('metadata')).toBe('naming')
    expect(settingsSection('metadata')).toBe('naming')
  })

  it('leaves the other slugs where they are', () => {
    expect(movedSection('profiles')).toBeUndefined()
    expect(movedSection('nothing')).toBeUndefined()
    expect(movedSection('toString')).toBeUndefined()
    expect(movedSection(undefined)).toBeUndefined()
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
