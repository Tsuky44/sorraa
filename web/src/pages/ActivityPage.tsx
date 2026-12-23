import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Fragment, type ReactNode, useId, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import { type ActivityScope, followable, relaunchable } from '../activity'
import {
  type ActivityCriteria,
  type GiveUpOptions,
  type Grab,
  type GrabAction,
  type GrabActionResult,
  type DownloadLoad,
  type GrabPage,
  type ImportLoad,
  actOnGrabs,
  findBlockedReleases,
  findGrabs,
  findQueue,
  getGrab,
  unblockReleases,
} from '../api/client'
import type { NameOf } from '../choice'
import { fill } from '../decision'
import { type QueueGroup, groupGrabs, refreshOf, stageOf } from '../grabStage'
import { formatDateTime, plural, t } from '../i18n'
import { Page } from '../layout/Layout'
import { useModal } from '../layout/modal'
import {
  ActivityChips,
  ActivityFiltersPanel,
  ActivityToolbar,
  Highlight,
  MoreRows,
  ValueButton,
  formatCount,
  useActivityCriteria,
  useSavedActivityFilters,
} from './ActivityFilters'
import { ChoiceDetail, ChoiceLine, type Selection, SelectAllBox, SelectBar, SelectBox, useQualityNames, useSelection } from './ChoiceView'
import { FollowText, GrabTimes, StageActions, StageBar, StagePill, StageTimeline, StageWhy, Steps, stageSince, useNow } from './GrabStage'
import { HistorySection } from './HistorySection'
import { problemText } from './problem'

/** How often the queue is read again: the server asks the clients every few seconds. */
const QUEUE_REFRESH = 5000

/** How often an open row is read again: its client is asked about it at every pass, every 5 s (ADR 0054). */
const WATCH_REFRESH = 3000

/** How many ended grabs or blocked releases a page brings; the next comes while scrolling. */
const PAGE_SIZE = 100

/** The parts of the activity, each under a tab of its own. */
const TABS = ['queue', 'ended', 'blocklist', 'history'] as const
type Tab = (typeof TABS)[number]

/** What one action on many grabs asks for. */
interface Act {
  action: GrabAction
  ids: number[]
  options?: GiveUpOptions
}

/**
 * The downloads under way, what was grabbed before, the releases turned
 * away and what happened. Only the tab shown is read with its criteria; the
 * address holds them (ADR 0045), and another tab starts without any.
 */
export function ActivityPage() {
  const [params, setParams] = useSearchParams()
  const tab: Tab = TABS.find(name => name === params.get('tab')) ?? 'queue'
  const queue = useQuery({
    queryKey: ['grabs', 'queue-tab', 'whole'],
    queryFn: () => findGrabs({ tab: 'queue', criteria: {}, limit: 1 }),
    refetchInterval: QUEUE_REFRESH,
  })
  const ended = useQuery({
    queryKey: ['grabs', 'ended', 'whole'],
    queryFn: () => findGrabs({ tab: 'ended', criteria: {}, limit: 1 }),
    refetchInterval: QUEUE_REFRESH * 6,
  })
  const blocked = useQuery({
    queryKey: [...BLOCKLIST, 'whole'],
    queryFn: () => findBlockedReleases({ criteria: {}, limit: 1 }),
    refetchInterval: QUEUE_REFRESH * 6,
  })
  const counts: Partial<Record<Tab, number>> = { queue: queue.data?.total, ended: ended.data?.total, blocklist: blocked.data?.total }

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
      {tab === 'queue' && <QueueSection whole={queue.data?.total} />}
      {tab === 'ended' && <EndedSection whole={ended.data?.total} />}
      {tab === 'blocklist' && <BlocklistSection whole={blocked.data?.total} />}
      {tab === 'history' && <HistorySection />}
    </Page>
  )
}

/** The bar of a tab: its search, segments, filter panel and chips, and the criteria it holds. */
function useTabFilters(scope: ActivityScope) {
  const filters = useActivityCriteria(scope)
  const [panel, setPanel] = useState(false)
  const saved = useSavedActivityFilters(scope)
  const filtered = Object.keys(filters.normal).length > 0

  const bar = (counts: Readonly<Record<string, number>> | undefined, total: number | undefined, whole: number | undefined): ReactNode => (
    <>
      <ActivityToolbar
        scope={scope}
        criteria={filters.criteria}
        typed={filters.typed}
        onType={filters.setTyped}
        counts={counts}
        total={total}
        whole={filtered ? whole : undefined}
        onApply={filters.apply}
        onFilters={() => setPanel(true)}
      />
      <ActivityChips scope={scope} criteria={filters.criteria} saved={saved} onApply={filters.apply} />
      {panel && (
        <ActivityFiltersPanel scope={scope} criteria={filters.criteria} saved={saved} onApply={filters.apply} onClose={() => setPanel(false)} />
      )}
    </>
  )

  return { ...filters, filtered, bar }
}

/** The counts of statuses of the first page of grabs, by status. */
function statusCounts(page: GrabPage | undefined): Record<string, number> | undefined {
  return page?.statuses === undefined ? undefined : Object.fromEntries(page.statuses.map(count => [count.status, count.count]))
}

/** Acting on many grabs, then reading the activity again. */
function useGrabActions(onDone: () => void) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ action, ids, options }: Act) => actOnGrabs(action, ids, options),
    onSuccess: () => {
      onDone()

      return refreshActivity(queryClient)
    },
  })
}

function refreshActivity(queryClient: ReturnType<typeof useQueryClient>) {
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: ['grabs'] }),
    queryClient.invalidateQueries({ queryKey: BLOCKLIST }),
    queryClient.invalidateQueries({ queryKey: ['events'] }),
  ])
}

/** Nothing listed: none at all, or none the criteria keep, with the way back. */
function Empty({ filtered, none, onClear }: { filtered: boolean; none: string; onClear: () => void }) {
  return (
    <div className="empty">
      <p>{filtered ? t('activity.empty.filtered') : none}</p>
      {filtered && (
        <button type="button" className="quiet" onClick={onClear}>
          {t('library.filters.clear')}
        </button>
      )}
    </div>
  )
}

/** What a click on a value of a grab narrows the list to. */
interface GrabNarrow {
  search: string | undefined
  status: (status: Grab['status']) => void
  indexer: (name: string) => void
  client: (name: string) => void
}

function narrowGrabs(criteria: ActivityCriteria, apply: (criteria: ActivityCriteria) => void): GrabNarrow {
  const add = (key: 'indexer' | 'downloadClient', name: string) =>
    apply({ ...criteria, [key]: [...(criteria[key] ?? []).filter(other => other !== name), name] })

  return {
    search: criteria.q,
    status: status => apply({ ...criteria, status: [status] }),
    indexer: name => add('indexer', name),
    client: name => add('downloadClient', name),
  }
}

/**
 * What is not in the library yet, whole, by stage, the closest to the library first (ADR 0054): every grab the
 * criteria keep can be selected.
 */
function QueueSection({ whole }: { whole: number | undefined }) {
  const filters = useTabFilters('queue')
  const queue = useQuery({ queryKey: ['grabs', 'queue-tab', filters.normal], queryFn: () => findQueue(filters.normal), refetchInterval: query => refreshOf(query.state.data?.items, QUEUE_REFRESH) })
  const nameOf = useQualityNames()
  const now = useNow()
  const items = queue.data?.items ?? []
  const selection = useSelection(items.map(grab => grab.id))
  const [giveUp, setGiveUp] = useState<number[]>()
  const act = useGrabActions(() => {
    selection.clear()
    setGiveUp(undefined)
  })
  const narrow = narrowGrabs(filters.criteria, filters.apply)
  const failure = queue.error ?? act.error
  const imports = queue.data?.imports
  const chosen = items.filter(grab => selection.selected.has(grab.id))
  const importable = chosen.filter(grab => (grab.status === 'completed' || grab.status === 'import_failed') && grab.importJob === undefined).map(grab => grab.id)
  const followed = chosen.filter(grab => ACTIVE.has(grab.status)).map(grab => grab.id)
  const toRelaunch = relaunchable(chosen, now)

  return (
    <section aria-labelledby="queue-title">
      <h2 id="queue-title" className="visually-hidden">
        {t('activity.queue')}
      </h2>
      {filters.bar(statusCounts(queue.data), queue.data?.total, whole)}
      <p className="queue-pace">
        {imports !== undefined && (
          <span>
            {fill(t('stage.pace.imports'), { running: String(imports.running), waiting: String(imports.waiting), atOnce: String(imports.atOnce) })}
          </span>
        )}
        {(queue.data?.downloads ?? []).map(load => (
          <DownloadLoadText key={load.downloadClientId} load={load} />
        ))}
        <span>{t('stage.pace.follow')}</span>
      </p>
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <p role="status" className="notice">
        {act.isSuccess ? outcomeText(act.data) : ''}
      </p>
      <SelectBar selection={selection}>
        <button type="button" className="danger" disabled={act.isPending || followed.length === 0} onClick={() => setGiveUp(followed)}>
          {t('activity.action.giveup')}
        </button>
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
          disabled={act.isPending || toRelaunch.length === 0}
          title={t('activity.action.relaunch.hint')}
          onClick={() => act.mutate({ action: 'relaunch', ids: toRelaunch })}
        >
          {fill(t('activity.action.relaunch'), { count: String(toRelaunch.length) })}
        </button>
        <button
          type="button"
          className="quiet"
          disabled={act.isPending}
          title={t('activity.action.forget.hint')}
          onClick={() => act.mutate({ action: 'forget', ids: selection.ids })}
        >
          {t('activity.action.forget')}
        </button>
      </SelectBar>
      {queue.isSuccess && items.length === 0 && (
        <Empty filtered={filters.filtered} none={t('activity.queue.none')} onClear={() => filters.apply({})} />
      )}
      {items.length > 0 && (
        <div className="table-wrap">
          <table className="activity-table queue-table">
            <thead>
              <tr>
                <th scope="col" className="pick">
                  <SelectAllBox selection={selection} />
                </th>
                <th scope="col" className="fold">
                  <span className="visually-hidden">{t('choice.why')}</span>
                </th>
                <th scope="col">{t('grabs.column.release')}</th>
                <th scope="col">{t('stage.column.stage')}</th>
                <th scope="col">{t('activity.column.progress')}</th>
                <th scope="col">{t('stage.column.follow')}</th>
                <th scope="col">{t('grabs.column.client')}</th>
              </tr>
            </thead>
            {groupGrabs(items).map(({ group, grabs }) => (
              <tbody key={group}>
                <tr className="group-row">
                  <th scope="rowgroup" colSpan={7}>
                    {t(`stage.group.${group}`)} <span className="count">{grabs.length}</span>
                    {group === 'importing' && imports !== undefined && <span className="meta"> · {groupDetail(group, imports)}</span>}
                  </th>
                </tr>
                {grabs.map(grab => (
                  <QueueRow
                    key={grab.id}
                    grab={grab}
                    nameOf={nameOf}
                    selection={selection}
                    narrow={narrow}
                    imports={imports}
                    now={now}
                    pending={act.isPending}
                    onImport={({ id }) => act.mutate({ action: 'import', ids: [id] })}
                    onGiveUp={({ id }) => setGiveUp([id])}
                  />
                ))}
              </tbody>
            ))}
          </table>
        </div>
      )}
      {giveUp !== undefined && giveUp.length > 0 && (
        <GiveUpDialog
          count={giveUp.length}
          pending={act.isPending}
          onCancel={() => setGiveUp(undefined)}
          onConfirm={options => act.mutate({ action: 'fail', ids: giveUp, options })}
        />
      )}
    </section>
  )
}

/** What the head of a group of the queue adds to its count. */
function groupDetail(group: QueueGroup, imports: ImportLoad): string | undefined {
  return group === 'importing' ? fill(t('stage.group.importing.detail'), { running: String(imports.running), atOnce: String(imports.atOnce) }) : undefined
}

/** How full a download client is (ADR 0055): at its limit, sorraa hands it nothing by itself. */
function DownloadLoadText({ load }: { load: DownloadLoad }) {
  const full = load.underWay >= load.limit
  const text = fill(t(full ? 'stage.pace.downloads.full' : 'stage.pace.downloads'), {
    client: load.downloadClient,
    underWay: formatCount(load.underWay),
    limit: formatCount(load.limit),
  })

  return full ? <strong className="queue-full">{text}</strong> : <span>{text}</span>
}

/**
 * A grab of the queue as a row: its release, its four steps with why it is where it is, its bar, the news of its
 * client. Open, it says where it stands in full, read again every few seconds while its client is asked about it at
 * every pass.
 */
function QueueRow({
  grab: listed,
  nameOf,
  selection,
  narrow,
  imports,
  now,
  pending,
  onImport,
  onGiveUp,
}: {
  grab: Grab
  nameOf: NameOf
  selection: Selection
  narrow: GrabNarrow
  imports: ImportLoad | undefined
  now: number
  pending: boolean
  onImport: (grab: Grab) => void
  onGiveUp: (grab: Grab) => void
}) {
  const [open, setOpen] = useState(false)
  const detailId = useId()
  const watched = open && (ACTIVE.has(listed.status) || listed.importJob !== undefined)
  const live = useQuery({
    queryKey: ['grabs', 'one', listed.id],
    queryFn: () => getGrab(listed.id, ACTIVE.has(listed.status)),
    enabled: watched,
    refetchInterval: WATCH_REFRESH,
  })
  const grab = watched && live.data !== undefined ? live.data : listed
  const stage = stageOf(grab)
  const selected = selection.selected.has(grab.id) || undefined
  const since = stageSince(grab, stage)

  return (
    <Fragment>
      <tr data-selected={selected} data-open={open || undefined}>
        <td className="pick">
          <SelectBox selection={selection} id={grab.id} name={grab.releaseName} />
        </td>
        <td className="fold">
          <button
            type="button"
            className="ghost fold-button"
            aria-expanded={open}
            aria-controls={detailId}
            aria-label={fill(t('stage.row.open'), { name: grab.releaseName })}
            onClick={() => setOpen(!open)}
          >
            {open ? '▾' : '▸'}
          </button>
        </td>
        <th scope="row" className="path">
          <Highlight text={grab.releaseName} search={narrow.search} />
          <br />
          <Link to={`/media/${grab.mediaId}`} className="meta">
            <Highlight text={grab.mediaTitle ?? t('library.title')} search={narrow.search} />
          </Link>
          {grab.choice !== undefined && <ChoiceLine choice={grab.choice} nameOf={nameOf} />}
        </th>
        <td className="stage-cell">
          <Steps stage={stage} />
          <StagePill grab={grab} onFilter={narrow.status} /> {since !== undefined && <span className="meta">{since}</span>}
          <StageWhy grab={grab} stage={stage} imports={imports} now={now} />
          <GrabTimes grab={grab} now={now} />
          <StageActions grab={grab} stage={stage} pending={pending} onImport={onImport} onGiveUp={onGiveUp} />
        </td>
        <td>
          <StageBar grab={grab} stage={stage} />
        </td>
        <td>
          <FollowText grab={grab} stage={stage} watched={watched && ACTIVE.has(grab.status)} now={now} />
        </td>
        <td>
          <ValueButton title={fill(t('activity.value.indexer'), { name: grab.downloadClient })} onClick={() => narrow.client(grab.downloadClient)}>
            <Highlight text={grab.downloadClient} search={narrow.search} />
          </ValueButton>
        </td>
      </tr>
      {open && (
        <tr className="why-row" id={detailId} data-selected={selected}>
          <td />
          <td />
          <td colSpan={5}>
            <StageTimeline grab={grab} now={now} />
            {grab.choice !== undefined && <ChoiceDetail choice={grab.choice} nameOf={nameOf} />}
          </td>
        </tr>
      )}
    </Fragment>
  )
}

/** The grabs no longer followed, a page at a time. */
function EndedSection({ whole }: { whole: number | undefined }) {
  const filters = useTabFilters('ended')
  const ended = useInfiniteQuery({
    queryKey: ['grabs', 'ended', filters.normal],
    queryFn: ({ pageParam }) => findGrabs({ tab: 'ended', criteria: filters.normal, cursor: pageParam, limit: PAGE_SIZE }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
    refetchInterval: QUEUE_REFRESH * 6,
  })
  const nameOf = useQualityNames()
  const items = ended.data?.pages.flatMap(page => page.items) ?? []
  const selection = useSelection(items.map(grab => grab.id))
  const act = useGrabActions(() => selection.clear())
  const narrow = narrowGrabs(filters.criteria, filters.apply)
  const failure = ended.error ?? act.error

  const now = useNow(60000)
  const chosen = items.filter(grab => selection.selected.has(grab.id))
  const unblockable = chosen.filter(grab => grab.status === 'failed').map(grab => grab.id)
  const toFollow = followable(chosen)

  return (
    <section aria-labelledby="ended-title">
      <h2 id="ended-title" className="visually-hidden">
        {t('activity.ended')}
      </h2>
      {filters.bar(statusCounts(ended.data?.pages[0]), ended.data?.pages[0]?.total, whole)}
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <p role="status" className="notice">
        {act.isSuccess ? outcomeText(act.data) : ''}
      </p>
      <SelectBar selection={selection}>
        <button
          type="button"
          className="quiet"
          disabled={act.isPending || toFollow.length === 0}
          title={t('activity.action.follow.hint')}
          onClick={() => act.mutate({ action: 'follow', ids: toFollow })}
        >
          {fill(t('activity.action.follow'), { count: String(toFollow.length) })}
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
          onClick={() => act.mutate({ action: 'forget', ids: selection.ids })}
        >
          {t('activity.action.remove')}
        </button>
      </SelectBar>
      {ended.isSuccess && items.length === 0 && (
        <Empty filtered={filters.filtered} none={t('activity.ended.none')} onClear={() => filters.apply({})} />
      )}
      {items.length > 0 && (
        <div className="table-wrap">
          <table className="activity-table">
            <thead>
              <tr>
                <th scope="col" className="pick">
                  <SelectAllBox selection={selection} />
                </th>
                <th scope="col" className="fold">
                  <span className="visually-hidden">{t('choice.why')}</span>
                </th>
                <th scope="col">{t('grabs.column.release')}</th>
                <th scope="col">{t('stage.column.stage')}</th>
                <th scope="col">{t('grabs.column.indexer')}</th>
                <th scope="col">{t('grabs.column.client')}</th>
                <th scope="col">{t('grabs.column.date')}</th>
              </tr>
            </thead>
            <tbody>
              {items.map(grab => (
                <GrabRow key={grab.id} grab={grab} nameOf={nameOf} selection={selection} search={narrow.search} columns={5} now={now}>
                  <td className="stage-cell">
                    <Steps stage={stageOf(grab)} />
                    <StagePill grab={grab} onFilter={narrow.status} />{' '}
                    {stageSince(grab, stageOf(grab)) !== undefined && <span className="meta">{stageSince(grab, stageOf(grab))}</span>}
                    <StageWhy grab={grab} stage={stageOf(grab)} imports={undefined} now={now} />
                    <GrabTimes grab={grab} now={now} />
                  </td>
                  <td>
                    <ValueButton title={fill(t('activity.value.indexer'), { name: grab.indexer })} onClick={() => narrow.indexer(grab.indexer)}>
                      <Highlight text={grab.indexer} search={narrow.search} />
                    </ValueButton>
                  </td>
                  <td>
                    <ValueButton title={fill(t('activity.value.indexer'), { name: grab.downloadClient })} onClick={() => narrow.client(grab.downloadClient)}>
                      <Highlight text={grab.downloadClient} search={narrow.search} />
                    </ValueButton>
                  </td>
                  <td>{formatDateTime(grab.grabbedAt)}</td>
                </GrabRow>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <MoreRows hasMore={ended.hasNextPage} loading={ended.isFetchingNextPage} onMore={ended.fetchNextPage} />
    </section>
  )
}

/** The releases turned away, a page at a time. */
function BlocklistSection({ whole }: { whole: number | undefined }) {
  const filters = useTabFilters('blocklist')
  const queryClient = useQueryClient()
  const blocklist = useInfiniteQuery({
    queryKey: [...BLOCKLIST, filters.normal],
    queryFn: ({ pageParam }) => findBlockedReleases({ criteria: filters.normal, cursor: pageParam, limit: PAGE_SIZE }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
    refetchInterval: QUEUE_REFRESH * 6,
  })
  const items = blocklist.data?.pages.flatMap(page => page.items) ?? []
  const selection = useSelection(items.map(blocked => blocked.id))
  const unblock = useMutation({
    mutationFn: unblockReleases,
    onSuccess: () => {
      selection.clear()

      return refreshActivity(queryClient)
    },
  })
  const search = filters.criteria.q
  const failure = blocklist.error ?? unblock.error

  return (
    <section aria-labelledby="blocklist-title">
      <h2 id="blocklist-title" className="visually-hidden">
        {t('activity.blocklist')}
      </h2>
      <p className="meta">{t('activity.blocklist.hint')}</p>
      {filters.bar(undefined, blocklist.data?.pages[0]?.total, whole)}
      <p role="alert" className="error">
        {failure === null ? '' : problemText(failure)}
      </p>
      <p role="status" className="notice">
        {unblock.isSuccess ? fill(t('activity.blocklist.removed'), { count: String(unblock.data) }) : ''}
      </p>
      <SelectBar selection={selection}>
        <button type="button" className="quiet" disabled={unblock.isPending} onClick={() => unblock.mutate(selection.ids)}>
          {fill(t('activity.action.unblock'), { count: String(selection.ids.length) })}
        </button>
      </SelectBar>
      {blocklist.isSuccess && items.length === 0 && (
        <Empty filtered={filters.filtered} none={t('activity.blocklist.none')} onClear={() => filters.apply({})} />
      )}
      {items.length > 0 && (
        <div className="table-wrap">
          <table className="activity-table">
            <thead>
              <tr>
                <th scope="col" className="pick">
                  <SelectAllBox selection={selection} />
                </th>
                <th scope="col">{t('grabs.column.release')}</th>
                <th scope="col">{t('activity.blocklist.reason')}</th>
                <th scope="col">{t('activity.blocklist.date')}</th>
              </tr>
            </thead>
            <tbody>
              {items.map(blocked => (
                <tr key={blocked.id} data-selected={selection.selected.has(blocked.id) || undefined}>
                  <td className="pick">
                    <SelectBox selection={selection} id={blocked.id} name={blocked.releaseName} />
                  </td>
                  <th scope="row" className="path">
                    <Highlight text={blocked.releaseName} search={search} />
                    <br />
                    <Link to={`/media/${blocked.mediaId}`} className="meta">
                      <Highlight text={blocked.mediaTitle} search={search} />
                    </Link>
                  </th>
                  <td>
                    <Highlight text={blocked.reason ?? ''} search={search} />
                  </td>
                  <td>{formatDateTime(blocked.blockedAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <MoreRows hasMore={blocklist.hasNextPage} loading={blocklist.isFetchingNextPage} onMore={blocklist.fetchNextPage} />
    </section>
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
 * A grab as a row: its box, the fold that tells its moments and why it was
 * taken, its release and its media, then the cells the table gives; unfolded,
 * the explanation in a row of its own under it.
 */
function GrabRow({
  grab,
  nameOf,
  selection,
  search,
  columns,
  now,
  children,
}: {
  grab: Grab
  nameOf: NameOf
  selection: Selection
  /** What is searched for, marked in the release and the title. */
  search: string | undefined
  /** How many cells follow the release. */
  columns: number
  now: number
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
          <button
            type="button"
            className="ghost fold-button"
            aria-expanded={open}
            aria-controls={whyId}
            aria-label={fill(t(grab.choice === undefined ? 'stage.row.open' : 'choice.why.row'), { name: grab.releaseName })}
            onClick={() => setOpen(!open)}
          >
            {open ? '▾' : '▸'}
          </button>
        </td>
        <th scope="row" className="path">
          <Highlight text={grab.releaseName} search={search} />
          <br />
          <Link to={`/media/${grab.mediaId}`} className="meta">
            <Highlight text={grab.mediaTitle ?? t('library.title')} search={search} />
          </Link>
          {grab.choice !== undefined && <ChoiceLine choice={grab.choice} nameOf={nameOf} />}
        </th>
        {children}
      </tr>
      {open && (
        <tr className="why-row" id={whyId} data-selected={selected}>
          <td />
          <td />
          <td colSpan={columns}>
            <StageTimeline grab={grab} now={now} />
            {grab.choice !== undefined && <ChoiceDetail choice={grab.choice} nameOf={nameOf} />}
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

  useModal(dialog)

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

/** Where a grab stands, with the reason when it went wrong; with onFilter, a click keeps the grabs of that status. */
export function GrabStatus({ grab, onFilter }: { grab: Grab; onFilter?: (status: Grab['status']) => void }) {
  const verdict = BAD.has(grab.status) ? 'rejected' : grab.status === 'imported' ? 'accepted' : undefined
  const state = STUCK.has(grab.status) ? 'stuck' : ACTIVE.has(grab.status) ? 'active' : undefined
  if (onFilter !== undefined) {
    return (
      <button
        type="button"
        className="status value-status"
        data-verdict={verdict}
        data-state={state}
        title={grab.message ?? t('activity.value.status')}
        onClick={() => onFilter(grab.status)}
      >
        {t(`grab.status.${grab.status}`)}
      </button>
    )
  }

  return (
    <span className="status" data-verdict={verdict} data-state={state} title={grab.message}>
      {t(`grab.status.${grab.status}`)}
    </span>
  )
}
