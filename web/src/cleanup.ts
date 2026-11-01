import type { CleanupRule, CleanupRuleDraft } from './api/client'

const HOURS_PER_DAY = 24
const MINUTES_PER_HOUR = 60

/** The settings of a cleanup rule as its form holds them: numbers as typed, lists as one line. */
export interface CleanupForm {
  name: string
  /** The id of the download client, as the select holds it; empty for none. */
  downloadClientId: string
  enabled: boolean
  dryRun: boolean
  /** Hours between two runs. */
  everyHours: string
  freeBelowGB: string
  freeTargetGB: string
  /** Days a torrent has to be complete, and idle. */
  minAgeDays: string
  minInactiveDays: string
  crossSeedTag: string
  /** Comma-separated. */
  categories: string
  keepTags: string
}

/** The tag cross-seed gives the torrents it adds. */
export const CROSS_SEED_TAG = 'cross-seed'

/** A number as people type it: no trailing zeros, at most two decimals. */
function plain(value: number): string {
  return String(Math.round(value * 100) / 100)
}

/**
 * The form of a new rule, or of one to change. A new rule starts as a
 * rehearsal, with what a seedbox usually wants: week-old, three-day idle
 * torrents, the cross-seed tag of cross-seed.
 */
export function cleanupFormOf(rule: CleanupRule | null, firstClientId: number | undefined): CleanupForm {
  if (rule === null) {
    return {
      name: '',
      downloadClientId: firstClientId === undefined ? '' : String(firstClientId),
      enabled: true,
      dryRun: true,
      everyHours: '1',
      freeBelowGB: '200',
      freeTargetGB: '400',
      minAgeDays: '7',
      minInactiveDays: '3',
      crossSeedTag: CROSS_SEED_TAG,
      categories: '',
      keepTags: '',
    }
  }

  return {
    name: rule.name,
    downloadClientId: String(rule.downloadClientId),
    enabled: rule.enabled,
    dryRun: rule.dryRun,
    everyHours: plain(rule.intervalMinutes / MINUTES_PER_HOUR),
    freeBelowGB: String(rule.freeBelowGB),
    freeTargetGB: String(rule.freeTargetGB),
    minAgeDays: plain(rule.minAgeHours / HOURS_PER_DAY),
    minInactiveDays: plain(rule.minInactiveHours / HOURS_PER_DAY),
    crossSeedTag: rule.crossSeedTag,
    categories: rule.categories.join(', '),
    keepTags: rule.keepTags.join(', '),
  }
}

/** The entries of a comma-separated line, trimmed, without the empty ones. */
export function listOf(line: string): string[] {
  return line
    .split(',')
    .map(entry => entry.trim())
    .filter(entry => entry !== '')
}

/** What a form asks the API. */
export function cleanupDraftOf(form: CleanupForm): CleanupRuleDraft {
  return {
    name: form.name.trim(),
    downloadClientId: Number(form.downloadClientId),
    enabled: form.enabled,
    dryRun: form.dryRun,
    intervalMinutes: Math.round(Number(form.everyHours) * MINUTES_PER_HOUR),
    freeBelowGB: Number(form.freeBelowGB),
    freeTargetGB: Number(form.freeTargetGB),
    minAgeHours: Math.round(Number(form.minAgeDays) * HOURS_PER_DAY),
    minInactiveHours: Math.round(Number(form.minInactiveDays) * HOURS_PER_DAY),
    crossSeedTag: form.crossSeedTag.trim(),
    categories: listOf(form.categories),
    keepTags: listOf(form.keepTags),
  }
}

/** Whether a form can be saved: what the API refuses is not offered. */
export function cleanupFormValid(form: CleanupForm): boolean {
  const draft = cleanupDraftOf(form)
  const finite = [draft.intervalMinutes, draft.freeBelowGB, draft.freeTargetGB, draft.minAgeHours, draft.minInactiveHours].every(
    Number.isFinite,
  )

  return (
    finite &&
    draft.name !== '' &&
    draft.downloadClientId > 0 &&
    draft.intervalMinutes >= 5 &&
    draft.freeBelowGB >= 1 &&
    draft.freeTargetGB >= draft.freeBelowGB &&
    (draft.minAgeHours ?? 0) >= 0 &&
    (draft.minInactiveHours ?? 0) >= 0
  )
}

/** The draft that changes only whether a rule runs by itself. */
export function cleanupToggled(rule: CleanupRule): CleanupRuleDraft {
  return { ...ruleDraft(rule), enabled: !rule.enabled }
}

function ruleDraft(rule: CleanupRule): CleanupRuleDraft {
  return {
    name: rule.name,
    downloadClientId: rule.downloadClientId,
    enabled: rule.enabled,
    dryRun: rule.dryRun,
    intervalMinutes: rule.intervalMinutes,
    freeBelowGB: rule.freeBelowGB,
    freeTargetGB: rule.freeTargetGB,
    minAgeHours: rule.minAgeHours,
    minInactiveHours: rule.minInactiveHours,
    crossSeedTag: rule.crossSeedTag,
    categories: rule.categories,
    keepTags: rule.keepTags,
  }
}

/** A duration in minutes as a short sentence part: 90 → "1.5 h", 30 → "30 min", 2880 → "2 d". */
export function everyText(minutes: number): string {
  if (minutes >= MINUTES_PER_HOUR * HOURS_PER_DAY && minutes % (MINUTES_PER_HOUR * HOURS_PER_DAY) === 0) {
    return `${minutes / (MINUTES_PER_HOUR * HOURS_PER_DAY)} d`
  }
  if (minutes >= MINUTES_PER_HOUR) return `${plain(minutes / MINUTES_PER_HOUR)} h`

  return `${minutes} min`
}

/** A number of hours as days when it is a whole number of them. */
export function hoursText(hours: number): string {
  if (hours >= HOURS_PER_DAY && hours % HOURS_PER_DAY === 0) return `${hours / HOURS_PER_DAY} d`

  return `${hours} h`
}
