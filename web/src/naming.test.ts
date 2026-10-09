import { describe, expect, it } from 'vitest'

import { insertToken } from './naming'

describe('insertToken', () => {
  it('puts the token at the caret and moves the caret after it', () => {
    expect(insertToken('{title} - ', 'year', 10, 10, 255)).toEqual({ text: '{title} - {year}', caret: 16 })
    expect(insertToken('S{season:00}', 'title', 0, 0, 255)).toEqual({ text: '{title}S{season:00}', caret: 7 })
  })

  it('replaces what is selected, whichever way it was selected', () => {
    expect(insertToken('{title} XXX {year}', 'quality', 8, 11, 255)).toEqual({ text: '{title} {quality} {year}', caret: 17 })
    expect(insertToken('{title} XXX {year}', 'quality', 11, 8, 255)).toEqual({ text: '{title} {quality} {year}', caret: 17 })
  })

  it('goes to the end when the caret is beyond the text', () => {
    expect(insertToken('{title} ', 'group', 99, 99, 255)).toEqual({ text: '{title} {group}', caret: 15 })
  })

  it('leaves a template that would grow past its limit', () => {
    expect(insertToken('{title}', 'episode_title', 7, 7, 12)).toEqual({ text: '{title}', caret: 7 })
  })
})
