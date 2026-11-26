import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useEffect, useId, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'

import {
  type ActivityScope,
  ACTIVE_STATUSES,
  ENDED_STATUSES,
  ENDED_SEGMENTS,
  EVENT_KINDS,
  HISTORY_SEGMENTS,
  PERIODS,
  type Segment,
  QUEUE_SEGMENTS,
  activityFromParams,
  countActivity,
  hasCriterion,
  highlightParts,
  normalizeActivity,
  periodOf,
  sameActivity,
  segmentCount,
  segmentOf,
  toggleActivityValue,
  withPeriod,
  withoutActivity,
  writeActivity,
} from '../activity'
import {
  type ActivityCriteria,
  type ActivityFilter,
  type ActivityTab,
  ApiError,
  addActivityFilter,
  listActivityFilters,
  listDownloadClients,
  listIndexers,
  removeActivityFilter,
  replaceActivityFilter,
} from '../api/client'
import { fill } from '../decision'
import { type MessageKey, formatDate, language, lookup, t } from '../i18n'
import { Icon } from '../layout/Icon'

/** How long the search waits for the next keystroke before asking the server. */
const SEARCH_DELAY_MS = 250

const DAY_MS = 24 * 60 * 60 * 1000

/** A count as the language writes it: 9 922. */
const countFormat = new Intl.NumberFormat(language)

export function formatCount(count: number): string {
  return countFormat.format(count)
}

/** The text of a key built from values the types do not narrow. */
function text(key: string): string {
  return lookup(key) ?? key
}

/** The query of the saved filters of a tab. */
export const activityFiltersKey = (tab: ActivityTab) => ['activity-filters', tab] as const

/** The segments of a scope, and the list criterion they set. */
export function segmentsOf(scope: ActivityScope): { segments: readonly Segment[]; key: 'kind' | 'status' } | undefined {
  if (scope === 'history' || scope === 'media') return { segments: HISTORY_SEGMENTS, key: 'kind' }
  if (scope === 'queue') return { segments: QUEUE_SEGMENTS, key: 'status' }
  if (scope === 'ended') return { segments: ENDED_SEGMENTS, key: 'status' }

  return undefined
}

/** The name segments go by in the texts. */
function segmentGroup(scope: ActivityScope): 'history' | 'queue' | 'ended' {
  return scope === 'media' ? 'history' : scope === 'queue' || scope === 'ended' ? scope : 'history'
}

/**
 * The criteria of a scope, kept in the address so that a reload or a link
 * shows the same rows (ADR 0045), with the search as it is typed, sent a
 * moment after the last keystroke.
 */
export function useActivityCriteria(scope: ActivityScope) {
  const [params, setParams] = useSearchParams()
  const criteria = useMemo(() => activityFromParams(params, scope), [params, scope])
  const q = criteria.q ?? ''
  const [typed, setTyped] = useState(q)
  const [seen, setSeen] = useState(q)
  // A search changed from elsewhere (a chip, a saved filter) replaces what was typed.
  if (q !== seen) {
    setSeen(q)
    if (q !== typed.trim()) setTyped(q)
  }
  const search = typed.trim()
  const apply = (next: ActivityCriteria) => setParams(writeActivity(params, next), { replace: true })

  useEffect(() => {
    if (search === q) return
    const timer = setTimeout(
      () => setParams(writeActivity(params, { ...criteria, q: search === '' ? undefined : search }), { replace: true }),
      SEARCH_DELAY_MS,
    )

    return () => clearTimeout(timer)
  }, [search, q, params, criteria, setParams])

  return { criteria, normal: normalizeActivity(criteria), typed, setTyped, apply }
}

/** A text with what is searched for marked. */
export function Highlight({ text: value, search }: { text: string; search: string | undefined }) {
  const parts = highlightParts(value, search ?? '')

  return (
    <>
      {parts.map((part, i) =>
        part.found ? (
          <mark key={i} className="found">
            {part.text}
          </mark>
        ) : (
          part.text
        ),
      )}
    </>
  )
}

/** A value of a row that narrows the list to it when clicked. */
export function ValueButton({ label, title, onClick, children }: { label?: string; title: string; onClick: () => void; children: ReactNode }) {
  return (
    <button type="button" className="value" title={title} aria-label={label} onClick={onClick}>
      {children}
    </button>
  )
}

/**
 * The search, the segments and the button of the panel of a scope, and how
 * many rows the criteria keep of how many there are.
 */
export function ActivityToolbar({
  scope,
  criteria,
  typed,
  onType,
  counts: byValue,
  total,
  whole,
  onApply,
  onFilters,
}: {
  scope: ActivityScope
  criteria: ActivityCriteria
  typed: string
  onType: (text: string) => void
  /** How many rows each value of the list of the segments keeps, from the first page. */
  counts: Readonly<Record<string, number>> | undefined
  total: number | undefined
  /** How many rows there are without any criterion, when the criteria narrow them. */
  whole: number | undefined
  onApply: (criteria: ActivityCriteria) => void
  onFilters: () => void
}) {
  const searchId = useId()
  const shortcuts = segmentsOf(scope)
  const group = segmentGroup(scope)
  const current = shortcuts === undefined ? undefined : segmentOf(shortcuts.segments, criteria[shortcuts.key])
  const active = countActivity(criteria, shortcuts?.segments ?? [], shortcuts?.key)
  const placeholder =
    scope === 'blocklist'
      ? t('activity.search.placeholder.blocklist')
      : scope === 'queue' || scope === 'ended'
        ? t('activity.search.placeholder.grabs')
        : t('activity.search.placeholder.history')

  return (
    <div className="toolbar activity-bar">
      <search className="library-search">
        <label htmlFor={searchId} className="visually-hidden">
          {t('activity.search.label')}
        </label>
        <Icon name="search" size={16} />
        <input
          id={searchId}
          type="search"
          value={typed}
          spellCheck={false}
          autoComplete="off"
          placeholder={placeholder}
          onChange={event => onType(event.target.value)}
        />
      </search>
      {shortcuts !== undefined && (
        <div
          className="segmented"
          role="radiogroup"
          aria-label={shortcuts.key === 'kind' ? t('activity.segments.history') : t('activity.segments.grabs')}
        >
          {shortcuts.segments.map(segment => (
            <button
              key={segment.id}
              type="button"
              role="radio"
              aria-checked={current === segment.id}
              onClick={() => onApply({ ...criteria, [shortcuts.key]: segment.values.length === 0 ? undefined : [...segment.values] })}
            >
              {text(`activity.segment.${group}.${segment.id}`)}
              {byValue !== undefined && <span className="segment-count">{formatCount(segmentCount(shortcuts.segments, segment.id, byValue))}</span>}
            </button>
          ))}
        </div>
      )}
      <button type="button" className={active > 0 ? undefined : 'quiet'} aria-haspopup="dialog" onClick={onFilters}>
        <Icon name="filter" size={16} />
        {t('library.filters')}
        {active > 0 && <span className="button-count">{active}</span>}
      </button>
      {total !== undefined && (
        <span className="activity-total" role="status">
          {whole === undefined ? formatCount(total) : fill(t('activity.total'), { shown: formatCount(total), total: formatCount(whole) })}
        </span>
      )}
    </div>
  )
}

/** A day of the API for a date input; a day before for the end of a range, whose bound is the start of the next day. */
function dayOf(value: string | undefined, shift = 0): string {
  if (value === undefined) return ''
  const time = new Date(value).getTime()

  return Number.isNaN(time) ? '' : new Date(time + shift).toISOString().slice(0, 10)
}

function startOf(day: string, shift = 0): string | undefined {
  if (day === '') return undefined
  const time = new Date(`${day}T00:00:00Z`).getTime()

  return Number.isNaN(time) ? undefined : new Date(time + shift).toISOString()
}

/** One criterion as a chip: what it says, and the criteria without it. */
interface Chip {
  key: string
  label: string
  without: ActivityCriteria
}

function periodText(criteria: ActivityCriteria): string | undefined {
  if (criteria.withinDays === 1) return t('activity.chip.day')
  if (criteria.withinDays !== undefined) return fill(t('activity.chip.withinDays'), { days: String(criteria.withinDays) })
  const from = criteria.since === undefined ? undefined : formatDate(criteria.since)
  const to = criteria.until === undefined ? undefined : formatDate(dayOf(criteria.until, -DAY_MS))
  if (from !== undefined && to !== undefined) return fill(t('activity.chip.range'), { from, to })
  if (from !== undefined) return fill(t('activity.chip.since'), { date: from })
  if (to !== undefined) return fill(t('activity.chip.until'), { date: to })

  return undefined
}

/** The criteria of the panel as chips; the search has its field, and a list a segment names its segment. */
function chipsOf(scope: ActivityScope, criteria: ActivityCriteria): Chip[] {
  const chips: Chip[] = []
  const shortcuts = segmentsOf(scope)
  const kinds = criteria.kind ?? []
  if (kinds.length > 0 && (shortcuts?.key !== 'kind' || segmentOf(shortcuts.segments, kinds) === undefined)) {
    chips.push({
      key: 'kind',
      label: `${t('activity.filter.kind')} : ${kinds.map(kind => text(`event.${kind}`)).join(', ')}`,
      without: withoutActivity(criteria, 'kind'),
    })
  }
  const statuses = criteria.status ?? []
  if (statuses.length > 0 && (shortcuts?.key !== 'status' || segmentOf(shortcuts.segments, statuses) === undefined)) {
    chips.push({
      key: 'status',
      label: `${t('activity.filter.status')} : ${statuses.map(status => text(`grab.status.${status}`)).join(', ')}`,
      without: withoutActivity(criteria, 'status'),
    })
  }
  if (criteria.mediaKind !== undefined) {
    chips.push({
      key: 'mediaKind',
      label: `${t('activity.filter.mediaKind')} : ${t(`activity.filter.mediaKind.${criteria.mediaKind}`)}`,
      without: withoutActivity(criteria, 'mediaKind'),
    })
  }
  for (const key of ['indexer', 'downloadClient'] as const) {
    const names = criteria[key] ?? []
    if (names.length > 0) {
      chips.push({ key, label: `${t(`activity.filter.${key}`)} : ${names.join(', ')}`, without: withoutActivity(criteria, key) })
    }
  }
  const period = periodText(criteria)
  if (period !== undefined) {
    chips.push({ key: 'period', label: `${t('activity.filter.period')} : ${period}`, without: withoutActivity(criteria, 'since', 'until', 'withinDays') })
  }

  return chips
}

/** The criteria once the panel is cleared: the search and a segment stay, each has its own control. */
function cleared(scope: ActivityScope, criteria: ActivityCriteria): ActivityCriteria {
  const shortcuts = segmentsOf(scope)
  const values = shortcuts === undefined ? undefined : criteria[shortcuts.key]
  const named = shortcuts !== undefined && values !== undefined && segmentOf(shortcuts.segments, values) !== undefined

  return named && shortcuts !== undefined ? { q: criteria.q, [shortcuts.key]: values } : { q: criteria.q }
}

/** The saved filter the criteria are, the criteria as chips, and the way to clear them. */
export function ActivityChips({
  scope,
  criteria,
  saved,
  onApply,
}: {
  scope: ActivityScope
  criteria: ActivityCriteria
  saved: readonly ActivityFilter[]
  onApply: (criteria: ActivityCriteria) => void
}) {
  const chips = chipsOf(scope, criteria)
  const current = saved.find(filter => sameActivity(filter.criteria, criteria))
  const empty = Object.keys(normalizeActivity(criteria)).length === 0
  if (saved.length === 0 && chips.length === 0) return null

  return (
    <div className="criteria-bar">
      {saved.length > 0 && (
        <label className="saved-filter">
          <span>{t('library.filters.saved.label')}</span>
          <select
            value={current?.id ?? (empty ? 'none' : 'custom')}
            onChange={event => onApply(saved.find(item => String(item.id) === event.target.value)?.criteria ?? {})}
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
          <button type="button" aria-label={fill(t('library.chip.remove'), { criterion: chip.label })} onClick={() => onApply(chip.without)}>
            <Icon name="close" size={12} />
          </button>
        </span>
      ))}
      {chips.length > 0 && (
        <button type="button" className="ghost" onClick={() => onApply(cleared(scope, criteria))}>
          {t('library.filters.clear')}
        </button>
      )}
    </div>
  )
}

/** One saved filter: applied with a click, renamed in place, removed after a confirmation. */
function SavedFilterRow({
  filter,
  current,
  onApply,
}: {
  filter: ActivityFilter
  current: boolean
  onApply: (criteria: ActivityCriteria) => void
}) {
  const queryClient = useQueryClient()
  const [renaming, setRenaming] = useState<string | undefined>()
  const [removing, setRemoving] = useState(false)
  const settled = () => queryClient.invalidateQueries({ queryKey: activityFiltersKey(filter.tab) })
  const rename = useMutation({
    mutationFn: (name: string) => replaceActivityFilter(filter.id, { tab: filter.tab, name, criteria: filter.criteria }),
    onSuccess: async () => {
      setRenaming(undefined)
      await settled()
    },
  })
  const remove = useMutation({ mutationFn: () => removeActivityFilter(filter.id), onSuccess: settled })

  if (renaming !== undefined) {
    return (
      <li className="saved-row">
        <form
          className="saved-rename"
          onSubmit={event => {
            event.preventDefault()
            if (renaming.trim() !== '') rename.mutate(renaming.trim())
          }}
        >
          <input aria-label={t('library.filters.save.name')} value={renaming} maxLength={100} onChange={event => setRenaming(event.target.value)} />
          <button type="submit" disabled={rename.isPending}>
            {t('library.filters.saved.ok')}
          </button>
          <button type="button" className="ghost" onClick={() => setRenaming(undefined)}>
            {t('library.filters.saved.cancel')}
          </button>
        </form>
        {rename.isError && (
          <p role="alert" className="error">
            {fill(t('library.filters.error'), { detail: rename.error instanceof ApiError ? rename.error.message : '' })}
          </p>
        )}
      </li>
    )
  }

  return (
    <li className="saved-row" aria-current={current ? 'true' : undefined}>
      <button type="button" className="saved-apply" onClick={() => onApply(filter.criteria)}>
        {filter.name}
      </button>
      {removing ? (
        <>
          <button type="button" className="danger" disabled={remove.isPending} onClick={() => remove.mutate()}>
            {t('library.filters.saved.confirm')}
          </button>
          <button type="button" className="ghost" onClick={() => setRemoving(false)}>
            {t('library.filters.saved.cancel')}
          </button>
        </>
      ) : (
        <>
          <button
            type="button"
            className="icon-button"
            aria-label={fill(t('library.filters.saved.rename'), { name: filter.name })}
            title={fill(t('library.filters.saved.rename'), { name: filter.name })}
            onClick={() => setRenaming(filter.name)}
          >
            <Icon name="rename" size={14} />
          </button>
          <button
            type="button"
            className="icon-button"
            aria-label={fill(t('library.filters.saved.remove'), { name: filter.name })}
            title={fill(t('library.filters.saved.remove'), { name: filter.name })}
            onClick={() => setRemoving(true)}
          >
            <Icon name="trash" size={14} />
          </button>
        </>
      )}
    </li>
  )
}

/** Names to tick: those set up, and those the criteria name that are no longer. */
function NameChecks({
  legend,
  names,
  chosen,
  onToggle,
}: {
  legend: string
  names: readonly string[]
  chosen: readonly string[]
  onToggle: (name: string) => void
}) {
  const all = [...new Set([...names, ...chosen])]

  return (
    <fieldset>
      <legend>{legend}</legend>
      {all.length === 0 ? (
        <p className="meta">{t('activity.filter.names.none')}</p>
      ) : (
        <div className="check-list">
          {all.map(name => (
            <label key={name}>
              <input type="checkbox" checked={chosen.includes(name)} onChange={() => onToggle(name)} />
              {name}
            </label>
          ))}
        </div>
      )}
    </fieldset>
  )
}

/**
 * The filters of a scope in the panel of the library: every change applies
 * at once; a tab of the activity keeps its saved filters (ADR 0045).
 */
export function ActivityFiltersPanel({
  scope,
  criteria,
  saved,
  onApply,
  onClose,
}: {
  scope: ActivityScope
  criteria: ActivityCriteria
  saved: readonly ActivityFilter[]
  onApply: (criteria: ActivityCriteria) => void
  onClose: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const queryClient = useQueryClient()
  const tab = scope === 'media' ? undefined : scope
  const current = saved.find(filter => sameActivity(filter.criteria, criteria))
  const [name, setName] = useState(current?.name ?? '')
  const existing = saved.find(filter => filter.name.toLocaleLowerCase() === name.trim().toLocaleLowerCase())
  const save = useMutation({
    mutationFn: () => {
      if (tab === undefined) throw new Error('no tab')
      const draft = { tab, name: name.trim(), criteria: normalizeActivity(criteria) }

      return existing === undefined ? addActivityFilter(draft) : replaceActivityFilter(existing.id, draft)
    },
    onSuccess: () => (tab === undefined ? undefined : queryClient.invalidateQueries({ queryKey: activityFiltersKey(tab) })),
  })
  const indexers = useQuery({ queryKey: ['indexers'], queryFn: listIndexers, staleTime: 60000 })
  const clients = useQuery({ queryKey: ['download-clients'], queryFn: listDownloadClients, staleTime: 60000 })
  const [range, setRange] = useState(periodOf(criteria) === 'range')
  const period = range ? 'range' : periodOf(criteria)

  useEffect(() => {
    if (dialog.current?.open === false) dialog.current.showModal()
  }, [])

  const set = (next: Partial<ActivityCriteria>) => onApply({ ...criteria, ...next })
  const statuses = scope === 'queue' ? ACTIVE_STATUSES : ENDED_STATUSES
  const periodHint =
    scope === 'blocklist'
      ? t('activity.filter.period.blocklist')
      : scope === 'queue' || scope === 'ended'
        ? t('activity.filter.period.grabs')
        : t('activity.filter.period.history')

  return (
    <dialog ref={dialog} className="drawer" aria-labelledby={titleId} onClose={onClose}>
      <header>
        <div>
          <h2 id={titleId}>{t('library.filters.title')}</h2>
          <p className="meta">{t('library.filters.help')}</p>
        </div>
        <button
          type="button"
          className="icon-button"
          aria-label={t('library.filters.close')}
          title={t('library.filters.close')}
          onClick={() => dialog.current?.close()}
        >
          <Icon name="close" size={16} />
        </button>
      </header>
      <div className="drawer-body">
        {tab !== undefined && (
          <section aria-labelledby={`${titleId}-saved`}>
            <h3 id={`${titleId}-saved`}>{t('activity.filters.saved')}</h3>
            {saved.length === 0 ? (
              <p className="meta">{t('library.filters.saved.none')}</p>
            ) : (
              <ul className="saved-list">
                {saved.map(filter => (
                  <SavedFilterRow key={filter.id} filter={filter} current={filter.id === current?.id} onApply={onApply} />
                ))}
              </ul>
            )}
          </section>
        )}

        {hasCriterion(scope, 'kind') && (
          <fieldset>
            <legend>
              {t('activity.filter.kind')} <span className="hint">{t('activity.filter.kind.hint')}</span>
            </legend>
            <div className="toggles">
              {EVENT_KINDS.map(kind => (
                <button
                  key={kind}
                  type="button"
                  aria-pressed={criteria.kind?.includes(kind) ?? false}
                  onClick={() => onApply(toggleActivityValue(criteria, 'kind', kind))}
                >
                  {text(`event.${kind}`)}
                </button>
              ))}
            </div>
          </fieldset>
        )}

        {hasCriterion(scope, 'status') && (
          <fieldset>
            <legend>
              {t('activity.filter.status')} <span className="hint">{t('activity.filter.status.hint')}</span>
            </legend>
            <div className="toggles">
              {statuses.map(status => (
                <button
                  key={status}
                  type="button"
                  aria-pressed={criteria.status?.includes(status) ?? false}
                  onClick={() => onApply(toggleActivityValue(criteria, 'status', status))}
                >
                  {t(`grab.status.${status}`)}
                </button>
              ))}
            </div>
          </fieldset>
        )}

        {hasCriterion(scope, 'mediaKind') && (
          <fieldset>
            <legend>{t('activity.filter.mediaKind')}</legend>
            <div className="segmented" role="radiogroup" aria-label={t('activity.filter.mediaKind')}>
              {(['any', 'movie', 'series'] as const).map(option => (
                <button
                  key={option}
                  type="button"
                  role="radio"
                  aria-checked={(criteria.mediaKind ?? 'any') === option}
                  onClick={() => set({ mediaKind: option === 'any' ? undefined : option })}
                >
                  {t(`activity.filter.mediaKind.${option}`)}
                </button>
              ))}
            </div>
          </fieldset>
        )}

        <NameChecks
          legend={t('activity.filter.indexer')}
          names={indexers.data?.map(indexer => indexer.name) ?? []}
          chosen={criteria.indexer ?? []}
          onToggle={value => onApply(toggleActivityValue(criteria, 'indexer', value))}
        />

        {hasCriterion(scope, 'downloadClient') && (
          <NameChecks
            legend={t('activity.filter.downloadClient')}
            names={clients.data?.map(client => client.name) ?? []}
            chosen={criteria.downloadClient ?? []}
            onToggle={value => onApply(toggleActivityValue(criteria, 'downloadClient', value))}
          />
        )}

        <fieldset>
          <legend>
            {t('activity.filter.period')} <span className="hint">{periodHint}</span>
          </legend>
          <div className="segmented" role="radiogroup" aria-label={t('activity.filter.period')}>
            {PERIODS.map(option => (
              <button
                key={option}
                type="button"
                role="radio"
                aria-checked={period === option}
                onClick={() => {
                  setRange(option === 'range')
                  onApply(withPeriod(criteria, option))
                }}
              >
                {t(`activity.period.${option}` as MessageKey)}
              </button>
            ))}
          </div>
          {period === 'range' && (
            <div className="range-fields">
              <label>
                <span className="faint">{t('activity.period.since')}</span>
                <input type="date" value={dayOf(criteria.since)} onChange={event => set({ since: startOf(event.target.value) })} />
              </label>
              <label>
                <span className="faint">{t('activity.period.until')}</span>
                {/* The day chosen is included: the bound is the start of the next one. */}
                <input
                  type="date"
                  value={dayOf(criteria.until, -DAY_MS)}
                  onChange={event => set({ until: startOf(event.target.value, DAY_MS) })}
                />
              </label>
            </div>
          )}
        </fieldset>
      </div>
      <footer>
        <form
          className="save-filter"
          onSubmit={event => {
            event.preventDefault()
            if (name.trim() !== '' && tab !== undefined) save.mutate()
          }}
        >
          {tab !== undefined && (
            <>
              <label htmlFor={`${titleId}-name`} className="visually-hidden">
                {t('library.filters.save.name')}
              </label>
              <input
                id={`${titleId}-name`}
                placeholder={t('library.filters.save.name')}
                value={name}
                maxLength={100}
                onChange={event => setName(event.target.value)}
              />
              <button type="submit" disabled={name.trim() === '' || save.isPending}>
                {existing === undefined ? t('library.filters.save') : t('library.filters.save.update')}
              </button>
            </>
          )}
          <button type="button" className="ghost" onClick={() => onApply(cleared(scope, criteria))}>
            {t('library.filters.clear')}
          </button>
        </form>
        {save.isError && (
          <p role="alert" className="error">
            {fill(t('library.filters.error'), { detail: save.error instanceof ApiError ? save.error.message : '' })}
          </p>
        )}
      </footer>
    </dialog>
  )
}

/** The saved filters of a tab; none for the history of a media. */
export function useSavedActivityFilters(scope: ActivityScope): ActivityFilter[] {
  const tab = scope === 'media' ? undefined : scope
  const saved = useQuery({
    queryKey: activityFiltersKey(tab ?? 'history'),
    queryFn: () => listActivityFilters(tab ?? 'history'),
    enabled: tab !== undefined,
  })

  return tab === undefined ? [] : (saved.data ?? [])
}

/** Loads the next page while the end of the list comes into view, or on a click. */
export function MoreRows({ hasMore, loading, onMore }: { hasMore: boolean; loading: boolean; onMore: () => Promise<unknown> }) {
  const sentinel = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const node = sentinel.current
    if (node === null || !hasMore || typeof IntersectionObserver === 'undefined') return
    const observer = new IntersectionObserver(
      entries => {
        if (entries.some(entry => entry.isIntersecting) && !loading) void onMore()
      },
      { rootMargin: '600px' },
    )
    observer.observe(node)

    return () => observer.disconnect()
  }, [hasMore, loading, onMore])

  return (
    <>
      <div ref={sentinel} />
      {hasMore && (
        <p className="more">
          <button type="button" className="quiet" disabled={loading} onClick={() => void onMore()}>
            {loading ? t('library.more.loading') : t('library.more')}
          </button>
        </p>
      )}
    </>
  )
}
