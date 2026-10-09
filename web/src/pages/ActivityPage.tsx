import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'

import { type Grab, listGrabs } from '../api/client'
import { fill } from '../decision'
import { formatDateTime, t } from '../i18n'
import { Page } from '../layout/Layout'
import { formatDuration, formatSize, percent } from '../search'
import { problemText } from './problem'

/** How often the queue is read again: the server asks the clients every 20 seconds. */
const QUEUE_REFRESH = 5000

/** The downloads under way, then what was grabbed before. */
export function ActivityPage() {
  const queue = useQuery({
    queryKey: ['grabs', 'queue'],
    queryFn: () => listGrabs({ active: true }),
    refetchInterval: QUEUE_REFRESH,
  })
  const history = useQuery({ queryKey: ['grabs', 'history'], queryFn: () => listGrabs({}), refetchInterval: QUEUE_REFRESH * 6 })
  const failure = queue.error ?? history.error
  const ended = history.data?.filter(grab => !ACTIVE.has(grab.status)) ?? []

  return (
    <Page title={t('nav.activity')}>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <section aria-labelledby="queue-title">
        <h2 id="queue-title">{t('activity.queue')}</h2>
        {queue.data?.length === 0 && <p className="empty">{t('activity.queue.none')}</p>}
        {queue.data !== undefined && queue.data.length > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col">{t('grabs.column.release')}</th>
                  <th scope="col">{t('grabs.column.status')}</th>
                  <th scope="col">{t('activity.column.progress')}</th>
                  <th scope="col">{t('activity.column.left')}</th>
                  <th scope="col">{t('grabs.column.client')}</th>
                </tr>
              </thead>
              <tbody>
                {queue.data.map(grab => (
                  <tr key={grab.id}>
                    <ReleaseCell grab={grab} />
                    <td>
                      <GrabStatus grab={grab} />
                    </td>
                    <td>
                      <progress max={1} value={grab.progress} aria-label={`${grab.releaseName} : ${percent(grab.progress)}`} />{' '}
                      {percent(grab.progress)}
                    </td>
                    <td>
                      {formatSize(grab.sizeLeft)}
                      {grab.etaSeconds !== undefined && (
                        <>
                          <br />
                          <span className="meta">
                            {fill(t('activity.eta'), { time: formatDuration(grab.etaSeconds), speed: formatSize(grab.speed) })}
                          </span>
                        </>
                      )}
                    </td>
                    <td>{grab.downloadClient}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <section aria-labelledby="history-title">
        <h2 id="history-title">{t('activity.ended')}</h2>
        {history.data !== undefined && ended.length === 0 && <p className="empty">{t('activity.ended.none')}</p>}
        {ended.length > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col">{t('grabs.column.release')}</th>
                  <th scope="col">{t('grabs.column.status')}</th>
                  <th scope="col">{t('grabs.column.indexer')}</th>
                  <th scope="col">{t('grabs.column.client')}</th>
                  <th scope="col">{t('grabs.column.date')}</th>
                </tr>
              </thead>
              <tbody>
                {ended.map(grab => (
                  <tr key={grab.id}>
                    <ReleaseCell grab={grab} />
                    <td>
                      <GrabStatus grab={grab} />
                    </td>
                    <td>{grab.indexer}</td>
                    <td>{grab.downloadClient}</td>
                    <td>{formatDateTime(grab.grabbedAt)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </Page>
  )
}

const ACTIVE: ReadonlySet<Grab['status']> = new Set(['sent', 'queued', 'downloading', 'paused', 'stalled'])

function ReleaseCell({ grab }: { grab: Grab }) {
  return (
    <th scope="row" className="path">
      {grab.releaseName}
      <br />
      <Link to={`/media/${grab.mediaId}`} className="meta">
        {grab.mediaTitle ?? t('library.title')}
      </Link>
    </th>
  )
}

/** Where a grab stands, with the reason when it went wrong. */
export function GrabStatus({ grab }: { grab: Grab }) {
  const verdict = grab.status === 'failed' || grab.status === 'missing' ? 'rejected' : grab.status === 'completed' ? 'accepted' : undefined

  return (
    <span className="status" data-verdict={verdict} title={grab.message}>
      {t(`grab.status.${grab.status}`)}
    </span>
  )
}
