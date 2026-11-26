import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Fragment, type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import {
  type GiveUpOptions,
  type Grab,
  type GrabAction,
  type GrabActionResult,
  actOnGrabs,
  listBlockedReleases,
  listGrabs,
  listQueue,
  unblockReleases,
} from '../api/client'
import type { NameOf } from '../choice'
import { fill } from '../decision'
import { formatDateTime, plural, t } from '../i18n'
import { Page, QUEUE } from '../layout/Layout'
import { formatDuration, formatSize, percent } from '../search'
import { ChoiceDetail, ChoiceLine, SelectAllBox, SelectBar, SelectBox, useQualityNames, useSelection } from './ChoiceView'
import { HistorySection } from './HistorySection'
import { problemText } from './problem'

/** How often the queue is read again: the server asks the clients every few seconds. */
const QUEUE_REFRESH = 5000

/** The parts of the activity, each under a tab of its own. */
const TABS = ['queue', 'ended', 'blocklist', 'history'] as const
type Tab = (typeof TABS)[number]

/** What one action on many grabs asks for. */
interface Act {
  action: GrabAction
  ids: number[]
  options?: GiveUpOptions
}

/** The downloads under way, what was grabbed before, the releases turned away and what happened. */
export function ActivityPage() {
  const [params, setParams] = useSearchParams()
  const tab: Tab = TABS.find(name => name === params.get('tab')) ?? 'queue'
  const queue = useQuery({ queryKey: QUEUE, queryFn: listQueue, refetchInterval: QUEUE_REFRESH })
  const history = useQuery({ queryKey: ['grabs', 'history'], queryFn: () => listGrabs({}), refetchInterval: QUEUE_REFRESH * 6 })
  const blocklist = useQuery({ queryKey: BLOCKLIST, queryFn: listBlockedReleases, refetchInterval: QUEUE_REFRESH * 6 })
  const queryClient = useQueryClient()
  const nameOf = useQualityNames()

  const ended = history.data?.filter(grab => !ACTIVE.has(grab.status)) ?? []
  const queueSelection = useSelection(queue.data?.map(grab => grab.id) ?? [])
  const endedSelection = useSelection(ended.map(grab => grab.id))
  const blockSelection = useSelection(blocklist.data?.map(blocked => blocked.id) ?? [])
  const [giveUp, setGiveUp] = useState(false)

  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: ['grabs'] }),
      queryClient.invalidateQueries({ queryKey: BLOCKLIST }),
      queryClient.invalidateQueries({ queryKey: ['events'] }),
    ])
  const act = useMutation({
    mutationFn: ({ action, ids, options }: Act) => actOnGrabs(action, ids, options),
    onSuccess: () => {
      queueSelection.clear()
      endedSelection.clear()
      setGiveUp(false)

      return refresh()
    },
  })
  const unblock = useMutation({
    mutationFn: unblockReleases,
    onSuccess: () => {
      blockSelection.clear()

      return refresh()
    },
  })
  const failure = queue.error ?? history.error ?? blocklist.error ?? act.error ?? unblock.error
  const counts: Partial<Record<Tab, number>> = { queue: queue.data?.length, blocklist: blocklist.data?.length }

  const selectedEnded = ended.filter(grab => endedSelection.selected.has(grab.id))
  const importable = selectedEnded.filter(grab => grab.status === 'import_failed' || grab.status === 'completed').map(grab => grab.id)
  const unblockable = selectedEnded.filter(grab => grab.status === 'failed').map(grab => grab.id)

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
      <p role="status" className="notice">
        {act.isSuccess ? outcomeText(act.data) : unblock.isSuccess ? fill(t('activity.blocklist.removed'), { count: String(unblock.data) }) : ''}
      </p>
      <section aria-labelledby="queue-title" hidden={tab !== 'queue'}>
        <h2 id="queue-title" className="visually-hidden">
          {t('activity.queue')}
        </h2>
        <SelectBar selection={queueSelection}>
          <button type="button" className="danger" disabled={act.isPending} onClick={() => setGiveUp(true)}>
            {t('activity.action.giveup')}
          </button>
          <button
            type="button"
            className="quiet"
            disabled={act.isPending}
            title={t('activity.action.forget.hint')}
            onClick={() => act.mutate({ action: 'forget', ids: queueSelection.ids })}
          >
            {t('activity.action.forget')}
          </button>
        </SelectBar>
        {queue.data?.length === 0 && <p className="empty">{t('activity.queue.none')}</p>}
        {queue.data !== undefined && queue.data.length > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col" className="pick">
                    <SelectAllBox selection={queueSelection} />
                  </th>
                  <th scope="col" className="fold">
                    <span className="visually-hidden">{t('choice.why')}</span>
                  </th>
                  <th scope="col">{t('grabs.column.release')}</th>
                  <th scope="col">{t('grabs.column.status')}</th>
                  <th scope="col">{t('activity.column.progress')}</th>
                  <th scope="col">{t('activity.column.left')}</th>
                  <th scope="col">{t('grabs.column.client')}</th>
                </tr>
              </thead>
              <tbody>
                {queue.data.map(grab => (
                  <GrabRow key={grab.id} grab={grab} nameOf={nameOf} selection={queueSelection} columns={5}>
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
                  </GrabRow>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {giveUp && queueSelection.ids.length > 0 && (
          <GiveUpDialog
            count={queueSelection.ids.length}
            pending={act.isPending}
            onCancel={() => setGiveUp(false)}
            onConfirm={options => act.mutate({ action: 'fail', ids: queueSelection.ids, options })}
          />
        )}
      </section>
      <section aria-labelledby="history-title" hidden={tab !== 'ended'}>
        <h2 id="history-title" className="visually-hidden">
          {t('activity.ended')}
        </h2>
        <SelectBar selection={endedSelection}>
          <button
            type="button"
            className="quiet"
            disabled={act.isPending || importable.length === 0}
            onClick={() => act.mutate({ action: 'import', ids: importable })}
          >
            {fill(t('activity.action.import'), { count: String(importable.length) })}
          </button>
          <button
            type="button"
            className="quiet"
            disabled={act.isPending || unblockable.length === 0}
            onClick={() => act.mutate({ action: 'unblock', ids: unblockable })}
          >
            {fill(t('activity.action.unblock'), { count: String(unblockable.length) })}
          </button>
          <button
            type="button"
            className="quiet"
            disabled={act.isPending}
            title={t('activity.action.remove.hint')}
            onClick={() => act.mutate({ action: 'forget', ids: endedSelection.ids })}
          >
            {t('activity.action.remove')}
          </button>
        </SelectBar>
        {history.data !== undefined && ended.length === 0 && <p className="empty">{t('activity.ended.none')}</p>}
        {ended.length > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col" className="pick">
                    <SelectAllBox selection={endedSelection} />
                  </th>
                  <th scope="col" className="fold">
                    <span className="visually-hidden">{t('choice.why')}</span>
                  </th>
                  <th scope="col">{t('grabs.column.release')}</th>
                  <th scope="col">{t('grabs.column.status')}</th>
                  <th scope="col">{t('grabs.column.indexer')}</th>
                  <th scope="col">{t('grabs.column.client')}</th>
                  <th scope="col">{t('grabs.column.date')}</th>
                </tr>
              </thead>
              <tbody>
                {ended.map(grab => (
                  <GrabRow key={grab.id} grab={grab} nameOf={nameOf} selection={endedSelection} columns={5}>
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
                  </GrabRow>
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
        <SelectBar selection={blockSelection}>
          <button type="button" className="quiet" disabled={unblock.isPending} onClick={() => unblock.mutate(blockSelection.ids)}>
            {fill(t('activity.action.unblock'), { count: String(blockSelection.ids.length) })}
          </button>
        </SelectBar>
        {blocklist.data?.length === 0 && <p className="empty">{t('activity.blocklist.none')}</p>}
        {blocklist.data !== undefined && blocklist.data.length > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col" className="pick">
                    <SelectAllBox selection={blockSelection} />
                  </th>
                  <th scope="col">{t('grabs.column.release')}</th>
                  <th scope="col">{t('activity.blocklist.reason')}</th>
                  <th scope="col">{t('activity.blocklist.date')}</th>
                </tr>
              </thead>
              <tbody>
                {blocklist.data.map(blocked => (
                  <tr key={blocked.id} data-selected={blockSelection.selected.has(blocked.id) || undefined}>
                    <td className="pick">
                      <SelectBox selection={blockSelection} id={blocked.id} name={blocked.releaseName} />
                    </td>
                    <th scope="row" className="path">
                      {blocked.releaseName}
                      <br />
                      <Link to={`/media/${blocked.mediaId}`} className="meta">
                        {blocked.mediaTitle}
                      </Link>
                    </th>
                    <td>{blocked.reason ?? ''}</td>
                    <td>{formatDateTime(blocked.blockedAt)}</td>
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

/** What a batch did: how many grabs were done and how many were left aside. */
function outcomeText(results: readonly GrabActionResult[]): string {
  const done = results.filter(result => result.done).length

  return fill(t('activity.done'), { done: String(done), skipped: String(results.length - done) })
}

const BLOCKLIST = ['blocked-releases'] as const

const ACTIVE: ReadonlySet<Grab['status']> = new Set(['sent', 'queued', 'downloading', 'paused', 'stalled'])
const BAD: ReadonlySet<Grab['status']> = new Set(['failed', 'missing', 'import_failed'])
const STUCK: ReadonlySet<Grab['status']> = new Set(['paused', 'stalled'])

/**
 * A grab as a row: its box, the fold that tells why it was taken, its
 * release and its media, then the cells the table gives; unfolded, the
 * explanation in a row of its own under it.
 */
function GrabRow({
  grab,
  nameOf,
  selection,
  columns,
  children,
}: {
  grab: Grab
  nameOf: NameOf
  selection: ReturnType<typeof useSelection>
  /** How many cells follow the release. */
  columns: number
  children: ReactNode
}) {
  const [open, setOpen] = useState(false)
  const whyId = useId()
  const selected = selection.selected.has(grab.id) || undefined

  return (
    <Fragment>
      <tr data-selected={selected}>
        <td className="pick">
          <SelectBox selection={selection} id={grab.id} name={grab.releaseName} />
        </td>
        <td className="fold">
          {grab.choice !== undefined && (
            <button
              type="button"
              className="ghost fold-button"
              aria-expanded={open}
              aria-controls={whyId}
              aria-label={fill(t('choice.why.row'), { name: grab.releaseName })}
              onClick={() => setOpen(!open)}
            >
              {open ? '▾' : '▸'}
            </button>
          )}
        </td>
        <th scope="row" className="path">
          {grab.releaseName}
          <br />
          <Link to={`/media/${grab.mediaId}`} className="meta">
            {grab.mediaTitle ?? t('library.title')}
          </Link>
          {grab.choice !== undefined && <ChoiceLine choice={grab.choice} nameOf={nameOf} />}
        </th>
        {children}
      </tr>
      {open && grab.choice !== undefined && (
        <tr className="why-row" id={whyId} data-selected={selected}>
          <td />
          <td />
          <td colSpan={columns}>
            <ChoiceDetail choice={grab.choice} nameOf={nameOf} />
          </td>
        </tr>
      )}
    </Fragment>
  )
}

/** Giving up on the selected downloads, with what it leads to. */
function GiveUpDialog({
  count,
  pending,
  onCancel,
  onConfirm,
}: {
  count: number
  pending: boolean
  onCancel: () => void
  onConfirm: (options: GiveUpOptions) => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const [blocklist, setBlocklist] = useState(true)
  const [searchAgain, setSearchAgain] = useState(true)
  const title = fill(plural(count, 'activity.giveup.title'), { count: String(count) })

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  return (
    <dialog ref={dialog} className="confirm-dialog" aria-labelledby={titleId} onClose={onCancel}>
      <form
        method="dialog"
        onSubmit={event => {
          event.preventDefault()
          onConfirm({ blocklist, searchAgain })
        }}
      >
        <h2 id={titleId}>{title}</h2>
        <p className="meta">{t('activity.giveup.text')}</p>
        <label className="option">
          <input type="checkbox" checked={blocklist} onChange={event => setBlocklist(event.target.checked)} />
          <span>
            {t('activity.giveup.blocklist')}
            <br />
            <span className="meta">{t('activity.giveup.blocklist.hint')}</span>
          </span>
        </label>
        <label className="option">
          <input type="checkbox" checked={searchAgain} onChange={event => setSearchAgain(event.target.checked)} />
          <span>
            {t('activity.giveup.search')}
            <br />
            <span className="meta">{t('activity.giveup.search.hint')}</span>
          </span>
        </label>
        <label className="option" data-unavailable>
          <input type="checkbox" disabled />
          <span>
            {t('activity.giveup.client')}
            <br />
            <span className="meta">{t('activity.giveup.client.hint')}</span>
          </span>
        </label>
        <div className="actions">
          <button type="button" className="quiet" onClick={() => dialog.current?.close()}>
            {t('activity.giveup.cancel')}
          </button>
          <button type="submit" className="danger" disabled={pending}>
            {title}
          </button>
        </div>
      </form>
    </dialog>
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
