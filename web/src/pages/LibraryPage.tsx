import { type InfiniteData, keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import {
  type LibraryCriteria,
  type LibraryFilter,
  type LibraryItem,
  type LibraryItemPage,
  type MediaSummary,
  listLibraryFilters,
  listLibraryItems,
  listQualities,
  listQueue,
  listQualityProfiles,
  listRootFolders,
} from '../api/client'
import { fill } from '../decision'
import { formatDate, plural, t } from '../i18n'
import { languageName } from '../languages'
import { Icon, type IconName } from '../layout/Icon'
import { Page, QUEUE } from '../layout/Layout'
import { Monitored } from '../layout/Monitored'
import { Poster } from '../layout/Poster'
import { useRowWindow } from '../layout/rowWindow'
import {
  FACT_SORT,
  type Fact,
  LIBRARY,
  LIBRARY_SORTS,
  type LibraryDisplay,
  type LibraryOrder,
  type LibraryView,
  VIEWS,
  countCriteria,
  criteriaFromParams,
  downloadsByMedia,
  formatRuntime,
  formatSize,
  loadDisplay,
  normalizeCriteria,
  orderFromParams,
  qualityText,
  sameCriteria,
  saveDisplay,
  titleState,
  withoutCriterion,
  writeCriteria,
} from '../library'
import { type KeptList, keepList, keptList } from '../libraryCache'
import { LibraryFiltersPanel, LIBRARY_FILTERS } from './LibraryFilters'
import { LibraryOptions } from './LibraryOptions'
import { QUALITY_PROFILES } from './QualityProfilesSection'
import { ROOT_FOLDERS } from './SettingsPage'
import { SeriesFlag, StateBar, StateChips, StateLegend } from './TitleState'

/** How long the search waits for the next keystroke before asking the server. */
const SEARCH_DELAY_MS = 250

/**
 * How many media the first page of the library brings, enough to fill the screen at once; the rest of the library
 * follows in pages of NEXT_PAGE_SIZE, without waiting for the scroll (ADR 0044).
 */
const FIRST_PAGE_SIZE = 100
const NEXT_PAGE_SIZE = 500

/** How long a list of the library stays in memory once the page is left. */
const LIST_MEMORY_MS = 30 * 60_000

/** How long the lists wait, once nothing more arrives, before being kept on this device. */
const KEEP_DELAY_MS = 500

/** A list kept on this device, as the query of the library holds its pages. */
function asPages(kept: KeptList | undefined): InfiniteData<LibraryItemPage, string | undefined> | undefined {
  if (kept === undefined) return undefined

  return { pages: kept.pages, pageParams: kept.pages.map((_, i) => (i === 0 ? undefined : kept.pages[i - 1]?.nextCursor)) }
}

const VIEW_ICONS: Record<LibraryView, IconName> = { posters: 'grid', table: 'table', compact: 'compact' }

/** The view the address asks for; "grid" and "list" are the names it had before the compact view. */
function viewOf(value: string | null): LibraryView | undefined {
  if (value === 'grid') return 'posters'
  if (value === 'list') return 'table'

  return (VIEWS as readonly (string | null)[]).includes(value) ? (value as LibraryView) : undefined
}

/** The names behind the ids a media carries, from the settings. */
export interface Lookups {
  quality: (id: string) => string
  profile: (id: number | undefined) => string
  rootFolder: (id: number | undefined) => string
}

export function LibraryPage() {
  const [params, setParams] = useSearchParams()
  const [display, setDisplay] = useState(loadDisplay)
  const [panel, setPanel] = useState<'filters' | LibraryView | undefined>()
  const criteria = useMemo(() => criteriaFromParams(params), [params])
  const view = viewOf(params.get('view')) ?? display.view
  const order = orderFromParams(params, display.order)
  const q = criteria.q ?? ''
  const [text, setText] = useState(q)
  const [seen, setSeen] = useState(q)
  // A search changed from elsewhere (a chip, a saved filter) replaces what was typed.
  if (q !== seen) {
    setSeen(q)
    if (q !== text.trim()) setText(q)
  }
  const search = text.trim()

  const remember = (next: LibraryDisplay) => {
    setDisplay(next)
    saveDisplay(next)
  }
  const apply = (next: LibraryCriteria) => setParams(writeCriteria(params, next), { replace: true })
  const reorder = (next: LibraryOrder) => {
    const out = new URLSearchParams(params)
    out.delete('sort')
    out.delete('order')
    setParams(out, { replace: true })
    remember({ ...display, order: next })
  }
  const choose = (next: LibraryView) => {
    const out = new URLSearchParams(params)
    out.delete('view')
    setParams(out, { replace: true })
    remember({ ...display, view: next })
  }

  useEffect(() => {
    if (search === q) return
    const timer = setTimeout(
      () => setParams(writeCriteria(params, { ...criteria, q: search === '' ? undefined : search }), { replace: true }),
      SEARCH_DELAY_MS,
    )

    return () => clearTimeout(timer)
  }, [search, q, params, criteria, setParams])

  const normal = normalizeCriteria(criteria)
  // The list kept on this device under these criteria, read once and only when the query is not in memory.
  const keptKey = JSON.stringify([normal, order])
  const kept = useMemo(() => {
    let read: { list: KeptList | undefined } | undefined

    return () => (read ??= { list: keptList(keptKey) }).list
  }, [keptKey])
  const library = useInfiniteQuery({
    queryKey: [...LIBRARY, 'list', normal, order],
    queryFn: ({ pageParam }) =>
      listLibraryItems({
        ...normal,
        sort: order.sort,
        order: order.order,
        limit: pageParam === undefined ? FIRST_PAGE_SIZE : NEXT_PAGE_SIZE,
        cursor: pageParam,
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: last => last.nextCursor,
    initialData: () => asPages(kept()),
    initialDataUpdatedAt: () => kept()?.savedAt,
    placeholderData: keepPreviousData,
    gcTime: LIST_MEMORY_MS,
  })
  const filtered = Object.keys(normal).length > 0
  const whole = useQuery({
    queryKey: [...LIBRARY, 'list', 'total'],
    queryFn: () => listLibraryItems({ limit: 1 }),
    enabled: filtered,
    gcTime: LIST_MEMORY_MS,
  })
  const qualities = useQuery({ queryKey: ['qualities'], queryFn: listQualities, staleTime: Infinity })
  const profiles = useQuery({ queryKey: QUALITY_PROFILES, queryFn: listQualityProfiles })
  const folders = useQuery({ queryKey: ROOT_FOLDERS, queryFn: listRootFolders })
  const saved = useQuery({ queryKey: LIBRARY_FILTERS, queryFn: listLibraryFilters })
  // The menu reads the queue every few seconds; the library shares its cache (ADR 0048).
  const queue = useQuery({ queryKey: QUEUE, queryFn: listQueue })
  const downloads = useMemo(() => downloadsByMedia(queue.data ?? []), [queue.data])
  const lookups: Lookups = {
    quality: id => qualities.data?.find(quality => quality.id === id)?.name ?? id,
    profile: id => profiles.data?.find(profile => profile.id === id)?.name ?? '',
    rootFolder: id => folders.data?.find(folder => folder.id === id)?.path ?? '',
  }

  const items = useMemo(() => library.data?.pages.flatMap(page => page.items) ?? [], [library.data])
  const total = library.data?.pages[0]?.total
  // The rest of the library follows the first page at once: the scroll then never waits for the server.
  const { hasNextPage, isFetching, isFetchNextPageError, isPlaceholderData, fetchNextPage, data } = library
  useEffect(() => {
    if (hasNextPage && !isFetching && !isFetchNextPageError && !isPlaceholderData) void fetchNextPage()
  }, [hasNextPage, isFetching, isFetchNextPageError, isPlaceholderData, fetchNextPage])
  // What arrived is kept on this device for the next visit, once nothing more is coming. A refresh that changed
  // nothing gives the same data back, which is not written again.
  const keptData = useRef<unknown>(undefined)
  useEffect(() => {
    if (data === undefined || isFetching || isPlaceholderData || keptData.current === data) return
    const timer = setTimeout(() => {
      keepList(keptKey, data.pages)
      keptData.current = data
    }, KEEP_DELAY_MS)

    return () => clearTimeout(timer)
  }, [data, isFetching, isPlaceholderData, keptKey])

  const count =
    total === undefined
      ? undefined
      : filtered && whole.data?.total !== undefined
        ? fill(t('library.count.of'), { shown: String(total), total: String(whole.data.total) })
        : String(total)
  const active = countCriteria(criteria)

  const toolbar = (
    <div className="toolbar">
      <search className="library-search">
        <label htmlFor="library-search" className="visually-hidden">
          {t('library.search.label')}
        </label>
        <Icon name="search" size={16} />
        <input
          id="library-search"
          type="search"
          value={text}
          spellCheck={false}
          autoComplete="off"
          placeholder={t('library.search.placeholder')}
          onChange={event => setText(event.target.value)}
        />
      </search>
      <nav className="segmented" aria-label={t('library.filter.label')}>
        {(['all', 'movie', 'series'] as const).map(kind => (
          <Link
            key={kind}
            to={`/?${writeCriteria(params, { ...criteria, kind: kind === 'all' ? undefined : kind }).toString()}`}
            replace
            aria-current={(criteria.kind ?? 'all') === kind ? 'true' : undefined}
          >
            {t(`library.filter.${kind}`)}
          </Link>
        ))}
      </nav>
      <button
        type="button"
        className={active > 0 ? undefined : 'quiet'}
        aria-haspopup="dialog"
        aria-expanded={panel === 'filters'}
        onClick={() => setPanel('filters')}
      >
        <Icon name="filter" size={16} />
        {t('library.filters')}
        {active > 0 && <span className="button-count">{active}</span>}
      </button>
      <div className="sort-control">
        <label htmlFor="library-sort">{t('library.sort.label')}</label>
        <select
          id="library-sort"
          value={order.sort}
          onChange={event => reorder({ ...order, sort: event.target.value as LibraryOrder['sort'] })}
        >
          {LIBRARY_SORTS.map(sort => (
            <option key={sort} value={sort}>
              {t(`library.sort.${sort}`)}
            </option>
          ))}
        </select>
        <button
          type="button"
          className="icon-button"
          aria-label={t(`library.order.${order.order}`)}
          title={t(`library.order.${order.order}`)}
          onClick={() => reorder({ ...order, order: order.order === 'asc' ? 'desc' : 'asc' })}
        >
          <Icon name={order.order === 'asc' ? 'arrowUp' : 'arrowDown'} size={16} />
        </button>
      </div>
      <div className="segmented" role="radiogroup" aria-label={t('library.view.label')}>
        {VIEWS.map(option => (
          <button
            key={option}
            type="button"
            role="radio"
            aria-checked={view === option}
            aria-label={t(`library.view.${option}`)}
            title={t(`library.view.${option}`)}
            onClick={() => choose(option)}
          >
            <Icon name={VIEW_ICONS[option]} size={16} />
          </button>
        ))}
      </div>
      <button
        type="button"
        className="quiet icon-only"
        aria-label={t('library.options')}
        title={t('library.options')}
        aria-haspopup="dialog"
        onClick={() => setPanel(view)}
      >
        <Icon name="options" size={16} />
      </button>
      <Link to="/add" className="button">
        <Icon name="add" size={16} />
        {t('library.add')}
      </Link>
    </div>
  )

  return (
    <Page title={t('library.title')} count={count} toolbar={toolbar}>
      <CriteriaBar criteria={criteria} saved={saved.data ?? []} lookups={lookups} onChange={apply} />
      {library.isPending && <p className="meta">{t('library.loading')}</p>}
      {library.isError && (
        <p role="alert" className="error">
          {t('library.error')}
        </p>
      )}
      {library.isSuccess && items.length === 0 && filtered && (
        <div className="empty">
          <p>{q !== '' && countCriteria(criteria) === 0 ? t('library.search.none') : t('library.empty.filtered')}</p>
          <button type="button" className="quiet" onClick={() => apply({})}>
            {t('library.filters.clear')}
          </button>
        </div>
      )}
      {library.isSuccess && items.length === 0 && !filtered && (
        <div className="empty">
          <p>{t('library.empty')}</p>
          <Link to="/add" className="button">
            <Icon name="add" size={16} />
            {t('library.empty.add')}
          </Link>
        </div>
      )}
      {items.length > 0 && view === 'posters' && <PosterGrid items={items} display={display} lookups={lookups} downloads={downloads} />}
      {items.length > 0 && view === 'table' && (
        <LibraryTable
          items={items}
          display={display}
          order={order}
          lookups={lookups}
          downloads={downloads}
          onSort={reorder}
          onColumns={() => setPanel('table')}
        />
      )}
      {items.length > 0 && view === 'compact' && <CompactList items={items} display={display} lookups={lookups} downloads={downloads} />}
      {library.hasNextPage && library.isFetchNextPageError && (
        <p className="more">
          <button
            type="button"
            className="quiet"
            disabled={library.isFetchingNextPage}
            onClick={() => void library.fetchNextPage()}
          >
            {library.isFetchingNextPage ? t('library.more.loading') : t('library.more')}
          </button>
        </p>
      )}
      {items.length > 0 && display.legend && <StateLegend cutoffMark={display.cutoffMark} />}
      {panel === 'filters' && (
        <LibraryFiltersPanel
          criteria={criteria}
          saved={saved.data ?? []}
          qualities={qualities.data ?? []}
          profiles={profiles.data ?? []}
          folders={folders.data ?? []}
          onChange={apply}
          onClose={() => setPanel(undefined)}
        />
      )}
      {panel !== undefined && panel !== 'filters' && (
        <LibraryOptions display={display} tab={panel} onChange={remember} onClose={() => setPanel(undefined)} />
      )}
    </Page>
  )
}

/** One criterion as a chip: what it says, and the criteria without it. */
interface Chip {
  key: string
  label: string
  without: LibraryCriteria
}

function range(low: number | undefined, high: number | undefined, write: (n: number) => string): string {
  if (low !== undefined && high !== undefined) return fill(t('library.range.both'), { min: write(low), max: write(high) })
  if (low !== undefined) return fill(t('library.range.min'), { value: write(low) })

  return fill(t('library.range.max'), { value: write(high ?? 0) })
}

/** The criteria of the filter panel as chips; the kind and the search have their own controls. */
function chipsOf(criteria: LibraryCriteria, lookups: Lookups): Chip[] {
  const chips: Chip[] = []
  const list = <T,>(key: keyof LibraryCriteria, label: string, values: T[] | undefined, name: (value: T) => string) => {
    if (values !== undefined && values.length > 0) {
      chips.push({ key, label: `${label} : ${values.map(name).join(', ')}`, without: withoutCriterion(criteria, key) })
    }
  }
  if (criteria.monitored !== undefined) {
    chips.push({
      key: 'monitored',
      label: `${t('library.filter.monitored')} : ${t(criteria.monitored ? 'library.filter.monitored.yes' : 'library.filter.monitored.no')}`,
      without: withoutCriterion(criteria, 'monitored'),
    })
  }
  list('state', t('library.filter.state'), criteria.state, state => t(`library.state.${state}`))
  list('qualityProfileId', t('library.filter.profile'), criteria.qualityProfileId, id => lookups.profile(id) || String(id))
  list('quality', t('library.filter.quality'), criteria.quality, lookups.quality)
  list('rootFolderId', t('library.filter.root'), criteria.rootFolderId, id => lookups.rootFolder(id) || String(id))
  if (criteria.sizeMin !== undefined || criteria.sizeMax !== undefined) {
    chips.push({
      key: 'size',
      label: `${t('library.filter.size')} ${range(criteria.sizeMin, criteria.sizeMax, formatSize)}`,
      without: withoutCriterion(criteria, 'sizeMin', 'sizeMax'),
    })
  }
  if (criteria.yearFrom !== undefined || criteria.yearTo !== undefined) {
    chips.push({
      key: 'year',
      label: `${t('library.filter.year')} ${range(criteria.yearFrom, criteria.yearTo, String)}`,
      without: withoutCriterion(criteria, 'yearFrom', 'yearTo'),
    })
  }
  list('originalLanguage', t('library.filter.originalLanguage'), criteria.originalLanguage, languageName)
  list('audioLanguage', t('library.filter.audioLanguage'), criteria.audioLanguage, languageName)
  if (criteria.addedWithinDays !== undefined) {
    chips.push({
      key: 'addedWithinDays',
      label: `${t('library.filter.added')} : ${fill(t('library.chip.addedWithin'), { days: String(criteria.addedWithinDays) })}`,
      without: withoutCriterion(criteria, 'addedWithinDays'),
    })
  }
  if (criteria.addedFrom !== undefined || criteria.addedTo !== undefined) {
    const from = criteria.addedFrom === undefined ? undefined : new Date(criteria.addedFrom).getTime()
    const to = criteria.addedTo === undefined ? undefined : new Date(criteria.addedTo).getTime()
    chips.push({
      key: 'added',
      label: `${t('library.filter.added')} ${range(from, to, time => formatDate(new Date(time).toISOString()))}`,
      without: withoutCriterion(criteria, 'addedFrom', 'addedTo'),
    })
  }
  if (criteria.runtimeMin !== undefined || criteria.runtimeMax !== undefined) {
    chips.push({
      key: 'runtime',
      label: `${t('library.filter.runtime')} ${range(criteria.runtimeMin, criteria.runtimeMax, formatRuntime)}`,
      without: withoutCriterion(criteria, 'runtimeMin', 'runtimeMax'),
    })
  }

  return chips
}

/** The saved filter the criteria are, the criteria as chips, and the way to clear them. */
function CriteriaBar({
  criteria,
  saved,
  lookups,
  onChange,
}: {
  criteria: LibraryCriteria
  saved: LibraryFilter[]
  lookups: Lookups
  onChange: (criteria: LibraryCriteria) => void
}) {
  const chips = chipsOf(criteria, lookups)
  const current = saved.find(filter => sameCriteria(filter.criteria, criteria))
  const empty = Object.keys(normalizeCriteria(criteria)).length === 0
  if (saved.length === 0 && chips.length === 0) return null

  return (
    <div className="criteria-bar">
      {saved.length > 0 && (
        <label className="saved-filter">
          <span>{t('library.filters.saved.label')}</span>
          <select
            value={current?.id ?? (empty ? 'none' : 'custom')}
            onChange={event => {
              const filter = saved.find(item => String(item.id) === event.target.value)
              onChange(filter?.criteria ?? {})
            }}
          >
            <option value="none">{t('library.filters.saved.nothing')}</option>
            {current === undefined && !empty && <option value="custom">{t('library.filters.saved.custom')}</option>}
            {saved.map(filter => (
              <option key={filter.id} value={filter.id}>
                {filter.name}
              </option>
            ))}
          </select>
        </label>
      )}
      {chips.map(chip => (
        <span key={chip.key} className="criterion">
          <span>{chip.label}</span>
          <button
            type="button"
            aria-label={fill(t('library.chip.remove'), { criterion: chip.label })}
            onClick={() => onChange(chip.without)}
          >
            <Icon name="close" size={12} />
          </button>
        </span>
      ))}
      {chips.length > 0 && (
        <button type="button" className="ghost" onClick={() => onChange({ kind: criteria.kind, q: criteria.q })}>
          {t('library.filters.clear')}
        </button>
      )}
    </div>
  )
}

/** What a fact says of a media, as text; empty when it says nothing. */
function factText(fact: Fact, media: LibraryItem, summary: MediaSummary, lookups: Lookups): string {
  switch (fact) {
    case 'kind':
      return t(`library.kind.${media.kind}`)
    case 'year':
      return media.year === undefined ? '' : String(media.year)
    case 'content':
      return media.kind === 'series'
        ? `${summary.seasons} ${plural(summary.seasons, 'library.seasons')} · ${summary.units} ${plural(summary.units, 'library.episodes')}`
        : ''
    case 'series':
      return media.seriesStatus === undefined ? '' : t(`series.${media.seriesStatus}`)
    case 'progress':
      return summary.released > 0 ? `${summary.held}/${summary.released}` : ''
    case 'quality':
      return qualityText(summary, lookups.quality)
    case 'size':
      return summary.files > 0 ? formatSize(summary.sizeOnDisk) : ''
    case 'profile':
      return [...new Set(media.versions.map(version => lookups.profile(version.effectiveQualityProfileId)).filter(Boolean))].join(', ')
    case 'rootFolder':
      return [...new Set(media.versions.map(version => lookups.rootFolder(version.rootFolderId)).filter(Boolean))].join(', ')
    case 'runtime':
      return summary.runtimeMinutes === undefined ? '' : formatRuntime(summary.runtimeMinutes)
    case 'language':
      return media.originalLanguage === undefined ? '' : languageName(media.originalLanguage)
    case 'added':
      return formatDate(media.addedAt)
    case 'nextRelease':
      return summary.nextRelease === undefined ? '' : formatDate(summary.nextRelease)
  }
}

function heldText(summary: MediaSummary): string {
  return fill(t('library.held'), { held: String(summary.held), aired: String(summary.released) })
}

/** The facts of a media, one after the other. */
function Facts({ facts, media, summary, lookups }: { facts: Fact[]; media: LibraryItem; summary: MediaSummary; lookups: Lookups }) {
  const parts: ReactNode[] = []
  for (const fact of facts) {
    const text = factText(fact, media, summary, lookups)
    if (text === '') continue
    parts.push(
      <span key={fact} className="fact" title={fact === 'progress' ? heldText(summary) : t(`library.fact.${fact}`)}>
        {text}
      </span>,
    )
  }

  return <>{parts}</>
}

/** How many downloads the queue follows for each media. */
type Downloads = Map<number, number>

function PosterGrid({
  items,
  display,
  lookups,
  downloads,
}: {
  items: LibraryItem[]
  display: LibraryDisplay
  lookups: Lookups
  downloads: Downloads
}) {
  const list = useRef<HTMLUListElement>(null)
  // The height of a row follows the size of the posters and what is shown under them.
  const look = `posters ${display.posterSize} ${display.posterTitle} ${display.posterFacts.length > 0}`
  const shown = useRowWindow(list, items.length, look, true)

  return (
    <ul ref={list} className="grid" data-size={display.posterSize} style={{ paddingTop: shown.before, paddingBottom: shown.after }}>
      {items.slice(shown.start, shown.end).map((media, i) => {
        const summary = media.summary

        return (
          <li key={media.id} data-row data-monitored={media.monitored} aria-setsize={items.length} aria-posinset={shown.start + i + 1}>
            <Link to={`/media/${media.id}`} className="card" aria-label={display.posterTitle ? undefined : media.title}>
              <span className="poster-frame">
                <Poster path={media.posterPath} title={media.title} />
                {display.posterState && <SeriesFlag status={media.seriesStatus} />}
                {display.posterState && (
                  <StateChips summary={summary} downloads={downloads.get(media.id) ?? 0} cutoffMark={display.cutoffMark} />
                )}
                {display.posterBar && <StateBar summary={summary} />}
                {display.posterFlag && (
                  <span className="poster-flag" data-monitored={media.monitored} aria-hidden="true">
                    <Icon name="bookmark" size={14} />
                  </span>
                )}
              </span>
              {display.posterTitle && <span className="title">{media.title}</span>}
            </Link>
            {display.posterFacts.length > 0 && (
              <span className="meta poster-facts">
                <Facts facts={display.posterFacts} media={media} summary={summary} lookups={lookups} />
              </span>
            )}
          </li>
        )
      })}
    </ul>
  )
}

function LibraryTable({
  items,
  display,
  order,
  lookups,
  downloads,
  onSort,
  onColumns,
}: {
  items: LibraryItem[]
  display: LibraryDisplay
  order: LibraryOrder
  lookups: Lookups
  downloads: Downloads
  onSort: (order: LibraryOrder) => void
  onColumns: () => void
}) {
  const body = useRef<HTMLTableSectionElement>(null)
  const shown = useRowWindow(body, items.length, 'table', false)
  const columns = display.columns.filter(column => column.shown).map(column => column.fact)
  const header = (label: string, sort: LibraryOrder['sort'] | undefined, className?: string) => {
    if (sort === undefined) {
      return (
        <th scope="col" className={className}>
          {label}
        </th>
      )
    }
    const sorted = order.sort === sort

    return (
      <th scope="col" className={className} aria-sort={sorted ? (order.order === 'asc' ? 'ascending' : 'descending') : undefined}>
        <button
          type="button"
          className="sort"
          onClick={() => onSort({ sort, order: sorted && order.order === 'asc' ? 'desc' : 'asc' })}
        >
          {label}
          {sorted && <Icon name={order.order === 'asc' ? 'arrowUp' : 'arrowDown'} size={12} />}
        </button>
      </th>
    )
  }
  // The rows not rendered keep their room, so that the scroll bar says where the view is.
  const spacer = (height: number) =>
    height > 0 && (
      <tr className="spacer" aria-hidden="true">
        <td colSpan={columns.length + 3} style={{ height }} />
      </tr>
    )

  return (
    <div className="table-wrap">
      <table className="library-table" aria-rowcount={items.length + 1}>
        <thead>
          <tr aria-rowindex={1}>
            <th scope="col" className="narrow">
              <span className="visually-hidden">{t('monitored.yes')}</span>
            </th>
            {header(t('library.column.title'), 'title')}
            {columns.map(fact => (
              <FactHeader key={fact} fact={fact} render={header} />
            ))}
            <th scope="col" className="narrow">
              <button
                type="button"
                className="icon-button"
                aria-label={t('library.options.columns')}
                title={t('library.options.columns')}
                onClick={onColumns}
              >
                <Icon name="table" size={14} />
              </button>
            </th>
          </tr>
        </thead>
        <tbody ref={body}>
          {spacer(shown.before)}
          {items.slice(shown.start, shown.end).map((media, i) => {
            const summary = media.summary

            return (
              <tr key={media.id} data-row aria-rowindex={shown.start + i + 2}>
                <td className="narrow">
                  <Monitored monitored={media.monitored} />
                </td>
                <th scope="row">
                  <span className="row-title">
                    <Link to={`/media/${media.id}`}>{media.title}</Link>
                    <SeriesFlag status={media.seriesStatus} />
                  </span>
                </th>
                {columns.map(fact => (
                  <td key={fact} className={fact === 'size' || fact === 'runtime' ? 'numeric nowrap' : 'nowrap'}>
                    {fact === 'progress' ? (
                      <span className="list-progress">
                        <StateBar summary={summary} />
                        <StateChips summary={summary} downloads={downloads.get(media.id) ?? 0} cutoffMark={display.cutoffMark} />
                        {titleState(summary) !== 'partial' && <span className="ratio">{factText(fact, media, summary, lookups)}</span>}
                      </span>
                    ) : fact === 'quality' && summary.qualities.length > 0 ? (
                      <span className="quality-tag">{factText(fact, media, summary, lookups)}</span>
                    ) : (
                      factText(fact, media, summary, lookups) || <span className="faint">—</span>
                    )}
                  </td>
                ))}
                <td />
              </tr>
            )
          })}
          {spacer(shown.after)}
        </tbody>
      </table>
    </div>
  )
}

function FactHeader({
  fact,
  render,
}: {
  fact: Fact
  render: (label: string, sort: LibraryOrder['sort'] | undefined, className?: string) => ReactNode
}) {
  return <>{render(t(`library.column.${fact}`), FACT_SORT[fact], fact === 'size' || fact === 'runtime' ? 'numeric' : undefined)}</>
}

function CompactList({
  items,
  display,
  lookups,
  downloads,
}: {
  items: LibraryItem[]
  display: LibraryDisplay
  lookups: Lookups
  downloads: Downloads
}) {
  const list = useRef<HTMLUListElement>(null)
  const look = `compact ${display.compactPoster} ${display.compactOverview} ${display.compactFacts.length > 0}`
  const shown = useRowWindow(list, items.length, look, false)

  return (
    <ul
      ref={list}
      className="compact-list"
      data-poster={display.compactPoster}
      style={{ paddingTop: shown.before, paddingBottom: shown.after }}
    >
      {items.slice(shown.start, shown.end).map((media, i) => {
        const summary = media.summary

        return (
          <li key={media.id} data-row data-monitored={media.monitored} aria-setsize={items.length} aria-posinset={shown.start + i + 1}>
            {display.compactPoster && (
              <span className="compact-poster">
                <Poster path={media.posterPath} title={media.title} />
              </span>
            )}
            <div className="compact-body">
              <div className="compact-title">
                <Monitored monitored={media.monitored} />
                <Link to={`/media/${media.id}`}>{media.title}</Link>
                <SeriesFlag status={media.seriesStatus} />
              </div>
              {display.compactFacts.length > 0 && (
                <div className="meta compact-facts">
                  <Facts facts={display.compactFacts} media={media} summary={summary} lookups={lookups} />
                </div>
              )}
              {/* Present even when empty: every row of the list has one height. */}
              {display.compactOverview && <p className="compact-overview">{media.overview}</p>}
            </div>
            <span className="list-progress compact-progress">
              <StateBar summary={summary} />
              <StateChips summary={summary} downloads={downloads.get(media.id) ?? 0} cutoffMark={display.cutoffMark} />
              {summary.released > 0 && titleState(summary) !== 'partial' && (
                <span className="ratio" title={heldText(summary)}>
                  {summary.held}/{summary.released}
                </span>
              )}
            </span>
          </li>
        )
      })}
    </ul>
  )
}
