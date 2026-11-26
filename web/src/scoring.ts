import type {
  CustomFormat,
  Decision,
  FormatLadder,
  MediaKind,
  QualityProfile,
  QualityProfileDraft,
  SimulatedRelease,
} from './api/client'

/** What a profile being edited makes of one custom format: a score as typed, or a ban. */
export interface Effect {
  /** The score as typed; empty when the format is not counted. */
  score: string
  forbidden: boolean
}

/** The effects of a profile being edited, by custom format. */
export type Effects = Readonly<Record<number, Effect>>

/** The score thresholds of a profile, as typed. */
export interface Thresholds {
  minimum: string
  cutoff: string
  gain: string
}

/** Everything the scoring screen changes in a profile. */
export interface ScoringEdit {
  effects: Effects
  thresholds: Thresholds
  defaultFor: readonly MediaKind[]
}

/** What a stored profile says, as the scoring screen edits it. */
export function editOf(profile: QualityProfile): ScoringEdit {
  const effects: Record<number, Effect> = {}
  for (const entry of profile.formatScores) {
    effects[entry.formatId] = entry.forbidden === true ? { score: '', forbidden: true } : { score: String(entry.score), forbidden: false }
  }

  return {
    effects,
    thresholds: {
      minimum: String(profile.minFormatScore),
      cutoff: profile.formatScoreCutoff === 0 ? '' : String(profile.formatScoreCutoff),
      gain: String(profile.minFormatScoreGain),
    },
    defaultFor: profile.defaultFor,
  }
}

/** A whole number as typed, or the fallback when it is not one. */
function whole(text: string, fallback: number): number {
  const value = Number(text.trim())

  return text.trim() !== '' && Number.isInteger(value) ? value : fallback
}

/** The score a typed effect stands for; undefined when the format is not counted or forbidden. */
export function scoreOf(effect: Effect | undefined): number | undefined {
  if (effect === undefined || effect.forbidden || effect.score.trim() === '') return undefined
  const value = Number(effect.score)

  return Number.isInteger(value) ? value : undefined
}

/** The scores and bans of an edit, as a profile stores them, by format. */
export function formatScoresOf(effects: Effects): QualityProfileDraft['formatScores'] {
  const formatScores: QualityProfileDraft['formatScores'] = []
  for (const [id, effect] of Object.entries(effects)) {
    const score = scoreOf(effect)
    if (effect.forbidden) formatScores.push({ formatId: Number(id), score: 0, forbidden: true })
    else if (score !== undefined) formatScores.push({ formatId: Number(id), score })
  }

  return formatScores.sort((a, b) => a.formatId - b.formatId)
}

/** The score thresholds as a profile stores them; what is not a whole number keeps its default. */
export function thresholdsOf(thresholds: Thresholds): Pick<QualityProfileDraft, 'minFormatScore' | 'formatScoreCutoff' | 'minFormatScoreGain'> {
  return {
    minFormatScore: whole(thresholds.minimum, 0),
    formatScoreCutoff: Math.max(whole(thresholds.cutoff, 0), 0),
    minFormatScoreGain: Math.max(whole(thresholds.gain, 1), 1),
  }
}

/** The draft that makes a profile say what the scoring screen shows; the rest of the profile stays. */
export function draftOf(profile: QualityProfile, edit: ScoringEdit): QualityProfileDraft {
  return {
    name: profile.name,
    qualities: profile.qualities,
    cutoff: profile.cutoff,
    upgradesAllowed: profile.upgradesAllowed,
    languages: profile.languages,
    subtitleLanguages: profile.subtitleLanguages,
    languageRequired: profile.languageRequired,
    delayHours: profile.delayHours,
    rules: profile.rules,
    formatScores: formatScoresOf(edit.effects),
    ...thresholdsOf(edit.thresholds),
    defaultFor: [...edit.defaultFor],
  }
}

/** Whether an edit differs from what the profile stores. */
export function changed(profile: QualityProfile, edit: ScoringEdit): boolean {
  const stored = draftOf(profile, editOf(profile))
  const typed = draftOf(profile, edit)
  const kinds = (list: readonly MediaKind[]) => [...list].sort().join(',')

  return (
    JSON.stringify(stored.formatScores) !== JSON.stringify(typed.formatScores) ||
    stored.minFormatScore !== typed.minFormatScore ||
    stored.formatScoreCutoff !== typed.formatScoreCutoff ||
    stored.minFormatScoreGain !== typed.minFormatScoreGain ||
    kinds(stored.defaultFor ?? []) !== kinds(typed.defaultFor ?? [])
  )
}

/** The custom formats that are not tiers of a ladder, by name. */
export function standalone(formats: readonly CustomFormat[]): CustomFormat[] {
  return formats.filter(format => format.ladderId === undefined)
}

/** The highest score an edit gives among the given formats, 1 at least: what the tints are scaled to. */
export function highest(formats: readonly CustomFormat[], effects: Effects): number {
  return Math.max(1, ...formats.map(format => scoreOf(effects[format.id]) ?? 0))
}

/** How strongly a score is tinted, from 0 (none) to 1 (the highest of its group). */
export function strength(score: number | undefined, top: number): number {
  if (score === undefined || score <= 0) return 0

  return Math.min(score / top, 1)
}

/** The most a release can score with an edit: the best tier of each ladder and every positive format. */
export function bestScore(ladders: readonly FormatLadder[], formats: readonly CustomFormat[], effects: Effects): number {
  const best = (tiers: readonly CustomFormat[]) => Math.max(0, ...tiers.map(tier => scoreOf(effects[tier.id]) ?? 0))

  return (
    ladders.reduce((sum, ladder) => sum + best(ladder.tiers), 0) +
    standalone(formats).reduce((sum, format) => sum + Math.max(scoreOf(effects[format.id]) ?? 0, 0), 0)
  )
}

/** Whether an edit scores or forbids one of the given formats at least: a ladder it does not is folded away. */
export function isScored(formats: readonly CustomFormat[], effects: Effects): boolean {
  return formats.some(format => effects[format.id]?.forbidden === true || scoreOf(effects[format.id]) !== undefined)
}

/** What a stored profile makes of a format: its score, a ban, or nothing when it does not count it. */
export type Mark = number | 'forbidden'

/** The marks a profile gives to the given formats, in their order, leaving out those it does not count. */
export function marksOf(profile: QualityProfile, formats: readonly CustomFormat[]): Mark[] {
  return formats.flatMap(format => {
    const entry = profile.formatScores.find(score => score.formatId === format.id)
    if (entry === undefined) return []

    return [entry.forbidden === true ? 'forbidden' : entry.score]
  })
}

/** The profiles that count one of the given formats, with what they make of them: who uses a format or a ladder. */
export function usersOf(profiles: readonly QualityProfile[], formats: readonly CustomFormat[]): { profile: QualityProfile; marks: Mark[] }[] {
  return profiles.flatMap(profile => {
    const marks = marksOf(profile, formats)

    return marks.length === 0 ? [] : [{ profile, marks }]
  })
}

/** How much of the formats a profile uses: the ladders and the formats on their own it counts, and how many it forbids. */
export function formatsUsed(
  profile: QualityProfile,
  ladders: readonly FormatLadder[],
  formats: readonly CustomFormat[],
): { ladders: number; formats: number; forbidden: number } {
  const effects = editOf(profile).effects

  return {
    ladders: ladders.filter(ladder => isScored(ladder.tiers, effects)).length,
    formats: standalone(formats).filter(format => isScored([format], effects)).length,
    forbidden: profile.formatScores.filter(score => score.forbidden === true).length,
  }
}

/** A release of the simulator, as typed. */
export interface SimulatorRow {
  name: string
  /** The size in gigabytes, as typed; empty when unknown. */
  size: string
  freeleech: boolean
  /** The episodes of a season pack, as typed; empty when unknown. */
  episodes: string
}

const GIGABYTE = 1024 ** 3

/** The releases to simulate: the rows that name one, sizes in bytes. */
export function simulated(rows: readonly SimulatorRow[]): SimulatedRelease[] {
  return rows
    .filter(row => row.name.trim() !== '')
    .map(row => {
      const size = Number(row.size.replace(',', '.'))
      const episodes = Number(row.episodes)

      return {
        name: row.name.trim(),
        ...(row.size.trim() !== '' && Number.isFinite(size) && size > 0 ? { size: Math.round(size * GIGABYTE) } : {}),
        ...(row.freeleech ? { flags: ['freeleech' as const] } : {}),
        ...(Number.isInteger(episodes) && episodes > 0 ? { packEpisodes: episodes } : {}),
      }
    })
}

/**
 * The audio languages of the held file, as the simulator sends them: the one
 * picked, or for MULTi what a MULTi release holds; none when it is not known,
 * which stands for the original language of the title.
 */
export function heldLanguages(choice: string, multiLanguages: readonly string[]): string[] {
  if (choice === '') return []

  return choice === 'multi' ? ['multi', ...multiLanguages] : [choice]
}

/** One share of the score of a release: a ladder, or the formats on their own together. */
export interface ScorePart {
  /** The name of the ladder; empty for the formats on their own. */
  ladder: string
  score: number
}

/** The score of a decision split by ladder, the ladders first, in the order met. */
export function scoreParts(decision: Decision): ScorePart[] {
  const parts: ScorePart[] = []
  let alone = 0
  for (const match of decision.formats) {
    if (match.forbidden === true) continue
    if (match.ladder === undefined) alone += match.score
    else parts.push({ ladder: match.ladder, score: match.score })
  }
  if (alone !== 0) parts.push({ ladder: '', score: alone })

  return parts
}

/** The bounds of a size condition ("2-5", "30-", "-4") as two texts, either one empty. */
export function sizeBounds(value: string): [string, string] {
  const cut = value.indexOf('-')
  if (cut < 0) return [value, '']

  return [value.slice(0, cut).trim(), value.slice(cut + 1).trim()]
}

/** A tier of a ladder of sizes being edited: its name and where it ends. */
export interface SizeTier {
  id?: number
  name: string
  /** The upper bound in gigabytes, as typed; empty for the last tier, which has none. */
  upTo: string
  inFilename: boolean
}

/** Whether every tier of a ladder is one bound of size, which the editor shows as a scale. */
export function isSizeLadder(tiers: readonly CustomFormat[]): boolean {
  return (
    tiers.length > 0 &&
    tiers.every(tier => tier.conditions.length === 1 && tier.conditions[0]?.kind === 'size' && tier.conditions[0].negate !== true)
  )
}

/** The size conditions of the tiers of a scale: each starts where the one before it ends. */
export function sizeConditions(tiers: readonly SizeTier[], from: string): string[] {
  let least = from.trim() === '' ? '0' : from.trim()

  return tiers.map((tier, index) => {
    const most = index === tiers.length - 1 ? '' : tier.upTo.trim()
    const value = `${least}-${most}`
    least = most

    return value
  })
}

/** The query key of the format ladders, shared by every screen that lists them. */
export const FORMAT_LADDERS = ['format-ladders'] as const
