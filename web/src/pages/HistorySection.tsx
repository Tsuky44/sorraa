import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Fragment, useState } from 'react'
import { Link } from 'react-router'

import { type ActivityScope, type HistoryRow, foldBursts } from '../activity'
import { type Event, deleteEvents, findEvents } from '../api/client'
import { type NameOf, failureText, replacementText } from '../choice'
import { fill } from '../decision'
import { formatDateTime, lookup, t } from '../i18n'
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
import { ChoiceDisclosure, type Selection, SelectAllBox, SelectBar, SelectBox, useQualityNames, useSelection } from './ChoiceView'
import { problemText } from './problem'

const BAD: ReadonlySet<Event['kind']> = new Set(['download_failed', 'download_stuck', 'import_failed'])
const GOOD: ReadonlySet<Event['kind']> = new Set(['imported', 'upgraded'])

/** How many events a page of the history brings; the next comes while scrolling. */
const PAGE_SIZE = 200

/** How many titles a burst names before it counts the others. */
const BURST_NAMES = 3

/** What a row of the history narrows the list to when one of its values is clicked. */
interface Narrow {
  search: string | undefined
  kind: (kind: Event['kind']) => void
  indexer: (name: string) => void
}

/**
 * What happened: to one media, or to the whole library when no media is
 * given, narrowed by the criteria of the address (ADR 0045).
 */
export function HistorySection({ mediaId }: { mediaId?: number }) {
  const scope: ActivityScope = mediaId === undefined ? 'history' : 'media'
  const { criteria, normal, typed, setTyped, apply } = useActivityCriteria(scope)
  const [panel, setPanel] = useState(false)
  const saved = useSavedActivityFilters(scope)
  const events = useInfiniteQuery({
    queryKey: ['events', mediaId ?? 'all', normal],
    queryFn: ({ pageParam }) => findEvents({ mediaId, criteria: normal, cursor: pageParam, limit: PAGE_SIZE }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
    refetchInterval: 30000,
  })
  const filtered = Object.keys(normal).length > 0
  const whole = useQuery({
    queryKey: ['events', mediaId ?? 'all', 'whole'],
    queryFn: () => findEvents({ mediaId, criteria: {}, limit: 1 }),
    enabled: filtered,
    refetchInterval: 30000,
  })
  const nameOf = useQualityNames()
  const queryClient = useQueryClient()
  const items = events.data?.pages.flatMap(page => page.items) ?? []
  const first = events.data?.pages[0]
  const counts = first?.kinds === undefined ? undefined : Object.fromEntries(first.kinds.map(count => [count.kind, count.count]))
  const selection = useSelection(items.map(event => event.id))
  const remove = useMutation({
    mutationFn: deleteEvents,
    onSuccess: () => {
      selection.clear()

      return queryClient.invalidateQueries({ queryKey: ['events'] })
    },
  })
  const narrow: Narrow = {
    search: normal.q,
    kind: kind => apply({ ...criteria, kind: [kind] }),
    indexer: name => apply({ ...criteria, indexer: [...(criteria.indexer ?? []).filter(other => other !== name), name] }),
  }
  const rows = foldBursts(items)

  return (
    <section aria-labelledby="history-section-title">
      <h2 id="history-section-title" className="visually-hidden">
        {t('history.title')}
      </h2>
      <ActivityToolbar
        scope={scope}
        criteria={criteria}
        typed={typed}
        onType={setTyped}
        counts={counts}
        total={first?.total}
        whole={filtered ? whole.data?.total : undefined}
        onApply={apply}
        onFilters={() => setPanel(true)}
      />
      <ActivityChips scope={scope} criteria={criteria} saved={saved} onApply={apply} />
      {(events.isError || remove.isError) && (
        <p role="alert" className="error">
          {problemText(events.error ?? remove.error)}
        </p>
      )}
      <p role="status" className="notice">
        {remove.isSuccess ? fill(t('history.removed'), { count: String(remove.data) }) : ''}
      </p>
      <SelectBar selection={selection}>
        <button
          type="button"
          className="quiet"
          title={t('history.action.remove.hint')}
          disabled={remove.isPending}
          onClick={() => remove.mutate(selection.ids)}
        >
          {t('history.action.remove')}
        </button>
      </SelectBar>
      {events.isSuccess && items.length === 0 && (
        <div className="empty">
          <p>{filtered ? t('activity.empty.filtered') : t('history.none')}</p>
          {filtered && (
            <button type="button" className="quiet" onClick={() => apply({})}>
              {t('library.filters.clear')}
            </button>
          )}
        </div>
      )}
      {items.length > 0 && (
        <div className="table-wrap">
          <table className="activity-table">
            <thead>
              <tr>
                <th scope="col" className="pick">
                  <SelectAllBox selection={selection} />
                </th>
                <th scope="col">{t('history.column.date')}</th>
                <th scope="col">{t('history.column.event')}</th>
                <th scope="col">{t('history.column.detail')}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map(row => (
                <HistoryRows
                  key={'burst' in row ? `burst-${row.burst[0]?.id}` : row.event.id}
                  row={row}
                  oneMedia={mediaId !== undefined}
                  nameOf={nameOf}
                  selection={selection}
                  narrow={narrow}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
      <MoreRows hasMore={events.hasNextPage} loading={events.isFetchingNextPage} onMore={events.fetchNextPage} />
      {panel && <ActivityFiltersPanel scope={scope} criteria={criteria} saved={saved} onApply={apply} onClose={() => setPanel(false)} />}
    </section>
  )
}

function kindLabel(kind: Event['kind']): string {
  return lookup(`event.${kind}`) ?? kind
}

function verdictOf(kind: Event['kind']): 'rejected' | 'accepted' | undefined {
  return BAD.has(kind) ? 'rejected' : GOOD.has(kind) ? 'accepted' : undefined
}

/** A row of the history: one event, or a burst folded in one row that unfolds. */
function HistoryRows({
  row,
  oneMedia,
  nameOf,
  selection,
  narrow,
}: {
  row: HistoryRow
  oneMedia: boolean
  nameOf: NameOf
  selection: Selection
  narrow: Narrow
}) {
  if ('event' in row) return <EventRow event={row.event} oneMedia={oneMedia} nameOf={nameOf} selection={selection} narrow={narrow} />

  return <BurstRows burst={row.burst} oneMedia={oneMedia} nameOf={nameOf} selection={selection} narrow={narrow} />
}

function EventRow({
  event,
  oneMedia,
  nameOf,
  selection,
  narrow,
  inner = false,
}: {
  event: Event
  oneMedia: boolean
  nameOf: NameOf
  selection: Selection
  narrow: Narrow
  /** A row of an unfolded burst. */
  inner?: boolean
}) {
  return (
    <tr className={inner ? 'burst-inner' : undefined} data-selected={selection.selected.has(event.id) || undefined}>
      <td className="pick">
        <SelectBox selection={selection} id={event.id} name={`${kindLabel(event.kind)} ${event.releaseName ?? event.mediaTitle}`} />
      </td>
      <td className="nowrap">{formatDateTime(event.at)}</td>
      <td>
        {!inner && (
          <button type="button" className="status value-status" data-verdict={verdictOf(event.kind)} title={t('activity.value.kind')} onClick={() => narrow.kind(event.kind)}>
            {kindLabel(event.kind)}
          </button>
        )}
      </td>
      <th scope="row" className="path">
        {!oneMedia && (
          <>
            <Link to={`/media/${event.mediaId}`}>
              <Highlight text={event.mediaTitle} search={narrow.search} />
            </Link>
            <br />
          </>
        )}
        {event.releaseName !== undefined && <Highlight text={event.releaseName} search={narrow.search} />}
        {event.message !== undefined && (
          <>
            {event.releaseName !== undefined && <br />}
            <span className="meta">
              <Highlight text={event.message} search={narrow.search} />
            </span>
          </>
        )}
        {(event.indexer !== undefined || event.downloadClient !== undefined) && (
          <>
            <br />
            <span className="meta">
              {event.indexer !== undefined && (
                <ValueButton title={fill(t('activity.value.indexer'), { name: event.indexer })} onClick={() => narrow.indexer(event.indexer ?? '')}>
                  <Highlight text={event.indexer} search={narrow.search} />
                </ValueButton>
              )}
              {event.indexer !== undefined && event.downloadClient !== undefined && ' → '}
              {event.downloadClient !== undefined && <Highlight text={event.downloadClient} search={narrow.search} />}
            </span>
          </>
        )}
        {event.choice !== undefined && <ChoiceDisclosure choice={event.choice} nameOf={nameOf} />}
        {event.replacement !== undefined && <span className="because">{replacementText(event.replacement, nameOf)}</span>}
        {event.failure !== undefined && <span className="because">{failureText(event.failure)}</span>}
      </th>
    </tr>
  )
}

/** The last part of a path an event says, such as where an import placed its file. */
function fileName(path: string | undefined): string {
  return path?.split('/').pop() ?? ''
}

/** The values of a burst that all its events share, or none. */
function shared(values: (string | undefined)[]): string | undefined {
  const first = values[0]

  return first !== undefined && values.every(value => value === first) ? first : undefined
}

/** Events of a kind in the same minute, folded in one row (ADR 0045); ticking it ticks them all. */
function BurstRows({
  burst,
  oneMedia,
  nameOf,
  selection,
  narrow,
}: {
  burst: Event[]
  oneMedia: boolean
  nameOf: NameOf
  selection: Selection
  narrow: Narrow
}) {
  const [open, setOpen] = useState(false)
  const first = burst[0]
  if (first === undefined) return null
  const ids = burst.map(event => event.id)
  const all = ids.every(id => selection.selected.has(id))
  const some = !all && ids.some(id => selection.selected.has(id))
  const names = [...new Set(burst.map(event => (oneMedia ? (event.releaseName ?? fileName(event.message)) : event.mediaTitle)).filter(Boolean))]
  const shown = names.slice(0, BURST_NAMES).join(', ')
  const message = shared(burst.map(event => event.message))
  const byIndexer = new Map<string, number>()
  for (const event of burst) {
    if (event.indexer !== undefined) byIndexer.set(event.indexer, (byIndexer.get(event.indexer) ?? 0) + 1)
  }
  const client = shared(burst.map(event => event.downloadClient))
  const time = formatDateTime(first.at)

  return (
    <Fragment>
      <tr className="burst" data-selected={all || undefined}>
        <td className="pick">
          <input
            type="checkbox"
            aria-label={fill(t('activity.burst.select'), { count: String(burst.length), time })}
            checked={all}
            ref={box => {
              if (box !== null) box.indeterminate = some
            }}
            onChange={() => selection.toggleMany(ids)}
          />
        </td>
        <td className="nowrap">{time}</td>
        <td className="nowrap">
          <button type="button" className="status value-status" data-verdict={verdictOf(first.kind)} title={t('activity.value.kind')} onClick={() => narrow.kind(first.kind)}>
            {kindLabel(first.kind)}
          </button>
          <span className="burst-count">× {formatCount(burst.length)}</span>
        </td>
        <th scope="row" className="path">
          <Highlight text={names.length > BURST_NAMES ? fill(t('activity.burst.others'), { titles: shown, count: String(names.length - BURST_NAMES) }) : shown} search={narrow.search} />
          {message !== undefined && (
            <>
              <br />
              <span className="meta">
                <Highlight text={message} search={narrow.search} />
              </span>
            </>
          )}
          {byIndexer.size > 0 && (
            <>
              <br />
              <span className="meta">
                {[...byIndexer].map(([name, count], i) => (
                  <Fragment key={name}>
                    {i > 0 && ' · '}
                    <ValueButton title={fill(t('activity.value.indexer'), { name })} onClick={() => narrow.indexer(name)}>
                      {name}
                    </ValueButton>{' '}
                    {count}
                  </Fragment>
                ))}
                {client !== undefined && ` → ${client}`}
              </span>
            </>
          )}
          <br />
          <button type="button" className="ghost burst-toggle" aria-expanded={open} onClick={() => setOpen(!open)}>
            {open ? `▾ ${t('activity.burst.fold')}` : `▸ ${fill(t('activity.burst.unfold'), { count: String(burst.length) })}`}
          </button>
        </th>
      </tr>
      {open && burst.map(event => <EventRow key={event.id} event={event} oneMedia={oneMedia} nameOf={nameOf} selection={selection} narrow={narrow} inner />)}
    </Fragment>
  )
}
