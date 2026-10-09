import type { CalendarEntry } from './api/client'

/** How many days one screen of the calendar shows. */
export const CALENDAR_DAYS = 28

/** A day as the API writes it: 2026-10-09. */
export function isoDay(date: Date): string {
  return date.toISOString().slice(0, 10)
}

/** The day that is `days` after an ISO day (before, when negative). */
export function addDays(day: string, days: number): string {
  const date = new Date(`${day}T00:00:00Z`)
  date.setUTCDate(date.getUTCDate() + days)

  return isoDay(date)
}

/** The Monday of the week an ISO day is in. */
export function weekStart(day: string): string {
  const weekday = new Date(`${day}T00:00:00Z`).getUTCDay()

  return addDays(day, weekday === 0 ? -6 : 1 - weekday)
}

/** What comes out on one day. */
export interface CalendarDay {
  date: string
  entries: CalendarEntry[]
}

/** The entries of a calendar by day, in order; days when nothing comes out are left out. */
export function byDay(entries: readonly CalendarEntry[]): CalendarDay[] {
  const days: CalendarDay[] = []
  for (const entry of entries) {
    const last = days[days.length - 1]
    if (last !== undefined && last.date === entry.date) last.entries.push(entry)
    else days.push({ date: entry.date, entries: [entry] })
  }

  return days
}

/** The film, or the series with the number and the title of its episode. */
export function entryLabel(entry: CalendarEntry): string {
  if (entry.unitKind !== 'episode') return entry.mediaTitle
  const two = (n: number | undefined) => String(n ?? 0).padStart(2, '0')
  const code = `S${two(entry.seasonNumber)}E${two(entry.episodeNumber)}`

  return entry.title === undefined ? `${entry.mediaTitle} · ${code}` : `${entry.mediaTitle} · ${code} · ${entry.title}`
}
