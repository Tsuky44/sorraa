import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'

import { getCalendar } from '../api/client'
import { CALENDAR_DAYS, addDays, byDay, entryLabel, isoDay, weekStart } from '../calendar'
import { fill } from '../decision'
import { formatDate, t } from '../i18n'
import { Page } from '../layout/Layout'
import { problemText } from './problem'

/** Where a calendar application subscribes to the calendar. */
const FEED = '/api/v1/calendar.ics'

/** What comes out when: films and series on one calendar, four weeks at a time. */
export function CalendarPage() {
  const today = isoDay(new Date())
  const [from, setFrom] = useState(() => weekStart(today))
  const to = addDays(from, CALENDAR_DAYS - 1)
  const calendar = useQuery({ queryKey: ['calendar', from, to], queryFn: () => getCalendar({ from, to }) })
  const days = byDay(calendar.data?.items ?? [])

  const toolbar = (
    <div className="toolbar">
      <button type="button" className="quiet" onClick={() => setFrom(addDays(from, -CALENDAR_DAYS))}>
        {t('calendar.previous')}
      </button>
      <button type="button" className="quiet" disabled={from === weekStart(today)} onClick={() => setFrom(weekStart(today))}>
        {t('calendar.today')}
      </button>
      <button type="button" className="quiet" onClick={() => setFrom(addDays(from, CALENDAR_DAYS))}>
        {t('calendar.next')}
      </button>
    </div>
  )

  return (
    <Page title={t('nav.calendar')} toolbar={toolbar}>
      <p className="meta">
        {fill(t('calendar.span'), { from: formatDate(from), to: formatDate(to) })}{' '}
        <a href={FEED}>{t('calendar.feed')}</a> <span>{t('calendar.feed.hint')}</span>
      </p>
      <p role="alert" className="error">
        {calendar.isError ? problemText(calendar.error) : ''}
      </p>
      <div aria-live="polite">
        {calendar.isSuccess && days.length === 0 && <p className="empty">{t('calendar.none')}</p>}
        {days.map(day => (
          <section key={day.date} aria-label={formatDate(day.date)} className="calendar-day" data-today={day.date === today}>
            <h2>{formatDate(day.date)}</h2>
            <ul>
              {day.entries.map(entry => (
                <li key={entry.unitId}>
                  <Link to={`/media/${entry.mediaId}`}>{entryLabel(entry)}</Link>{' '}
                  <span className="status" data-status={entry.status}>
                    {t(`status.${entry.status}`)}
                  </span>
                  {!entry.monitored && <span className="meta"> {t('calendar.unmonitored')}</span>}
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    </Page>
  )
}
