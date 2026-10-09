import { describe, expect, it } from 'vitest'

import { languages, pickLanguage } from './index'

describe('languages', () => {
  it('translate every key of the reference language with a non-empty text', () => {
    const reference = Object.keys(languages.en).sort()

    for (const [name, messages] of Object.entries(languages)) {
      expect(Object.keys(messages).sort(), name).toEqual(reference)
      for (const [key, text] of Object.entries(messages)) {
        expect(text.trim(), `${name}: ${key}`).not.toBe('')
      }
    }
  })
})

describe('pickLanguage', () => {
  it('takes the first preferred language the interface speaks', () => {
    expect(pickLanguage(['de-DE', 'fr-CA', 'en'])).toBe('fr')
  })

  it('falls back to English', () => {
    expect(pickLanguage(['de-DE'])).toBe('en')
    expect(pickLanguage([])).toBe('en')
  })
})
