import { describe, expect, it } from 'vitest'

import type { Decision, GrabChoice } from './api/client'
import {
  alternativeText,
  choiceSummary,
  failureText,
  fileScoreText,
  formatChips,
  formatTerms,
  gainsText,
  heldText,
  replacementText,
  signed,
  triggerText,
} from './choice'

const nameOf = (id: string | undefined) => (id === 'webdl-1080p' ? 'WEBDL-1080p' : id === 'webdl-720p' ? 'WEBDL-720p' : (id ?? ''))

const taken: Decision = {
  accepted: true,
  upgrade: false,
  quality: 'webdl-1080p',
  qualityRank: 2,
  qualityCount: 8,
  revision: 1,
  language: 'wanted',
  formatScore: 690,
  formats: [
    { id: 1, name: '0.5 to 1 GB', score: 600, ladder: 'Size' },
    { id: 2, name: 'French', score: 100 },
    { id: 3, name: 'AAC', score: -10 },
  ],
  rejections: [],
}

const choice: GrabChoice = {
  trigger: 'retry',
  retryOf: { id: 7, releaseName: 'Show.S03E236.VOF.1080p-BYOR' },
  decision: taken,
  profile: { name: '4K & HD', cutoff: 'bluray-1080p', upgradesAllowed: true, minFormatScore: 0, minFormatScoreGain: 10, formatScoreCutoff: 1000 },
  gains: [],
  weighed: 9,
  accepted: 4,
  others: [],
}

describe('choiceSummary', () => {
  it('says what started the grab, what was taken and among how many', () => {
    const parts = choiceSummary(choice, nameOf)
    expect(parts).toHaveLength(5)
    expect(parts[1]).toBe('WEBDL-1080p')
    expect(parts[3]).toContain('+690')
    expect(parts[4]).toMatch(/4/)
    expect(parts[4]).toMatch(/9/)
  })

  it('leaves out the count of a release taken by hand', () => {
    expect(choiceSummary({ ...choice, trigger: 'manual', weighed: 0, accepted: 0 }, nameOf)).toHaveLength(4)
  })

  it('writes out a trigger it has no text for', () => {
    expect(choiceSummary({ ...choice, trigger: 'ask_a_friend' }, nameOf)[0]).toBe('Ask a friend')
  })
})

describe('triggerText', () => {
  it('names the grab a retry follows', () => {
    expect(triggerText(choice)).toContain('Show.S03E236.VOF.1080p-BYOR')
  })
})

describe('formatChips', () => {
  it('names the step of a ladder with its ladder', () => {
    const labels = formatChips(taken).map(chip => chip.label)
    expect(labels[0]).toMatch(/^Size ?: 0.5 to 1 GB$/)
    expect(labels.slice(1)).toEqual(['French', 'AAC'])
    expect(formatChips(taken)[0]?.ladder).toBe(true)
  })
})

describe('formatTerms', () => {
  it('says the total against the thresholds of the profile', () => {
    const terms = formatTerms(choice)
    expect(terms).toContain('690')
    expect(terms).toContain('10')
    expect(terms).toContain('1000')
    expect(formatTerms({ ...choice, profile: { ...choice.profile, formatScoreCutoff: undefined } })).not.toContain('1000')
  })

  it('says the score as a file when the indexer adds to it', () => {
    expect(fileScoreText(taken)).toBeUndefined()
    expect(formatTerms(choice)).not.toContain('650')
    const flagged = { ...taken, fileFormatScore: 650 }
    expect(fileScoreText(flagged)).toContain('650')
    expect(formatTerms({ ...choice, decision: flagged })).toContain('650')
  })
})

describe('alternativeText', () => {
  it('gives the reasons of a refused release', () => {
    const refused = { releaseName: 'x', decision: { ...taken, accepted: false, rejections: [{ reason: 'blocklisted' as const }] } }
    expect(alternativeText(refused, nameOf)).not.toMatch(/Blocklisted/)
  })

  it('says what put an accepted release after the one taken', () => {
    const lesser = { releaseName: 'y', behind: 'quality' as const, decision: { ...taken, quality: 'webdl-720p', qualityRank: 3 } }
    expect(alternativeText(lesser, nameOf)).toContain('WEBDL-720p')
    expect(alternativeText({ ...lesser, behind: 'seeders' as const, seeders: 3 }, nameOf)).toContain('3')
  })
})

describe('heldText and gains', () => {
  it('writes a file in a few words', () => {
    expect(heldText({ quality: 'webdl-720p', revision: 1, languages: [], formatScore: 80 }, nameOf)).toBe('WEBDL-720p · +80')
  })

  it('says what replacing gains, or that it gains nothing', () => {
    expect(gainsText(['quality', 'format_score'])).not.toBe(gainsText([]))
  })

  it('says a first file replaces nothing', () => {
    const file = { quality: 'webdl-1080p', revision: 1, languages: [], formatScore: 690 }
    expect(replacementText({ file, gains: [] }, nameOf)).not.toContain('WEBDL')
    expect(replacementText({ file, replaced: { ...file, quality: 'webdl-720p', formatScore: 80 }, gains: ['quality'] }, nameOf)).toContain('WEBDL-720p · +80')
  })
})

describe('signed and failureText', () => {
  it('signs a score', () => {
    expect([signed(5), signed(0), signed(-10)]).toEqual(['+5', '0', '-10'])
  })

  it('says what a failure led to', () => {
    expect(failureText({ blocklisted: true, searchedAgain: false })).not.toBe(failureText({ blocklisted: false, searchedAgain: true }))
  })
})
