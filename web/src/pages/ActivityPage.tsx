import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router'

import { type Grab, failGrab, importGrab, listBlockedReleases, listGrabs, unblockRelease } from '../api/client'
import { fill } from '../decision'
import { formatDateTime, t } from '../i18n'
import { Page, QUEUE } from '../layout/Layout'
import { HistorySection } from './HistorySection'
import { formatDuration, formatSize, percent } from '../search'
import { problemText } from './problem'

/** How often the queue is read again: the server asks the clients every 20 seconds. */
const QUEUE_REFRESH = 5000

/** The parts of the activity, each under a tab of its own. */
const TABS = ['queue', 'ended', 'blocklist', 'history'] as const
type Tab = (typeof TABS)[number]

/** The downloads under way, what was grabbed before, the releases turned away and what happened. */
export function ActivityPage() {
  const [params, setParams] = useSearchParams()
  const tab: Tab = TABS.find(name => name === params.get('tab')) ?? 'queue'
  const queue = useQuery({
    queryKey: QUEUE,
    queryFn: () => listGrabs({ active: true }),
    refetchInterval: QUEUE_REFRESH,
  })
  const history = useQuery({ queryKey: ['grabs', 'history'], queryFn: () => listGrabs({}), refetchInterval: QUEUE_REFRESH * 6 })
  const queryClient = useQueryClient()
  const blocklist = useQuery({ queryKey: BLOCKLIST, queryFn: listBlockedReleases, refetchInterval: QUEUE_REFRESH * 6 })
  // A grab given up on leaves the queue for the ended ones, and its release joins the blocklist.
  const giveUp = useMutation({
    mutationFn: failGrab,
    onSuccess: () =>
      Promise.all([queryClient.invalidateQueries({ queryKey: ['grabs'] }), queryClient.invalidateQueries({ queryKey: BLOCKLIST })]),
  })
  const unblock = useMutation({ mutationFn: unblockRelease, onSuccess: () => queryClient.invalidateQueries({ queryKey: BLOCKLIST }) })
  // An import that fails again is no error: the grab says why.
  const reimport = useMutation({ mutationFn: importGrab, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['grabs'] }) })
  const failure = queue.error ?? history.error ?? blocklist.error ?? giveUp.error ?? unblock.error ?? reimport.error
  const ended = history.data?.filter(grab => !ACTIVE.has(grab.status)) ?? []
  const counts: Partial<Record<Tab, number>> = { queue: queue.data?.length, blocklist: blocklist.data?.length }

  return (
    <Page title={t('nav.activity')}>
      <nav className="tabs" aria-label={t('activity.tabs')}>
        {TABS.map(name => (
          <button
            key={name}
            type="button"
            className="tab"
            aria-current={tab === name ? 'page' : undefined}
            onClick={() => setParams(name === 'queue' ? {} : { tab: name }, { replace: true })}
          >
            {t(`activity.tab.${name}`)}
            {(counts[name] ?? 0) > 0 && <span className="count">{counts[name]}</span>}
          </button>
        ))}
      </nav>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <section aria-labelledby="queue-title" hidden={tab !== 'queue'}>
        <h2 id="queue-title" className="visually-hidden">
          {t('activity.queue')}
        </h2>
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
                  <th scope="col" className="narrow">
                    <span className="visually-hidden">{t('activity.giveup')}</span>
                  </th>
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
                      <span className="queue-progress">
                        <progress max={1} value={grab.progress} aria-label={`${grab.releaseName} : ${percent(grab.progress)}`} />
                        <span className="ratio">{percent(grab.progress)}</span>
                      </span>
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
                    <td className="narrow">
                      <button
                        type="button"
                        className="quiet"
                        disabled={giveUp.isPending}
                        title={t('activity.giveup.hint')}
                        aria-label={`${t('activity.giveup')} : ${grab.releaseName}`}
                        onClick={() => giveUp.mutate(grab.id)}
                      >
                        {t('activity.giveup')}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <section aria-labelledby="history-title" hidden={tab !== 'ended'}>
        <h2 id="history-title" className="visually-hidden">
          {t('activity.ended')}
        </h2>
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
                  <th scope="col" className="narrow">
                    <span className="visually-hidden">{t('activity.import')}</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {ended.map(grab => (
                  <tr key={grab.id}>
                    <ReleaseCell grab={grab} />
                    <td>
                      <GrabStatus grab={grab} />
                      {grab.message !== undefined && (
                        <>
                          <br />
                          <span className="meta">{grab.message}</span>
                        </>
                      )}
                    </td>
                    <td>{grab.indexer}</td>
                    <td>{grab.downloadClient}</td>
                    <td>{formatDateTime(grab.grabbedAt)}</td>
                    <td className="narrow">
                      {(grab.status === 'import_failed' || grab.status === 'completed') && (
                        <button
                          type="button"
                          className="quiet"
                          disabled={reimport.isPending}
                          aria-label={`${t('activity.import')} : ${grab.releaseName}`}
                          onClick={() => reimport.mutate(grab.id)}
                        >
                          {t('activity.import')}
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <section aria-labelledby="blocklist-title" hidden={tab !== 'blocklist'}>
        <h2 id="blocklist-title" className="visually-hidden">
          {t('activity.blocklist')}
        </h2>
        <p className="meta">{t('activity.blocklist.hint')}</p>
        {blocklist.data?.length === 0 && <p className="empty">{t('activity.blocklist.none')}</p>}
        {blocklist.data !== undefined && blocklist.data.length > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col">{t('grabs.column.release')}</th>
                  <th scope="col">{t('activity.blocklist.reason')}</th>
                  <th scope="col">{t('activity.blocklist.date')}</th>
                  <th scope="col" className="narrow">
                    <span className="visually-hidden">{t('settings.folders.remove')}</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {blocklist.data.map(blocked => (
                  <tr key={blocked.id}>
                    <th scope="row" className="path">
                      {blocked.releaseName}
                      <br />
                      <Link to={`/media/${blocked.mediaId}`} className="meta">
                        {blocked.mediaTitle}
                      </Link>
                    </th>
                    <td>{blocked.reason ?? ''}</td>
                    <td>{formatDateTime(blocked.blockedAt)}</td>
                    <td className="narrow">
                      <button
                        type="button"
                        className="quiet"
                        disabled={unblock.isPending}
                        aria-label={`${t('settings.folders.remove')} : ${blocked.releaseName}`}
                        onClick={() => unblock.mutate(blocked.id)}
                      >
                        {t('settings.folders.remove')}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <div hidden={tab !== 'history'}>
        <HistorySection />
      </div>
    </Page>
  )
}

const BLOCKLIST = ['blocked-releases'] as const

const ACTIVE: ReadonlySet<Grab['status']> = new Set(['sent', 'queued', 'downloading', 'paused', 'stalled'])
const BAD: ReadonlySet<Grab['status']> = new Set(['failed', 'missing', 'import_failed'])
const STUCK: ReadonlySet<Grab['status']> = new Set(['paused', 'stalled'])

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
  const verdict = BAD.has(grab.status) ? 'rejected' : grab.status === 'imported' ? 'accepted' : undefined
  const state = STUCK.has(grab.status) ? 'stuck' : ACTIVE.has(grab.status) ? 'active' : undefined

  return (
    <span className="status" data-verdict={verdict} data-state={state} title={grab.message}>
      {t(`grab.status.${grab.status}`)}
    </span>
  )
}
