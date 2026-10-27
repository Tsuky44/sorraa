import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'

import { type Event, listEvents } from '../api/client'
import { formatDateTime, t } from '../i18n'
import { problemText } from './problem'

const BAD: ReadonlySet<Event['kind']> = new Set(['download_failed', 'import_failed'])
const GOOD: ReadonlySet<Event['kind']> = new Set(['imported', 'upgraded'])

/** What happened: to one media, or to the whole library when no media is given. */
export function HistorySection({ mediaId }: { mediaId?: number }) {
  const events = useQuery({
    queryKey: ['events', mediaId ?? 'all'],
    queryFn: () => listEvents(mediaId),
    refetchInterval: 30000,
  })

  return (
    <section aria-labelledby="history-section-title">
      <h2 id="history-section-title" className="visually-hidden">
        {t('history.title')}
      </h2>
      {events.isError && (
        <p role="alert" className="error">
          {problemText(events.error)}
        </p>
      )}
      {events.data?.length === 0 && <p className="empty">{t('history.none')}</p>}
      {events.data !== undefined && events.data.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">{t('history.column.date')}</th>
                <th scope="col">{t('history.column.event')}</th>
                <th scope="col">{t('history.column.detail')}</th>
              </tr>
            </thead>
            <tbody>
              {events.data.map(event => (
                <tr key={event.id}>
                  <td className="nowrap">{formatDateTime(event.at)}</td>
                  <td>
                    <span className="status" data-verdict={BAD.has(event.kind) ? 'rejected' : GOOD.has(event.kind) ? 'accepted' : undefined}>
                      {t(`event.${event.kind}`)}
                    </span>
                  </td>
                  <th scope="row" className="path">
                    {mediaId === undefined && (
                      <>
                        <Link to={`/media/${event.mediaId}`}>{event.mediaTitle}</Link>
                        <br />
                      </>
                    )}
                    {event.releaseName ?? ''}
                    {event.message !== undefined && (
                      <>
                        {event.releaseName !== undefined && <br />}
                        <span className="meta">{event.message}</span>
                      </>
                    )}
                    {(event.indexer !== undefined || event.downloadClient !== undefined) && (
                      <>
                        <br />
                        <span className="meta">{[event.indexer, event.downloadClient].filter(Boolean).join(' → ')}</span>
                      </>
                    )}
                  </th>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
