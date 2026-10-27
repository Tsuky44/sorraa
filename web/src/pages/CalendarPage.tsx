import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router'

import { getCalendar } from '../api/client'
import { CALENDAR_DAYS, addDays, byDay, entryLabel, isoDay, weekStart } from '../calendar'
import { fill } from '../decision'
import { formatDate, language, t } from '../i18n'
import { Icon } from '../layout/Icon'
import { Page } from '../layout/Layout'
import { problemText } from './problem'

/** Where a calendar application subscribes to the calendar. */
const FEED = '/api/v1/calendar.ics'

const weekday = new Intl.DateTimeFormat(language, { weekday: 'short', timeZone: 'UTC' })
const monthDay = new Intl.DateTimeFormat(language, { day: 'numeric', timeZone: 'UTC' })
const month = new Intl.DateTimeFormat(language, { month: 'short', timeZone: 'UTC' })

/** What comes out when: films and series on one calendar, four weeks at a time. */
export function CalendarPage() {
  const today = isoDay(new Date())
  const [from, setFrom] = useState(() => weekStart(today))
  const to = addDays(from, CALENDAR_DAYS - 1)
  const calendar = useQuery({ queryKey: ['calendar', from, to], queryFn: () => getCalendar({ from, to }) })
  const days = byDay(calendar.data?.items ?? [])

  const toolbar = (
    <div className="toolbar">
      <a href={FEED} className="button quiet" title={t('calendar.feed.hint')}>
        <Icon name="download" size={16} />
        {t('calendar.feed')}
      </a>
      <div className="actions">
        <button
          type="button"
          className="quiet icon-button"
          aria-label={t('calendar.previous')}
          title={t('calendar.previous')}
          onClick={() => setFrom(addDays(from, -CALENDAR_DAYS))}
        >
          <Icon name="chevronLeft" size={16} />
        </button>
        <button type="button" className="quiet" disabled={from === weekStart(today)} onClick={() => setFrom(weekStart(today))}>
          {t('calendar.today')}
        </button>
        <button
          type="button"
          className="quiet icon-button"
          aria-label={t('calendar.next')}
          title={t('calendar.next')}
          onClick={() => setFrom(addDays(from, CALENDAR_DAYS))}
        >
          <Icon name="chevronRight" size={16} />
        </button>
      </div>
    </div>
  )

  return (
    <Page title={t('nav.calendar')} toolbar={toolbar}>
      <p className="meta">{fill(t('calendar.span'), { from: formatDate(from), to: formatDate(to) })}</p>
      <p role="alert" className="error">
        {calendar.isError ? problemText(calendar.error) : ''}
      </p>
      <div aria-live="polite" className="agenda">
        {calendar.isSuccess && days.length === 0 && <p className="empty">{t('calendar.none')}</p>}
        {days.map(day => (
          <section key={day.date} aria-label={formatDate(day.date)} className="calendar-day" data-today={day.date === today}>
            <h2>
              <span className="visually-hidden">{formatDate(day.date)}</span>
              <span className="weekday" aria-hidden="true">
                {weekday.format(new Date(day.date))}
              </span>
              <span className="day" aria-hidden="true">
                {monthDay.format(new Date(day.date))}
              </span>
              <span className="month" aria-hidden="true">
                {month.format(new Date(day.date))}
              </span>
            </h2>
            <ul>
              {day.entries.map(entry => (
                <li key={entry.unitId}>
                  <Icon name={entry.unitKind === 'episode' ? 'series' : 'movie'} size={16} />
                  <Link to={`/media/${entry.mediaId}`}>{entryLabel(entry)}</Link>
                  {!entry.monitored && <span className="meta">{t('calendar.unmonitored')}</span>}
                  <span className="status" data-status={entry.status}>
                    {t(`status.${entry.status}`)}
                  </span>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    </Page>
  )
}
