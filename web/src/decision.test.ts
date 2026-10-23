import { describe, expect, it } from 'vitest'

import { fill, releaseFacts } from './decision'

describe('fill', () => {
  it('puts each value in its place', () => {
    expect(fill('{quality} reaches {cutoff}', { quality: 'WEB-DL 1080p', cutoff: 'Bluray 1080p' })).toBe(
      'WEB-DL 1080p reaches Bluray 1080p',
    )
  })

  it('leaves a place without a value as it is', () => {
    expect(fill('{quality} is held', {})).toBe('{quality} is held')
  })
})

describe('releaseFacts', () => {
  it('lists what the name says, leaving out what it is silent about', () => {
    const facts = releaseFacts({
      title: 'Breaking Bad',
      seasons: [5],
      episodes: [15, 16],
      quality: 'webdl-1080p',
      source: 'webdl',
      resolution: 1080,
      remux: false,
      videoCodec: 'h264',
      hdr: [],
      languages: ['fr', 'multi'],
      subtitleLanguages: [],
      group: 'GRP',
      proper: true,
      repack: false,
      revision: 2,
    })

    expect(facts).toEqual([
      ['title', 'Breaking Bad'],
      ['seasons', '5'],
      ['episodes', '15, 16'],
      ['source', 'webdl'],
      ['resolution', '1080'],
      ['videoCodec', 'h264'],
      ['languages', 'fr, multi'],
      ['group', 'GRP'],
      ['revision', '2'],
    ])
  })
})
