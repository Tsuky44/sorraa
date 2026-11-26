import { describe, expect, it } from 'vitest'

import type { CustomFormat, Decision, FormatLadder, QualityProfile } from './api/client'
import {
  bestScore,
  changed,
  draftOf,
  editOf,
  formatsUsed,
  heldLanguages,
  isScored,
  isSizeLadder,
  marksOf,
  scoreParts,
  simulated,
  sizeBounds,
  sizeConditions,
  standalone,
  strength,
  usersOf,
} from './scoring'

const profile: QualityProfile = {
  id: 4,
  name: '4K & HD',
  qualities: ['webdl-2160p', 'webdl-1080p'],
  cutoff: 'webdl-2160p',
  upgradesAllowed: true,
  languages: ['fr'],
  subtitleLanguages: [],
  languageRequired: true,
  formatScores: [
    { formatId: 1, score: 800 },
    { formatId: 2, score: 0, forbidden: true },
    { formatId: 3, score: 200 },
  ],
  minFormatScore: 200,
  formatScoreCutoff: 2800,
  minFormatScoreGain: 50,
  delayHours: 0,
  rules: { sizeLimits: [], minSeeders: 0, rejectUndersized: false, packUpgradeMinEpisodes: 2, upgradePauseHours: 24 },
  defaultFor: ['series'],
}

const format = (id: number, name: string, ladderId?: number): CustomFormat => ({
  id,
  name,
  inFilename: false,
  conditions: [{ kind: 'size', value: '0-2' }],
  ...(ladderId === undefined ? {} : { ladderId, ladderName: 'Size', position: id }),
})

describe('editing the scores of a profile', () => {
  it('writes back what the profile says, bans included', () => {
    const draft = draftOf(profile, editOf(profile))

    expect(draft.formatScores).toEqual(profile.formatScores)
    expect(draft).toMatchObject({ minFormatScore: 200, formatScoreCutoff: 2800, minFormatScoreGain: 50, defaultFor: ['series'] })
    expect(draft.languageRequired).toBe(true)
    expect(changed(profile, editOf(profile))).toBe(false)
  })

  it('drops an empty score, keeps a ban, and reads an empty cutoff as none', () => {
    const edit = editOf(profile)
    const draft = draftOf(profile, {
      ...edit,
      effects: { ...edit.effects, 1: { score: '', forbidden: false }, 3: { score: '', forbidden: true }, 9: { score: 'abc', forbidden: false } },
      thresholds: { minimum: '', cutoff: '', gain: '0' },
    })

    expect(draft.formatScores).toEqual([
      { formatId: 2, score: 0, forbidden: true },
      { formatId: 3, score: 0, forbidden: true },
    ])
    expect(draft).toMatchObject({ minFormatScore: 0, formatScoreCutoff: 0, minFormatScoreGain: 1 })
  })

  it('sees a change of a score, of a threshold or of a default', () => {
    const edit = editOf(profile)

    expect(changed(profile, { ...edit, effects: { ...edit.effects, 1: { score: '700', forbidden: false } } })).toBe(true)
    expect(changed(profile, { ...edit, thresholds: { ...edit.thresholds, cutoff: '3000' } })).toBe(true)
    expect(changed(profile, { ...edit, defaultFor: ['series', 'movie'] })).toBe(true)
    expect(changed(profile, { ...edit, defaultFor: ['series'] })).toBe(false)
  })
})

describe('what a profile can score', () => {
  const tiers = [format(1, 'Light', 7), format(2, 'Heavy', 7)]
  const ladder: FormatLadder = { id: 7, name: 'Size', perEpisode: true, tiers }
  const formats = [...tiers, format(3, 'x265'), format(5, 'Bad')]

  it('counts the best tier of each ladder and every positive format', () => {
    const effects = { ...editOf(profile).effects, 5: { score: '-500', forbidden: false } }

    expect(standalone(formats).map(entry => entry.name)).toEqual(['x265', 'Bad'])
    expect(bestScore([ladder], formats, effects)).toBe(1000)
  })

  it('tints a score against the highest of its group', () => {
    expect(strength(400, 800)).toBe(0.5)
    expect(strength(undefined, 800)).toBe(0)
    expect(strength(-10, 800)).toBe(0)
  })
})

describe('who uses a format', () => {
  const tiers = [format(1, 'Light', 7), format(2, 'Heavy', 7)]
  const ladder: FormatLadder = { id: 7, name: 'Size', perEpisode: true, tiers }
  const formats = [...tiers, format(3, 'x265'), format(5, 'Bad')]
  const other: QualityProfile = { ...profile, id: 5, name: 'Plain', formatScores: [] }

  it('sees a ladder as counted when one of its tiers is scored or forbidden', () => {
    const effects = editOf(profile).effects

    expect(isScored(tiers, effects)).toBe(true)
    expect(isScored([tiers[1] as CustomFormat], effects)).toBe(true)
    expect(isScored([format(5, 'Bad')], effects)).toBe(false)
    expect(isScored(tiers, { 1: { score: '', forbidden: false } })).toBe(false)
  })

  it('gives the marks of a profile in the order of the formats, bans included', () => {
    expect(marksOf(profile, tiers)).toEqual([800, 'forbidden'])
    expect(marksOf(profile, [format(5, 'Bad')])).toEqual([])
  })

  it('lists only the profiles that count one of the formats', () => {
    expect(usersOf([profile, other], tiers)).toEqual([{ profile, marks: [800, 'forbidden'] }])
    expect(usersOf([profile, other], [format(5, 'Bad')])).toEqual([])
  })

  it('counts the ladders and the formats a profile uses, and its bans', () => {
    expect(formatsUsed(profile, [ladder], formats)).toEqual({ ladders: 1, formats: 1, forbidden: 1 })
    expect(formatsUsed(other, [ladder], formats)).toEqual({ ladders: 0, formats: 0, forbidden: 0 })
  })
})

describe('the simulator', () => {
  it('says the languages of the held file as a MULTi release would hold them', () => {
    expect(heldLanguages('', ['fr'])).toEqual([])
    expect(heldLanguages('en', ['fr'])).toEqual(['en'])
    expect(heldLanguages('multi', ['fr'])).toEqual(['multi', 'fr'])
  })

  it('sends the rows that name a release, sizes in bytes', () => {
    expect(
      simulated([
        { name: ' Show.S01E01.1080p.WEB ', size: '6,4', freeleech: true, episodes: '' },
        { name: 'Show.S01.1080p.WEB', size: '', freeleech: false, episodes: '10' },
        { name: '  ', size: '3', freeleech: false, episodes: '' },
      ]),
    ).toEqual([
      { name: 'Show.S01E01.1080p.WEB', size: 6871947674, flags: ['freeleech'] },
      { name: 'Show.S01.1080p.WEB', packEpisodes: 10 },
    ])
  })

  it('splits a score by ladder, the formats on their own together', () => {
    const decision = {
      formats: [
        { id: 3, name: 'x265', score: 200 },
        { id: 4, name: 'HDR', score: 20 },
        { id: 1, name: '2160p', score: 1000, ladder: 'Resolution' },
        { id: 2, name: 'Heavy', score: 0, ladder: 'Size', forbidden: true },
      ],
    } as unknown as Decision

    expect(scoreParts(decision)).toEqual([
      { ladder: 'Resolution', score: 1000 },
      { ladder: '', score: 220 },
    ])
  })
})

describe('a ladder of sizes', () => {
  it('reads the bounds of a size', () => {
    expect(sizeBounds('2-5')).toEqual(['2', '5'])
    expect(sizeBounds('30-')).toEqual(['30', ''])
    expect(sizeBounds('-4')).toEqual(['', '4'])
  })

  it('is one whose tiers are all one bound of size', () => {
    expect(isSizeLadder([format(1, 'Light', 7)])).toBe(true)
    expect(isSizeLadder([{ ...format(1, 'MULTi', 7), conditions: [{ kind: 'name', value: 'multi' }] }])).toBe(false)
    expect(isSizeLadder([])).toBe(false)
  })

  it('makes each tier start where the one before it ends, the last one open', () => {
    const tier = (upTo: string) => ({ name: upTo, upTo, inFilename: false })

    expect(sizeConditions([tier('2'), tier('5'), tier('99')], '')).toEqual(['0-2', '2-5', '5-'])
  })
})
