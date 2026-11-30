import type { Alternative, Decision, GrabChoice, HeldFile, Replacement } from './api/client'
import { fill } from './decision'
import { t } from './i18n'
import { languageName } from './languages'
import { describe, rejectionText } from './visibility'

/** Turns the id of a quality into its name. */
export type NameOf = (qualityId: string | undefined) => string

/** A score as an explanation writes it: signed. */
export function signed(score: number): string {
  return score > 0 ? `+${score}` : String(score)
}

/** A custom format a release has, as a chip says it: the step of its ladder, and its score. */
export interface FormatChip {
  label: string
  score: number
  forbidden: boolean
  ladder: boolean
}

export function formatChips(decision: Decision): FormatChip[] {
  return decision.formats.map(format => ({
    label: format.ladder === undefined || format.ladder === '' ? format.name : fill(t('choice.formats.tier'), { ladder: format.ladder, tier: format.name }),
    score: format.score,
    forbidden: format.forbidden === true,
    ladder: format.ladder !== undefined && format.ladder !== '',
  }))
}

/** What a file is, in a few words: its quality, its languages, its score. */
export function heldText(held: HeldFile, nameOf: NameOf): string {
  const parts = [nameOf(held.quality)]
  if (held.languages.length > 0) parts.push(held.languages.map(languageName).join(', '))
  parts.push(signed(held.formatScore))

  return parts.join(' · ')
}

/** What replacing a file gains, in words, or that it gains nothing the profile counts. */
export function gainsText(gains: readonly string[]): string {
  if (gains.length === 0) return t('choice.gains.none')

  return fill(t('choice.gains'), { gains: gains.map(gain => describe('gain', gain)).join(', ') })
}

/** The line every grab shows: what started it, the quality, the language, the score, and among how many. */
export function choiceSummary(choice: GrabChoice, nameOf: NameOf): string[] {
  const { decision } = choice
  const parts = [describe('choice.short', choice.trigger), nameOf(decision.quality)]
  if (decision.language !== undefined) {
    parts.push(describe('choice.lang', decision.multilingual === true ? 'multilingual' : decision.language))
  }
  if (decision.formats.length > 0) parts.push(fill(t('choice.formats.score'), { score: signed(decision.formatScore) }))
  if (choice.weighed > 0) {
    parts.push(
      choice.accepted <= 1
        ? fill(t('choice.weighed.alone'), { weighed: String(choice.weighed) })
        : fill(t('choice.weighed'), { accepted: String(choice.accepted), weighed: String(choice.weighed) }),
    )
  }

  return parts
}

/** What started a grab, in a sentence. */
export function triggerText(choice: GrabChoice): string {
  return describe('choice.trigger', choice.trigger, { release: choice.retryOf?.releaseName ?? '' })
}

/** Where the quality of the release stands in the profile. */
export function qualityText(choice: GrabChoice, nameOf: NameOf): string[] {
  const { decision, profile } = choice
  const lines = [
    decision.qualityRank === undefined
      ? fill(t('choice.quality.refused'), { quality: nameOf(decision.quality), profile: profile.name })
      : fill(t('choice.quality'), {
          quality: nameOf(decision.quality),
          rank: String(decision.qualityRank),
          count: String(decision.qualityCount),
          profile: profile.name,
        }),
  ]
  if (profile.cutoff !== '') lines.push(fill(t('choice.quality.cutoff'), { cutoff: nameOf(profile.cutoff) }))
  if (!profile.upgradesAllowed) lines.push(t('choice.quality.noUpgrades'))

  return lines
}

/** The language of the release against what the profile wants. */
export function languageText(decision: Decision): string {
  if (decision.language === undefined) return t('choice.language.none')

  return describe('choice.language', decision.multilingual === true ? 'multilingual' : decision.language)
}

/** The total of the formats against the thresholds of the profile. */
export function formatTerms(choice: GrabChoice): string {
  const { profile } = choice
  const terms = fill(t('choice.formats.terms'), {
    score: String(choice.decision.formatScore),
    minimum: String(profile.minFormatScore),
    gain: String(profile.minFormatScoreGain),
  })

  const cutoff = profile.formatScoreCutoff === undefined ? '' : fill(t('choice.formats.cutoff'), { cutoff: String(profile.formatScoreCutoff) })
  const asFile = fileScoreText(choice.decision)

  return terms + cutoff + (asFile === undefined ? '' : ` · ${asFile}`)
}

/** What a release scores as the file it would become, when its indexer adds to its score: what a held file is compared with. */
export function fileScoreText(decision: Decision): string | undefined {
  if (decision.fileFormatScore === undefined) return undefined

  return fill(t('choice.formats.asFile'), { score: String(decision.fileFormatScore) })
}

/** Why another release was not taken: its reasons, or what put it after. */
export function alternativeText(alternative: Alternative, nameOf: NameOf): string {
  if (alternative.behind === undefined) {
    const reasons = alternative.decision.rejections.map(rejection => rejectionText(rejection, nameOf)).join(' ')

    return fill(t('choice.other.refused'), { reasons })
  }
  const criterion = describe('behind', alternative.behind, {
    quality: nameOf(alternative.decision.quality),
    score: String(alternative.decision.formatScore),
    seeders: String(alternative.seeders ?? 0),
  })
  return fill(t('choice.other.behind'), { criterion })
}

/** What an import placed against what it replaced. */
export function replacementText(replacement: Replacement, nameOf: NameOf): string {
  if (replacement.replaced === undefined) return t('replacement.first')

  return `${fill(t('replacement.replaces'), { from: heldText(replacement.replaced, nameOf), to: heldText(replacement.file, nameOf) })} ${gainsText(replacement.gains)}`
}

/** What a failure led to. */
export function failureText(failure: { blocklisted: boolean; searchedAgain: boolean }): string {
  return `${t(failure.blocklisted ? 'failure.blocked' : 'failure.notBlocked')} · ${t(failure.searchedAgain ? 'failure.searched' : 'failure.notSearched')}`
}
