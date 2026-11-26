import type { ReactNode } from 'react'

import type { LibraryItem, MediaSummary } from '../api/client'
import { fill } from '../decision'
import { formatDate, language, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { type TitleState, seriesOver, titleState } from '../library'

/* The state of a title at a glance (ADR 0048): a chip and a bar in the colour
   of the state, never told by the hue alone, and a flag for a series that is
   over. */

const dayMonth = new Intl.DateTimeFormat(language, { day: 'numeric', month: 'short', timeZone: 'UTC' })

/** A date of the API as a day and a month: "3 déc.". */
function shortDate(value: string): string {
  const date = new Date(value)

  return Number.isNaN(date.getTime()) ? value : dayMonth.format(date)
}

/** The state of a title in words, as the chip says it. */
export function stateText(summary: MediaSummary, cutoffMark: boolean): string {
  const counts = { held: String(summary.held), released: String(summary.released) }
  const state = titleState(summary)
  const text =
    state === 'upcoming'
      ? summary.nextRelease === undefined
        ? t('titleState.upcoming')
        : fill(t('titleState.upcoming.date'), { date: formatDate(summary.nextRelease) })
      : fill(t(`titleState.${state}`), counts)

  return cutoffMark && summary.belowCutoff > 0
    ? `${text}, ${fill(t('titleState.cutoff'), { count: String(summary.belowCutoff) })}`
    : text
}

function downloadText(downloads: number): string {
  return downloads > 1 ? fill(t('titleState.downloading.many'), { count: String(downloads) }) : t('titleState.downloading')
}

/** What a chip shows for a state: a check, the count held out of those out, a magnifier, the date to come. */
function ChipContent({ state, summary }: { state: TitleState; summary: Pick<MediaSummary, 'held' | 'released' | 'nextRelease'> }) {
  switch (state) {
    case 'complete':
      return <Icon name="check" size={13} />
    case 'partial':
      return (
        <span>
          {summary.held}/{summary.released}
        </span>
      )
    case 'empty':
      return <Icon name="search" size={13} />
    case 'upcoming':
      return (
        <>
          <Icon name="calendar" size={13} />
          {summary.nextRelease !== undefined && <span>{shortDate(summary.nextRelease)}</span>}
        </>
      )
  }
}

/** The chip of the state of a title, then one for the downloads under way; their meaning is written for screen readers. */
export function StateChips({ summary, downloads, cutoffMark }: { summary: MediaSummary; downloads: number; cutoffMark: boolean }) {
  const state = titleState(summary)
  const said = stateText(summary, cutoffMark)

  return (
    <span className="state-chips">
      <span className="state-chip" data-state={state} title={said} aria-hidden="true">
        <ChipContent state={state} summary={summary} />
        {cutoffMark && summary.belowCutoff > 0 && <Icon name="arrowUp" size={12} />}
      </span>
      {downloads > 0 && (
        <span className="state-chip" data-state="downloading" title={downloadText(downloads)} aria-hidden="true">
          <Icon name="download" size={13} />
        </span>
      )}
      <span className="visually-hidden">{downloads > 0 ? `${said}. ${downloadText(downloads)}.` : `${said}.`}</span>
    </span>
  )
}

/** How much of what came out is on disk, as a bar in the colour of the state; nothing while nothing came out. */
export function StateBar({ summary }: { summary: MediaSummary }) {
  if (summary.released === 0) return null

  return (
    <span className="bar" data-state={titleState(summary)} data-complete={summary.held === summary.released} aria-hidden="true">
      <span style={{ width: `${(summary.held / summary.released) * 100}%` }} />
    </span>
  )
}

/** "Ended" or "Canceled" with a flag, for a series no new episode of is expected; nothing otherwise. */
export function SeriesFlag({ status }: { status: LibraryItem['seriesStatus'] }) {
  if (!seriesOver(status)) return null

  return (
    <span className="series-flag" title={t('titleState.legend.ended')}>
      <Icon name="flag" size={12} />
      {t(`series.${status}`)}
    </span>
  )
}

/** What each sign of the state means, at the foot of the library. */
export function StateLegend({ cutoffMark }: { cutoffMark: boolean }) {
  const sample = { held: 3, released: 5 }
  const items: { key: string; sign: ReactNode; text: string }[] = [
    { key: 'complete', sign: <ChipContent state="complete" summary={sample} />, text: t('titleState.legend.complete') },
    { key: 'partial', sign: <ChipContent state="partial" summary={sample} />, text: t('titleState.legend.partial') },
    { key: 'empty', sign: <ChipContent state="empty" summary={sample} />, text: t('titleState.legend.empty') },
    { key: 'downloading', sign: <Icon name="download" size={13} />, text: t('titleState.legend.downloading') },
    { key: 'upcoming', sign: <ChipContent state="upcoming" summary={sample} />, text: t('titleState.legend.upcoming') },
  ]

  return (
    <aside className="state-legend" aria-label={t('titleState.legend')}>
      <ul>
        {items.map(item => (
          <li key={item.key}>
            <span className="state-chip" data-state={item.key} aria-hidden="true">
              {item.sign}
            </span>
            {item.text}
          </li>
        ))}
        {cutoffMark && (
          <li>
            <span className="state-chip" data-state="complete" aria-hidden="true">
              <Icon name="check" size={13} />
              <Icon name="arrowUp" size={12} />
            </span>
            {t('titleState.legend.cutoff')}
          </li>
        )}
        <li>
          <span className="series-flag" aria-hidden="true">
            <Icon name="flag" size={12} />
            {t('series.ended')}
          </span>
          {t('titleState.legend.ended')}
        </li>
        <li>
          <span className="poster-flag" data-monitored="false" aria-hidden="true">
            <Icon name="bookmark" size={12} />
          </span>
          {t('titleState.legend.unmonitored')}
        </li>
      </ul>
    </aside>
  )
}
