import { describe, expect, it } from 'vitest'

import { episodeRuns, fill, fillParts, rankingNotes, rejectionValues, releaseFacts } from './decision'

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

describe('fillParts', () => {
  const link = { to: '/settings/naming' }

  it('cuts the text around each value', () => {
    expect(fillParts('Set in {naming}.', { naming: link })).toEqual(['Set in ', link, '.'])
    expect(fillParts('{naming} sets it', { naming: link })).toEqual([link, ' sets it'])
  })

  it('leaves a place without a value in the text', () => {
    expect(fillParts('{title} in {naming}', { naming: link })).toEqual(['{title} in ', link])
    expect(fillParts('{toString}', { naming: link })).toEqual(['{toString}'])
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
      light: false,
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

  it('tells a light encode of a disc', () => {
    const facts = releaseFacts({
      title: 'Dune',
      seasons: [],
      episodes: [],
      quality: 'bluray-1080p',
      source: 'bluray',
      resolution: 1080,
      remux: false,
      light: true,
      hdr: [],
      languages: ['fr'],
      subtitleLanguages: [],
      proper: false,
      repack: false,
      revision: 1,
    })

    expect(facts).toContainEqual(['source', 'bluray light'])
  })
})

describe('rejectionValues', () => {
  it('rounds measures and writes the pause', () => {
    const values = rejectionValues(
      { reason: 'upgrade_paused', until: '2026-10-10T12:00:00Z', pause: 'import_failed', actual: 2.345, limit: 5 },
      id => id ?? '',
      value => `on ${value}`,
      reason => `because ${reason}`,
    )
    expect(values).toMatchObject({ until: 'on 2026-10-10T12:00:00Z', pause: 'because import_failed', actual: '2.3', limit: '5' })
  })

  it('leaves out what a reason does not carry', () => {
    const values = rejectionValues({ reason: 'cutoff_met' }, id => id ?? '', String, String)
    expect(values).toMatchObject({ actual: '', limit: '', until: '', pause: '' })
  })
})

describe('rankingNotes', () => {
  const decision = {
    accepted: true,
    upgrade: false,
    quality: 'webdl-1080p',
    qualityCount: 3,
    revision: 1,
    formats: [],
    formatScore: 0,
    rejections: [],
  }

  it('says nothing of what is not known', () => {
    expect(rankingNotes(decision)).toEqual([])
  })

  it('lists what ranked a release, in the order it counts', () => {
    expect(
      rankingNotes({
        ...decision,
        afterEpisodes: true,
        health: 'weak',
        sizeFit: 'far',
        perMinute: 181.6,
        idealPerMinute: 45,
        indexerPriority: 10,
        protocol: 'usenet',
        protocolPreferred: true,
      }),
    ).toEqual([
      ['ranking.afterEpisodes', {}],
      ['ranking.health.weak', {}],
      ['ranking.size.far', { actual: '182', ideal: '45' }],
      ['ranking.indexer', { priority: '10' }],
      ['ranking.protocol', {}],
    ])
  })
})

describe('releaseFacts of the origin', () => {
  it('lists the streaming service, the bits per colour and the French dub', () => {
    const facts = releaseFacts({
      title: 'Show',
      seasons: [],
      episodes: [],
      quality: 'webdl-1080p',
      remux: false,
      light: false,
      hdr: [],
      languages: ['fr'],
      subtitleLanguages: [],
      streamingService: 'amzn',
      bitDepth: 10,
      frenchVariant: 'vfq',
      proper: false,
      repack: false,
      revision: 1,
    })

    expect(facts).toEqual([
      ['title', 'Show'],
      ['languages', 'fr'],
      ['streamingService', 'amzn'],
      ['bitDepth', '10'],
      ['frenchVariant', 'vfq'],
    ])
  })
})

describe('episodeRuns', () => {
  const range = (from: number, to: number) => `${from} to ${to}`

  it('writes the episodes that follow one another as one run', () => {
    const missing = Array.from({ length: 25 }, (_, i) => i + 2)
    expect(episodeRuns(missing, range)).toBe('2 to 26')
    expect(episodeRuns([1, 3, 4, 5, 9, 10], range)).toBe('1, 3 to 5, 9, 10')
  })

  it('writes a single episode as it is, and none as nothing', () => {
    expect(episodeRuns([7], range)).toBe('7')
    expect(episodeRuns([], range)).toBe('')
  })
})
