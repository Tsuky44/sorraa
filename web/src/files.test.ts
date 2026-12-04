import { describe, expect, it } from 'vitest'

import type { Grab, MediaFileDetail, ProfileTerms, ReleaseInfo } from './api/client'
import { audioLanguages, contentOf, filesByUnit, languageCode, pendingGrab, recapOf, scoreScale, termsOf } from './files'

const name: ReleaseInfo = {
  title: 'Game of Thrones',
  seasons: [8],
  episodes: [3],
  quality: 'bluray-2160p',
  remux: false,
  light: false,
  hdr: [],
  languages: [],
  subtitleLanguages: [],
  proper: false,
  repack: false,
  revision: 1,
}

/** A file of the live library, taken over from Sonarr: S08E03 of Game of Thrones. */
function file(overrides: Partial<MediaFileDetail> = {}): MediaFileDetail {
  return {
    id: 7,
    unitId: 2990,
    versionId: 462,
    path: 'Game Of Thrones/Season 08/Game of Thrones - S08 E03 [FR+EN] Bluray-2160p.mkv',
    size: 5514791743,
    quality: 'bluray-2160p',
    revision: 1,
    languages: [],
    subtitleLanguages: [],
    tracksProbed: false,
    formatScore: 1600,
    releaseName: '',
    importedAt: '2026-11-26T14:39:39Z',
    upgraded: false,
    name,
    nameFrom: 'file',
    formats: [],
    currentFormatScore: 1600,
    belowCutoff: false,
    ...overrides,
  }
}

const series: ProfileTerms = {
  name: '4K & HD Séries',
  cutoff: 'bluray-2160p',
  upgradesAllowed: true,
  minFormatScore: 200,
  formatScoreCutoff: 2800,
  minFormatScoreGain: 50,
}

describe('recapOf', () => {
  it('sums up a season of the live library', () => {
    const files = [
      file({ unitId: 1, formatScore: 1700, importedAt: '2026-11-26T14:39:39Z', languages: ['fr', 'en'] }),
      file({ unitId: 2, formatScore: 1600, quality: 'bluray-1080p', belowCutoff: true, languages: ['en', 'fr'], size: 1000 }),
      file({ unitId: 3, formatScore: 2300, importedAt: '2026-11-27T08:00:00Z' }),
    ]
    const recap = recapOf(files, () => series)

    expect(recap).toEqual({
      files: 3,
      size: 5514791743 * 2 + 1000,
      qualities: [
        { quality: 'bluray-2160p', count: 2 },
        { quality: 'bluray-1080p', count: 1 },
      ],
      scores: { least: 1600, most: 2300 },
      scoreCutoff: 2800,
      belowCutoff: 1,
      latest: '2026-11-27T08:00:00Z',
      languages: ['fr', 'en'],
      withLanguages: 2,
    })
  })

  it('says nothing of a season without files', () => {
    expect(recapOf([], () => undefined)).toEqual({ files: 0, size: 0, qualities: [], belowCutoff: 0, languages: [], withLanguages: 0 })
  })
})

describe('audioLanguages', () => {
  it('goes by the languages the engine weighs the file with', () => {
    expect(audioLanguages(file({ languages: ['fr', 'multi'] }))).toEqual(['fr'])
  })

  it('falls back on the name, MULTi alone when it says no more', () => {
    expect(audioLanguages(file({ name: { ...name, languages: ['multi'] } }))).toEqual(['multi'])
    expect(languageCode('multi')).toBe('MULTi')
    expect(languageCode('fr')).toBe('FR')
  })
})

describe('contentOf', () => {
  it('reads what the name of a release says until the file is probed', () => {
    const fromRelease = file({
      nameFrom: 'release',
      name: { ...name, videoCodec: 'h265', resolution: 2160, hdr: ['dv', 'hdr10plus'], audioCodec: 'eac3', audioChannels: '5.1', group: 'SpK79' },
      languages: ['fr', 'multi'],
    })

    expect(contentOf(fromRelease)).toEqual({
      probed: false,
      video: ['H.265', '2160p', 'Dolby Vision', 'HDR10+'],
      audio: ['EAC3 5.1 FR'],
      subtitles: [],
      group: 'SpK79',
    })
  })

  it('tells what the probe read in the file', () => {
    const probed = file({
      mediaInfo: {
        video: { codec: 'hevc', width: 3840, height: 2160, bitDepth: 10, hdr: ['dv', 'hdr10'] },
        audio: [
          { codec: 'eac3', channels: 6, layout: '5.1(side)', language: 'fr', default: true },
          { codec: 'truehd', channels: 8, language: 'en' },
        ],
        subtitles: [
          { codec: 'subrip', language: 'fr', forced: true },
          { codec: 'hdmv_pgs_subtitle', forced: false },
        ],
      },
    })

    expect(contentOf(probed)).toMatchObject({
      probed: true,
      video: ['H.265', '3840×2160', '10 bits', 'Dolby Vision', 'HDR10'],
      audio: ['EAC3 5.1 FR', 'TrueHD 7.1 EN'],
    })
    expect(contentOf(probed).subtitles).toHaveLength(2)
    expect(contentOf(probed).subtitles[1]).toBe('?')
  })
})

describe('scoreScale', () => {
  it('places the score between the least score and the score cutoff', () => {
    const scale = scoreScale(1600, series)

    expect(scale.score).toBeCloseTo((1600 / (2800 * 1.07)) * 100)
    expect(scale.minimum).toBeCloseTo((200 / (2800 * 1.07)) * 100)
    expect(scale.cutoff).toBeCloseTo((2800 / (2800 * 1.07)) * 100)
  })

  it('keeps a score past every mark on the scale', () => {
    expect(scoreScale(5000, series).score).toBe(100)
    expect(scoreScale(-300, series).score).toBe(0)
    expect(scoreScale(300, undefined)).toEqual({ score: 100 })
  })
})

describe('filesByUnit and termsOf', () => {
  it('index the files by unit and the terms by version', () => {
    const byUnit = filesByUnit([file({ unitId: 1, versionId: 1 }), file({ unitId: 1, versionId: 2 }), file({ unitId: 2 })])
    const terms = termsOf({ items: [], versions: [{ versionId: 462, profile: series }, { versionId: 7 }] })

    expect(byUnit.get(1)).toHaveLength(2)
    expect(byUnit.get(2)).toHaveLength(1)
    expect(terms(462)).toBe(series)
    expect(terms(7)).toBeUndefined()
  })
})

describe('pendingGrab', () => {
  const grab = (id: number, status: Grab['status'], grabbedAt: string): Grab =>
    ({ id, mediaId: 563, unitId: 8889, status, grabbedAt }) as Grab

  it('finds the latest grab of the unit still on its way', () => {
    // S03E07 of The Rings of Power on the live instance: a failed grab, then another.
    const grabs = [grab(65, 'failed', '2026-11-26T14:45:20Z'), grab(144, 'downloading', '2026-11-26T18:05:53Z')]

    expect(pendingGrab(grabs, 8889)?.id).toBe(144)
    expect(pendingGrab(grabs.slice(0, 1), 8889)).toBeUndefined()
    expect(pendingGrab(grabs, 1)).toBeUndefined()
  })
})
